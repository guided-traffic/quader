# Security review · module 3: Authorization core

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/{authz,visibility,project,rowfilter,managed,qname,repository}`, of `internal/api/v1`: `access.go`,
`authorize.go`, `authz_api.go`, `authz_explain_api.go`, `roles.go`, `subject.go`, `visibility_api.go`, `ownership_api.go`,
`effective_api.go`, `namespace_api.go`, `projects_api.go`, `project_*.go`, `repositories_*.go`, `repository_*.go`,
`managed_api.go`; compared against `docs/security/{permissions,visibility,delegated-administration}.md`.
Focus: default-allow and fail-open on errors; decision caches after a revocation; a Valkey value deciding access; escalation (a
role above one's own, another project, public where forbidden, instance administrator); delegated administration; what
`internal` includes; a virtual repository reading what a member denies; existence oracles; batch endpoints authorizing one
element; name confusion (case, Unicode, reserved names); row filters on lists but not on reads by id; a stored upstream
credential readable through the API; mass assignment in PATCH; check and act apart in time.

## Findings

2 Medium · 9 Low · 4 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-007](#sr-007) | Medium | Confirmed | Rejected selector texts of a token scope check are kept without a bound in the decision point's cache |
| [SR-008](#sr-008) | Medium | Confirmed | The refusal of a token scope's path pattern names a repository the caller may not read |
| [SR-071](#sr-071) | Low | Confirmed | An anonymous caller tells an existing project key from a missing one by GET /projects/{key} |
| [SR-072](#sr-072) | Low | Confirmed | An Owner's policy write and validation tell another project's service account from a missing principal |
| [SR-073](#sr-073) | Low | Suspicion | The explanation of a caller's own access is decided without the exposure of the endpoint it arrives on |
| [SR-074](#sr-074) | Low | Suspicion | A wiki read addressed to a virtual repository is admitted by the artifacts gate alone |
| [SR-075](#sr-075) | Low | Confirmed | A holder of identities:write alone reaches the role Owner of a project through a member group |
| [SR-076](#sr-076) | Low | Confirmed | A stored default level public is given to new projects and repositories while public is unavailable |
| [SR-077](#sr-077) | Low | Confirmed | An Owner's remote write tells the names of client certificates and outbound proxies, and a certificate's hosts |
| [SR-078](#sr-078) | Low | Confirmed | An Ansible name pattern with an upper-case letter is not folded and matches no name |
| [SR-079](#sr-079) | Low | Confirmed | An anonymous caller reads the Owner references and the creator of every public project |
| [SR-265](#sr-265) | Info | Confirmed | A declaration of a system role other than admin would admit a token with admin: true of a non-administrator |
| [SR-266](#sr-266) | Info | Suspicion | A CI subject without a bundle reads internal, and a repository document that does not parse fails open |
| [SR-267](#sr-267) | Info | Suspicion | A virtual repository's route matches include and exclude patterns on the name as passed |
| [SR-268](#sr-268) | Info | Confirmed | The delivery decider over the snapshot answers delivered when the repository cannot be read |

<a id="sr-007"></a>

### SR-007: Rejected selector texts of a token scope check are kept without a bound in the decision point's cache

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (static trace from the handler to the map insert; no run, no measurement of the growth;
  the rate limit class of the operation was not read)
- **Fixed:** 2026-12-23, by the change "checking or creating a token scope no longer names repositories you may not read, and
  can no longer fill a replica's memory" (package SRF-SCOPE-1; R-ARCH-032, Q-AUTHZ-466 to Q-AUTHZ-468). Reproduced on the old
  code: the cache grew from 0 to 5,001 entries. The decision point's selector cache keeps only texts that parse, a check before
  a save does not use it, and a scope from a request passes the token service's own rules first (16 KiB, 50 grants, the
  grammar).
- **Module:** Authorization core
- **Location:** `internal/authz/decide.go:1078-1102` (`patternCache`, `full`, `reset`),
  `internal/authz/decide.go:1131-1152` (`patternCache.selector`), `internal/authz/index_warning.go:43-50`
  (`coveredOn`), `internal/authz/index_warning.go:60-70` (`HidesIndexFor`); reached from
  `internal/api/v1/tokens_api.go:349-370` (`ValidateTokenScope`), `:304-318` (`scopeWarnings`), `:272-292`
  (`refusePathPatterns`); `internal/auth/scope/scope.go:271` (`ParseStored`)
- **Description:** The engine caches every selector text it parses. A text that parses goes to `sels`, a text that
  does not goes to `bad`, keyed by the whole text. `full()` counts only `len(c.sels)+len(c.res)`, so `bad` is never
  what triggers a reset and has no bound of its own. `POST /api/v1/authz/validate-token-scope` is declared
  `authenticated: true`. Its handler decodes the body, reads the scope with `token.ParseStoredScope` (JSON only, no
  selector grammar, no length check) and calls `HidesIndexFor` with the caller's selector texts. `HidesIndexFor`
  runs `coveredOn`, which asks `selectorsMatch` for every repository of the index, so each text the caller sent is
  parsed and, when it does not parse, stored in `bad` for the life of the process. `qname.ParseSelector` refuses a
  text over 1024 characters, but the refused text is still the map key, so its size is bounded only by
  `api.max_request_body_bytes` (default 1 MiB). No request validation against the OpenAPI schema runs in production
  (`openapi3filter` is used in `apitest` only). `refusePathPatterns` feeds the same cache on the token create
  paths before the token service validates the scope, and rendered CI inline selectors reach it per job.
- **Trigger condition:** Any signed-in caller (a session or a token; no role, no membership) sends scope checks
  whose elements list `read`, a package pattern and selector texts that are not selectors, each call with new
  texts. The index must hold at least one repository. The growth stops only when the installation's own distinct
  selectors and pattern sets pass 4096, which resets all three maps.
- **Impact:** Memory of every API replica the caller reaches grows by up to the body limit per request and is
  never released: a replica runs out of memory and restarts; repeated, the management API and the decision point
  on it are unavailable. No data is disclosed.
- **Fix recommendation:** Count `bad` in the bound and never cache a text that cannot be a selector by length:

  ```go
  func (c *patternCache) full() bool { return len(c.sels)+len(c.bad)+len(c.res) > patternCacheMax }

  func (c *patternCache) selector(t string, in qname.Context) (selector, bool) {
      if len(t) > 4*qname.MaxSelectorLength { // bytes; no selector is longer
          return selector{}, false // not cached
      }
      ...
  }
  ```

  In addition validate the scope (`scope.Validate` or the token service's check) in `ValidateTokenScope` and
  `refusePathPatterns` before any engine helper is called, and answer 422 for a scope that does not validate.
- **Regression test:** `internal/authz`, unit, milliseconds: build an engine with one repository, call
  `HidesIndexFor` 10,000 times with a distinct unparsable selector each (a few bytes), and assert that
  `len(e.compile.bad)` stays at or below `patternCacheMax`. A second case passes one text of 64 KiB and asserts it
  is not a key of `bad`.
- **Dependencies:** none

<a id="sr-008"></a>

### SR-008: The refusal of a token scope's path pattern names a repository the caller may not read

- **Severity / CWE:** Medium / CWE-203
- **Status:** Confirmed (static trace from the four handlers to the three engine helpers and the sentence of the
  422; no run. Not read: the rate limit class of the token operations)
- **Fixed:** 2026-12-23, by the change "checking or creating a token scope no longer names repositories you may not read, and
  can no longer fill a replica's memory" (package SRF-SCOPE-1; R-AUTHZ-005, R-AUTHZ-016). The refusal of a path pattern counts
  only the repositories its writer or the token's owner may read, and who may write is decided before the pattern is judged. A
  pattern that is wrong only for a hidden repository is stored and then folded to lower case or fails closed, because a refusal
  would name the hidden repository.
- **Module:** Authorization core
- **Location:** `internal/api/v1/tokens_api.go:272-293` (`refusePathPatterns`), `:443` (`CreateToken`),
  `internal/api/v1/technical_tokens_api.go:349`, `internal/api/v1/cli_login_api.go:327`,
  `internal/api/v1/ollama_keys_api.go:69`; `internal/authz/path_case.go:15-33` (`UpperCasePath`),
  `internal/authz/path_inpackage.go:39-56` (`InPackagePath`), `internal/authz/path_nopackage.go:74-98`
  (`NoPackagePaths`); the sentences: `internal/authz/validate.go:543-545` (`upperCaseDetail`),
  `internal/authz/path_inpackage.go:80-88`, `internal/authz/path_nopackage.go:124-130`
- **Description:** A token create refuses a scope whose path pattern cannot work on a repository its selectors
  cover. The three helpers walk every repository of the installed index (`for _, r := range idx.repos`), match
  the caller's selector texts against it and, at the first hit, return its qualified name, which the 422
  `invalid_scope` prints: "... covers `<project>/<key>`, whose format stores lower-case paths", "... names only
  paths inside the package ... of `<project>/<key>`", "... cannot narrow `<project>/<key>`: an APT archive
  has no document per package". No helper asks whether the caller may read the repository, and
  `refusePathPatterns` runs before the token service validates anything. The warning of the same form was
  narrowed to what the token's owner may read for exactly this reason (Q-AUTHZ-461,
  `docs/spec/authorization.md:9079`: "learn from the warning that a Debian repository it may not read exists");
  the refusals were left as they were and tell more than that warning did: the name, and by the sentence the
  format family. `idx.repos` is a map, so repeated requests with a selector that covers everything answer with
  different repositories; a project glob, a key glob and the `:<format>` filter of a selector narrow the walk,
  and a key selector answers for one exact name. `hideExistence` and a `private` level play no part.
- **Trigger condition:** Any signed-in principal that may ask for a personal token (a user, external ones
  included, or a service account), with no membership and no capability, sends a token create whose scope
  element holds selectors of its choice and one path pattern of the refused kinds: any restricting pattern
  (formats without a package document: Debian, RPM, apk, conda, CRAN, Helm, ClamAV), a pattern with an
  upper-case letter (NuGet, Ansible, Ollama), or a pattern inside a package (every format with package names).
  Nothing is stored: the request ends with the 422.
- **Impact:** The caller reads the qualified names of repositories it may not read, of every project, with
  their format family, one per request, and so the project keys. This defeats R-AUTHZ-016 (one 404 for a
  hidden and a missing repository) and `hideExistence` for names. No content, grant or configuration leaks.
- **Fix recommendation:** Count only the repositories the token's owner reads, as `HidesIndexFor` does, and
  never name a repository in the sentence of a scope's refusal:

  ```go
  // internal/api/v1/tokens_api.go
  func (s *Server) refusePathPatterns(ctx context.Context, owner *authz.Subject, raw []byte) error {
      ...
      if bad := eng.NoPackagePathsFor(ctx, *owner, qname.Context{}, g.Repositories, inc, exc); len(bad) > 0 {
          return errs.E(errs.Unprocessable, errs.CodeInvalidScope, bad[0].Detail) // readable repositories only
      }
  ```

  with the helpers filtering their candidates by `ReadableOn(idx, owner, ...)` before the first hit. A pattern
  that would only fail on an unreadable repository is then taken, which is safe: the decision point folds the
  case (Q-AUTHZ-254) and decides a package without a path fail closed (Q-AUTHZ-343).
- **Regression test:** `internal/api/v1` (the handler test that runs `refusePathPatterns` over a real decision
  point, beside `TestR_AUTHZ_005_ATokenScopesUpperCasePathPatternOverALowerCaseFormatIsRefused`), bytes and
  milliseconds: an index with one private NuGet repository of project `ops`; a subject without grants creates
  a token with the selector `*/*` and the path pattern `Acme/**`; assert the answer does not hold `ops/` and
  equals the answer of the same request against an index without that repository.
- **Dependencies:** Q-AUTHZ-461 (the decision that closed the warning's side); H-45 is the timing neighbour.
  Shares the pattern, not the fix, with [SR-072](#sr-072).

<a id="sr-071"></a>

### SR-071: An anonymous caller tells an existing project key from a missing one by GET /projects/{key}

- **Severity / CWE:** Low / CWE-204
- **Status:** Confirmed (static trace: stage `noCredential`, declaration `public: true`, handler order; the
  text of the two answers was read, the HTTP answers were not produced)
- **Fixed:** 2026-12-23, by the change "without signing in, nobody can find out which project keys exist or read the names of a
  public project's Owners" (package SRL-PROJECTREAD-1; R-AUTHZ-026, R-API-047, Q-AUTHZ-469). While nothing is public an
  anonymous caller is answered 401 before the project is looked up, for the project and for its storage quota.
- **Module:** Authorization core
- **Location:** `internal/api/v1/projects_api.go:526-541` (`GetProject`: `svc.Get` at 530, `anonymousGate` at 534),
  `internal/api/v1/repositories_api.go:81-90` (`anonymousGate`), `internal/app/wire_authz.go:97-107`
  (`publicContent`), `internal/auth/stage.go:700-715` (`noCredential`); the same order in
  `internal/api/v1/storage_quota_api.go:55-60` (`GetProjectStorageQuota`, outside this module)
- **Description:** `GET /api/v1/projects/{key}` is declared `public: true`. The handler reads the project from the
  database first and only then asks `anonymousGate`. A key that names no project answers 404 from `svc.Get`; a key
  that names a project answers 401 from the gate while no repository is `public`. Once public content exists the
  two cases are the same 404 (`sight.listed` then `notFoundProject`), and on an endpoint with
  `auth.anonymous: false` the authentication stage answers 401 for both. The gap is the state between: the endpoint
  admits requests without a credential and nothing is public. The lookup also costs a database read per
  unauthenticated request before any gate.
- **Trigger condition:** No credential. An endpoint with `auth.anonymous: true` and an index without public
  content (`Index.PublicContent()` false): for example anonymous access switched on ahead of the first public
  repository, or after the last one was made private.
- **Impact:** An outside caller enumerates the project keys of an installation that shows nothing to anonymous
  callers. Keys are 2 to 32 characters and usually name teams, customers or products. Nothing else of a project
  leaks.
- **Fix recommendation:** Ask the gate before the lookup, in both handlers:

  ```go
  err = s.anonymousGate(r.Context())
  if err == nil { p, err = svc.Get(r.Context(), key) }
  ```

- **Regression test:** `internal/api/v1`, handler test with the in-memory project service, milliseconds: an
  anonymous request with `PublicContent` returning false gets 401 with the same body for a stored key and for a
  key that does not exist; the project service's `Get` is not called.
- **Dependencies:** H-45 (timing of hidden resources) is the documented neighbour; this is a status difference.

<details>
<summary>The same flaw as module 5 (Management API handlers, files n to z) reported it: "The storage quota read of a project tells an anonymous caller which project keys exist"</summary>

The duplicate check's note: The kept finding already names the same lookup-before-`anonymousGate` order in
`GetProjectStorageQuota` (storage_quota_api.go:55-60) and fixes both handlers, so the dropped one is its second handler seen
from the other module; take over the `quotaProject` -> `svc.Get` trace of the quota handler and the dependency R-AUTHZ-016.

- **Severity / CWE:** Low / CWE-203 (CWE-204)
- **Status:** Confirmed (order of the calls read in the handler; the 404 of `project.Service.Get` read in
  `internal/project/store.go`; the central step admits the operation as `public`)
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/storage_quota_api.go:55-63` (`GetProjectStorageQuota`, `quotaProject`); the
  same order stands in `internal/api/v1/projects_api.go:526` (`GetProject`, another module's file)
- **Description:** the operation is declared `public`, so the handler decides. It loads the project first
  (`quotaProject` -> `svc.Get`, 404 for a missing key) and only then runs `s.anonymousGate(ctx)`. While the
  anonymous gate is closed (anonymous access is not admitted or nothing is public) an anonymous caller gets
  404 for a key no project has and 401 for a key that exists. With the gate open the answers are equal (a
  hidden project is answered with the text of a missing one).
- **Trigger condition:** no credential; an installation whose anonymous gate is closed, which is the state of
  an installation that wants to show nothing to the outside.
- **Impact:** enumeration of project keys without signing in.
- **Fix recommendation:** run `anonymousGate` before the project is loaded, in both handlers:
  `if err := s.anonymousGate(ctx); err != nil { httpserver.Problem(w, r, err); return }`.
- **Regression test:** `internal/api/v1`, handler test with the gate closed: an anonymous request for an
  existing and for a missing project key must both answer 401. Bytes, milliseconds.
- **Dependencies:** R-AUTHZ-016; none

</details>

<a id="sr-072"></a>

### SR-072: An Owner's policy write and validation tell another project's service account from a missing principal

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed (static trace of the three write handlers, the validation handler and `projectRule`;
  `AsProjectOwner` has no caller outside tests; the owner-change path was traced to `refuseForeignAccount`)
- **Fixed:** 2026-12-25, by the change "a refusal or a policy list no longer tells a project's Owner which accounts, client
  certificates and outbound proxies exist elsewhere in the installation" (package SRL-OWNERORACLE-1; R-AUTHZ-019, R-AUTHZ-026,
  Q-AUTHZ-197, Q-AUTHZ-1140). A service account of another project or repository gets an Owner, a delegated manager and a
  package's owner the same answer as a name that does not exist, in a policy, its validation, a package's owners and a
  reservation; a holder of the operation's capability keeps the precise reason. A unit test and cases of the integration areas
  `authz` and `repository` hold it.
- **Module:** Authorization core
- **Location:** `internal/authz/validate.go:119` (`AsProjectOwner`), `internal/authz/validate.go:567-596`
  (`projectRule`), `internal/api/v1/authz_api.go:63-69` (`policyWriteOpts`),
  `internal/api/v1/project_policies_api.go:192-241`, `:270-308`, `:313-357` (create, replace, patch),
  `internal/api/v1/authz_api.go:366-392` (`ValidatePermissionPolicy`); second place:
  `internal/authz/ownership.go:949-977` (`AddOwnerTx`), `:822-858` (`ownerRef`), `:880-893`
  (`refuseForeignAccount`)
- **Description:** `projectRule` answers `No principal ... exists.` for a service account of another project only
  when the write carries `writeOpts.owner`. `AsProjectOwner`, which sets it for an Owner without a policies
  capability, is called by tests only. The handlers of `/projects/{projectKey}/policies` pass `policyWriteOpts`
  (CI visibility only) and, for a delegated manager, `AsDelegate`. So an Owner gets the reason `outside_project`
  ("belongs to another project") for an account that exists and `unknown` for one that does not, and for a name
  of three parts `outside_repository` against `unknown`, which also tells whether a repository of another project
  has an account of that name. A delegated manager, who holds less, gets the hiding answer because `AsDelegate`
  sets `owner`. `docs/security/delegated-administration.md:141-143` and `docs/security/permissions.md:473` state
  the hiding as built. The owner operations have the same difference for a wider audience: an owner of a package
  name who may still publish it adds an owner by reference, and `ownerRef` answers `unknown` for a missing
  principal while `refuseForeignAccount` answers `outside_project` and names the project key for an existing one.
- **Trigger condition:** A user who is Owner of any project, through a session or a token with `admin: true`,
  writes or validates a project policy whose entry names `service-account:<otherProject>/<name>`. Or: a user or
  service account that owns a package name in a repository with ownership enforced and holds `deploy` there
  posts that reference to the name's owners. No capability is needed.
- **Impact:** Existence of service accounts of projects the caller is no member of, and with it of those project
  keys and, for three-part names, repository keys. No credential and no grant is disclosed or changed.
- **Fix recommendation:** Mark the Owner's write where the API already knows it, next to `delegateWriteOpts`:

  ```go
  if held, _ := s.holds(ctx, capPoliciesWrite); !held { opts = append(opts, authz.AsProjectOwner(projectKey)) }
  ```

  for create, replace, patch and for `validate-policy` (`capPoliciesRead`). In `AddOwnerTx` answer the reason
  `unknown` for a foreign project's account unless the caller holds `identities:read`.
- **Regression test:** `test/integration/authz` (or the handler test of `internal/api/v1` with the stub policy
  service), bytes and milliseconds: an Owner of project `web` validates a policy naming an existing account of
  project `ops` and one naming a missing account; both answers carry the same reason and detail shape. The
  existing `internal/authz/project_oracle_test.go` asserts this only with the option passed by hand.
- **Dependencies:** H-392 (an Owner enumerates user and group names) is the documented neighbour and does not
  cover service accounts of other projects.

<a id="sr-073"></a>

### SR-073: The explanation of a caller's own access is decided without the exposure of the endpoint it arrives on

- **Severity / CWE:** Low / CWE-200
- **Status:** Suspicion (verified: the subject of a self explanation takes the endpoint of the question, an empty
  endpoint admits everything in `ExposureCeiling.Admits`; not verified: whether an endpoint with exposure rules
  serves `/api/v1/authz/explain` in a deployed configuration, and whether the spec decides this on purpose)
- **Fixed:** 2026-12-24, by the change "Explain access no longer describes a repository that the endpoint it is asked on hides"
  (package SRL-EXPLAINHIDDEN-1; R-AUTHZ-024, R-EP-014, Q-AUTHZ-472). The endpoint a request comes on decides whether the
  repository exists for the asker, for every caller, administrators included, and for every kind of explanation; an `endpoint`
  named in the question does not lift it. The builder's test compares the whole explanation of a hidden repository with that of
  a missing one (five kinds of asker, four named endpoints, three questions); two HTTP answers were not compared. What stays is
  H-4992: inside a repository the endpoint exposes, the explanation names what the endpoint hides in it (SRF-EXPLAINEP-1).
- **Module:** Authorization core
- **Location:** `internal/authz/explain_service.go:164-180` (`explainSubject`), `:269-272` (`Subject.explained`),
  `:117` (`readsRepository` on the explained subject), `internal/authz/exposure.go:475-478` (`Admits`)
- **Description:** A caller who explains itself is decided as `caller.explained(eq.Endpoint)`, which replaces the
  request's endpoint by the one named in the body, and by none when the body names none. Without an endpoint the
  exposure ceiling admits every coordinate. The test that keeps a hidden repository equal to a missing one
  (`readsRepository`) runs on that subject. The lists and reads of the management API apply the request's
  endpoint (`visibleKeys(..., true)`, `GetRepository`), so a repository an endpoint does not expose is a 404
  there, while the explanation on the same endpoint answers `known`, its class, its format and the sources of
  the caller's grants.
- **Trigger condition:** A signed-in caller, or a holder of a leaked session or token that reaches only an
  endpoint with exposure rules, asks `POST /api/v1/authz/explain` about a repository that endpoint does not
  expose and that the principal may read elsewhere, with no `endpoint` member.
- **Impact:** Existence, class, format, policy names and project role for repositories the endpoint is configured
  to keep out of sight. Nothing the principal could not read through another endpoint; the exposure rule's
  purpose for a leaked credential is weakened for metadata, not for content.
- **Fix recommendation:** Decide the existence test of a self explanation on the request's own subject, and let
  the body's endpoint only narrow further:

  ```go
  if r == nil || (in.self && !in.full && !o.e.readsRepository(idx, caller, eq.Repository)) { ...missing... }
  ```

- **Regression test:** `internal/authz`, unit, milliseconds: an engine with an `ExposureCeiling` whose endpoint
  `edge` exposes repository `a/x` only; a subject on `edge` with a grant on `a/y` explains `a/y` without an
  endpoint; assert `Coordinate.Known` is false and the steps equal those of a missing repository.
- **Dependencies:** none

<a id="sr-074"></a>

### SR-074: A wiki read addressed to a virtual repository is admitted by the artifacts gate alone

- **Severity / CWE:** Low / CWE-863
- **Status:** Suspicion (verified: `evaluateWith` builds the gate coordinate without the part and skips the read
  on the virtual repository itself; not verified: that every wiki route of every format asks the supplying
  member with the part wiki before it serves, for example the NuGet README route on a virtual repository)
- **Fixed:** 2026-12-24, by the change "a NuGet package's README is shown only to who may read the wiki of the repository that
  holds it" (package SRL-WIKIGATE-1; R-AUTHZ-034, R-AUTHZ-035, R-NUGET-024, R-ANS-037, Q-AUTHZ-473). It held for NuGet's README
  route: with a temporary probe the builder saw a reader of a virtual repository, and one whose only grant is on another package
  of the repository, pass the dispatcher's wiki check. The handler now asks the wiki of the package in the repository that holds
  it; a virtual repository passes a closed member over. Check 15 of the format kit serves the wiki routes too, so a later format
  cannot forget it. The virtual repository's own wiki level decides nothing, against the recommendation below (Q-AUTHZ-274).
  Shown by unit tests and the probe; no NuGet client was run.
- **Module:** Authorization core
- **Location:** `internal/authz/decide.go:609-651` (`evaluateWith`: gate at 613, `continue` at 645-650),
  `internal/api/dispatch/dispatcher.go:720-726` (`partOf`)
- **Description:** For a virtual repository the gate is asked as
  `Coordinate{Repository, Addressed, Kind}`, so `Part` is dropped and the artifacts level decides. The loop then
  skips `Read` on the virtual repository because "the gate above was this very check". A coordinate with
  `PartWiki` whose repository is the virtual one is therefore allowed wherever the artifacts gate is, whatever
  the wiki level of the virtual repository or of its members. The design decides content on the member that
  holds it, so this is sound only if each wiki route re-asks the member with `PartWiki`.
- **Trigger condition:** A caller who passes the artifacts gate of a virtual repository (for example by the level
  `internal`) and requests a route declared as wiki content on it, where a member's wiki level is lower than its
  artifacts level and the handler serves without a second decision on that member.
- **Impact:** If such a handler exists: documentation (README, collection docs) of a member whose wiki is closed
  to the caller. If none exists: no impact, and the virtual repository's own wiki level is without effect.
- **Fix recommendation:** Keep the part in the gate coordinate so the virtual repository's wiki level applies,
  and add a kit check that a wiki route on a virtual repository issues a member decision with `PartWiki`:

  ```go
  ok, reason, by := e.allowedAction(st, Read, r, Coordinate{Repository: c.Repository, Addressed: c.Addressed,
      Kind: c.Kind, Part: c.Part})
  ```

- **Regression test:** `internal/authz`, unit, milliseconds: index with a virtual repository (artifacts
  `internal`, wiki `private`) over one member; an internal subject without grants; assert the decision of
  `Coordinate{Repository: virtual, Part: PartWiki}` is not `Allow`. Format kit: one case per format with a wiki
  route, member wiki `private`, asserting the refusal through the virtual repository.
- **Dependencies:** H-880 (documentation shipped inside an artifact) is a different, documented gap.

<a id="sr-075"></a>

### SR-075: A holder of identities:write alone reaches the role Owner of a project through a member group

- **Severity / CWE:** Low / CWE-269
- **Status:** Confirmed (static trace from the declaration to the grant index; no run)
- **Documented:** 2026-12-25, in the gap H-394 of [authorization.md](../../spec/authorization.md), with the change of SR-072
  (package SRL-OWNERORACLE-1). No code was changed, so the finding is not counted as fixed. Filling groups is what
  `identities:write` is for, and every guard found would take the role's daily work away and leave the way through an identity
  link open. H-394, R-AUTHZ-011 and the security pages say now that a holder of `identities:write` fills a group that is Owner
  of a project.
- **Module:** Authorization core
- **Location:** `internal/auth/principal/guards.go:24-33` (`guardRoleHolder`),
  `internal/auth/principal/groups.go:516` (`PatchMembers`), `:582-593` (`changeMembers`),
  `internal/meta/postgres/queries/identity.sql:457-464` (`IdentityHoldsRole`), `api/openapi.yaml:4455-4468`
  (`patchGroupMembers`), `internal/authz/index.go:427-461` (`addProjects`), `internal/authz/project.go:28-42`
  (`roleOf`)
- **Description:** `patchGroupMembers` is declared with `identities:write` (recent authentication, and
  `x-quader-ci: provisioning`). `changeMembers` refuses only a group of origin `scim` and asks
  `guardRoleHolder`. That guard asks `IdentityHoldsRole`, which reads `authz_role_binding` alone: it protects a
  group a system role is bound to and nothing else. A group that is a member of a project gives its members the
  group's project role (`addProjects` writes the role per group, `roleOf` reads it through `sub.Groups`), and a
  group named in a policy gives its actions. So the membership of a group that is Owner of a project, or that
  holds `manage` by a policy, is a change of who administers that project, and it needs neither `projects:write`
  nor the role Owner of the project. The system role `security-admin` holds `identities:*` and `policies:*` but
  not `projects:write` and not `repositories:write-config`; the separation the capability list draws between it
  and `admin` ends at this operation. Q-AUTHZ-69 (`docs/spec/authorization.md:4978`) gives the separation of
  capabilities as the reason for the guard on role holders; the same reason holds for a project's role holders.
- **Trigger condition:** A caller that holds `identities:write` but not `projects:write` (a `security-admin`, or
  a provisioning token) adds a user it controls, itself included, to a group of origin other than `scim` that is
  Owner of a project or is named with `manage` in a policy of it.
- **Impact:** The added user is Owner of the project at the next grant index: members, policies, repositories,
  service accounts and content of a project the caller had no right to administer. No installation capability
  is gained. The change is audited as a group membership change, not as a change of a project's Owners.
- **Fix recommendation:** Extend the guard of `changeMembers` in the same transaction: a change of the members of
  a group that is a member of a project, or that a policy names with `manage`, needs `projects:write` or the
  role Owner of each such project. `IdentityGroupProjects` (`internal/auth/principal/groups.go:366`) already
  reads the projects of a group.

  ```go
  // in changeMembers, after guardRoleHolder
  if err := s.guardProjectHolder(ctx, qs, c, groupID); err != nil { // 403 unless projects:write or Owner of each
      return err
  }
  ```
- **Regression test:** `internal/auth/principal`: a caller with `identities:write` only patches the members of a
  group that is Owner of a project and is refused with 403; with `projects:write` it is admitted. One more case
  in `test/integration/identity` is not needed if the unit test runs against the queries.
- **Dependencies:** H-394 (`docs/spec/authorization.md:9154`) names the identity provider's group controller
  "or an administrator of Quader" for the same reach and is the documented neighbour; SEC-006 of the earlier
  report shares `guardRoleHolder`. First reported as SEC-011.

<a id="sr-076"></a>

### SR-076: A stored default level public is given to new projects and repositories while public is unavailable

- **Severity / CWE:** Low / CWE-276
- **Status:** Confirmed (static trace of both create paths; no run)
- **Fixed:** 2026-12-25, by the change "while anonymous access is off, a new project or repository is never created public, even
  when the default visibility is still public" (package SRL-VISDEFAULT-1; R-AUTHZ-033, R-AUTHZ-037, R-API-076, Q-AUTHZ-540). A
  create that names no level takes at most `internal` while `public` is unavailable, and the dialogs preselect that level.
  Existing levels and the stored default stay. Unit tests hold it.
- **Module:** Authorization core
- **Location:** `internal/project/visibility.go:32-51` (`chosenLevel`, the return at `:37-39` before the check at
  `:44`), `internal/project/crud.go:106` (`CreateIn`), `internal/repository/visibility.go:50-104` (`decide`,
  baseline at `:55`, `opensPublic` at `:95-96`), `:185` (`resolveLevels`), `internal/visibility/visibility.go:349`
- **Description:** `chosenLevel` returns the installation's default level when the body names none, before it
  asks `publicAvailable()`. A named `public` is refused while anonymous access is off on the default endpoint;
  the unnamed default is not. For a repository, `decide` takes as baseline on a create the lower of the default
  and the project's level, and `opensPublic` compares the outcome with that baseline: with default and project
  both `public` the outcome equals the baseline, so no 409 is answered and, because nothing rises,
  `resolveLevels` does not call `RaiseGate` either. The settings write refuses a default that becomes `public`
  while `public` is unavailable (`internal/visibility/visibility.go:349`), but nothing looks at a default that
  was stored while it was available. `docs/security/visibility.md:106` says that while anonymous access is
  `false` "no level can be set to `public`".
- **Trigger condition:** The default level was set to `public` while the default endpoint allowed anonymous
  access. The operator then sets `endpoints.default.auth.anonymous: false`. A caller that may create a project
  or a repository creates one without naming a level (or, for a repository in a public project, naming `public`).
- **Impact:** The new project or repository is stored `public`. Every authenticated subject reads it, external
  users and tokens of any scope included (the level `public` is decided before the scope in `allowedAction`),
  an endpoint that still allows anonymous access serves it anonymously, and it is anonymous on the default
  endpoint the moment that is opened again. The operator who closed anonymous access expects no new public
  data. `createProject` asks for a recent authentication; the repository create does not on this path.
- **Fix recommendation:** Decide the unnamed case under the same check, and test the outcome of a create instead
  of its difference from the baseline.

  ```go
  // internal/project/visibility.go, chosenLevel
  if named == "" {
      if rules.Default == visibility.Public && !publicAvailable() {
          return visibility.Internal, nil // or refuse with the 409 of a named public
      }
      return rules.Default, nil
  }
  // internal/repository/visibility.go, decide: on a create
  if cur == nil && out == visibility.Public && !publicOK { /* the 409 of opensPublic */ }
  ```
- **Regression test:** `internal/project`: `chosenLevel("")` with default `public` and `publicAvailable` false
  does not return `public`. `internal/repository`: `decide` on a create with default and project `public` and
  `publicOK` false refuses or lowers.
- **Dependencies:** none in this module. First reported as SEC-014.

<a id="sr-077"></a>

### SR-077: An Owner's remote write tells the names of client certificates and outbound proxies, and a certificate's hosts

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed for the create and the update of a repository (static trace from the service to the
  problem's `errors[]`; no run). The unsaved upstream test is said by the code's comment to ask the same check;
  that path was not traced.
- **Fixed:** 2026-12-25, by the same change as SR-072 (package SRL-OWNERORACLE-1; R-REPO-034, R-REPO-037, Q-REPO-1400). A client
  certificate or an outbound proxy an Owner may not set is refused before its name is looked up. A case of the integration area
  `projects` holds it.
- **Module:** Authorization core
- **Location:** `internal/repository/outbound_proxy.go:15-23` (`checkReferences`), `:30-56`
  (`checkClientCertificate`, the two answers at `:43-45` and `:51-54`), `:62-79` (`checkOutboundProxy`),
  `internal/repository/delegated.go:43-72` (`remoteWriteRules`), `:145-152` (`checkDelegatedRemote`),
  `internal/repository/pass_through_switch.go:13-21` (`checkInTx`), `internal/repository/service.go:349-380`
  (`createTx`), `:723-745` (`updatedDocument`), `internal/repository/validate.go:302-319` (`validation.err`),
  `internal/errs/problem.go:211`
- **Description:** A named outbound proxy and a client certificate are the installation's: their lists need
  `settings:read` (`api/openapi.yaml:3122-3134`, `:3342-3354`), and an Owner of a project may name neither
  (Q-REPO-127, Q-REPO-586). `checkDelegatedRemote` adds the refusal `outbound_path_restricted` to the
  validation, but the write goes on: `createTx` and `updatedDocument` call `checkInTx` before `v.err()`, and
  `checkReferences` looks the names up for every caller. For a name no row has it adds `unknown_reference`
  ("no client certificate is named ...", "no outbound proxy is named ..."); for a certificate that exists and
  whose hosts do not hold the upstream's host it adds `certificate_host_refused` with the certificate's whole
  host list in the detail. `validation.err` returns every field, and the problem document carries them. So the
  refused write of an Owner answers differently for a name that exists and one that does not, and prints the
  hosts a certificate is presented to.
- **Trigger condition:** A caller with the role Owner of any project, without `settings:read`, sends a create
  (or an update) of a remote repository of its project that names `remote.clientCertificate` or
  `remote.outboundProxy.name` with a candidate name, and reads `errors[]` of the 422. An upstream URL on a host
  of the caller's choice gets the host list of an existing certificate.
- **Impact:** An Owner learns which client certificates and outbound proxies the installation defines, by name,
  and for each certificate the host patterns it is presented to: the internal upstreams that ask for mutual
  TLS. No key, password or address of a proxy is disclosed, and nothing is written. Names are guessed one per
  request under the API's rate limit.
- **Fix recommendation:** Do not look up a reference the caller may not name. Either end the validation before
  the lookups when a rule of the delegated writer refused the field, or pass the caller to `checkReferences`:

  ```go
  // internal/repository/pass_through_switch.go, checkInTx
  if c.Restricted && v.has(errs.CodeOutboundPathRestricted) {
      return nil // the write is refused; say nothing about the installation's names
  }
  ```

  A stored reference an Owner sends back unchanged is still checked, because the delegated rule does not
  refuse it.
- **Regression test:** `internal/repository` (service test with the queries): a Restricted caller's create that
  names a missing certificate and one that names an existing certificate with a foreign upstream host answer
  the same `errors[]`, without `unknown_reference` and without `certificate_host_refused`.
- **Dependencies:** none. Not in the earlier report; round 1 listed `internal/repository/validate*.go` and the
  upstream files as not read.

<a id="sr-078"></a>

### SR-078: An Ansible name pattern with an upper-case letter is not folded and matches no name

- **Severity / CWE:** Low / CWE-178
- **Status:** Confirmed (static trace of the fold of names and of patterns to the four places that compile a
  name pattern; no run)
- **Fixed:** 2026-12-25, by the change "an Ansible name pattern written with capital letters now matches the collections it
  names" (package SRL-PATTERNFOLD-1; R-ANS-002, R-AUTHZ-005, R-ARCH-010, Q-ANS-250). A pattern is folded with the format's name
  rule, as the names are. Check 10 of the format kit holds every format to it.
- **Module:** Authorization core
- **Location:** `internal/formats/ansible/names.go:18-23` (`names.Normalize`: a string with a pattern character
  is returned as written), `:26-36` (`normalizeName` lowers a name); used by
  `internal/authz/pattern.go:32-40` (`fold`), `:70-75` (`compileName`), `:169-178` (`globSet.match`),
  `internal/repository/store.go:87-89`, `:157-166` (`foldAll`, include and exclude patterns),
  `internal/repository/claims.go:119-125` (`parseFolded`, claims and pin rules)
- **Description:** Names and name patterns are meant to be folded by one function, so that a pattern meets the
  names in the form the format compares (`fold`: "names and patterns are folded by the same function"). Every
  format that folds a name folds a pattern the same way (NuGet, PyPI, Cargo, Composer, Terraform, Ollama,
  VS Code extensions) except Ansible: `Normalize` lowers a name (`Acme.Tools` becomes `acme.tools`) but returns
  a string with `*`, `?` or another pattern character untouched. A pattern `Acme.*` is therefore compiled
  with its capital letter and compared with names that are always lower case: it matches nothing, on an
  include list (fails closed) and on an exclude list, a claim or a pin rule (fails open). An exact name in
  the same list is folded and works, which hides the difference from the writer. Nothing refuses or warns:
  the upper-case refusal of Q-AUTHZ-253 covers path patterns only (`HasUpperCase` in
  `internal/authz/validate.go:494-514`). `docs/security/permissions.md:97` records the same flaw of NuGet's
  path patterns as a finding of a penetration test.
- **Trigger condition:** A writer with the right to write the list (a policy's or token scope's
  `packages.exclude`, a repository's `excludePatterns`, a claim, a pin rule) on an Ansible repository writes a
  wildcard pattern with a capital letter, for example as a remote's upstream spells a namespace.
- **Impact:** The control the pattern states is absent: a caller reads collections a grant's exclude names; a
  claim `Acme.*` keeps no remote member of a virtual repository from serving `acme.*` (dependency confusion);
  an exclude pattern keeps no name from a virtual repository's members. The stored pattern reads as written
  everywhere, so the gap is not visible in the UI.
- **Fix recommendation:** Fold the pattern as the name is folded, as the other formats do:

  ```go
  func (names) Normalize(s string) (string, bool) {
      if strings.ContainsAny(s, patternChars) {
          return strings.ToLower(s), true
      }
      return normalizeName(s)
  }
  ```

  and add to the format contract's kit a check that `Normalize(pattern)` matches `Normalize(name)` for a name
  the format folds.
- **Regression test:** `internal/formats/ansible`, unit, microseconds: `repository.CompilePattern` of
  `Normalize("Acme.*")` matches `Normalize("Acme.Tools")`. `internal/formats/formattest` (the kit): for every
  format whose `Normalize` changes a sample name, the folded pattern `<Name prefix>*` matches the folded name.
- **Dependencies:** Q-AUTHZ-254 (the path form); Q-REPO-106 (claims are stored folded)

<a id="sr-079"></a>

### SR-079: An anonymous caller reads the Owner references and the creator of every public project

- **Severity / CWE:** Low / CWE-200 (exposure of information), CWE-203 (enumeration of valid account names)
- **Status:** Confirmed
- **Fixed:** 2026-12-23, with SR-071, by the change "without signing in, nobody can find out which project keys exist or read
  the names of a public project's Owners" (package SRL-PROJECTREAD-1; R-AUTHZ-026, R-AUTHZ-035, R-UI-020, R-TFP-013,
  Q-AUTHZ-469, Q-AUTHZ-470, Q-UI-323). The Owners, the creator and the last editor are shown to people of the company at the
  main installation's own door, to the project's members and to a holder of `projects:read`; everyone else gets `null`. The
  owner released the change of the screen on 2026-12-23 ("Vorschau Projektnamen freigeben").
- **Module:** Authorization core
- **Location:** `internal/api/v1/projects_api.go:50-62` (`toProject`), `:98-157` (`ListProjects`),
  `:526-561` (`GetProject`), `:195-206` (`levelAdmits`), `:220-228` (`projectSight.listed`);
  `internal/api/v1/repositories_api.go:81-90` (`anonymousGate`); `api/openapi.yaml:10617-10632` and
  `:10786-10791` (`listProjects`, `getProject` declared `public: true`); `internal/project/store.go:171-183`
  (`refOfRow` for `createdBy`, `updatedBy`); `internal/project/crud.go:50-82` (`List` loads every member)
- **Description:** `toProject` writes `owners` (every member with the role Owner, as `user:<name>` or
  `group:<name>`), `createdBy` and `updatedBy` into the answer for every caller who sees the project. Who sees a
  project is decided by `projectSight.listed`, and `levelAdmits` answers true for every subject when the project's
  level is `public`. Both operations are declared `public: true`, and `anonymousGate` lets an anonymous caller
  pass as soon as one `public` level opens anything. `oneForCaller` narrows the repository count and the bytes to
  what the caller reads, and `projectReads` withholds the member, service account and policy counts, but nothing
  narrows the three reference members. The specification says the owners go to "everyone who sees the project:
  whom to ask for access" (`docs/spec/authorization.md:2852`, Q-UI-323) and keeps the members list with the
  members and `projects:read` (R-AUTHZ-035 rule 8, `:593-595`); it does not say that "everyone" includes a caller
  without a credential, and no page of `docs/security` names this case or `createdBy` and `updatedBy`. The lookup
  of names for a project administrator is bounded and documented as H-392; this path has no bound, no sign-in and
  no rate limit of its own.
- **Trigger condition:** an endpoint with `auth.anonymous: true`, at least one public repository (the gate), and
  a project with the level `public`. A request without a credential to `GET /api/v1/projects` or
  `GET /api/v1/projects/{key}` then carries the three members.
- **Impact:** the sign-in names of the Owners, the names of Owner groups and the name of the administrator who
  created or last changed each public project are readable from the internet. They are the input of password
  guessing and of targeted phishing against the accounts with the most rights in a project. No content and no
  grant is exposed; the members list itself stays protected.
- **Fix recommendation:** leave `owners`, `createdBy` and `updatedBy` out of the answer for an anonymous subject
  (the question "whom to ask for access" needs a signed-in caller), or answer display names instead of sign-in
  names there. State the anonymous case in Q-UI-323 and in `docs/security/visibility.md`.
- **Regression test:** `internal/api/v1`, handler test beside the project list tests: with a public project that
  has an Owner user and an Owner group and with the public-content gate open, an anonymous `GET` of the project
  and of the list answers 200 without `owners`, `createdBy` and `updatedBy`; a signed-in non-member still gets
  `owners`.
- **Dependencies:** neighbour of [SR-071](#sr-071) (same handler, the order of lookup and gate). The signed-in neighbour is the
  documented H-392.

<a id="sr-265"></a>

### SR-265: A declaration of a system role other than admin would admit a token with admin: true of a non-administrator

- **Severity / CWE:** Info / CWE-863
- **Status:** Confirmed as a code inconsistency; dormant: `api/openapi.yaml` declares only `role: admin` (23
  operations), for which the two rules agree
- **Fixed:** 2026-12-23, with SR-008, by the change "checking or creating a token scope no longer names repositories you may not
  read, and can no longer fill a replica's memory" (package SRF-SCOPE-1; R-AUTHZ-013): a token exercises a declared role only
  with `admin: true` and an owner who holds `admin`.
- **Module:** Authorization core
- **Location:** `internal/authz/decide.go:947-956` (`requireOn`, role form), `internal/authz/decide.go:275-300`
  (`capabilities`)
- **Description:** `capabilities` gives a token the full bundle of its owner's roles only with `Scope.Admin` and
  the role `admin`; any other token exercises just its `system` items. The role form of `requireOn` allows when
  the owner holds the declared role and `sub.Scope == nil || sub.Scope.Admin`. For a role other than `admin` that
  admits a token with `admin: true` of a holder who is not an administrator, although such a token exercises no
  capability of that role.
- **Trigger condition:** None today. It becomes live with the first operation declared `role: auditor`,
  `role: security-admin`, `role: repository-admin` or `role: webhook-admin`.
- **Impact:** A token that the scope rules treat as carrying no system right would pass that operation.
- **Fix recommendation:** Use one rule: `roles.has(role) && (sub.Scope == nil || sub.Scope.Admin &&
  roles.has(RoleAdmin))`, or refuse a `role:` declaration other than `admin` when the document is loaded.
- **Regression test:** `internal/authz`, unit, microseconds: a subject bound to `auditor` with a scope
  `{admin: true}`; assert `requireOn(idx, sub, "role:auditor")` is not `Allow`.
- **Dependencies:** none

<a id="sr-266"></a>

### SR-266: A CI subject without a bundle reads internal, and a repository document that does not parse fails open

- **Severity / CWE:** Info / CWE-636
- **Status:** Suspicion (the code is as described; no path that reaches either state was found, and the
  constructors named below were read; a path through a module not read here is not excluded)
- **Fixed:** 2026-12-25, by the change "a CI token without its record, a repository whose stored settings cannot be read and a
  name in an unusual spelling are refused instead of let through" (package SRI-AUTHZ-1; R-AUTHZ-030, Q-AUTHZ-541). A CI subject
  without the record of its grants is not internal, and a repository whose stored document cannot be read is disabled and hidden
  in the index. Unit tests hold it. Nothing was found that produces either state.
- **Module:** Authorization core
- **Location:** `internal/authz/visibility.go:73-81` (`Internal`), `internal/authz/index.go:298-322`
  (`parseRepoConfig`), `:508-511` (the `!ok` branch), `internal/authz/populate.go:27-35` (`populateAction`)
- **Description:** Two defaults of the decision point are open where the state is unexpected. (a) `Internal`
  asks the bundle only when the subject is a CI subject and `s.CI != nil`; a CI subject with a nil bundle falls
  to `return kindOf(s) != kindBastion` and reads every internal repository. (b) A stored repository document
  that does not parse sets only `ownership = enforce` and `unlisted = true`; `cacheFill` stays empty, which
  `populateAction` reads as `read`, `hide` is read as `inherit`, and `disabled` stays false. The constructors
  read keep both unreachable today: `decodeCIContext` (`internal/auth/token/cit.go:141-146`) refuses an empty
  context, `JobSubject.Subject` (`internal/authz/jobsubject.go:66-81`) takes the bundle of the job's standing,
  and `mappingOf` of the explain service sets a subject without a bundle inactive. A stored document passes
  the write's validation before it is stored.
- **Trigger condition:** (a) A later constructor builds a subject of the CI kind without its bundle. (b) A
  repository row whose `config` no longer parses: a change of the stored format without a migration, or a row
  written outside the service.
- **Impact:** (a) such a subject would read internal repositories its mappings do not grant. (b) a disabled
  repository would be served again, a hidden one would answer 403 instead of 404, and a remote would fill its
  cache on a read. Both are latent.
- **Fix recommendation:**

  ```go
  // internal/authz/visibility.go, Internal
  if kindOf(s) == kindCI {
      return s.CI != nil && s.ciInternal()
  }
  // internal/authz/index.go, the !ok branch: also
  info.disabled, info.hide, info.cacheFill = true, "true", cacheFillNever // a value populateAction refuses
  ```
- **Regression test:** `internal/authz`: `Internal` of a CI subject with a nil bundle is false; an index built
  from a row with an unreadable `config` refuses a read and a populate of that repository.
- **Dependencies:** none. First reported as SEC-015.

<a id="sr-267"></a>

### SR-267: A virtual repository's route matches include and exclude patterns on the name as passed

- **Severity / CWE:** Info / CWE-178
- **Status:** Suspicion (verified: `routeOf` folds the name for pin rules and claims and passes the request
  with the unfolded name to `admits`; not verified: a caller that passes a name which `NormalizeName` would
  change. The descriptors of the formats set it, in modules not read here)
- **Fixed:** 2026-12-25, by the same change as SR-266 (package SRI-AUTHZ-1; R-REPO-005, Q-REPO-811). The route of a virtual
  repository matches the include and exclude patterns on the folded name too. A unit test holds it. No caller was found that
  passes another spelling.
- **Module:** Authorization core
- **Location:** `internal/repository/routing.go:211-222`, `:245` (`routeOf`), `:390-395` (`admits`),
  `internal/repository/store.go:87-89` (the patterns are stored folded)
- **Description:** `routeOf` computes `name` with `cat.NormalizeName` and uses it for `pins.best` and the claim
  lookup, with the comment that an unfolded spelling "would miss a claim or a pin rule on its folded form".
  The include and exclude patterns, which are folded as well, are asked with `req`, whose `Name` is the
  caller's. The contract of `RouteRequest.Name` says the format normalized it; where a caller does not, an
  exclude pattern of the virtual repository or of a member is missed while its claims still apply.
- **Trigger condition:** A request path of some format that hands routing a package name in a spelling other
  than the folded one. None was found; none was searched for outside this module.
- **Impact:** Latent: an excluded name would be admitted through a virtual repository.
- **Fix recommendation:** Pass the folded name on: `req.Name = name` after the fold in `routeOf`, and the same
  in `memberAdmits` (which already folds).
- **Regression test:** `internal/repository`, unit, microseconds: a NuGet virtual repository with the exclude
  pattern `acme.*`; `routeOf` with `RouteRequest{Name: "Acme.Core"}` is not `Admitted`.
- **Dependencies:** none

<a id="sr-268"></a>

### SR-268: The delivery decider over the snapshot answers delivered when the repository cannot be read

- **Severity / CWE:** Info / CWE-636 (not failing securely)
- **Status:** Confirmed
- **Fixed:** 2026-12-25, by the change "a remote's download queue, catalogue and syncs wait for delivery rules they cannot read
  instead of treating every version as allowed" (package SRI-CURATION-1; R-CUR-003, R-CUR-005, R-CUR-009, R-CUR-027, Q-CUR-110).
  The lookup of the rules answers an error: a request gets `503` with a retry hint, and a sync's step is repeated. Unit tests
  hold it. By its builder's reading the impact does not hold as written: a sync stored no blocked version, because the fill
  decides again. The real case was a person with only the right to fill the cache, whose start of a blocked version's download
  was accepted (`202`) in that moment.
- **Module:** Authorization core
- **Location:** `internal/repository/delivery.go:159-182` (`Decider.set`);
  `internal/remotecuration/rules/rules.go:363-366` and `:446-449` (a nil `*Set` answers `Delivered`);
  `internal/repository/reader.go:182-207` (`SnapshotReader.ByID` errors); wired at
  `internal/app/wire_delivery_rules.go:54`; consumers `internal/remotecuration/queue/sync.go:512-524`
  (`filterOf`), `internal/api/v1/remote_downloads_api.go:500, 757, 1215, 1585, 1704`,
  `internal/api/v1/upstream_catalogue_api.go:325, 607, 632`, `internal/app/wire_delivery_requests.go:80`
- **Description:** `Decider.set` returns nil when the decider has no reader, when the repository ID does not
  parse and when `Reader.ByID` returns an error. A nil rule set is the set of a repository without delivery rules:
  every version is delivered. `SnapshotReader.ByID` returns an error when the snapshot cannot be read or the
  repository cannot be confirmed in time (503), so a database or snapshot failure turns "the rules block this
  version" into "delivered" for every consumer of the decider. The consumers are the filter of a sync run (a
  version the rules block is then not left out and is fetched and stored), the previews and lists of the downloads
  and catalogue API, and the delivery requests. The serve path does not use this decider: it decides on the
  request's own loaded repository (`r.Delivery()`), so a blocked version is still not delivered to a client. That
  bounds the effect to bytes stored that the rules meant to keep out, and to a list that shows a blocked version
  as deliverable for the time of the failure.
- **Trigger condition:** a read of the configuration snapshot fails or times out while a sync run of a remote
  with delivery rules computes its filter, or while an administrator opens a preview.
- **Impact:** a sync run stores versions that the remote's delivery rules block; storage and upstream traffic
  the rules were to save, and scanner work for content nobody may fetch. No delivery to a client.
- **Fix recommendation:** let `set` return the error and make `Decide` answer a refusing decision (or an error
  the caller must handle) when the repository could not be read; `filterOf` should then stop the run with a
  retryable error instead of fetching everything.
- **Regression test:** `internal/repository`, unit: a `Decider` with a `Reader` whose `ByID` returns an error
  must not answer a decision that `Delivered()`; `internal/remotecuration/queue`, unit: `filterOf` with such a
  decider returns an error and plans no fetch.
- **Dependencies:** none.

Reported here as well and kept with another module's finding of the same flaw: "A kept source key of a remote survives a change
of the upstream that decides what it fetches" in [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-45 | Hiding unauthorized resources is not timing-safe | Low | `docs/security/permissions.md` |
| H-102 | Several coordinates decided without `Begin` can straddle an index swap (dormant) | Low | `docs/security/permissions.md`, `internal/authz/engine.go` |
| H-396 | An Owner's policy or member write is decided on the replica's index, not under the lock | Medium | `docs/security/permissions.md`, `internal/api/v1/authorize.go` |
| H-326 | A token scoped to a virtual repository by key reaches members added later | Medium | `docs/security/permissions.md`, `internal/authz/decide.go` (`scopeAdmitsThrough`) |
| H-2581 | A cleanup rule keeps removing after its author lost `delete` | Low | `docs/security/permissions.md` |
| H-686 | A removal refused for a file its route does not name tells that the file exists | Low | `docs/security/permissions.md` |
| H-299, H-335 | Cost of package lists and NuGet search for callers with row-level grants | Low | `docs/security/permissions.md`, `internal/authz/rows_compiled.go` |
| H-4174 | A caller whose grants name packages reads no signed index (Debian, RPM, apk) | Info | `docs/security/permissions.md` |
| H-21, H-22 | No reservation for generic repositories; no two-person rule for permission changes | Low | `docs/security/permissions.md` |
| H-2475, H-85 | A declared user is bound to the first sign-in; group names of the login flow applied as given | Medium | `docs/security/permissions.md` (identity module) |
| H-392, H-2790 | An Owner and a delegated manager enumerate user and group names by prefix | Low | `docs/security/delegated-administration.md`, `internal/project/lookup.go` |
| H-394 | Whoever controls an Owner group administers the project | Medium | `docs/spec/authorization.md` |
| H-398 | A failed project delete can leave the project without some of its policies | Low | `docs/spec/authorization.md` |
| H-403, H-1021, H-1022 | What a project still reaches of, and cannot control in, the built-in project `upstream` | Low | `docs/security/delegated-administration.md` |
| H-880, H-881, H-883, H-884 | Wiki level and shipped docs; public remotes fetch for anyone; lowering withdraws nothing held; `internal` is the caller's property | Low to Medium | `docs/security/visibility.md` |
| H-1001, H-1002, H-885 | Restricting a level closes nothing that has it; restricted and default levels not journaled | Low | `docs/security/visibility.md` |
| H-1052 | A technical token or a private CI's token reads every `internal` repository | Medium | `docs/security/visibility.md` |
| H-2483 to H-2486 | Unlisted files: the path is the only secret, logs carry it, deletion and pattern order | Low | `docs/security/visibility.md` |
| H-394 | Who controls a group's membership (the identity provider, or an administrator of Quader) controls the project roles the group gives; met in the trace of the first finding, which is the part the page does not name: a holder of `identities:write` without `projects:write` | Low | `docs/spec/authorization.md:9154`, `internal/authz/index.go:427-461` |
| H-3010 | A provisioning choice narrowed to projects is bound by the project of the path; an operation whose body names a second project needs its own check (`createProject` and `moveRepository` have it) | Low | `docs/spec/authorization.md:9177`, `internal/api/v1/ci_provisioning_api.go:120-185` |
| Q-AUTHZ-450, `docs/security/ci-federation.md:382` | A narrowed provisioning token holds the whole capability bundle on its projects' operations: it is an unrestricted repository writer there (a `secretRef` of the domain folder, a named proxy, a client certificate, `privateAddresses: true`, mirror mode, weaker scanning gates), which an Owner of the same project is refused. Stated as design, not marked as a gap; see Notes | Low | `internal/api/v1/repositories_api.go:102-121`, `internal/repository/delegated.go:43-47` |
| H-166 | A job has no endpoint of its own; the job subject keeps the endpoint of the request that queued it | Info | `docs/security/endpoints-and-exposure.md`, `internal/authz/jobsubject.go:66-81` |
| R-REPO claims, `docs/spec/repositories-and-proxy.md:1719-1722` | The warning `claim_overlaps` tells a holder of `manage` that a claim of another repository (global, or sharing a virtual repository) overlaps its pattern, without naming it | Info | `internal/repository/claims.go:481-620` |
| H-3738 (`docs/security/terraform.md:603`) | A remote's source keys read whatever its upstream names on their hosts; the third finding is the part the page does not name (an Owner makes itself the upstream and keeps the key) | Medium | `internal/repository/delegated.go:57-93`, `internal/repository/remote_sources.go` |
| H-282 (`docs/security/egress.md:381`) | The upstream test, the unsaved one included, is open to an Owner and tells what it sees of an address | Info | `internal/repository/upstream.go:160-232` |
| Q-REPO-106 (`docs/spec/repositories-and-proxy.md:7987`), SEC-046 of the earlier report | The automatic claim is skipped without a refusal at 1000 claims of the repository | Low | `internal/repository/routing.go:1044-1063`, `internal/repository/claims.go:36` |
| R-REPO-038 (stated by the code's own refusal text) | A remote of a format with package names reaches private address ranges without `privateAddresses`; an Owner may create one. The address policy is the outbound module's | Low | `internal/repository/validate_remote.go:423-433` |
| R-REPO-023, `docs/spec/repositories-and-proxy.md:1719` | `claim_overlaps` tells a holder of `manage` that another repository's claim overlaps, without naming it (met again in `claimOverlaps`) | Info | `internal/repository/claims.go:831-860` |
| H-392 | A project administrator enumerates user and group names by prefix through the project's lookup | Low | `internal/project/lookup.go`, `docs/spec/authorization.md` (H-392), `docs/security/delegated-administration.md:285` |
| H-2790 | A delegated manager reads the installation's names by prefix | Low | `internal/project/lookup.go`, `docs/security/delegated-administration.md:297` |

## Checked and found sound

| Defence | Where |
|---|---|
| Deny by default; no action implies another; an unknown repository is refused before any lookup | `internal/authz/decide.go` (`evaluateWith`, `allowedAction`, `refusal`) |
| Staleness bound: a decision on an unconfirmed index waits, then answers 503; Valkey messages only trigger an epoch read | `internal/authz/engine.go` (`confirmed`, `hintLoop`), `wait.go`, `catchup.go` |
| Index build fails closed: unknown member kinds, auto-join groups, foreign project accounts skipped; wiki never above artifacts; unreadable config enforces ownership | `internal/authz/index.go` |
| Token scope is a ceiling, also through a virtual repository; `admin: true` gives the bundle only to a holder of `admin` | `internal/authz/decide.go` (`scopeAdmits`, `scopeAdmitsThrough`, `capabilities`) |
| A CI, Bastion, system, certificate or link subject carries no system role | `internal/authz/decide.go:249-267` (`rolesOf`) |
| Exposure ceiling and Bastion distribution are applied before the repository lookup; anonymous through a virtual repository only when public throughout | `internal/authz/decide.go:575-600`, `exposure.go`, `distribution.go` |
| An undeclared operation is refused; project forms answer 404 to a non-member before any handler | `internal/api/v1/authorize.go` (`authorize`, `hideProject`, `projectRoleAdmits`) |
| Project Owner administration needs a session or a token with `admin: true` | `internal/authz/project.go` (`mayAdminister`, `inForce`) |
| A request without a credential is 401 on an endpoint without anonymous access, and never passes an unsafe method on `/api/v1` | `internal/auth/stage.go:700-715` (`noCredential`) |
| Policy names: `^[a-z0-9][a-z0-9._-]{0,127}$`, a global name holds no `/`, so a project route never addresses a global policy | `internal/authz/validate.go:345-351`, `policy.go` (`StoredPolicyName`, `splitPolicyName`) |
| A policy's project is fixed; update and delete lock the policy and check its project under the lock | `internal/authz/store.go` (`Update`, `Delete`, `ownsPolicy`) |
| Key selectors are bound to repository rows FOR SHARE in the write's transaction | `internal/authz/store.go:572-591` (`bindKeySelectors`) |
| Delegated manager: decided under the policy lock from stored entries; only entries change; never its own or its groups' entry; never `manage`; only actions it holds | `internal/authz/delegate.go` (`delegateWrite`, `fixedUnchanged`, `checkEntries`) |
| `delegatedManager` admits only GET, PUT, PATCH of the named policy and the filtered list; create and delete are not declared with it | `api/openapi.yaml`, `internal/api/v1/project_policies_api.go` (`managedOnly`, `delegateWriteOpts`) |
| Role bindings: only users, groups, instance service accounts; auto-join group refused under the group lock; `roles:write` is in the admin bundle only | `internal/authz/bindings.go`, `roles.go` |
| Member writes under the project row lock; auto-join group and non-user/group principals refused | `internal/project/members.go` |
| Visibility: public needs public availability, restricted levels need `security-settings:write`, a raise needs recent authentication, repository never above project, wiki never above artifacts | `internal/project/visibility.go`, `internal/repository/visibility.go`, `internal/visibility/visibility.go` |
| Repository reads authorize before the lookup; a consumer view omits configuration; config readers pass the endpoint's ceiling | `internal/api/v1/repositories_api.go` (`GetRepository`), `repositories_batch_api.go`, `internal/repository/document.go` (`ConsumerView`) |
| A secret field never marshals its value: `{"set": true}` or the reference | `internal/repository/remote.go:335-343` (`SecretField.MarshalJSON`), `:229-243` (`Header.MarshalJSON`) |
| A kept upstream credential does not follow a change of url, credential hosts, redirect forwarding or `ansible.authUrl`; an Owner names no installation secret, proxy, client certificate, source network or private addresses | `internal/repository/delegated.go` |
| Owner changes: anonymous 401 and CI 403 before any lookup; refusal is the same 403 for a missing name; decided on owners read under the row lock; an owner must still hold `deploy` and a scope that admits `manage` | `internal/authz/ownership.go` (`changeTarget`, `changeAllowed`, `publishes`, `scopeReachesName`) |
| `GET /package-owners` without `policies:read`: own identity only, rows filtered to readable repositories | `internal/authz/ownership.go:1134-1195` (`OwnedBy`) |
| Effective read: `policies:read`, or read then `manage` on the coordinate; a hidden repository gets the read's refusal | `internal/authz/effective.go:157-175` |
| Explain about another principal or token is 403 before the reference is resolved | `internal/authz/explain_service.go:164-239` |
| Repository and project keys are ASCII lower-case grammars without case or Unicode folding; a selector of the wrong context is an error, not an empty match | `internal/qname/qname.go`, `selector.go` |
| Glob matching is linear in the product of the lengths | `internal/qname/selector.go:197-219` |
| Row filter: an expression that does not compile matches nothing; a set with a path expression refuses a row without a path | `internal/rowfilter/rowfilter.go` |
| A lookup of an unknown repository key is single-flight with a bounded negative cache | `internal/repository/reader.go` (`ByName`) |
| Namespace page names only repositories whose configuration the caller reads and the endpoint exposes | `internal/api/v1/namespace_api.go` |
| Exposure rules compile fail-closed: a rule that does not compile is skipped, an unknown endpoint is mode `rules`, a format that cannot be exposed is hidden, a version rule without versioning refuses | `internal/authz/exposure.go` (`buildExposure`, `admitsItem`, `View`) |
| A CI subject never holds `manage`; a project tier's grants come from its own project's policies only; groups are matched by ID; the bound user's decision is asked again | `internal/authz/ci.go` (`admits`, `inlineFor`, `userAllows`), `internal/authz/ci_scope.go` |
| Provisioning capabilities exist only with `Scope.Admin` and a provisioning contribution that still counts; a project's choice gives the role Owner only while its writer is an active Owner | `internal/authz/provisioning.go`, `internal/authz/project_role.go` (`ciProvisionedRole`) |
| A narrowed provisioning choice is gated by the `projectKey` of the path; `createProject` and `moveRepository` check the project of the body | `internal/api/v1/authorize.go`, `internal/api/v1/ci_provisioning_api.go:120-185` |
| The ownership decision: bypass first, owners need the identity or `manage`, then the reservation, then a free first version; the claim is taken under the row lock and decided again after `ON CONFLICT DO NOTHING`; a claim without claimers is refused | `internal/authz/ownership.go:1-700` (`judge`, `CheckTx`, `ClaimTx`) |
| Reservation owners are resolved with the refusal of a foreign project's and another repository's account | `internal/authz/reservation.go`, `internal/authz/ownership_ci.go` |
| A populate (cache fill by a read) is refused for a session cookie, an endpoint without `cache_fill`, system, certificate and link subjects and anonymous through a Bastion; an unknown action refuses | `internal/authz/populate.go` |
| The row filter follows the decision of a single read: bypass before scope, `public` without scope, everything else under scope, an unlisted level reads no row, the ceiling factor fails closed | `internal/authz/visible.go`, `internal/authz/ceiling.go`, `internal/authz/rows_compiled.go`, `internal/authz/decide.go:268-560` |
| A Bastion's reach is never `full` where a read could refuse; a disabled repository reaches nothing | `internal/authz/reach.go` |
| The policy list of a project Owner answers empty for an unknown principal or repository | `internal/authz/policy_list.go` |
| Declared role bindings are applied by `quader migrate` only; an unknown user and an auto-join group are refused | `internal/authz/declared.go` |
| The marker `managed` is set only by a provisioning token with the header and grants nothing | `internal/managed/managed.go`, `internal/api/v1/managed_api.go`, `internal/api/v1/authorize.go:331-342` |
| A repository move locks both projects in key order and the row, refuses references, asks a restricted Owner for the role in the target and refuses it under a global key selector, lowers the levels to the target; a target the caller is no member of answers 404 | `internal/project/move.go`, `internal/api/v1/repositories_api.go:1316-1392` |
| Virtual members are bare keys of the own project or `upstream/<key>`, locked `FOR SHARE`, with the cycle and depth checks; the deploy target is local and a member | `internal/repository/validate_virtual.go`, `internal/repository/members.go` |
| A batch takes its project from the path and runs each entry as the single call in a savepoint; batch-get authorizes before the lookup and reports a hidden key as missing | `internal/repository/batch.go`, `internal/api/v1/repositories_batch_api.go` |
| An Owner gives a secret as a value: a `secretRef` is refused but the stored one sent back unchanged, and a kept credential does not follow a change of where it goes; a `secretRef` stays in its domain folder | `internal/repository/delegated.go`, `internal/repository/secret_ref.go` |
| `npm.externalDependencies` names only keys of the own project | `internal/repository/validate_npm.go:23-72` |
| A service account name with a `/` and a project that does not match the path are refused on the read | `internal/auth/principal/serviceaccounts.go:258-297` (`loadAccountOf`), `internal/api/v1/project_accounts_api.go` |
| The credential check of a quick setup and of the repository defaults carries a state and a detail, never a value | `internal/api/v1/repositories_credential.go`, `internal/api/v1/repositories_quick_setup_api.go`, `internal/api/v1/repository_defaults_api.go` |
| A restricted level is chosen only with `security-settings:write`; the project's level, the create of a project, the move and the visibility settings ask for a recent authentication | `internal/api/v1/visibility_api.go`, `api/openapi.yaml` (`setProjectVisibility`, `createProject`, `moveRepository`, `updateVisibilitySettings`) |
| The handlers of package owners, owned packages and the effective read decide nothing themselves: each passes the request's index and subject to the ownership service | `internal/api/v1/ownership_api.go`, `internal/api/v1/effective_api.go` |
| A delete of a repository locks the project `FOR SHARE` and the row, honours `If-Match`, and never deletes a repository of the project upstream | `internal/repository/delete.go:1-140` |
| The pattern matcher is linear: one state vector per name, one retreat point per path segment, 1024 bytes and no control characters per pattern; a lone backslash and `**` inside a path segment are refused | `internal/repository/pattern.go` |
| The regular expression a listing gets says what the matcher says: literals quoted, `[^/]` for `?` and `*`, an escaped `/` in a path segment matches nothing in both | `internal/repository/pattern_regexp.go` |
| A resource set fails closed for a coordinate without a name or a path once it holds a pattern; an exclude on either spelling of a package refuses | `internal/authz/pattern.go` (`match`, `matchPath`, `matchEither`) |
| A selector keeps its context: a selector of a project context matches only its project; a key selector of a policy matches by repository ID | `internal/authz/selector.go` (`matches`, `coversProject`) |
| `PathsAllowed` decides each path with the evaluation of a single read, scope and ceiling included | `internal/authz/paths.go` |
| The token scope's warning counts only what the token's owner reads | `internal/api/v1/tokens_api.go:304-342` (`scopeWarnings`, `tokenOwner`) |
| The list of repositories shows a row only when the caller reads it or reads its configuration and the endpoint exposes it; `view=full` needs the configuration right; an empty project list answers 404 unless the caller sees the project | `internal/api/v1/repositories_api.go:720-1026` |
| A write of a repository takes its project from the path and refuses a body that names another; the member `project`, the read-only members and unknown members never reach the document | `internal/api/v1/repositories_api.go:294-386` |
| A stored repository document that does not parse, or patterns that do not compile, disable the repository for the request path | `internal/repository/store.go:66-110` |
| The upstream URL takes no user information, query or fragment; username, password and header values take no CR, LF or NUL; framing, proxy and cookie headers are refused; `Authorization` only as a sensitive header with `authMode` none | `internal/repository/validate_remote.go`, `validate_headers.go` |
| A mounted `secretRef` must bind the upstream's host and every host that receives credentials; `{"set": true}` keeps only a sealed value that exists | `internal/repository/validate_remote.go:351-362`, `internal/repository/secrets_store.go:173-188` |
| A sealed secret is bound to its repository and field by the associated data | `internal/repository/secrets_store.go:29-52` |
| A kept password or sensitive header is asked for again when the url changes, a host that receives credentials is added, redirects come to carry it or `ansible.authUrl` changes; the NuGet symbol server is reached only on the upstream's origin or an extra host | `internal/repository/delegated.go:57-102`, `:184-191`, `internal/formats/nuget/remote.go:249-275` |
| The unsaved upstream test holds a Restricted caller to the rules of a create and refuses `{"set": true}` | `internal/repository/upstream.go:160-232` |
| A service account of a repository: name without `/`, at least one action, no system role, none in the project upstream; read, update, disable, enable and delete resolve the account by repository and refuse another repository's | `internal/auth/principal/repoaccounts.go:84-163`, `internal/api/v1/repository_accounts_api.go` |
| Update, disable, enable and delete of a project's or the instance's account refuse a name with `/` and an account of another project (`accountOf`) | `internal/auth/principal/serviceaccounts.go:285-297`, `:381-429` |
| Claims: the write locks the auto-claim object and the row, a global claim that is added, kept, narrowed or removed asks the guard, removal or narrowing runs the shadowing check, the limit counts manual and automatic claims | `internal/repository/claims.go:481-731` |
| Reservations: a new one needs an owner and enforced ownership; owner references are resolved by the authorization service; the warning counts names and lists none | `internal/repository/reservations.go` |
| The shadowing confirmation covers exactly the names shown (SHA-256 over both lists, compared in constant time); a name published while the guard asked counts as unchecked | `internal/repository/shadowing.go:235-276`, `:553-565` |
| Routing fails closed for a name the format cannot fold: nothing admitted, no remote asked, a remote addressed directly refuses | `internal/repository/routing.go:202-262`, `:402-447` |
| The search guard keeps a term and the stem of a prefix pattern from a remote's upstream | `internal/repository/withheld.go` |
| A Bastion distributes a repository only when it allows the project; a missing and a disallowed Bastion answer alike | `internal/repository/bastions.go:74-98` |
| The well-known repositories' operations all declare `repositories:read-config` or `repositories:write-config`; address and account ask for a recent authentication | `api/openapi.yaml:20716-21310`, `internal/repository/upstream_ops.go:1-560` |
| An exposure rule is written on a configured endpoint only, keeps its repository, is locked for a replace and bounded per endpoint; the dry run shows stored versions only through `MayRead` | `internal/authz/exposure_service.go:660-1060` |
| The holders of a coordinate are computed from the request's index and never list `anonymous` | `internal/authz/holders.go` |
| The explain handler decides nothing: it passes the request's index and subject to the service | `internal/api/v1/authz_explain_api.go` |
| The first-publish shadowing check is confirmed again before commit under the configuration locks and row holds; a moved basis answers 503 `shadow_check_unavailable` unless an own claim covers the name; an overtaken decision is `meta.ErrConcurrentChange`; the claim limit is recounted at commit | `internal/repository/routing.go:470-1398` (`ShadowBasis`, `ExposureSet`, `AutoClaim`, `lockFirstPublish`, `writeAutoClaim`, `raiseAtCommit`, `checkOthersUnderLocks`, `confirmChecks`) |
| The SQL row filter and the Go evaluator decide the same rows: a factor without a set fails in both, an empty alternative is the whole, the ceiling factor is appended to every alternative including the bypass one, only the level `public` reads without a scope, an unlisted repository reads no row by level | `internal/meta/postgres/migrations/00193_row_readable.sql`, `internal/authz/rows_compiled.go`, `internal/rowfilter/rowfilter.go`, `internal/repository/pattern_regexp.go` |
| The explanation of another subject needs `policies:read` and `identities:read`; a missing and a foreign token answer the same 403; a hidden repository is traced with the steps of a missing one; owners are shown only to a caller who reads the package; a missing or disabled CI mapping is inactive | `internal/authz/explain_service.go:60-642`, `internal/authz/explain.go:170-730` |
| Exposure rules: name pattern, limits and per-format dimensions are validated; an unreadable package is answered as not held; a draft is checked only against its own repository; the delete hook journals the rules | `internal/authz/exposure_service.go:1-665, 1055-1197`, `exposure_repository.go`, `exposure_hook.go` |
| A hidden refusal is the bytes of `NotFound()`; the ownership refusal names no owner; anonymous denials are audited only with `record_anonymous_denials` | `internal/authz/errors.go:60-249`, `internal/authz/audit.go:76-231` |
| The link subject reads one exact path of a local repository, not through a virtual one, and only while its creator is an active user who may still deploy; the ceiling is asked first | `internal/authz/link.go`; also `certificate.go`, `system.go`, `ref.go` |
| The grant snapshot is read in one REPEATABLE READ READ ONLY transaction with the epochs | `internal/authz/source.go`; `grants_of.go`, `settings.go`, `policy_list_change.go`, `hooks.go`, `distribution.go`, `reach_package.go`, `limits.go` |
| A replay of the journal removes or narrows and never grants: roles compare in order, policies as exact sets, levels and settings by their order; an entry that cannot be read or names no object is skipped or reported unknown; a moved repository is disabled, not moved | `internal/authz/journal_replay.go:61-470`, `internal/authz/journal_replay_visibility.go`, `internal/project/journal_replay.go:60-250` |
| A virtual repository leaves out a missing member; nesting is checked for cycles and depth under the membership lock; a member that is disabled, being deleted, a placeholder or a system repository takes no part | `internal/repository/virtual.go`, `narrowed.go`, `effective.go`, `placeholder.go` |
| One answer for a missing and a disallowed Bastion | `internal/repository/bastions.go:60-254` |
| The address of a well-known upstream cannot change the hosts that receive a stored account (scheme and host of the URL plus every extra host with `sendCredentials`) without the account being entered again; an account the configuration declares is refused; a secret reference is refused, a value only | `internal/repository/upstream_ops.go:790-1040`, `internal/wellknown/reconcile.go:266-279` |
| Secret files of an upstream account are read bounded, and errors name the path and never the content; the fingerprint of a credential is a keyed HMAC whose key is sealed by the key ring | `internal/repository/upstream_accounts.go`, `upstream_credentials.go`, `upstream_managed.go` |
| Validation of remote sources: SSH known hosts refuse hashed names, wildcards and markers and are bounded (64 KiB, 100 entries); a service account key's `token_uri` must be Google's; the Ansible `authUrl` is https without user info or query and its host must be the upstream's or an extra host with `sendCredentials`; a delegated mirror is bounded to its scope | `internal/repository/remote_sources.go`, `validate_mirror.go`, `validate_ansible.go`, `validate_deb.go`, `validate_hex.go`, `validate_apk.go` |
| The canonical path: escapes decoded once, then no empty, `.` or `..` segment, no NUL, backslash, control or bidirectional control, bounded total and segment | `internal/repository/path.go` |
| A `%` in family, format, project or key is no name; matrix parameters are cut only at the key segment | `internal/qname/address.go`, `internal/qname/matrix.go` |
| The project lookup answers active principals only, without e-mail address and status (the documented H-392 bounds) | `internal/project/lookup.go`, queries `ProjectLookupUsers`, `ProjectLookupGroups` |
| Project deletion runs in rounds and refuses while the project holds repositories; the first Owners are validated | `internal/project/crud.go`, `internal/project/store.go:150-247` |
| A repository read authorizes and asks the ceiling before the lookup; administrator notes are dropped without the right to read the configuration; the formats list stands behind the anonymous gate | `internal/api/v1/repositories_api.go:121-292, 386-725, 1026-1320` |
| Project handlers: the list and the read show a project by membership, `projects:read` or its level; the repository count and bytes are narrowed to what the caller reads; member, account and policy counts only where the caller may list them | `internal/api/v1/projects_api.go:44-160, 186-745`, `internal/api/v1/project_accounts_api.go` |
| Terms version compared in constant time; a new key is checked against the reserved sub-paths and the format's refused keys | `internal/repository/terms.go`, `internal/repository/key.go` |
| Delivery rules and pin rules of a repository are compiled at load; a disabled repository has no delivery set | `internal/repository/delivery.go:1-158`, `internal/repository/pins.go` (see Notes for the skipped pattern) |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/repository/journal_replay.go` (1008 lines), `journal_replay_delivery.go`, `journal_replay_reservations.go` | Function list read only; the input is the installation's own journal after a restore, not a client's. The comparators of the authz and project replays were read, these were not |
| `internal/authz/journal_replay.go:470-737` (`readSettings`, `writeSetting`, `replaySettings`), `journal_replay_exposure.go` | Same input; the order of the settings was read, the write of the document was not |
| `internal/repository/upstream_ops.go:554-790` (switching on, bulk visibility, clients), `upstream_store.go`, `registry_presets.go`, `activity.go` | Administrator operations (`repositories:write-config` on the project upstream); function lists read, bodies not |
| `internal/repository/{assemble,build,codes,create_hooks,defaults,keys_hooks,project,repository,storage,vuln_weaken,wellknown,secret_columns}.go`, `validate_deb_mirror.go`, `namespace.go:1-60`, `quicksetup.go:180-end` | Small construction and default files; no decision of access seen in their names, bodies not read |
| `internal/project/{service,roles,upstream,project}.go`, `internal/authz/{action,uploader,metrics}.go` | Small type and wiring files, not read |
| `docs/security/visibility.md` lines 1-99, 117-178, 207-236 against the code | Only the parts earlier rounds compared were read |
| Whether every caller of `Routing.Route` and `Repository.Admits` passes the folded name | The callers are the formats' handlers (other modules) |
| Whether every wiki route asks the member again on a virtual repository | Wiki handlers are another module |
| How `internal/proxy/upstream/source.go` uses a kept source key | Another module |
| Whether the proxy engine matches `extraHosts` patterns the way `path.Match` does in `validate_ansible.go` | The engine is another module; a difference would move a credential to a host the validation did not admit |

