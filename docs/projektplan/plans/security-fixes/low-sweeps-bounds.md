# Security fixes · Low findings · group `sweeps-bounds`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-VSX-1 | SRL-VSXPAGE-1 |
| SRL-API-1 | SRL-STATUSBADGE-1 |
| SRL-AUTHZ-1 | SRL-POLICYCOUNT-1 |
| SRL-CLEANUP-1 | SRL-CLEANQUEUE-1 |
| SRL-JSON-1 | SRL-JSONMEMBERS-1 |
| SRL-NUGET-1 | SRL-NUGETDEPS-1 |
| SRL-CLI-1 | SRL-TERMINAL-1 |
| SRL-API-1 (its points 5 and 6) | SRL-SNIPPET-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-231 | The status badge's refusal cache on the main installation counts entries, and its key holds a version of any length | holds as reported | fix | SRL-STATUSBADGE-1 |
| SR-232 | A VS Code extension remote does not hold a page of versions to the page size it asked for | holds differently | fix | SRL-VSXPAGE-1 |
| SR-233 | A project Owner creates permission policies without a bound on their number, and every replica compiles each | holds as reported | fix | SRL-POLICYCOUNT-1 |
| SR-234 | Cleanup rules of one repository are not counted, and their runs fill the installation's one run queue | holds differently | fix | SRL-CLEANQUEUE-1 |
| SR-239 | A Cargo remote serves an upstream's index lines as they came and decides each by a case-insensitive reading | holds as reported | fix | SRL-JSONMEMBERS-1 |
| SR-240 | An npm remote checks a version entry's name and version on a case-insensitive reading and serves the entry's own | holds as reported | fix | SRL-JSONMEMBERS-1 |
| SR-241 | A Composer remote passes an upstream entry's transport-options and its kin beside the dist Quader wrote | does not hold | drop | not fixed: it does not hold |
| SR-242 | The client setup holds `scope` to no grammar and writes it unquoted into .npmrc, .yarnrc.yml and APT sources | holds as reported | fix | SRL-SNIPPET-1 |
| SR-243 | NuGet v2 entries join a dependency group's targetFramework, unchecked, into the `Dependencies` property | holds as reported | fix | SRL-NUGETDEPS-1 |
| SR-244 | backup verify, the offline storage tool and the import's progress print foreign names to the terminal | holds differently | fix | SRL-TERMINAL-1 |

## Packages

### SRL-CLEANQUEUE-1: One project's cleanup runs no longer keep the cleanup of other projects from starting

- **Findings:** SR-234
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:**
  - The unit is the project of a run's or a rule's repository (`repositories.project_id`); all instance-wide rules together are one unit.
  1. Waiting places are per unit: `enqueueRun` refuses when the unit of the rule already has `cleanup.queue_size` waiting runs; the count over the installation goes. A person gets the existing `429 cleanup_queue_full`, whose sentence now names the project (or the instance-wide rules); a scheduled rule is put off to the next dispatch as today. `CleanupRunsOpenCounts` returns the running runs and the unit's waiting runs.
  2. Start order: `CleanupRunsQueued` gives a free slot to the waiting run whose unit has the fewest running runs, counting the runs picked before it in the same statement, then to the oldest (`queued_at`, `id`). As built (Q-STOR-869), a run that just ended still counts for its unit while its own slot is given away; without that, and with one slot, the project whose run ended would win again on age.
  3. Dispatch order: `CleanupRulesDue` and `CleanupRulesWithDueMarks` read in turns over the units: every unit's longest-due rule first, then every unit's second, inside that by due time and ID. Their limit of 100 becomes a parameter so that a test can lower it.
  4. Not built: a bound on the number of rules, a new setting, interrupting a running run.
  5. The text of `cleanup.queue_size` in `internal/config/cleanup.go` says per project.
  - Decisions (a Q-STOR block): per-unit places instead of half of a global queue, because two projects of one Owner fill a shared queue; the project as the unit, not the repository, because an Owner has many repositories; no rule bound, because with turns the number of one project's rules costs nobody else anything. Stated in R-STOR-040: three long runs of one project hold the slots until one ends, at most `cleanup.max_run_duration`.
