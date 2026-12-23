# Security fixes · Authentication, authorization and the HTTP edge

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Read at `089f8c4ae3` on main (2026-12-23), together with the uncommitted change of the SR-001 builder in its worktree. Read only:
nothing was built, run or measured.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-005 | holds | `internal/httpserver/surface.go:50` (`strings.Contains(path, "/-/npm/v1/oidc/")` stands before the `/api/v1/` and `/files/` cases), `:85` `exchangeBelowRegistry`; `internal/api/v1/ratelimit.go:163`, `:198`, `:440` (`familyServed` false skips stage 7); `internal/api/rawfiles/handler.go:134`, `:179` (never asks `ServesRequest`) | Same cause, seen while tracing: on the role `api` of the default topology the UI's own content route, with a file path that holds the marker, is treated as an unserved path, so the session is ignored and a readable file answers 404. A working feature is broken, not only a limit skipped. |
| SR-006 | holds | `internal/auth/session/store.go:457` `copyForRequest` omits `breakGlassKey`; `:123` `keyUndeclared`, `:285` ff. `Validate`, `:336` `peekLookup`, `:348` `lookup` | Still holds on top of the SR-001 change as it stands in its worktree: that change adds a check to `entryFrom` and a refusal to `Create`, and does not touch `copyForRequest`. |
| SR-007 | holds | `internal/authz/decide.go:1078-1155`: `full()` counts `sels` and `res`, never `bad`; the key is the whole text; reached unvalidated from `internal/api/v1/tokens_api.go:349` (`ValidateTokenScope`) and `:272` (`refusePathPatterns`) through `token.ParseStoredScope` | Any signed-in caller. A text the parser refuses for its length is kept as a key all the same. |
| SR-008 | holds | `internal/authz/path_case.go:15`, `path_inpackage.go:39`, `path_nopackage.go:74` walk every repository of the index without a read check; used at `internal/api/v1/tokens_api.go:272` and `ci_mappings_api.go:140` | The correct sibling is `Engine.HidesIndexFor` (`index_warning.go`), which counts only what the owner may read (Q-AUTHZ-461). `idx.repos` is a map, so today the named repository also changes from call to call. |
| SR-039 | holds | `internal/ci/journal_replay.go:587` `optionsNarrow` compares `AllowUnprotectedRefs` only; `:382` `updateMapping` reads "narrows both ways" as already in effect | Both directions are wrong: a narrowed choice stays wide and is reported as in effect; a widening journaled together with a real narrowing is written. |
| SR-213 (rider) | holds | `internal/api/v1/tokens_api.go:553-577` `listOwner`: a missing account gives an empty page, a foreign one the caller's own tokens | Low |
| SR-265 (rider) | holds, dormant | `internal/authz/decide.go:947-956` `requireOn`, role form: `sub.Scope == nil \|\| sub.Scope.Admin` | Info; per the report only `role: admin` is declared today (not counted again) |

## Packages

### SRF-SCOPE-1: Checking or creating a token scope no longer names repositories you may not read, and can no longer fill a replica's memory

- **Findings:** SR-007, SR-008 (riders: SR-213, SR-265)
- **Size:** M (up to a day): three engine functions become one, two handlers and seven callers change, and the tests of the three old functions move.
- **What is built:**
  1. **The cache holds only texts that parsed.** The map `bad` of `patternCache` goes. A text that does not parse covers nothing, as today, and
     leaves no trace. `parseSelector` refuses a text over the grammar's bound (1024 characters), so no longer key can enter. `full()` then
     counts every map there is.
  2. **A walk over repositories compiles its selectors once.** The save-time walks (`HidesIndexFor`, the path checks) first turn the caller's
     texts into a `[]selector` and match every repository against it, instead of asking the cache selectors times repositories. This is what
     makes dropping `bad` free: a bad text is parsed once per call, not once per repository.
  3. **A scope from outside is validated before the engine sees it.** The token service gets one exported method that parses with its own
     options (`s.o.Scope`, the bounds of `scope.Parse`: 16 KiB, 50 grants, the grammar). `ValidateTokenScope` and `refusePathPatterns` use it in place of
     `token.ParseStoredScope`, which stays for stored scopes only. The documented answers stay: the check answers 200 without warnings for a
     scope the service would refuse ("the create names its problem", Q-AUTHZ-459), the create answers the service's own 422.
  4. **One engine function for the three path checks**, for example
     `Engine.PathPatternProblems(ctx, readers []Subject, in qname.Context, selectors, include, exclude)`. It compiles the selectors, takes the
     repositories they cover, keeps those at least one reader may read (`ReadableOn`, endpoint left empty as `HidesIndexFor` does), walks them in
     the order of their qualified names and returns the problems with list, index, repository and sentence, in today's precedence
     (no package path, then upper case, then inside a package). `refusePathPatterns` takes the first, `refuseInlinePaths` all of them.
     `UpperCasePath`, `InPackagePath` and `NoPackagePaths` are no longer exported.
  5. **Who may write is decided first.** `createTechnical` and `createTechnicalSecret` load the account before `secretRequest`;
     `PutCiProvisioning` and `PutProjectCiProvisioning` run `requireCIWrite` and `requireOwner` before `refuseInlinePaths`, which gets the context
     and the saver.
  6. **Riders.** `listOwner` answers a caller without `tokens:read` with its own tokens for an account that does not exist, as for a foreign one.
     The role form of `requireOn` admits a token only with `Scope.Admin` and an owner who holds `admin`, the rule `capabilities` already has.