## Notes

**Round 1.**

- Round 1 read the decision path in full (`decide.go`, `engine.go`, `index.go`, `authz.go`, the fixed-rule
  subjects), the enforcement point (`authorize.go`, `access.go`), the project and repository management handlers,
  the policy write path (`validate.go`, `store.go`, `delegate.go`, `bindings.go`), the owner API paths of
  `ownership.go`, `effective.go`, the gate of `explain_service.go`, `rowfilter`, `qname`, and
  `docs/security/permissions.md` and `delegated-administration.md`. Roughly 60 percent of the module's lines.
- `docs/projektplan/SECURITY_REPORT.md` was not opened. One recursive grep for `AsProjectOwner` over `*.md`
  printed three lines of it (a heading `SEC-012` with the same subject, a location line and a code line). The
  finding on `AsProjectOwner` had been derived from the code before that grep; nothing else of the report was seen.
- `ListProjectPermissionPolicies` (`internal/api/v1/project_policies_api.go:169`) loads every policy of the
  installation with three child statements each (`Service.List`, `assemble`) and filters afterwards. An Owner or
  a delegated manager of one small project therefore starts about 3N statements per call for N policies of all
  projects. Not a disclosure (the filter runs before the answer); a cost that grows with other projects' data.
- `AddOwnerTx` and `RemoveOwnerTx` take the claim row's lock (`readOwnership(..., true)`) before
  `changeAllowed` decides. A caller without any right holds that lock only until its own refusal rolls back.