- **Where:** `internal/meta/postgres/queries/cleanup.sql` (`CleanupRunsOpenCounts`, `CleanupRunsQueued`, `CleanupRulesDue`, `CleanupRulesWithDueMarks`) and the generated `q`; `internal/cleanup/service.go` (`enqueueRun`, `startQueued`, `queueFull`); `internal/cleanup/dispatch.go`; `internal/config/cleanup.go` and the generated schema.
- **Tests:** Integration in process, area `cleanup` (`test/integration/cleanup`), tiny repositories of a few rows, settings lowered. (a) `max_concurrent_runs` 1, `queue_size` 2: project A has one run running and two waiting; A's next trigger answers 429 naming A; a trigger of project B is queued; when A's run ends, B's starts before A's older waiting runs. (b) Dispatch limit 2: A's three overdue rules stay put off because A's places are full; B's rule, due later, gets its run in the same dispatch; an instance-wide rule counts as a unit of its own. Each under 0.5 s, about 1 s added to the area. The order lives in SQL, so no cheaper tier shows it. The existing unit tests of `queueFull`'s sentence are adjusted.
- **Gate:** conventions, cleanup, postgres
- **Docs:** `docs/spec/storage.md` R-STOR-040 (places per project, the start order, the dispatch order, what remains), Q-STOR-550 (its 'oldest waiting ones') and a new Q-STOR block; `docs/developer/cleanup.md`; the configuration reference of `cleanup.queue_size`; the manual's page on cleanup rules where it explains the 429.
- **Depends on / collides with, by its decider:** None must land first; no queued package touches `internal/cleanup` or its queries (SRF-NUM-1, in work, changes the OCI and Maven sweeps).
- **What a user or administrator notices:** `cleanup.queue_size` bounds the waiting runs of one project instead of the installation; the 429 names the project; another project's cleanup starts at the next free slot.
- **Shares files with** (not built side by side): SRL-CLEANVIEW-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-234** (holds differently): Cleanup rules of one repository are not counted, and their runs fill the installation's one run queue

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: each project gets its turn | Three rules in the existing queries, with the project as the unit and the instance-wide rules as one unit of their own. (1) A free slot goes to the waiting run whose project has the fewest running runs, then to the oldest. (2) One project's waiting runs take at most half of `cleanup.queue_size`, at least one; beyond that a person gets the existing 429 with a sentence that names the project's share, and a scheduled run waits for the next dispatch. (3) The dispatch reads due rules and due marks in turns over the projects. No new setting and no bound on the number of rules. | With one project, its runs still use all three slots. A project that starts more than five waiting runs at once sees the 429 earlier than today; its scheduled rules run some minutes later, as they already do with a full queue. Every other project's cleanup starts at the next free slot. | Closes both choke points whatever the number of rules or repositories, and helps an honest installation where many rules share the same hour. | Three queries become more involved. Runs already in progress are not interrupted, so a slot can still be held for up to two hours. |
  | B: a bound of rules and a queue share per repository | At most 50 rules per repository in `CreateTx` and a quarter of the queue per repository in `enqueueRun` (the report's fix). | A repository's 51st rule is refused; a repository has at most two waiting runs. | Small. | An Owner with several repositories gets around it, the dispatch's limit of 100 stays, and it adds a refusal that does not address the cause. |
  | C: no code, document it | A gap in the security pages: the gate is one for the installation and its order is by time alone. | None. | The actor holds two strong rights, and the effect is a delay. | It also happens without intent, and an administrator sees only a warning in the log. |

  **Chosen:** Package SRL-CLEANUP-1, a variant of the recommended option. The unit is the project of a run's repository; all
  instance-wide rules are one unit. (1) `cleanup.queue_size` counts the waiting runs of one unit, no longer of the installation.
  (2) A free slot goes to the waiting run whose unit has the fewest running runs, then the oldest. (3) The dispatch reads due
  rules and due marks in turns over the units (each unit's longest-due first), within its 100. No bound on the number of rules,
  no new setting, running runs are not interrupted.

  **Why:** Taking turns removes the cause at admission, start and dispatch, and holds whatever number of rules, repositories or
  projects one caller controls. A share of a global queue does not: two projects fill it. The waiting rows stay bounded by one
  open run per rule. It also helps an honest installation where one project has a large backlog. What remains is stated in the
  spec: three long runs of one project hold the slots until one ends, at most `max_run_duration`.

  **Checked in the code by the decider:** Read `internal/cleanup/service.go`: `enqueueRun` (515) compares all waiting runs with
  `queue_size` under the gate lock; `startQueued` (569) takes the oldest (`CleanupRunsQueued` orders by `queued_at, id`).
  `dispatch.go`: `dispatchRule` returns the queue-full error before `CleanupRuleSetNext`, so a postponed rule keeps its
  `next_run_at`; `CleanupRulesDue` is `ORDER BY next_run_at, id LIMIT 100`, `CleanupRulesWithDueMarks` is `LIMIT 100` with no
  order. Defaults: 3 running, 10 waiting, `min_schedule_interval` 6h. So 13 previews of one repository hold the gate, and a
  caller who triggers again whenever a place frees wins against the dispatch, which comes once a minute: holds. The
  pre-assessment's second choke point is overstated: the due list is first-come by due time and a rule that ran moves behind, so
  a backlog of due rules delays others in proportion to its size but does not lock them out; it becomes a lock-out only together
  with a share rule that keeps one project's rules postponed at the head of the 100. Its option A (half the queue per project,
  the total kept) is filled by two projects of one Owner; the report's fix is passed by an Owner with several repositories.


### SRL-STATUSBADGE-1: A status badge asked for with a very long version no longer grows a replica's memory

- **Findings:** SR-231
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  - SR-231:
  1. Rule: the refusal cache of the status badges holds no caller's string. Its key is the SHA-256 over repository ID, subject and version, each length-prefixed, computed once in `keptBadge` after `badgeVisible`.
  2. `StatusBadgeServices.Refusals` becomes `*cache.Cache[[32]byte, struct{}]`; the registration in `wire_status_badges.go` keeps `MaxEntries` 16384, which is now a memory bound of about 2 MB (3.3 MB, as measured once it was built). The comment at `statusBadgeRefusals` says so.
  3. The picture cache `status_badge` keeps its key: it holds only addresses that name something public.
  4. `path` of `getStatusBadge` in `api/openapi.yaml` is documented with `maxLength` 4096, what `CheckItemPath` accepts. No length is enforced: with the hash it does not matter for memory, and no code knows a longest version.
  - SR-242:
  5. Rule: the `scope` of the client setup is, after one leading `@`, `[A-Za-z0-9._~+-]+`. Enforced in `clientSetup`, replacing the check for `/` and `@`; anything else is the existing 422 naming `scope`. No rule for the first character: npm has scopes that begin with `-` and `_`.
  6. `scope` of `getClientSetup` in `api/openapi.yaml` gets the pattern and the sentence that the APT client takes it as the suite. The templates are not changed.
  - Decision: one pattern in the handler, not a validator per format on the descriptor.
- **Where:** `internal/api/v1/status_badges_api.go` (`StatusBadgeServices`, `keptBadge`), `internal/app/wire_status_badges.go`, `internal/api/v1/packages_api.go` (`clientSetup`), `api/openapi.yaml` and its embedded copy `internal/api/v1/openapi.yaml`.
- **Tests:** Unit, `internal/api/v1`. (a) With the existing badge fixture: an address with a version of 60 KiB that names nothing answers the 'not found' picture, the second request of the same address makes no store read, a second long version is a second entry; about 120 KB in memory, milliseconds. The key's type shows the bound. (b) Beside `setup_scope_test.go`, one table: `@team-a`, `-xun`, `_sh`, `team.b_1~x` (npm) and `bookworm-updates` (apt) pass; `x:registry=http://a`, `a b`, `a#b`, `a"b`, `a=b`, `${x}` answer 422 naming `scope`; bytes, microseconds. No integration test added.
- **Gate:** conventions, api, packages
- **Docs:** `docs/spec/api-and-ui.md` R-API-087 (the refusals are kept by a hash of the address) and R-API-030 (the grammar of `scope`); `docs/security/status-badges.md` H-2491 (the memory figure); `docs/developer/status-badges.md` where it names the refusal cache; the generated API reference.
- **Depends on / collides with, by its decider:** None must land first. `api/openapi.yaml` is touched by several queued packages in other places: the later landing rebases. SRF-BASTION-2 sets the same rule in `internal/bastion` and shares no file.
- **What a user or administrator notices:** A client-setup request with a `scope` that holds other characters than letters, digits and `._~+-` answers 422. Nothing changes for badges.
- **Settled across the groups (this holds where it differs from the points above):** No merge. Builds points 1 to 4 (SR-231) only; its points 5 and 6 (the scope of the client setup, SR-242) are built by SRL-SNIPPET-1 with this package's pattern. Gate: conventions, api.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-231** (holds as reported): The status badge's refusal cache on the main installation counts entries, and its key holds a version of any length

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: key the refusals by a hash | The refusal cache is keyed by the SHA-256 of repository, subject and version (32 bytes), computed once in `keptBadge`. The type of `StatusBadgeServices.Refusals` changes to `cache.Cache[[32]byte, struct{}]`. The entry bound then is a memory bound, about 2 MB. | Nobody notices anything. Every address answers as today. | Closes it whatever part of the address is long, for every format including one without a name rule. Refuses nothing, and is the rule already chosen for the Bastion. | One hash per badge request that passes the visibility check. A long version still costs the read of one row and one live read, which the per-address budget bounds. |
  | B: a length bound on the address | `badgeAddress` or `badgeVisible` answers the 'not found' picture for a version over 256 bytes, or a package or path over 1024, before anything is kept. | A file whose path is longer than 1024 bytes has no badge, although such a path is allowed (up to 4096). | Applies what the API document already says, and saves the database read. | With the documented limits the cache can still reach about 20 MB, so the 4 MB figure stays wrong. It refuses legal paths unless the document's number is raised, and then the cache can reach about 70 MB. |
  | C: weigh the entries in bytes | `MaxBytes` 4 MiB and a `Weigh` over the key's strings, in `wire_status_badges.go`. | None. | Two lines and an existing mechanism. | A caller with long versions pushes the other refusals out early, so a few requests undo the protection against a walk of names. |

  **Chosen:** Package SRL-API-1. The refusal cache is keyed by the SHA-256 of repository ID, subject and version
  (length-prefixed), computed once in `keptBadge`; `StatusBadgeServices.Refusals` becomes `cache.Cache[[32]byte, struct{}]`. No
  length is refused. `path` of `getStatusBadge` in `api/openapi.yaml` is documented with 4096, the bound `CheckItemPath`
  applies. The comment at `statusBadgeRefusals` and H-2491 get the true figure (about 2 MB).

  **Why:** The hash bounds the memory whatever part of the address is long, also for a format without a name rule, and refuses
  no address. A length bound would still leave tens of MB and would have to pick a number for versions that no code knows; a
  byte weight lets long keys push out the other refusals. It is the rule SRF-BASTION-2 sets for a Bastion, but that package
  shares no file with this one, so it does not ride.

  **Checked in the code by the decider:** Read `internal/api/v1/status_badges_api.go`: `badgeAddress` (line 101) takes
  `package`, `version`, `path` with no length check; `badgeVisible` builds `badgestore.Key{RepoID, Subject, Version: a.version}`
  (line 328) with the raw version; `keptBadge` calls `bs.Refusals.Set(key, struct{}{})` on `errBadgeRefused` (line 227).
  `internal/app/wire_status_badges.go`: `status_badge_refusal` is registered with `MaxEntries: 16384` and no `Weigh`; the
  comment still says about 4 MB. `internal/cache/cache.go` has `MaxBytes`/`Weigh`. The `maxLength` values of `getStatusBadge` in
  `api/openapi.yaml` (1024, 256, 1024) are applied by no code (`request_bounds.go` covers bodies). The pre-assessment is right
  on every point. Not measured: the 1 GiB figure (16,384 keys times the 64 KiB header bound).


### SRL-NUGETDEPS-1: A NuGet package whose dependency group names a framework with a separator in it is refused at the push

- **Findings:** SR-243
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Rule: the `targetFramework` of a dependency group of a local package holds no `|`, no `:` and no control character and is at most 256 bytes. Enforced in `readLocal`, in the loop that already checks each dependency's ID and range, so a push, the second write path and a reindex all pass it.
  2. The refusal is the format's existing 400 for a bad `.nuspec` (`nuspec.Invalid`), with a sentence that names the framework.
  3. `odata.Dependencies` and the remote's catalogue reader are not changed: a remote's upstream writes its whole answer.
  - Decision: refuse at the one entrance, not skip such parts when the v2 property is written (a silent difference between the v2 and v3 views).
- **Where:** `internal/formats/nuget/publish.go` (`readLocal`).
- **Tests:** Unit, `internal/formats/nuget`, rows in the existing table of refused `.nuspec` files: a framework with `|`, one with `:`, one with a control character are refused; `net8.0-windows7.0`, `.NETFramework,Version=v4.8` and `portable-net45+win8` pass. About 1 KB each, milliseconds. No integration test added.
- **Gate:** conventions, nuget
- **Docs:** `docs/spec/formats/nuget.md` R-NUGET-005 (the check) and R-NUGET-041 with Q-NUGET-235 (the framework is written as the `.nuspec` names it, which now cannot hold a separator); `docs/security/nuget-publish.md` one sentence; the manual's NuGet page in its list of refusals.
- **Depends on / collides with, by its decider:** None must land first. SRF-NUGET-1 changes `internal/formats/nuget/remote/*` and runs the same area `nuget`: no shared file.
- **What a user or administrator notices:** `dotnet nuget push` of such a package answers 400 and names the framework.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-243** (holds as reported): NuGet v2 entries join a dependency group's targetFramework, unchecked, into the `Dependencies` property

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: refuse such a framework at the push | `readLocal` refuses a group whose framework holds `\|`, `:` or a control character, or is longer than 256 bytes, with the format's existing 400 for a bad `.nuspec`, beside the checks of the dependency's ID and range. | `dotnet nuget push` of a crafted package is refused with a sentence that names the framework. Real names (`net8.0-windows7.0`, `.NETFramework,Version=v4.8`, `portable-net45+win8`) hold none of these characters. | All three parts of the joined text are then checked at the one place every local package passes. | A remote's entry can still carry such text, written by its own upstream. |
  | B: A, and leave such parts out when the property is written | In addition `odata.Dependencies` skips a dependency or an empty group whose ID, range or framework holds a separator. | For an odd upstream, the v2 entry lacks a dependency the v3 view shows. | The writer cannot produce a wrong property whatever row it is given. | It silently drops a dependency, which is itself a difference between two views, for a case in which nobody gains anything. |

  **Chosen:** Package SRL-NUGET-1. `readLocal` refuses a dependency group whose `targetFramework` holds `|`, `:` or a control
  character, or is longer than 256 bytes, with the format's existing 400 for a bad `.nuspec`, beside the checks of ID and range.
  `odata.Dependencies` is not changed.

  **Why:** All three parts of the joined text are then checked at the one place every local package passes. Real framework names
  hold none of these characters. A remote's upstream writes its whole answer and gains nothing, so skipping such parts in the
  writer would only add a silent difference between two views.

  **Checked in the code by the decider:** Read `internal/formats/nuget/nuspec/nuspec.go` 505: `TargetFramework` is the
  attribute's text. `publish.go` `readLocal` (61) checks each dependency's ID (`id.ValidateUpstream`, which allows no `:` or
  `|`) and range (`version.ParseRange`), not the framework. `odata/write.go` `Dependencies` (129) joins `id:range:framework`
  with `|`. `readLocal` is the one reader for a push (`publish.go` 56) and a reindex (`reindex.go` 26). The pre-assessment is
  right. SRF-NUGET-1 changes only `internal/formats/nuget/remote/*`, so it shares no file.


### SRL-POLICYCOUNT-1: A project holds at most 500 permission policies with 5,000 patterns in all, so one project can no longer grow the authorization index of every replica without end

- **Findings:** SR-233
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Rule: a project holds at most 500 policies, and the policies of a project hold at most 5,000 patterns together (package and path, include and exclude). Two constants beside `maxPatternCount` in `internal/authz/pattern.go`; no setting.
  2. Enforced in `Service.CreateIn` and `Service.Update` for a policy with a project, in the write's transaction, by one new query that returns the project's policy count and pattern count (for an update without the policy being replaced). A create is refused when the project already holds 500, or when its patterns plus the new policy's pass 5,000; an update when the other policies' patterns plus the new ones pass 5,000.
  3. The refusal is `409 policy_limit_reached` (new code in `internal/errs/codes.go`, as `exposure_rule_limit_reached`); its sentence names which bound, the number, and says to delete a policy or merge patterns. Nothing is written.
  4. Global policies are not counted. The built-in project has no policies already.
  5. No new lock: writes at the same moment may pass a bound by their number, which is harmless.
  - Decisions: constants, not `authz.max_policies_per_project` (a key nobody asked for); both counts, because the policy count alone leaves 500 MiB of pattern text; 500 instead of 200 policies so that a policy per repository and role fits.
- **Where:** `internal/authz/store.go` (`CreateIn`, `Update`), `internal/authz/pattern.go`, `internal/meta/postgres/queries/authz.sql` and the generated `q`, `internal/errs/codes.go`, `api/openapi.yaml` (the 409 of the three policy writes).
- **Tests:** Integration in process, area `authz`, in the policy store's existing cases, with the two bounds lowered through the package's test hook to 2 policies and 3 patterns: the third create answers `policy_limit_reached` and writes no row; an update that adds patterns past the bound is refused and leaves the policy as it was; a global policy is not counted and not refused. A few rows of bytes, about 0.2 s added to the `authz` area. Unit: none needed beyond the error's sentence.
- **Gate:** conventions, authz, projects, api, postgres
- **Docs:** `docs/spec/authorization.md` R-AUTHZ-021 (the two bounds and the 409) and R-AUTHZ-005; `docs/security/permissions.md` (the bound where the index is described, and under 'What this does not cover' what remains: the sum over all projects is not bounded); `docs/developer/authorization.md`; the manual's error-code page and its page on permission policies.
- **Depends on / collides with, by its decider:** None must land first. SRF-CIGRANT-1 and SRF-EXPLAIN-1 work in `internal/authz` in other files (`validate.go` of the CI grants, `explain_service.go`). `api/openapi.yaml` and `internal/errs/codes.go` rebase.
- **What a user or administrator notices:** The 501st policy of a project, or a write that takes the project's patterns past 5,000, answers 409 with the bound and what to do.
- **Name:** the deciders' results and files call it `SRL-POLICYCAP-1`.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-233** (holds as reported): A project Owner creates permission policies without a bound on their number, and every replica compiles each

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: two constants, policies and patterns of a project | One query in the transaction of a project policy's create and update counts the project's policies and their patterns. More than 200 policies or 5,000 patterns are refused with a 409 of its own code, as the exposure rules do. Constants beside `maxPatternCount`, no setting. Global policies and a restore's replay are not counted. Creates that run at the same moment may pass the bound by their number, which does no harm. | A project Owner, or Terraform, who reaches the bound gets a 409 that names the number and says to delete a policy or merge patterns. Members and visibility, the standard way to give access, are untouched. | The pattern count is what bounds the memory, to about 5 MiB of text per project. The policy count alone would still allow 200 MiB. It follows `MaxExposureRules`. | Two numbers that were chosen, not measured, and a new error code. |
  | B: a count alone, as a setting | `authz.max_policies_per_project` with default 200, checked in `CreateIn` (the report's fix). | The same 409 or 422; administrators get one more key. | One count, like the CI mappings. | A setting nobody asked for, and 200 full policies are still about 200 MiB per replica, so the finding is only narrowed. |
  | C: no code, document it | A gap in `docs/security/permissions.md` beside H-396: a project's policies are not counted. | None. | An Owner is a trusted role, and H-400 and H-2476 are handled this way. | This table feeds the decision of every request on every replica, unlike tokens or anchors, and the fix is half a day. |

  **Chosen:** Package SRL-AUTHZ-1. Two constants beside `maxPatternCount`: a project holds at most 500 policies and its policies
  together at most 5,000 patterns. `CreateIn` and `Update` count both in the write's transaction for a policy with a project and
  refuse beyond with `409 policy_limit_reached`, whose sentence names the number and says to delete a policy or merge patterns.
  Global policies are not counted. No setting. Writes at the same moment may pass the bound by their number.

  **Why:** The index decides every request of the installation, so one tenant's writes must not grow it without end; the pattern
  sum is what bounds the memory (5 MiB of text per project, per format rule). Constants follow the exposure rules. I take 500
  policies instead of the proposed 200: a project with a policy per repository and role reaches 200, and the policy count only
  bounds the grants walked per decision. A constant in a sensible range is not the owner's choice.

  **Checked in the code by the decider:** Read `internal/authz/store.go` `CreateIn` (line 121): resolve, insert, children,
  notify, no count. `pattern.go`: 256 patterns of 1024 characters per list. `index.go` `addPolicy` (line 667): patterns compiled
  once per format rule of the covered repositories (so one policy's text is held up to once per format), one grant per
  repository and entry, on every replica. `exposure_service.go` line 700: the sibling `MaxExposureRules` (1000) with `409
  exposure_rule_limit_reached`. `CreateIn` is called from the project policy API, the global policy API and project creation, so
  a check there covers every road. The pre-assessment is right; it missed that the compile is per format rule, which makes the
  pattern sum the bound that matters. Not measured: index memory and rebuild time.


### SRL-VSXPAGE-1: A VS Code extension remote refuses a page of versions that holds more entries than it asked for, before it reads them into memory

- **Findings:** SR-232
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Rule: a page of an upstream's version list holds at most `pageSize` (100) entries, and entry 101 is refused before it is decoded. Enforced in `readPage`, the one function `eachPage` and `preparePage` use.
  2. `readPage` opens a `json.Decoder` over the document, walks the top-level members (`offset`, `totalSize`, `extensions`, others skipped with `untrusted.SkipValue`) and reads `extensions` with `untrusted.WalkArray(dec, pageSize, ...)`, decoding one `upstreamObject` per element. Content after the first value is refused, as `untrusted.UnmarshalJSON` does.
  3. Offset, total and each object's identity (`of`) are checked as today.
  4. The refusal is `notADocument` (the format's 502, the stored copy stays) with the walk's error as its cause, so `errs.BoundOf` finds `upstream_list_entries` with limit 100: the download names Quader's bound and is not retried (R-CUR-034). No new bound key.
  5. The comment of `MirrorPage` ('at most 100') becomes true and names `readPage`.
  - Decision: the count before the decode, not a `len` check after it (the report's fix), because the decode is where 8 MiB become about 1.4 GB.
  - Not built, noted for SRF-MEM-1's meter: inside one entry a list such as `dependencies` still unfolds about tenfold (8 MiB to about 90 MB against a charge of 24 MiB).
- **Where:** `internal/formats/vsx/documents.go` (`readPage`); comment in `internal/formatdata/vsx/store.go` (`MirrorPage`).
- **Tests:** Unit, `internal/formats/vsx`, new cases beside `remote_test.go`: (a) a page of 100 minimal entries is read, about 10 KB, under 5 ms; (b) 101 entries are refused and `errs.BoundOf` gives `upstream_list_entries`, limit 100, under 5 ms; (c) a page of 1 MB of `{}` entries allocates less than a few MB (`TotalAlloc`, the pattern of `internal/formats/nuget/mirror_bound_test.go`), about 20 ms. No integration test: the 502 and its bound are covered by the existing cases of `vsxremote`. Adds nothing to any CI leg beyond the unit tests' milliseconds.
- **Gate:** conventions, vsxremote, vsxvirtual, mirror
- **Docs:** `docs/spec/formats/vsx.md` R-VSX-012 (a page of more than 100 entries is no page) and R-VSX-013; `docs/developer/vsx.md` where it describes the page reader; `docs/manual/formats/vsx.md` one sentence on the 502.
- **Depends on / collides with, by its decider:** None must land first (SRF-DECODE-1, which built `WalkArray`, has landed). SRF-VSX-1 changes `internal/formats/vsx/vsix/vsix.go` and the same spec page in other sections and runs `vsxremote` too: no shared code file. Build this one first of the group.
- **What a user or administrator notices:** Only an upstream that answers more than 100 versions in one page: that extension's list fails with a message naming Quader's bound.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-232** (holds differently): A VS Code extension remote does not hold a page of versions to the page size it asked for

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: read the page entry by entry, at most 100 | `readPage` walks the page's members and reads `extensions` with `WalkArray` and `pageSize` as the maximum, so entry 101 is refused before it is decoded. Offset, total and identity are checked as today. The refusal is the format's existing 502 and marks Quader's own bound with its limit of 100; the stored copy stays. | Only an upstream that answers more than it was asked for is affected: its extension's list fails, and the download's failure names Quader's bound. The real registry caps a page at 100 (noted in `paths.go`). | Closes both the memory and the statement count at the one function every caller uses, and makes the comment in `MirrorPage` true. | A registry that ignores `size` and sends everything at once stops working through a remote; none is known. |
  | B: check the count after the decode (the report's fix) | One `if len(pg.Extensions) > pageSize` after `json.Unmarshal`. | The same refusal. | One line. | The memory is already spent when the check runs, so the worse half stays open. |

  **Chosen:** Package SRL-VSX-1. `readPage` reads the page's members with a decoder and reads `extensions` with
  `untrusted.WalkArray` and `pageSize` (100) as the maximum, one `upstreamObject` per element; entry 101 is refused before it is
  decoded. Offset, total and each object's identity are checked as today. The refusal is the format's existing 502
  (`notADocument`) with the walk's bound as its cause, so a download names it as Quader's bound and does not retry.

  **Why:** Only a count taken before the decode closes both halves (the memory and the statements of one transaction), at the
  one function every caller uses. One 8 MiB answer of an upstream that a project Owner can point at a server of their own can
  take a replica down, so this package goes first.

  **Checked in the code by the decider:** Read `internal/formats/vsx/documents.go`: `readPage` (line 111) decodes the whole page
  with plain `json.Unmarshal` into `[]upstreamObject` and never checks `len(pg.Extensions)`; `preparePage` (`remote.go` 259)
  makes a row and up to nine mappings per entry; `PrepareFill` charges `3*size`. I counted the struct: 6 strings, a bool, 3
  maps, 3 slices, 12 `json.RawMessage` = 488 bytes, so 8 MiB of `{},` (3 bytes each) is about 1.36 GB before `of()` refuses
  anything. The pre-assessment is right, and right that the report's `len` check after the decode leaves the memory part open.
  `untrusted.WalkArray(dec, max, fn)` exists (`walk.go` 68) and refuses entry max+1 before it is decoded; its bound travels
  through `errs.WithCause` (`BoundOf` walks the chain). All five readers of a page go through `eachPage` or `preparePage`, both
  through `readPage`. Not verified by a run: that Open VSX caps a page at 100 (the code's own note in `paths.go`), and the
  memory figure.


### SRL-JSONMEMBERS-1: A Cargo or npm remote decides a version on the same reading of the upstream's document that the client has

- **Findings:** SR-239, SR-240
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  - Rule: where Quader decides on an upstream's JSON and a client reads the same members, Quader reads them by exact name and each at most once, through `untrusted.JSONObject` (built by SRF-VSX-1).
  1. Cargo: `index.ParseLine` takes the line's top-level members through `JSONObject` and decodes the known ones (`name`, `vers`, `deps`, `cksum`, `features`, `yanked`, `links`, `v`, `features2`, `rust_version`, `pubtime`) from it. A member named twice makes the line unreadable: a remote leaves that line out alone (Q-CARGO-49), every other caller gets the error it gets today for a bad line. A member such as `Vers` is unknown and decides nothing. The raw line is still what is stored and served.
  2. npm: `readVersions` reads an entry (`name`, `version`, `dist`, `repository`, `_npmUser`) and its `dist` (`tarball`, `integrity`, `shasum`) through `JSONObject`, in the form SRF-NPM-1 leaves the function in. `Check` and `Parse` refuse a top-level member named twice, a second `versions` included. The refusal is the existing `502 npm_invalid_upstream_document`; the stored document stays.
  3. No rule on look-alike spellings: `Name`, `Integrity` and the like pass on as unknown members.
  4. The builder reads Cargo's `IndexPackage` (cargo-util-schemas, `src/index.rs`) once to confirm exact names and the refusal of a repeated field, and notes it in `cargo.md` as read, not run.
  5. npm: `remote.Check` (`internal/formats/npm/remote/check.go`) decodes `time`, `dist-tags`, `maintainers` and `keywords` whole, bounded by the document's bytes only: each gets a bound on its count, read entry by entry, as `versions` has since SRF-NPM-1 (reported by that package's builder).
  - Decision: the same reading as the client, not serving Quader's own encoding of a line (which would drop members a newer Cargo adds).
- **Where:** `internal/formats/cargo/index/line.go` (`ParseLine`); `internal/formats/npm/remote/check.go` (`readVersions`, `Check`), `internal/formats/npm/remote/document.go` (`Parse`).
- **Tests:** Unit only, bytes, microseconds. `internal/formats/cargo`: two rows in the table of `readIndex`: a line with `vers` twice is left out and the next line is kept; a line with `vers` 2.0.0 and `Vers` 1.0.0 is read as 2.0.0. `internal/formats/npm/remote`: rows in the table of `Check`: `name` of another package beside a correct `Name` is refused as naming another package; `dist` twice and `versions` twice are refused; `Integrity` beside `integrity` records the exact one. No integration test added; the existing cases of the areas below run unchanged.
- **Gate:** conventions, cargolocal, cargoremote, cargovirtual, npm, virtual, mirror
- **Docs:** `docs/spec/formats/cargo.md` R-CARGO-016 with Q-CARGO-49 (a line that names a member twice is an unreadable line); `docs/spec/formats/npm.md` R-NPM-024 (exact names, a repeated member refused); `docs/developer/cargo.md` and `docs/developer/npm.md` where they describe the two readers.
- **Depends on / collides with, by its decider:** After SRF-CONDA-1 (landed; `internal/formats/untrusted/json.go`, whose `JSONObject` came with SRF-VSX-1), SRF-NPM-1 (`internal/formats/npm/remote/check.go`, the new form of `readVersions`) and SRF-DECODE-2 (`internal/formats/cargo/remote_index.go`, `readIndex`).
- **What a user or administrator notices:** None for real registries. A Cargo index line or an npm document made to be read in two ways is left out or refused.
- **Lands after:** SRL-NPMVER-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-239** (holds as reported): A Cargo remote serves an upstream's index lines as they came and decides each by a case-insensitive reading

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: read the line by exact names, each once | `ParseLine` takes the line's members through `JSONObject`, then decodes each known one. A line that names a member twice is unreadable and is left out alone, as Q-CARGO-49 already does with an unreadable line. A member such as `Vers` is an unknown one and decides nothing. | None for real registries. A line made to be read in two ways disappears from the index. | Quader then reads what Cargo reads, so the raw line can go on being served with members Quader does not know. No list of forbidden spellings is needed, which the report proposes on top. | Waits for SRF-CONDA-1's reader, or brings it along. |
  | B: serve the line Quader wrote | The remote writes `Line.Encode()` of what it read instead of the upstream's bytes. | Members a future Cargo adds to the index vanish until Quader knows them. | Decision and served text cannot differ, whatever the parser does. | Breaks new index features of crates.io through a remote; a mistake in Quader's struct would change every crate. |

  **Chosen:** Package SRL-JSON-1. `index.ParseLine` reads the line's top-level members by exact name, each at most once, through
  `untrusted.JSONObject`, then decodes the members Quader knows. A line that names a member twice is unreadable and is left out
  alone, as Q-CARGO-49 does with any unreadable line; a member such as `Vers` is an unknown member and decides nothing. The raw
  line is still served.

  **Why:** Quader then reads what Cargo reads, so the upstream's bytes can go on being served with members a newer Cargo adds.
  Serving Quader's own encoding instead would drop such members. No list of forbidden spellings is needed.

  **Checked in the code by the decider:** Read `internal/formats/cargo/index/line.go` `ParseLine`: `untrusted.UnmarshalJSON`
  into the struct, i.e. Go's decoder, which folds case and lets the last of two names win. `remote_index.go`: `readLine` decides
  on that reading and keeps `raw`; `handleRemoteIndex` writes `l.raw` after `readable(...)` decided `l.vers`; `virtual.go` 227
  puts `string(l.raw)` into the merge. So `vers` 2.0.0 followed by `Vers` 1.0.0 is decided as 1.0.0 and served as written.
  `untrusted.JSONObject` exists since SRF-VSX-1. Not verified by a run: that
  Cargo matches exact names and refuses a repeated known field (from knowledge of serde; the builder reads `IndexPackage` once).

  **SR-240** (holds as reported): An npm remote checks a version entry's name and version on a case-insensitive reading and serves the entry's own

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one exact reading for check and rendering | `readVersions` reads an entry and its `dist` through `JSONObject` (exact names, a repeated name refused). `Check` and `Parse` refuse a top-level member named twice. The refusal is the existing `502 npm_invalid_upstream_document`; the stored document stays. Other spellings such as `Name` pass on as unknown members. | None for real registries, whose documents name each member once. | Check, record and served document come from one reading, and R-NPM-024 holds for what the client gets. No rule about letter case is needed. | One faulty entry refuses the whole document, as every check of R-NPM-024 does today. |
  | B: refuse look-alike names as well | A plus a refusal of any member that equals `name`, `version` or `dist` only when case is ignored (the report's fix). | A package whose author wrote an odd extra member such as `Version` into package.json would make the whole package unavailable through the remote. | Also protects a client that ignores case. | npm, pnpm and Yarn read exact names; package.json members are the author's free text, so this can refuse real packages. |

  **Chosen:** Package SRL-JSON-1. `readVersions` reads an entry and its `dist` by exact names, each once, through
  `untrusted.JSONObject`; `Check` and `Parse` refuse a top-level member named twice. A refusal is the existing `502
  npm_invalid_upstream_document` and the stored document stays. Other spellings pass on as unknown members; nothing is refused
  for looking like a known name.

  **Why:** Check, record and served document then come from one reading. Refusing look-alike members (the report's addition)
  could refuse a real package whose author wrote an odd extra member; npm, pnpm and Yarn read exact names.

  **Checked in the code by the decider:** Read `internal/formats/npm/remote/check.go`: `readVersions` (182) decodes an entry
  into `versionEntry` and its `dist` into `distEntry` with Go's case-folding decoder and checks `Name` and `Version` there;
  `rewrite.go` `Entry` (50) decodes the same bytes into a map of exact names and serves all of them. So `name: other` followed
  by `Name: <package>` passes the check and is served with `name: other`; `Integrity` can likewise replace `integrity` in what
  is recorded. `Check` reassigns `versions` for a second top-level `versions` object while `Parse` (`document.go` 26) merges
  both into one map: confirmed. The tarball's address is Quader's, so no file passes a rule. The pre-assessment is right. Not
  run: what a client does with an entry of another name.


Parts of this group that are built in a package of another group's file:

- `sweeps-bounds/SRL-CLI-1`: [SRL-TERMINAL-1](low-backup-ci.md)

## Not fixed by a change of its own

### SR-241: drop

A Composer remote passes an upstream entry's transport-options and its kin beside the dist Quader wrote (does not hold).

**Chosen:** No code. No client applies the first two keys from a repository's entry, and the third is the upstream's ordinary
statement about its own package. The plan's row for SR-241 in `docs/projektplan/plans/security-fixes-plan.md` is completed with
the two keys it left open, and the note in `security-fixes/two-readers-disagree.md` that calls dropping a local's keys a tidy
one-line change is corrected: `default-branch` must stay.

**Why:** The suspicion's premise (Composer applies the keys to the download from Quader) is false for all three. A rule against
what no client does would also force Q-COMPOSER-19 to change.

**Checked in the code by the decider:** Read `internal/formats/composer/rewrite.go` `rewriteEntry` (264): it drops `source` and
`notification-url`, replaces `dist`, passes the rest. Read the two copies of Composer's source the first reader fetched (not
run): `ArrayLoader` applies `transport-options` only `if ($this->loadOptions && ...)`, and `ComposerRepository` builds `new
ArrayLoader($this->versionParser)` without it; `DownloadManager::download` calls `setInstallationSource($source)` for each
source it takes from the package's `source` and `dist` types, so an entry's `installation-source` is overwritten before any
download, and Quader drops `source`; `default-branch` is read by the loader as the default-branch alias of a dev version,
Packagist writes it, and R-COMPOSER-015 keeps it by name. The pre-assessment is right, also that the report's fix would break
`dev-main` of a Packagist package through a remote.

## Notes

The decider: Read in `the landing checkout` at `49a4e7d59a`; nothing was built, run or changed.
Order: SRL-VSX-1 first. One 8 MiB answer of an upstream costs about 1.4 GB before any check, the class of SR-051, which the plan
treats as Medium; a project Owner can point a remote at a server of their own. The other six have no order among themselves;
only SRL-JSON-1 waits (SRF-CONDA-1, SRF-NPM-1, SRF-DECODE-2). Where I differ from the pre-assessment: - SR-234: its share of
half a global queue is filled by two projects of one Owner. I chose places per project plus turns at start and dispatch, and
sized it M, not S. Its claim that more than 100 always-due rules lock others out of the dispatch is overstated: the due list is
first-come by due time; it turns into a lock-out only together with a share rule, which is why the dispatch order is part of the
package. - SR-242: its pattern demands a letter or digit first. npm scopes beginning with `-` and `_` exist (from memory, not
looked up), so the pattern has no rule for the first character. - SR-233: 500 policies instead of 200; the per-format compile of
patterns (read in `addPolicy`) is the reason the pattern sum is the bound that matters. - SR-231: does not ride with
SRF-BASTION-2 (no shared file); it is cut with SR-242, which lies in the same Go package and runs the same gate areas. - SR-243:
does not ride with SRF-NUGET-1 (other files). Findings of other groups that touch these packages: SR-160 uses SRL-CLI-1's
function at three more files; SR-108 and SR-317 sit in the readers SRL-JSON-1 changes; SR-087 and SR-316 are SRL-AUTHZ-1's rule
in other tables. If their groups decide 'fix', they join or follow these packages. Seen, not built: inside one VSX entry a list
such as `dependencies` still unfolds about tenfold against the charge of `PrepareFill` (at most about 90 MB for 8 MiB); it
belongs to SRF-MEM-1's meter. Not verified by a run: every memory figure (computed from struct sizes and bounds); Cargo's
reading of a repeated or differently cased member (knowledge of serde, the builder reads `IndexPackage`); Composer's behaviour
(two source copies fetched by the first reader, read, not run); that Open VSX caps a page at 100 (the code's own note). No
finding of this group needs the owner's decision: every choice is a constant, an answer code that follows an existing one, or
the place of a check.

The first reader: Everything was read in the checkout; nothing was built, run or changed in it. For SR-241 I read Composer's
public source at 2.8.12, 2.11.4 and main; the 2.8.12 copies lie in the session's scratch directory outside the repository. Where
my reading differs from the report: - SR-232 is worse than reported: the page is decoded whole before any check, and the
report's fix does not close that. Consider treating it as Medium. - SR-234 has a second choke point in the dispatch (the 100
rules due longest), which the report's fix leaves open. - SR-241 does not hold for any of the three keys, and the report's fix
would break `default-branch`. The note in `two-readers-disagree.md` that calls it a tidy one-line change needs the same
correction. - SR-244's third site (the importer's progress line) does not hold; its suggested pattern for a table file would
refuse every real backup. Not verified: all memory figures are computed from struct sizes and bounds, not measured. The
behaviour of Cargo, npm, Yarn and APT with crafted input is from knowledge of the clients. The numbers 200 policies and 5,000
patterns for SR-233 are proposals; the builder should look once at the largest real project before they go into the spec. No
finding of this group needs a decision of the product owner.