- **Decisions** (all decided by the recommendation; the development agent's):

  *How rejected texts are bounded*

  | Option | For | Against |
  |---|---|---|
  | (a) Count `bad` in `full()` and test the length first | two lines | rejected texts still push good entries of the decision path out of the cache, on demand of any signed-in caller |
  | (b) Do not keep rejected texts; compile once per walk (**recommended**) | nothing a caller sends and the grammar refuses is ever stored; fewer map lookups under the lock | a bad text on the decision path is parsed on every use |
  | (c) Move to the shared cache with a byte weight | one bound in bytes | a larger change to a hot path, for a map of short keys |

  (b): the only option in which a caller cannot displace other people's entries with rubbish. The cost under "Against" is small because stored scopes and
  grants were validated when they were saved; the builder confirms it with the existing allocation tests of the package.

  *A pattern that is wrong only for a repository nobody involved may read*

  | Option | For | Against |
  |---|---|---|
  | (a) Not refused, not named (**recommended**) | the rule Q-AUTHZ-461 already sets for the warnings | such a pattern is stored |
  | (b) Refused without the name | the pattern is not stored | still tells that a hidden repository exists, and of which kind |
  | (c) As today | none | the finding |

  (a) is safe because the refusal is feedback, not protection: the decision point folds the case itself (Q-AUTHZ-254) and a path pattern on
  a repository without package paths fails closed (Q-AUTHZ-343). The same state arises today when a repository is created after the token.

  *Whose reads count for a token*

  | Option | For | Against |
  |---|---|---|
  | (a) The token's owner | same as the warnings | a new service account reads nothing yet, so its administrator loses the feedback |
  | (b) The caller | simple | an Owner issuing for an account with wider reads gets no feedback |
  | (c) Either of the two (**recommended**) | keeps the feedback in both cases | two read checks |

  (c) shows nothing new: whoever may issue the account's tokens can already act as the account. For a CI mapping the reader is the saver.
- **Where:** `internal/authz/decide.go` (`patternCache`, `requireOn`), `index_warning.go`, `path_case.go`, `path_inpackage.go`, `path_nopackage.go`;
  `internal/auth/token/service.go`; `internal/api/v1/tokens_api.go` (`refusePathPatterns`, `ValidateTokenScope`, `CreateToken`, `listOwner`),
  `technical_tokens_api.go`, `cli_login_api.go`, `ollama_keys_api.go`, `ci_mappings_api.go` (`refuseInlinePaths`), `ci_project_api.go`,
  `ci_provisioning_api.go`, `ci_project_provisioning_api.go`, `ci_every_job_api.go`.
- **Tests:** all unit, milliseconds, a few hundred bytes unless said:
  - `internal/authz`: many distinct texts that do not parse leave the cache at its size (5,000 texts of about 20 bytes); one over-long text (2 KiB) is not kept.
  - `internal/authz`: one table for the path checks: readable repository named, hidden one neither named nor refused, both present names the
    readable one, the same answer on repeated calls. The three existing tests become rows of it.
  - `internal/api/v1`: the create's answer with a hidden repository equals the answer without it; the check with an invalid scope answers 200 without warnings.
    `no_package_paths_test.go` and `tokens_path_case_test.go` build the server without a token service and need one now.
  - `internal/api/v1`: `listOwner` for a missing and a foreign account gives the same result; `internal/authz`: an auditor's token with `admin: true` does not pass `role:auditor`.
  - No new integration test. `test/integration/ci/mappings_rules_test.go` and `test/integration/nuget/path_patterns_test.go` act as an administrator, who reads
    everything, and must stay green unchanged. CI legs gain no measurable time.
- **Gate:** `conventions`, `authz`, `identity`, `ci`, `nuget`, `deblocal`. No migration, chart, web or image change; `api/openapi.yaml` only if a description names the old behaviour.
- **Docs:** `docs/spec/authorization.md`: a new decision block that extends Q-AUTHZ-461 from the warnings to the refusals, with an "applied" line at Q-AUTHZ-253,
  Q-AUTHZ-255, Q-AUTHZ-343 and Q-AUTHZ-459; `docs/spec/identity-and-authentication.md` R-AUTH-028 (owner filter); `docs/security/permissions.md`;
  `docs/security/tokens-and-credentials.md:325`, whose "verified, no leak" paragraph gets the missing-account case. H-4174 (`permissions.md`) is left as it is.
- **Depends on / collides with:** no code file shared with SR-001, SR-002 or SR-003-004 as their worktrees stand. SR-001 also edits `docs/security/permissions.md`,
  `docs/spec/authorization.md` and the identity spec, so the later one rebases text. KEY-LIST: none. Packages of other groups that change the CI handlers or `tokens_api.go` land before or after, not beside.
- **For the owner:** none. The landing report tells him that the refusals he chose (Q-AUTHZ-255, Q-AUTHZ-343) now count only repositories the writer or the token's owner may read.

### SRF-EDGE-1: A request whose path merely contains npm's token-exchange path is rate limited and signed in like every other request

- **Findings:** SR-005 (riders: none)
- **Size:** S (up to half a day): one classifier, one check in the router, and their tests.
- **What is built:**
  1. **The marker is anchored.** One function next to `vsxExchange` recognises npm's exchange at its two real places only: the host root
     (`/-/npm/v1/oidc/…`) and right below a repository (`/api/npm/<project>/<repository>/-/npm/v1/oidc/…`), by counting segments. It serves both `familyOfPath` and
     `exchangeBelowRegistry`. Segment counting, not `qname.ParseAddress`: the function also classifies route patterns with placeholders, which that parser refuses.
  2. **The router keeps the promise by itself.** An endpoint's router answers the plain 404 before any handler, mux or uncleaned, when `servesPath` is
     false. Today only its fallback asks, so a handler that forgets, as the files handler does, answers a path that every stage before it
     treated as unserved. The check sits behind the stages, so the 401 of an unauthenticated unknown path stays as it is. It applies only to
     routers of `NewEndpointRouter`; the Bastion's and the ops router have no `servesPath`.
  3. The dispatcher's own check (`dispatcher.go:388`) becomes redundant and goes, unless its tests drive the dispatcher without a router; then it stays with a comment that says so.
  4. The probe `/x/-/npm/v1/oidc/token/exchange/package/y` leaves `familyProbes` (`routetable.go:198`): it is no exchange path any more. No replacement
     below `/api/npm/`, which the dispatcher's own pattern rightly matches.
- **Decisions** (decided by the recommendation):

  | Option | For | Against |
  |---|---|---|
  | (a) Anchor only | smallest | the next misclassification again meets handlers that do not ask |
  | (b) Anchor, and one check in the router (**recommended**) | stages and handlers cannot disagree about a path; closes the class, not the case | one classification more per request (string prefixes) |
  | (c) Anchor, and a check in each handler (the report's proposal) | explicit | every new handler must remember it, which is how this arose |
  | (d) Take the family from the matched route in every stage | exact | a route match before the stages, a rebuild of the chain |

  A 404 for unserved families before all stages was already rejected in Q-ARCH-306 (b), because it would change the 401 of unknown paths; (b) here does not do that.
- **Where:** `internal/httpserver/surface.go` (`familyOfPath`, `exchangeBelowRegistry`), `router.go` (`ServeHTTP`, `NewEndpointRouter`), `routetable.go` (`familyProbes`), `internal/api/dispatch/dispatcher.go`.
- **Tests:** all unit, milliseconds, no payload:
  - `internal/httpserver`: rows in the existing family table: marker inside a files path, a content route, a `/v2/` path, another format, deeper inside an npm repository, with an escaped slash; and the two real places.
  - `internal/httpserver`: a router whose endpoint lacks the family answers 404 and the registered handler was not called, for a mux route and an uncleaned one.
  - `internal/httpserver`: over the registered patterns, a placeholder filled with a marker does not change the family; the exceptions are the dispatcher's patterns of npm and vsx. One loop over the table, no cost per format beyond a string check.
  - `internal/api/v1`: stage 7 with a fake engine is asked once for a files path that holds the marker.
- **Gate:** `conventions`, `roles`, `endpoints`, `limits`, `files`, `ci`, `npm`. No migration, chart, web or image change.
- **Docs:** `docs/spec/endpoints.md` R-EP-005 (where the exchange lies, exactly); `docs/spec/architecture.md`: a new decision block and an "extended by" line at Q-ARCH-306; `docs/developer/endpoints.md`
  section "Surface"; a sentence in `docs/security/api-edge.md` on the router's check. H-1015 (mode `audit` has no request limit, `docs/security/usage-and-limits.md`) is left.
- **Depends on / collides with:** none of the builders at work; KEY-LIST none. A package of another group that edits `ratelimit.go` or the files handler does not collide, since neither changes here.
- **For the owner:** none

### SRF-CI-1: After a restore, a provisioning pipeline administers no more than it was last narrowed to

- **Findings:** SR-039 (riders: none)
- **Size:** S (up to half a day): one comparator, one completeness test, one more case in an existing fixture.
- **What is built:**
  1. `optionsNarrow` also judges `Provisioning`: both absent is equal; absent against present is never a narrowing; from "all" to "all" or to a non-empty list narrows; from
     a list only to a non-empty subset of the same texts, never to "all". Lists are compared as sets of texts, as the grants are; no glob is reasoned about.
     What cannot be ordered suspends the mapping, as R-HA-054 says.
  2. **No member can be forgotten again.** A test changes each member of the journaled mapping record and of the issuer record, nested ones included, and
     requires that the comparator does not call the two records equal, unless the member stands on an explicit list of ignored ones: description, version, a mapping's
     `labels`, an issuer's browse provider. The last two are ignored today without the spec saying so; they carry no authority (R-CI-038), and R-CI-020 now names them.
- **Decisions** (decided by the recommendation):

  | Option | For | Against |
  |---|---|---|
  | (a) Judge the member as sets, plus the completeness test (**recommended**) | a narrowed choice is restored narrowed; the next new member fails a test | none found |
  | (b) Any change of the choice suspends the mapping | simplest | a routine narrowing switches the pipeline off after every restore |
  | (c) Order globs by containment | a few more narrowings pass | what a glob covers depends on the projects that exist, the reason Q-CI-104 (c) was rejected |
- **Where:** `internal/ci/journal_replay.go` (`optionsNarrow`), `internal/ci/journal_replay_test.go`.
- **Tests:**
  - Unit, `internal/ci`: the table of the choice (equal, all to list, list to subset, list to other, list to all, present to absent, and a widening journaled with a narrowed grant), and the completeness test. Microseconds, no data.
  - Integration, `test/integration/backup/journal_ci_replay_test.go`: one provisioning choice in the existing fixture, narrowed after the restore point; outcome `applied` and the narrow list stored. Two records of a few hundred bytes, no new restore, expected under a second (not measured).
- **Gate:** `conventions`, `backup`, `ci`. No migration, chart, web or image change.
- **Docs:** `docs/spec/ci-federation.md` R-CI-020 (a rule for the choice, the two ignored members) and a line at Q-CI-127; `docs/security/backup-and-restore.md` (the comparators); `docs/security/ci-federation.md`. H-2981 and H-2982 are left: they are about what a pipeline writes and who may push.
- **Depends on / collides with:** SR-002 only in the page `backup-and-restore.md` and the area `backup`; its worktree does not touch the file of the integration case. SR-001 also edits `docs/spec/ci-federation.md`. KEY-LIST: none.
- **For the owner:** none

### SRF-AUTH-1: The local administrator stays signed in with a security key while a replica reads sessions from the database

- **Findings:** SR-006 (riders: none)
- **Size:** S (up to half a day): one struct is split in one file.
- **What is built:** `entry` is split into its fixed part, a struct embedded by value that `entryFrom` fills, and its changing part (`mu`, `lastSeen`). `copyForRequest` copies the fixed part whole, so a field
  added later cannot be left out. The rule afterwards: a session gets the same answer from the cache and from the shared database read, in both directions. A session with a declared key is
  admitted, one with a key no longer declared is refused, and whoami and the audit actor name the key on both paths.
- **Decisions** (decided by the recommendation):

  | Option | For | Against |
  |---|---|---|
  | (a) Copy the one field | one word | the next field is forgotten the same way |
  | (b) Split the struct (**recommended**) | the compiler does the copying | touches the lines that build an entry |
- **Where:** `internal/auth/session/store.go` (`entry`, `entryFrom`, `copyForRequest`).
- **Tests:** all unit in `internal/auth/session`, milliseconds, no data:
  - every field of the fixed part survives the copy (by reflection);
  - with a declared key and a change log that is not fresh, `Validate` returns the session with its key's name (through the existing `fillHook`), and so does `Peek` on a cache miss;
  - on the same path a session whose key is no longer declared is refused, also when no key is declared at all.
- **Gate:** `conventions`, `login`, `identity`. No migration, chart, web or image change.
- **Docs:** an acceptance criterion at R-AUTH-048 in `docs/spec/identity-and-authentication.md` and a sentence in `docs/security/login-and-sessions.md`. No gap is touched.
- **Depends on / collides with:** starts when SR-001 has landed: that change edits `entryFrom` and `Create` in the same file, `breakglass_test.go` and both documentation pages. KEY-LIST: none.
- **For the owner:** none

## Order

1. **SRF-SCOPE-1** first: any signed-in caller reaches both findings, so it has the largest effect.
2. **SRF-EDGE-1** and **SRF-CI-1** at the same time as it or right after. The three share no code file.
3. **SRF-AUTH-1** as soon as SR-001 has landed. It is the smallest, and it matters on the day it is needed: until then the local administrator with a security key is
   signed out exactly while a replica's change log is stale. If the SR-001 builder is still at work and has room, the split can go into that change instead.

## Not planned

No finding of the group is left without a package. Riders looked at and left:

| Finding | Why |
|---|---|
| SR-066, SR-067, SR-068, SR-069, SR-070, SR-264 | Authentication, but in other files (credential throttle, e-mail claim, command-line login, security key, groups, token settings). They want a small package of their own after SR-001, which changes the sign-in and the guards of `internal/auth/principal`. SR-069 is a question of cryptographic policy. |
| SR-072, SR-073, SR-074, SR-233 | Authorization, but in the policy validation, the explanation, the wiki read and the policy count. SR-074 is in `decide.go`, in another function, and is a suspicion to be traced first. SR-072 has the same pattern as SR-213, in a service of its own. |
| SR-215, SR-222, SR-259, SR-260 | HTTP edge and lists, in functions not changed here. SR-215 is in the dispatcher's coarse check, not in the surface check. |
| SR-173, SR-295, SR-296, SR-325 | CI federation, but not the replay's comparator; a CI package of their own. |

## Notes

- **Not verified:** the memory growth of SR-007 was read from the code, not measured. That no other bound limits the number of inline grants of a CI mapping was searched for by grep in
  `internal/ci/claims` and not found; only the request body's limit was seen. The role comparator of `internal/project` was not read in detail; the authorization comparators were read and miss no member.
- **SRF-SCOPE-1:** the decision point reads some CI grants in the instance context. If a text that does not parse there can reach it, it was cached as bad and is now parsed each time. The builder checks `ci.go:465`, `:527` and `ci_scope.go:159` with the package's allocation tests.
- **SRF-EDGE-1:** literal bound-host paths (`/v2/`, `/.well-known/…`) belong to `packages`, so the router's check does not touch a host bound to a repository.
- Numbers of new decision blocks come from the lander's reserved ranges; SR-001 uses Q-AUTH-696 to Q-AUTH-698 and migration 00351 in its worktree.
- The worktrees of the three builders were read at one moment and change; the collisions above are to be checked again when a package starts.