- `DeleteProjectPermissionPolicy` passes no write options; the stored name `<projectKey>/<name>` and the name
  grammar keep it inside the project, so no option is needed there today.
- The cache finding has a second feeder worth a look in the CI module: selectors rendered from job claims are
  parsed through the same cache per token exchange, and a rendered text that is no selector lands in `bad`.

**Round 2.**

- SEC-010 has two parts. The explain part holds and is round 1's finding. The other part is true in the code
  (`mayReadEffective` at `internal/authz/effective.go:157-160` and `OwnedBy` at
  `internal/authz/ownership.go:1134-1180` answer a holder of `policies:read` without asking the exposure of the
  endpoint), but R-EP-014 (`docs/spec/endpoints.md:1281-1283`) says capability operations (users, policies,
  settings) are not content and need only their capability. That part is the specification's choice and is not
  reported as a finding.
- A provisioning token narrowed to projects is treated as an unrestricted repository writer on its projects,
  because `writeCaller` sets `Restricted` from `repositories:write-config` and the narrowed bundle holds it.
  Through an operation whose path names its project it reaches what is the installation's: a mounted secret of
  the domain folder, a named outbound proxy, a client certificate, `privateAddresses: true`. The table of
  `docs/security/ci-federation.md:382` states "the same" bundle; neither it nor H-3010 says that this includes
  the installation's outbound resources. Worth one sentence on that page, or the narrowed choice is made a
  Restricted writer.
- `ciIdentities` (`internal/authz/ci.go:626-636`) counts derived principals as owner identities of a package
  also when the bundle is `DerivedReadOnly`. Whether a read-only derivation may publish as owner is the CI
  module's question; not verified here.
- `ciOwnFacts.owns` matches a mapping's owners by reference name. That equals a match by ID while principal
  names are unique; the uniqueness constraint was not read.
- Round 1's question about `%2F` in a service account name is answered for the read: `loadAccountOf` refuses a
  name that holds `/` and an account of another project.
- The earlier report said of SEC-014 "without recent authentication". `createProject` declares
  `x-quader-recent-auth: true` today; the statement holds for the repository create only.
- `evaluate` of the exposure ceiling skips the version rules when the item has no version; whether each format
  supplies the version on every read path is the format modules' question.

**Round 3.**

- Round 2's finding [SR-077](#sr-077) left the unsaved upstream test untraced. It holds there for the certificate:
  `UpstreamTestUnsaved` calls `checkClientCertificate` for every caller whose section names one, after
  `remoteWriteRules` added the Owner's refusal (`internal/repository/upstream.go:183`, `:191-200`), and
  `v.err()` returns both. The outbound proxy's name is not looked up on that path.
- Round 2's open question on a project's service account with an encoded `/` is answered for the writes as
  well: update, disable, enable and delete go through `accountOf` and `loadAccountOf`.
- `refuseInlinePaths` (`internal/api/v1/ci_mappings_api.go:140-170`) uses the same three helpers. A project
  mapping reads its selectors in the project context, so an Owner is answered about its own project only; a
  holder of `ci:write` without `repositories:read-config` gets the first finding's answer for the whole
  installation. The CI module owns that handler.
- `Index.RepositoriesAt` (`internal/authz/grants_of.go:280`) lists every repository at a level without a
  subject; its one caller is `internal/ci/view.go:309`. Whether that view shows the names to a reader who may
  not list them (a repository with `hideExistence`) is the CI module's question.
- The first finding's helpers also parse the caller's selector texts through the engine's pattern cache, the
  feeder round 1 named in [SR-007](#sr-007).
- `checkSignatureAnchors` (`internal/repository/validate.go:364-397`) answers "no trust anchor ... exists in
  the repository's scope" for a reference an Owner adds. The scopes include the installation's anchors; an
  Owner must be able to choose among them, so this was not taken as an oracle.
- A holder of `manage` on a local member may write a claim of scope `members` that covers every name
  (`**`): in every virtual repository that lists the member, those names then resolve from it alone, and
  other members' first publishes get no automatic claim (`decideAutoClaim`, `AutoClaimSkipped`). The spec
  gives claims to `manage` on purpose (R-REPO-023); the reach over a virtual repository the holder does not
  administer is worth one sentence in `docs/security/repository-model.md`.
- The regular expression of `Regexp` can hold up to 512 `(?:/[^/]*)*` groups for one path pattern of a token
  scope. What PostgreSQL's matcher costs for it was not measured; H-299 and H-335 are the documented
  neighbours.

**Round 4.**

- `validateExplain` (`internal/authz/explain_service.go`) answers "no endpoint ... is configured" to any signed-in
  caller, so a caller learns which endpoint names exist. Endpoint names are configuration, not secrets; no finding.
- The explanation shows the pattern of a reservation to a caller who may deploy to the repository but not read the
  package. The pattern is what refuses the caller's own publish, so it is needed there; noted only.
- `newPinIndex` (`internal/repository/pins.go:75-88`) and the claim index skip a stored pattern that does not
  parse: a pin rule that is skipped selects nothing, which opens the name to every member. Validation refuses such
  a pattern on write, so this is latent, the same class as [SR-266](#sr-266).
- `ParseServiceAccountKey` (`internal/repository/remote_sources.go:197-205`) checks no minimum RSA size; Go refuses
  keys below 1024 bits at use, and the provider issues 2048. Forced by the ecosystem; inventory only.
- `levelAdmits` does not ask the token's scope: a token narrowed to one repository still lists every internal and
  public project its principal sees. Project metadata is not content; design, not a finding.
- `toProject` also answers `quotaBytes` to every caller who sees the project, an anonymous one included. Not a
  name and not content; mentioned with the first finding's fix.
- The replay of `authz.policy.updated` writes the journaled include and exclude patterns without the syntax check
  of a policy write. The journal is the installation's own record and the comparator admits only a subset of the
  stored lists (or a new restricting include list), so no grant can follow; a pattern that does not parse would
  select nothing.
- Round 3 listed the SQL of the row filter as unread; it is read now and agrees with the compiler and the Go
  evaluator (table above).
