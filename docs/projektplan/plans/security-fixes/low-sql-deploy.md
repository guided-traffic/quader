# Security fixes · Low findings · group `sql-deploy`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-FILES-1 | SRL-FILEJOBS-1 |
| SRL-SEARCH-1 | SRL-GLOB-1 |
| SRL-RELEASE-1 | SRL-RELEASEJOBS-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-177 | The dedup key of a queued copy, move or trash restore names neither who asked nor how, and can collide | holds as reported | fix | SRL-FILEJOBS-1 |
| SR-178 | The Helm push plugin and four dev charts are downloaded without a digest held in the repository | holds as reported | document | documented, no code |
| SR-179 | The compose file runs Quader's own image by a movable tag | holds as reported | fix | SRL-PINS-1 |
| SR-180 | The build stages of the release image are referenced by tag without a digest | holds as reported | fix | SRL-PINS-1 |
| SR-181 | A file search glob may hold hundreds of wildcards, and its expression is matched against every file the caller reads | holds differently | fix | SRL-GLOB-1 |
| SR-183 | The release build of the Terraform provider compiles from a module cache restored without verification | holds as reported | fix | SRL-RELEASEJOBS-1 |
| SR-184 | The SCIM connector can be named in a permission policy, and no guard refuses it | holds differently | fix | SRL-SCIM-1 |
| SR-185 | A trash can restore or removal by entry id tells any signed-in caller the name of a repository it cannot see | holds differently | fix | SRL-FILEJOBS-1 |
| SR-186 | Go module updates are merged and released on green CI without review or a waiting time | holds as reported | ask-owner | a question for the owner |
| SR-187 | The release job publishes files of a downloaded artifact without refusing symbolic links | holds as reported | fix | SRL-RELEASEJOBS-1 |
| SR-188 | A job's end and the upstream downloads list go to jsonb with U+0000 kept, and a refused write is repeated | holds differently | ride | rides with a queued package |

## Packages

### SRL-FILEJOBS-1: A large copy, move, restore or delete that is asked for while a similar one waits now runs as it was asked, and a restore or removal from the trash can by entry no longer names a repository you cannot see

- **Findings:** SR-177, SR-185
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:**
  - Rule 1 (SR-177): a queued file operation is one job per request and caller.
  1. A helper in internal/jobs, for example RequestKey(kind, parts...), returns kind + ':' + hex SHA-256 over the canonical JSON of its parts. Decision: a hash, not a rendered text, so ':' in a path, a cut list and a forgotten option cannot collide, and a 4 KiB path stays out of the unique indexes on dedup_key.
  2. enqueueCopy hashes the whole CopyRequest as prepareCopy normalised it (paths, the version with its target package and version, DryRun, Overwrite, StopOnError, CopyProperties, Move), both repository ids and the marshalled JobSubject.
  3. enqueueRestore hashes the selection (ids sorted, never cut; or the operation; or repository id and path), Overwrite and the JobSubject. selectionKey remains only for the readable TargetKey.
  4. The queued delete (internal/items/delete.go) hashes repository id, path, the trash flag and the subject.
  5. Decision: the caller is the whole JobSubject (principal, token or session, endpoint), because the job decides every batch on exactly that standing. The same request with the same credential still answers the running job.
  6. No 409 and no comparison in the shared queue: two jobs on overlapping paths are possible today and decide per item.
  - Rule 2 (SR-185): a repository the caller cannot see answers as a missing one wherever the trash can or a copy names it.
  7. One helper in internal/files: the repository is not there for the caller when the read decision on it (KindMetadata, Read) is the hidden 404 and the caller holds neither deploy nor manage on the path named. Decision: deploy or manage count because Q-STOR-768 shows such a caller the entries.
  8. TrashRepo and the target of prepareCopy return that decision's 404 before any lookup's answer. A caller who sees the repository goes on as today.
  9. planTrash takes the caller: every unit whose action is refused and whose repository is not there for the caller is dropped, as an unknown id is; when nothing is left, the 404 'Nothing in the trash can matches the request.'. Decision: dropped, not the whole request refused, because a 404 for a mixed selection would still tell a hidden id from an unknown one. A refused unit in a repository the caller sees keeps the 403 with its name. RestoreTrash, PurgeTrash and the restore job use the same plan.
- **Where:** internal/jobs (the helper, beside queue.go), internal/files/copy.go (enqueueCopy, prepareCopy), internal/files/trash.go (TrashRepo, planTrash, decideTrash, decideRemoval, enqueueRestore, selectionKey, RestoreJob), internal/items/delete.go (enqueueDelete), the comments of CopyJobSpec, TrashJobSpec and DeleteJobSpec, api/openapi.yaml where the trash routes describe their 403 and 404.
- **Tests:**
  - Unit, internal/jobs: the helper gives the same key for the same parts, another for one changed field, always kind plus 64 hex digits. Microseconds, bytes.
  - Unit, internal/files (the fakes of copy_test.go record the EnqueueSpec): dry run against real copy, two subjects, a version copied to two target names, the path pairs 'a:b','c' against 'a','b:c' give two keys each; the same request twice gives one. Two selections of 40 ids that differ in the last id and one with overwrite give other keys; the same ids in another order give the same. Milliseconds, bytes.
  - Unit, internal/items: the delete's key differs by trash flag and by subject (the key function alone, no database). Microseconds.
  - Integration in process, area files, subtests of TestR_STOR_023_RestoreAndPermanentRemoval (test/integration/files/trash_restore_test.go) with one user without a grant: the id of a trashed file of a hidden repository and an unknown id give the same 404 body for restore and removal; the trash listing of a hidden and of a missing repository name too; a copy into both too; a selection of an own id and a hidden id restores the own one and says nothing of the other; a reader without deploy still gets the 403 that names the repository. About eight requests, no new payload, about 0.1 s more for the area.
- **Gate:** Integration areas files, api, conventions. No migration.
- **Docs:** docs/spec/storage.md R-STOR-018, R-STOR-019, R-STOR-023 (a queued request answers the running job only for the same request by the same caller) and Q-STOR-768 (the id and operation selections and the listing by name hide a repository); docs/security/file-transfer.md (the trash can's paragraph, the copy's target); docs/developer page of files and items (the key helper); docs/manual where it describes a queued copy or restore.
- **Depends on / collides with, by its decider:** After SRF-COPY-1 (queued; internal/files/copy.go with prepareCopy and decideUnits, deploy_checksum.go), which itself follows SRF-FILES-1 (internal/files), as gates-on-sibling-paths.md already notes for SR-177; and after SRF-OWN-1 (in work; the copy and upload paths of internal/files). It is never built side by side with one of the three. If it is pulled ahead while none of them is in work, they rebase a few lines of enqueueCopy and prepareCopy.
- **What a user or administrator notices:** A queued copy, move, restore or delete with other options or by another person gets a job of its own. A hidden repository answers like a missing one in the trash can and as a copy's target.
- **Lands after:** SRF-FILES-1, SRF-COPY-1, SRF-OWN-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. Points 7 and 8 (the helper in internal/files, TrashRepo, the target of prepareCopy) are point 6 of SRF-COPY-1 (SR-211, SR-212), which lands first: they are not built again. Point 9 (planTrash, SR-185) asks SRF-COPY-1's helper. If that helper does not count a caller who holds deploy or manage on the path as seeing the repository (Q-STOR-768), this package adds that one condition to it and builds no second helper.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-177** (holds as reported): The dedup key of a queued copy, move or trash restore names neither who asked nor how, and can collide

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: key is a hash of the whole request and the caller | One helper builds the key as kind plus SHA-256 over the canonical JSON of the job's arguments (ids, paths, version, every flag, the full id selection) and the job subject. Used by enqueueCopy, enqueueRestore and the queued delete. The readable target of the job stays in its own field. | The same request by the same caller still answers the running job; every other request gets its own job, which its caller can read. | Closes all variants (flags, cut selection, ':' ambiguity, foreign caller) with one rule. A new option of a request is in the key without anybody remembering it. It also keeps 4 KiB paths out of the btree unique indexes on dedup_key. | Two different jobs may work on overlapping paths at once. That is already possible today with neighbouring paths, and the jobs decide per item. |
  | B: refuse with 409 while a different job is active | insertJob compares the arguments of the active job and answers a conflict when they differ. | A caller sees an error instead of a wrong 202, and waits for a job they may not be able to read. | Never two jobs on the same target. | New refusal, needs a comparison in the shared queue, and one user's dry run still blocks another user's copy. |
  | C: no code, document it | A sentence on the storage page that a queued operation on the same paths is answered with the active job. | Unchanged: accepted operations may not run. | No work. | A 202 for something that never runs is a plain defect, and the fix is small. |

  **Chosen:** Package SRL-FILES-1, option A: one helper in internal/jobs builds the key as <kind>:<hex SHA-256> over the
  canonical JSON of the whole request (ids sorted, every flag, a version copy's target names) and the marshalled JobSubject.
  enqueueCopy, enqueueRestore and the queued delete (repo id, path, trash flag, subject) use it. TargetKey stays readable (the
  restore keeps the cut text there only).

  **Why:** A 202 for an operation that never runs with the caller's options is a plain defect, the rule is one helper, it
  refuses nothing, and a later request option is in the key without anybody remembering it. Two jobs on overlapping paths are
  possible today with neighbouring paths, and every batch is decided per item.

  **Checked in the code by the decider:** Read internal/files/copy.go:638-659 (enqueueCopy: key is
  kind:srcID:what:tgtID:TargetPath; DryRun, Overwrite, StopOnError, CopyProperties, a version copy's target package and version,
  and the subject are in the job's arguments only), internal/files/trash.go:567-600 (selectionKey cuts the sorted id list at 200
  characters; overwrite and subject missing), internal/items/delete.go:573-577 (items-delete:<repo>:<path>, without spec.Trash
  and the subject), internal/items/copy.go:1113, restore.go:43, delete.go:32 (all jobs.Exclusive),
  internal/jobs/queue.go:279-304 (insertJob returns the active job unchanged, Created false),
  internal/api/v1/jobs_api.go:241-257 (readableJob: 404 for a job the caller did not create unless settings:read),
  internal/authz/jobsubject.go (JobSubject holds principal, token or session id, endpoint). The pre-assessment is right on every
  point. Not checked by me: that repository.CheckPath admits ':' (taken from the report's own later note).

  **SR-185** (holds differently): A trash can restore or removal by entry id tells any signed-in caller the name of a repository it cannot see

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one visibility question for trash and copy target | A helper in internal/files asks a read decision and treats 'hidden' as 'not there'. TrashRepo and the copy's target answer the missing repository's 404. planTrash drops units in repositories the caller neither sees nor may act on, as unknown ids are dropped today; when nothing is left, the same 404 as for an unknown id. A caller who sees the repository keeps the 403 with its name. | A person with access notices nothing. Without access, hidden and missing look the same. | Makes Q-STOR-768 true ('a repository the caller cannot see is the 404 of a missing one') at all three places with one rule. | A mixed selection silently leaves out the units the caller cannot see, as it already does with unknown ids. |
  | B: drop the name from the 403 | The refusal names no repository. | A user with a partial right no longer learns which repository refused. | One line. | 403 against 404 still tells that the id exists; the name oracle stays; worse message for honest users. |
  | C: document | Name the gap on docs/security/file-transfer.md. | None. | Little is learned. | Hiding existence is a promise of the product, and the page would contradict the spec. |

  **Chosen:** Package SRL-FILES-1, option A made exact: a repository is not there for a caller when the read decision on it
  answers the 404 of a hidden one and the caller holds neither deploy nor manage on the path named (the listing's own rule,
  Q-STOR-768). TrashRepo and the copy's target then answer that 404. planTrash drops every unit that is refused and lies in such
  a repository, as an unknown id is dropped; when nothing is left it is the 404 of an empty plan. A caller who sees the
  repository keeps the 403 with its name. The restore job uses the same rule.

  **Why:** Hiding existence is a promise of the product (R-AUTHZ-016, Q-STOR-768 and the security page say it for the trash
  can). Dropping the name from the 403 would keep the 403-against-404 oracle.

  **Checked in the code by the decider:** Read internal/files/trash.go:63-73 (TrashRepo asks a write decision and goes on at a
  403), :296-363 (planTrash by ids with no repository filter; decideTrash and decideRemoval answer 403 with the repository's
  name; an unknown id is the 404 of the empty plan), internal/authz/decide.go:585-590 and :794-822 (a refused write of a
  signed-in caller is DenyVisible, also for a repository the index does not know, so the decision is the same 403 for a hidden
  and a missing repository), internal/files/copy.go:190-204 with files.go:321-346 (prepareCopy goes on at the 403 and then
  answers the lookup: 404 for a missing target, and for a hidden one a later answer that can even name its format, copyMode
  :251-258), internal/api/v1/mirror_api.go:315 (hiddenOr asks a read decision, the correct sibling). The pre-assessment's
  correction is right: TrashRepo, which the report takes as the model, hides nothing either, and the copy's target has the same
  mistake. I add: a rule that answers the whole request 404 when one unit is hidden would leave an oracle (a known own id mixed
  with a probe id), so the hidden units must be dropped as unknown ids are.


### SRL-GLOB-1: A file search refuses a path glob with more than 32 wildcards instead of running it against every file

- **Findings:** SR-181
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  - Rule: the expression a path glob compiles to has a bounded number of repetitions, enforced in compileGlob, the one place every caller passes.
  1. compileGlob counts the star wildcards as it emits them ('**/', '**' and '*' count one each) and refuses the glob above 32 with invalid_value on pathGlob, through the same refusal as its other faults. Decision: 32, because a glob a person writes has fewer than ten and the UI's own has one; '?' is not counted, it is one character class without repetition.
  2. '**/' compiles to the non-capturing group '(?:.*/)?'.
  3. Not built: collapsing of repeated '**/', a literal demanded in every segment (it would refuse '*/*/name*.jar') and handling of PostgreSQL's 'too complex' error, which 32 wildcards in 1024 bytes cannot reach.
  4. Once, not a test: the builder runs the worst accepted glob against PostgreSQL over the rows the search test has and writes the time into docs/security/search.md.
- **Where:** internal/api/v1/search_items_api.go (compileGlob and a constant beside searchGlobMax), api/openapi.yaml (the description of pathGlob).
- **Tests:** Unit, extending TestR_API_028_AGlobCompiles (internal/api/v1/search_items_api_test.go): 32 wildcards compile, 33 are refused with the field pathGlob, 40 '?' compile, '**/x' compiles to the non-capturing group. Microseconds, bytes. No integration case.
- **Gate:** Integration areas search, conventions.
- **Docs:** docs/spec/api-and-ui.md R-API-028 (the row of pathGlob: at most 1024 bytes and 32 wildcards), docs/security/search.md (the expression's bound and the measured number), docs/manual where the file search's glob is described.
- **Depends on / collides with, by its decider:** None. api/openapi.yaml is touched by several packages in separate places; the later landing rebases.
- **What a user or administrator notices:** A glob with more than 32 '*' answers 400 naming the bound.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-181** (holds differently): A file search glob may hold hundreds of wildcards, and its expression is matched against every file the caller reads

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: collapse runs and bound the wildcards | compileGlob folds repeated '**/' and '***' into one and refuses more than 32 wildcards with 'invalid_value' on pathGlob, as the other faults of a glob are refused. The group becomes non-capturing. | Nothing for a real search; an absurd glob gets a clear message instead of a timeout or a 500. | A few lines in one function that every caller passes. Realistic globs have fewer than ten wildcards. | One more documented number. |
  | B: demand a literal in every segment | Refuse globs whose segments hold only wildcards. | Useful searches such as '*/*/name*.jar' are refused. | Lets the index work more often. | Refuses what people type and changes Q-API-503. |
  | C: document | docs/security/search.md names the statement timeout and the rate class as the only bounds. | None. | Those bounds do hold. | A possible 500 from a user's input remains, and A is tiny. |

  **Chosen:** Package SRL-SEARCH-1: compileGlob refuses a glob with more than 32 star wildcards (each '**/', '**' or '*' counts
  one; '?' does not count, it is one character class) with invalid_value on pathGlob, as the glob's other faults are refused,
  and writes the group as non-capturing '(?:.*/)?'. No collapsing of runs and no handling of 2201B: with 32 wildcards in 1024
  bytes neither is needed.

  **Why:** The statement timeout already bounds the harm, so the smallest bound where the pattern is built is enough. A glob a
  person or the UI writes has fewer than ten wildcards.

  **Checked in the code by the decider:** Read internal/api/v1/search_items_api.go:235-275 (compileGlob: only bound 1024 bytes;
  '**/' becomes the capturing group '(.*/)?', '**' '.*', '*' '[^/]*') and :100-140 (a search without a selective filter is
  refused: a glob counts only with textfold.MinPart literal characters in its last segment or a literal first segment with a
  repository; a name, checksum or property also suffices, and then any glob rides along). So 'no index narrows the rows' is not
  literally true, as the pre-assessment says; the per-row cost of the expression is the open part. No handling of PostgreSQL's
  2201B exists (grep). The UI's own globs are '<folder>/**' (one wildcard). Not measured by anyone: the cost of a worst-case
  pattern.


### SRL-SCIM-1: The SCIM connector's token manages users and groups and reads nothing but public content, and the connector cannot be named in a permission policy

- **Findings:** SR-184
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  - Rule: outside the SCIM routes a token of the SCIM connector is a token of an account with nothing (Q-AUTH-660 a), whatever is granted to the account.
  1. Every token of the connector's account carries the empty scope (inherit false, no repository grant, no system item, admin false). It is set where a service account's token is created: CreateTechnicalTx and NewSecretTx take it from the account, as they take project and repository, and ApplyDeclaredSCIMTx writes it for the declared token. Decision: enforced at the shared create path and not only in the two SCIM functions, because the technical-token API creates further tokens on the account scim today and the SCIM routes accept every token of that principal.
  2. A create request that names a scope for the connector's account is refused with 422 invalid_scope and a sentence that the connector's tokens carry none. A rotation keeps the stored scope.
  3. A new migration adds the AI012 trigger of 00215's shape to authz_policy_entry and authz_project_policy_entry (insert and update of principal_id). The policy stores map AI012 to 409 managed_by_config with the reason, as the group and role paths do. Decision: trigger plus mapping, no lookup in the validation, so every writer is covered.
  4. ScimHoldsGrants also asks both policy entry tables and the account's technical tokens; EnsureSCIMConnectorTx's message names what to remove. Decision: an existing account scim with tokens of its own is not marked, because those tokens would pass the SCIM routes with their own scope.
  5. No rewrite of stored tokens (pre-alpha, no migration of data): a connector token issued before keeps its scope until it is issued or declared again. The security page says so.
  6. The empty scope does not touch the SCIM routes, which admit by principal (internal/scim/service.go:163).
- **Where:** internal/auth/token/scim.go, technical.go, service.go (the create path), internal/auth/principal/scim.go (EnsureSCIMConnectorTx), internal/meta/postgres/queries/scim.sql and the generated q package, a new migration (the next free number at landing), internal/authz/store.go (the two insert paths, the error mapping).
- **Tests:**
  - Integration in process, area identity, extending TestR_AUTH_039_SCIMProvisioning (test/integration/identity/scim_test.go): the issued token answers a SCIM request, gets the hidden 404 on a repository of visibility internal and reads a public one; a technical token with a scope on the account scim is 422; a global and a project policy entry that names the connector are 409 managed_by_config; an insert into each policy entry table is refused with AI012. Six requests and two statements, no payload, tens of milliseconds.
  - Integration in process, where EnsureSCIMConnectorTx is tested today: an account scim with a policy entry, and one with a technical token, stop the marking. Two cases, milliseconds.
  - Unit, internal/auth/token: the scope written for the declared token is the empty one. Microseconds.
- **Gate:** Integration areas identity, authz, postgres, conventions. One migration (expand).
- **Docs:** docs/security/scim-provisioning.md (the connector's paragraph: the empty scope, the three refused ways to grant, tokens issued before the change); docs/spec/identity-and-authentication.md R-AUTH-039 and the decision block Q-AUTH-660; docs/spec/authorization.md where it lists what refuses a principal in a policy entry; docs/developer page of identity (the create path's rule); docs/manual SCIM page if it describes the token's reach.
- **Depends on / collides with, by its decider:** No package of the queue changes these files. The migration takes the next free number at landing, so a package with a migration that lands first renumbers it. SRF-CIGRANT-1 and SRF-EXPLAIN-1 change internal/ci and internal/authz/explain_service.go, other files of the same areas.
- **What a user or administrator notices:** The connector's token reads only public content outside SCIM. Naming the connector in a policy answers 409 with the reason. An older connector token keeps its reach until it is issued again.
- **Lands after:** SRL-POLICYCOUNT-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. It lands after SRL-POLICYCOUNT-1: both change CreateIn and Update of internal/authz/store.go (the count before the insert there, the mapping of the trigger's refusal here). Its decider asks for a second look at the finding's severity: the connector's token reads every repository of the level internal today.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-184** (holds differently): The SCIM connector can be named in a permission policy, and no guard refuses it

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: connector tokens carry an empty scope, and policies refuse the connector | The issued and the declared SCIM token are created with inherit false and no grants, so no level 'internal', policy or later kind of grant reaches the token. In addition the AI012 trigger covers both policy entry tables, projectRule returns a field error that says why, and ScimHoldsGrants asks those tables too. | The token manages users and groups and reads only what is public. An administrator who names the connector in a policy gets a sentence instead of an entry with no effect. | The scope closes the whole class in one place, without a new kind of check in the decision. Makes the documentation true. | Needs a migration for the triggers. Tokens issued before keep their scope until they are replaced, which is acceptable in pre-alpha. |
  | B: only the triggers and the validation | The report's fix. | Policies refuse the connector; internal repositories stay readable. | Smallest change to the token code. | Leaves the larger hole open. |
  | C: refuse the connector on every route but SCIM | The authentication stage answers 403 for a connector token outside /scim. | As A, and the token cannot read public repositories either. | Strongest separation. | A special case on every request, needs the flag in the cached principal, and public content needs no protection. |
  | D: document | Correct Q-AUTH-660 and the page. | None. | No code. | Keeps a credential held by a third party that reads internal repositories for no purpose. |

  **Chosen:** Package SRL-SCIM-1, a variant of option A: (1) every token of the connector's account carries the empty scope
  (inherit false, no grant, no system item), set where a service account's token is created (CreateTechnicalTx, NewSecretTx) and
  in ApplyDeclaredSCIMTx; a request that names a scope for that account is refused with 422 invalid_scope. (2) AI012 triggers on
  authz_policy_entry and authz_project_policy_entry; the policy stores answer 409 managed_by_config. (3) quader migrate marks an
  existing account scim only when it holds no role, membership, policy entry or technical token.

  **Why:** Q-AUTH-660 (a) already decides that the token is 'an account with nothing' outside SCIM; the scope is the existing
  mechanism that makes it true for the level 'internal', policies and any later kind of grant at one place. The triggers keep a
  third way to grant from being silently accepted beside the two the schema refuses.

  **Checked in the code by the decider:** Read migration 00215 (AI012 triggers on group_membership and authz_role_binding only),
  queries/scim.sql:17-20 (ScimHoldsGrants asks those two tables), internal/auth/token/scim.go:91 and :146 (the declared token is
  stored with scope.Parse(nil), the issued one with a request without a scope: both scope.Default() = inherit),
  internal/authz/visibility.go:73-81 (a service account is an internal subject), decide.go:460-484 and :306-331 (a read by the
  level 'internal' is narrowed only by the token scope; inherit admits), internal/scim/service.go:154-173 (the SCIM routes admit
  any SAT of the connector's principal, not by scope), internal/api/v1/technical_tokens_api.go:370-400 with
  internal/auth/token/technical.go:97 (no guard: an administrator can create a further technical token with any scope on the
  account scim, and the SCIM routes accept it). The pre-assessment's wider reading is right: the connector's token reads every
  repository of visibility 'internal' today, against docs/security/scim-provisioning.md:50-54 and Q-AUTH-660. Its fix is
  incomplete in one point: it sets the scope only where the two SCIM tokens are created. All read, not run.


### SRL-PINS-1: The release image is built with toolchain images pinned by digest, and the Docker Compose setup runs the current Quader release by digest

- **Findings:** SR-179, SR-180
- **Size:** S (half a day)
- **Wave:** 4
- **What is built:**
  - Rule: every image the release build or the compose setup names is tag and digest, held in one place and moved by Renovate.
  1. tools/versions.env gets GO_BUILD_IMAGE (docker.io/library/golang:<go of go.mod>-alpine@sha256:…) and NODE_BUILD_IMAGE (docker.io/library/node:<web/.nvmrc>-alpine@sha256:…), index digests. The Containerfile's five FROM lines take them as build arguments; GO_VERSION and NODE_VERSION leave the Containerfile, the Makefile's six builds and build.yml's five.
  2. make versions-check fails when the tag of either image is not the version of go.mod or web/.nvmrc with '-alpine'.
  3. renovate.json: the golang image joins the group 'Go version' (node is in 'Node.js' already); the description of the switched-off dockerfile manager is corrected. Decision: the pull request of a new Go version is red until the image of that version exists, as the Node.js group already behaves.
  4. deploy/compose/compose.yaml: the default becomes ${QUADER_VERSION:-<newest release>@sha256:<index digest>}. The custom manager captures tag and digest; that update is committed as 'chore' (a rule for this one dependency), because the file ships in no image or chart and a 'fix' would start a release whose only content is its own version.
  5. The builder finds why Renovate left the default at 0.216.1 since 2026-12-04 and removes the cause; the report names it.
  6. deploy/compose/README.md: the default's row, and the upgrade step says QUADER_VERSION may be '<version>@sha256:<digest>' and where the digest of a release is read.
  7. The gap of SR-178 (document) is written with this package's documentation.
  8. The builder checks once with 'docker compose config' that the default with '@sha256:' resolves, and builds the image once locally; neither is a test.
- **Where:** tools/versions.env, Containerfile, Makefile (the six image builds and versions-check), .github/workflows/build.yml (the build arguments of the five image builds and the step pins), renovate.json, deploy/compose/compose.yaml, deploy/compose/README.md, test/chart/compose_test.go, internal/tools/ciworkflows (one new test).
- **Tests:**
  - Unit, internal/tools/ciworkflows: every FROM of the Containerfile names an earlier stage or an argument whose value in tools/versions.env holds '@sha256:'; the docs search image built in the same pipeline is the one named exception. Reads two files, milliseconds.
  - Unit, test/chart/compose_test.go: the existing assertion of TestTheComposeSetupPinsEachImageOnce requires version and digest in Quader's default. Reads one file, milliseconds.
  - Unit, reading renovate.json: the compose manager's expression captures a digest. Milliseconds.
- **Gate:** No integration area. make versions-check, make chart-test, go test ./internal/tools/ciworkflows, one image build.
- **Docs:** docs/developer/releasing.md (the build arguments, the Renovate section, the table of what the jobs fetch); docs/security/data-and-secret-flow.md (H-578 names the two build images among the automerged digests; the new gap for SR-178 beside H-325); deploy/compose/README.md; docs/manual where the compose installation and its upgrade are described.
- **Depends on / collides with, by its decider:** No package of the queue. SRL-RELEASE-1 changes other jobs of .github/workflows/build.yml, other tests of internal/tools/ciworkflows and the same sections of docs/developer/releasing.md: the two are not built side by side.
- **What a user or administrator notices:** A fresh compose installation runs the current release by digest. Nothing else.
- **Shares files with** (not built side by side): SRL-RELEASEJOBS-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-179** (holds as reported): The compose file runs Quader's own image by a movable tag

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: digest in the default value | ${QUADER_VERSION:-<newest>@sha256:<index digest>}. Renovate's custom manager also captures the digest; the chart test requires it. The README says that an override may carry @sha256 too. | A fresh compose installation runs exactly the named image. Overriding with a bare version works as before. | One line, same rule as the other images, no release machinery. Brings the stale default up to date at the same time. | The default is long and an operator who overrides with a tag only has no digest. |
  | B: the release job writes version and digest | After each release a job commits the new default to the repository. | The file is current after every release. | Never stale. | Another job with write rights and a commit per release, for a file few people use. |
  | C: document | The compose README says the tag can move and shows how to pin a digest. | None by default. | No code. | The unsafe form stays the default although the safe one costs one line. |

  **Chosen:** Package SRL-PINS-1, option A: the default becomes ${QUADER_VERSION:-<newest release>@sha256:<index digest>};
  Renovate's custom manager captures and moves tag and digest together; that update is committed as 'chore' so it starts no
  release of its own; the chart test requires the digest; the README says an override may carry @sha256 too. The builder finds
  out why the default stood still at 0.216.1 and removes the cause.

  **Why:** One line and one regular expression put Quader's own image under the rule every other image of the file follows, and
  bring a default 180 releases old up to date. A release job that commits the file would be new machinery for a path few use.

  **Checked in the code by the decider:** Read deploy/compose/compose.yaml:15-16
  (docker.io/guidedtraffic/quader:${QUADER_VERSION:-0.216.1}; every other image of the file is tag@sha256),
  test/chart/compose_test.go:80 (the test demands the tag-only form), the custom manager of renovate.json for QUADER_VERSION
  (captures the version only), deploy/compose/README.md:44 and :132, build.yml (a release's image digest goes into the charts
  only). git: the default was never moved since the file came on 2026-12-04; the newest tag is v0.396.0. The pre-assessment is
  right, including its correction that no release step writes the version. Not checked: why Renovate has not moved the default,
  and that compose accepts '@sha256:' inside a default value (not run).

  **SR-180** (holds as reported): The build stages of the release image are referenced by tag without a digest

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: build images as tag and digest in versions.env | GO_BUILD_IMAGE and NODE_BUILD_IMAGE in tools/versions.env, passed as build arguments by Makefile and build.yml. make versions-check compares their tags with go.mod and .nvmrc. Renovate moves them in the groups 'Go version' and 'Node.js'. | Nothing for users. Every change of a build image is a commit and stands in the provenance. | Same rule as the runtime base, on machinery that exists. A build of one commit always uses the same toolchain image. | The image can appear some hours after the Go release, so that pull request is red until both exist. Renovate merges digest moves by itself (H-578), so this gives a record and repeatability, not a review. |
  | B: document under H-578 | Add the build stages to the list of H-578. | None. | No work; automerge limits the gain of A. | The release image keeps an input that can change without any commit. |

  **Chosen:** Package SRL-PINS-1, option A: GO_BUILD_IMAGE and NODE_BUILD_IMAGE as tag@digest in tools/versions.env, passed as
  build arguments by the Makefile and build.yml in place of GO_VERSION and NODE_VERSION; make versions-check holds their tags to
  go.mod and web/.nvmrc; Renovate moves them in the groups 'Go version' and 'Node.js'.

  **Why:** These are the only inputs of the release image that can change without a commit. Two pins on managers and checks that
  exist make the build of one commit use one toolchain image; H-578 then describes what automerge leaves.

  **Checked in the code by the decider:** Read Containerfile:49-57, :74, :101, :154, :171 (node:${NODE_VERSION}-alpine and four
  times golang:${GO_VERSION}-alpine, no digest; every other FROM is a stage, RUNTIME_BASE_IMAGE or the docs search image built
  in the same pipeline), Makefile:17-18 and :316-385 (six builds pass the two versions from go.mod and web/.nvmrc),
  build.yml:142-143 and four more places, tools/versions.env:100 and :257 (RUNTIME_BASE_IMAGE and E2E_CLIENTS_NODE_IMAGE as
  tag@digest), renovate.json (the *_IMAGE manager handles tag plus digest; the dockerfile manager is off; the group Node.js
  already holds docker.io/library/node). The pre-assessment is right.


### SRL-RELEASEJOBS-1: The jobs that publish a release build and publish nothing a test job wrote without checking it

- **Findings:** SR-183, SR-187
- **Size:** S (half a day)
- **Wave:** 4
- **What is built:**
  - Rule: a job that publishes takes no file from a cache or an artifact a test job can write, unless it checks the file against a pin of the repository.
  1. build.yml, job terraform-provider: the step ./.github/actions/go-modules is replaced by a run of .github/scripts/go-mod-download.sh with GOMODCACHE set to an empty directory under the job's temporary directory. Decision: a fresh download and not 'go mod verify' after a restore, because it removes the trust instead of adding a step each new release job must remember; the fresh directory also covers a runner that kept a module cache. About half a minute per release; the script already bounds and retries.
  2. internal/tools/ciworkflows/caches_test.go: an entry for build.yml/terraform-provider in goModulesExempt with this reason, and a new test: no job that holds contents: write, id-token: write or pages: write, and not release.yml/semantic-release (which holds the App's token), uses ./.github/actions/go-modules. vuln-perf (issues: write, publishes nothing) is not such a job.
  3. tools/publish-coverage-record.sh: fetch writes each expected file with 'unzip -p <archive> <name> > <file>' (implemented.txt, checklist.md, README.md; coverage.json) and unpacks nothing. A link entry becomes the text of its target path; a missing name fails the fetch and the record is not published, as an unreadable one today.
  4. tools/fetch-e2e-reports.sh stays: its job holds no write right.
- **Where:** .github/workflows/build.yml (job terraform-provider), internal/tools/ciworkflows/caches_test.go, tools/publish-coverage-record.sh, internal/tools/ciworkflows/coveragerecord_test.go.
- **Tests:**
  - Unit over the parsed workflows, internal/tools/ciworkflows: the new rule of point 2 and the exemption naming a real job. Milliseconds, no data.
  - Unit with the script's existing fixture (coveragerecord_test.go builds zips and a local remote): an artifact whose implemented.txt is a symbolic link to a file holding a marker; the marker is not on the branch afterwards. About 0.2 s, bytes.
- **Gate:** No integration area. go test ./internal/tools/ciworkflows, make shellcheck, make actionlint.
- **Docs:** docs/developer/releasing.md (the table of the caches: the provider's job downloads its modules itself; the record's publish reads the named files only); docs/security/data-and-secret-flow.md (the narrowing H-80 relies on: what a release job takes from a test job).
- **Depends on / collides with, by its decider:** No package of the queue. Not side by side with SRL-PINS-1 (.github/workflows/build.yml, internal/tools/ciworkflows, docs/developer/releasing.md).
- **What a user or administrator notices:** None. The release of the Terraform provider takes about half a minute longer.
- **Shares files with** (not built side by side): SRL-PINS-1
- **Name:** the deciders' results and files call it `SRL-RELEASE-1`.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-183** (holds as reported): The release build of the Terraform provider compiles from a module cache restored without verification

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the release job downloads its modules fresh | The job runs .github/scripts/go-mod-download.sh without the restored cache, so Go checks every module against go.sum. An entry with the reason in goModulesExempt, and a test: no job with contents: write or id-token: write that publishes restores a shared cache. | Nothing for users; the release job takes about half a minute longer. | The release trusts go.sum and nothing a test job wrote. One rule for every later release job. | Half a minute per release and a dependency on the module proxy at that moment; the script already retries. |
  | B: go mod verify after the restore | One added step before the build. | None. | Keeps the cache; seconds of hashing. | Still starts from files a test job wrote and has to be remembered in each new job. |
  | C: document under H-80 | Name the provider's build in the gap. | None. | The precondition is already a known gap. | It lifts that gap from a test runner to a signed release, and A removes one step. |

  **Chosen:** Package SRL-RELEASE-1, option A: the job builds from a module cache it created itself (an empty GOMODCACHE under
  the job's temporary directory), filled by .github/scripts/go-mod-download.sh from the proxy against go.sum; it no longer uses
  the shared cache. A test keeps it so for every job that publishes.

  **Why:** It removes a trust instead of adding a check that each new release job must remember, for about half a minute per
  release. The fresh GOMODCACHE also covers a runner that kept a module cache on disk.

  **Checked in the code by the decider:** Read .github/workflows/build.yml:770-808 (terraform-provider: contents: write,
  id-token: write, uses ./.github/actions/go-modules, then hack/release/terraform-provider.sh),
  .github/actions/go-modules/action.yml (restore of GOMODCACHE/cache/download keyed by go.sum, saved by whichever job misses
  first), go-mod-download.sh, internal/tools/ciworkflows/caches_test.go:18-78. Parsed every workflow: of the jobs with a write
  permission only terraform-provider and performance.yml/vuln-perf (issues: write) use the module cache; install-buildx checks
  its cached archive against a digest. Go 1.27.5 source, cmd/go/internal/modfetch/fetch.go: the stored ziphash is what is
  compared (read in part, not run). No 'go mod verify' in the repository. The pre-assessment is right.

  **SR-187** (holds as reported): The release job publishes files of a downloaded artifact without refusing symbolic links

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: read the named files without unpacking | fetch() writes each of the four expected files with 'unzip -p <archive> <name> > file'. Nothing else in the archive reaches the disk. | None. | A symlink becomes its own target text, and paths or extra files in the archive do not matter. Fewer lines than a check. | None that I see; the script knows its file names already. |
  | B: refuse what is not a regular file | '[ -f ] && [ ! -L ]' before each hash-object. | None. | Also small. | The archive still writes into the runner's directory; each new file needs the check again. |
  | C: document | Name it under H-80. | None. | The precondition is known. | It leads from a test job to the release token, and A is a few lines. |

  **Chosen:** Package SRL-RELEASE-1, option A: fetch writes each expected file with 'unzip -p <archive> <name> > <file>' (the
  three record files, coverage.json); nothing of the archive is unpacked to disk. A missing name fails the fetch as an
  unreadable record does today.

  **Why:** It removes the way in instead of checking for one shape of it, in fewer lines than a check, and extra entries or
  paths of the archive stop mattering.

  **Checked in the code by the decider:** Read tools/publish-coverage-record.sh:99-110 (fetch unpacks the whole artifact with
  'unzip -q -o'; the three record files are checked with '[ -s ]' only, the badge with jq) and :160-169 (git hash-object -w on
  the unpacked path, which follows a link), and the job semantic-release of release.yml (App token created and checkout before
  the step; contents: read, the write is the App's). The pre-assessment is right. Not run: that unzip restores a link entry (its
  known behaviour) and that an artifact with one can be uploaded.


## Not fixed by a change of its own

### SR-178: document

The Helm push plugin and four dev charts are downloaded without a digest held in the repository (holds as reported).

**Chosen:** No code. A new gap H-<n> under 'What this does not cover' of docs/security/data-and-secret-flow.md, beside H-325 and
H-578: 'The Helm push plugin (HELM_PUSH_VERSION) is checked only against the checksums file of its own release, and the charts
of cert-manager, the internal secrets operator, the Valkey operator and kube-prometheus-stack of the dev profile are pulled by
version (chart_tgz of deploy/dev/lib.sh) with no digest in tools/versions.env. Whoever replaces one of these files under an
unchanged version runs code in the kind cluster of a developer or of a test job, or as the plugin on that machine; those jobs
hold the read-only Docker Hub token and no release secret, and nothing of it ships. What would close it: a SHA-256 per chart and
per platform of the plugin, checked on every use as chart_release_tgz does.' The identifier is reserved by the orchestrator;
SRL-PINS-1 writes the gap with its own documentation.

**Why:** The reach is a test job or a developer's kind cluster, two of the four charts are the organisation's own, a digest
filled at a version bump only catches a file replaced later, and the third-party actions of the same jobs run by movable tag
(H-325) with a wider reach. With SR-183 and SR-187 fixed a test job no longer reaches a release job. Five new kinds of pin and a
filler for chart archives cost more than this removes.

**Checked in the code by the decider:** Read deploy/dev/lib.sh:122-145 (chart_tgz: helm pull by version, a cached file reused
unchecked) against chart_release_tgz (:157, digest checked on every use), deploy/dev/up.sh:223, 242, 253, 395 (the four callers:
cert-manager, internal-secrets-operator, valkey-operator, kube-prometheus-stack), tools/versions.env:47-50 (the comment says the
plugin is deliberately checked against its release's checksums file so Renovate moves the pin alone),
hack/pins/fill-checksums.mjs (68 lines; reads a publisher's checksum file for Maven, Gradle and sbt only). The pre-assessment's
facts are right. Where I differ: its option A is not small. The charts have no publisher checksum file, so the filler would have
to learn chart archives, plus four plugin digests and post-upgrade tasks for four Renovate groups; and the existing chart
digests (HAProxy, Envoy) are edited by hand.

### SR-186: ask-owner

Go module updates are merged and released on green CI without review or a waiting time (holds as reported).

**Chosen:** Nothing is built before the answer. On (a): renovate.json gets minimumReleaseAge '7 days' on the automerging rules
for gomod and github-actions (Syft and Grype stay reviewed by hand, container digests carry no date and stay out), a unit test
in internal/tools/ciworkflows holds it, and releasing.md, ADR-130 and the section beside H-578 say so; size S, with SRL-PINS-1
if that has not landed. On (c): a gap H-<n> beside H-578 in docs/security/data-and-secret-flow.md naming compiled-in Go modules
merged and released without a person or a waiting time.

**Why:** The automerge policy is the owner's organisation standard (ADR-130), and the note of 2026-12-02 at H-578 keeps changes
to it as his. The control is cheap and standard, so it is worth his one answer.

**The question for the owner:** Renovate merges an update of a Go module or a GitHub Action as soon as CI is green, and each
merge goes out as a patch release, with no person looking. If somebody takes over one of these projects and publishes a bad
version shortly before the weekly run, it is built into a release. Such versions are usually found and withdrawn within days.
Should an update wait before it merges by itself? (a) Wait 7 days for Go modules and GitHub Actions; automerge stays as it is. A
hijacked version that is noticed within a week never reaches a release. An ordinary dependency fix arrives up to a week later;
updates Renovate raises for a known vulnerability are not held (the builder confirms this in Renovate's documentation first).
(b) Wait 3 days: half the delay, and it covers fewer of these cases. (c) Keep it as it is; the gap is written down beside H-578.
For a person using Quader nothing changes except when a dependency's fix arrives. Recommended: (a), because it is one line per
rule, needs no manual work, and leaves your automerge standard otherwise untouched.

**Checked in the code by the decider:** Parsed renovate.json: no minimumReleaseAge anywhere; the rule 'Go modules: automerge
minor and patch updates after CI passes' (require and indirect; minor, patch, digest), platformAutomerge true, and the rule that
commits these updates as 'fix', which Semantic Release turns into a patch release; the same for the Go version, GitHub Actions
(majors included) and most pins; schedule Mondays. Read ADR-130 (owner constraint: the organisation's CI and release standard,
with Renovate) and H-578 with its note of 2026-12-02 ('Whether to do that is the owner's policy; the automerge policy is
unchanged'). The pre-assessment's facts are right. I differ on who decides: a waiting time changes how the owner's standard
behaves, and the earlier note leaves that policy to him, so telling him afterwards is not enough. From knowledge, not checked:
Renovate does not hold its vulnerability updates by the waiting time.

### SR-188: ride

A job's end and the upstream downloads list go to jsonb with U+0000 kept, and a refused write is repeated (holds differently).

**Chosen:** With SRF-TEXT-2 (queued, #49, after SRF-TEXT-1), as a seventh point: settle's error body, Run.SetResult,
Run.SaveCheckpoint (internal/jobs/worker.go, run.go) and fills.Store.Publish (internal/fills/store_pg.go) pass their JSON
through storedtext.JSON before the statement. One unit case per writer (a text with U+0000 is stored cleaned; bytes,
microseconds); the gate gains the areas coordination and proxy. No second write path that stores row by row.

**Why:** Four calls of the helper SRF-TEXT-1 builds for exactly this shape; a package and a gate of its own would cost more than
the finding is worth, and whoever adds a producer later need not know the rule.

**Checked in the code by the decider:** Read internal/jobs/worker.go:646-720 (settle marshals the error text into jsonb, retries
a failed write four times and then leaves the lease to expire, so the job runs again), internal/jobs/run.go:110-117 (SetResult
marshals uncleaned), internal/proxy/attemptlog.go:189-203 (Content-Type cut to 100 bytes, not cleaned), and Go 1.27.5
net/textproto/reader.go:568-572 (a header value with a byte validHeaderValueByte refuses fails the read) and net/http's HTTP/2
path (ValidHeaderFieldValue). The pre-assessment is right that the producer the report leaves open does not exist for a header.
Not enumerated by anyone: the error texts of every job handler, which can wrap text of a package or a foreign system, so the
hazard for a job's end stays open. internal/storedtext does not exist in the checkout yet (SRF-TEXT-1 is in work).

## Notes

The decider: Everything is from reading the checkout at 49a4e7d59a and the Go 1.27.5 source on this machine. Nothing was built,
run or measured. From knowledge only, for the builders to confirm: unzip restores a link entry; Renovate does not hold
vulnerability updates by minimumReleaseAge; compose accepts '@sha256:' inside a default value; PostgreSQL's cost for a glob with
many wildcards. Result: 8 fix in five packages (SRL-FILES-1 M, SRL-SCIM-1 M, SRL-SEARCH-1 S, SRL-PINS-1 S, SRL-RELEASE-1 S), 1
ride (SR-188 with SRF-TEXT-2), 1 document (SR-178), 1 for the owner (SR-186). Where I left the pre-assessment: - SR-178:
document instead of its option A. Its facts hold; the cost of A is larger than it says and the risk it removes is small beside
H-325. - SR-184: its scope fix only covered the two SCIM functions. The technical-token API creates further tokens on the
account scim, and the SCIM routes accept every token of that principal, so the scope is enforced at the shared create path and
the marking refuses an account that already has tokens. - SR-185: the hidden units are dropped only when refused, and 'sees'
includes deploy or manage on the path, so a caller the listing already shows the entry keeps the 403. - SR-186: ask-owner
instead of fix-and-tell, because the note of 2026-12-02 at H-578 leaves the automerge policy to him. For the report: - SR-184
deserves a second look at its severity: by this reading the connector's token, which is stored at the identity provider, reads
every repository of visibility 'internal' today, with no policy at all. - SR-185: TrashRepo, which the report takes as the
model, does not hide a repository either; the copy's target has the same mistake and can name a hidden repository's format. -
SR-188: Go refuses a NUL in a header value (net/textproto and the HTTP/2 path), so the producer the report leaves open does not
exist; the error texts of the job handlers stay unenumerated. - SR-179: no release step writes the version; a Renovate manager
should move it and has not since 2026-12-04. Identifiers: SR-178's gap needs one H-<n>, and SR-186 one more on answer (c); the
reserved ones end at H-4809. Seen on the way, not part of these findings: the compose default 0.216.1 is 180 releases old
although rules.md says deploy/compose is kept current (SRL-PINS-1 takes it); ADR-130 says Renovate 'runs every day' while its
set is scheduled for Mondays. The pre-assessment's remark that docs/security/data-and-secret-flow.md overstates where
DOCKERHUB_PAT reaches was not checked by me.

The first reader: Everything here is from reading the code. I ran, built and measured nothing. From knowledge only, for the
builder to confirm: unzip restoring symlinks, Renovate not delaying vulnerability updates, compose accepting a digest inside a
default value, and PostgreSQL's cost for a glob with many wildcards. Three corrections to the report matter for the decision: 1.
SR-185: the check the report takes as the model (TrashRepo) does not hide a repository either, and the copy's target has the
same mistake. 2. SR-184: by my reading the SCIM connector's token reads every internal repository today, without any policy.
This is the most relevant finding of the group; the severity may deserve a second look. 3. SR-188: Go's HTTP code refuses the
character in a header, so the named open producer does not exist. Seen on the way, not part of these findings: - The compose
default is 0.216.1 while the newest tag is v0.396.0, although rules.md says deploy/compose is kept current; Renovate apparently
does not move it. - docs/security/data-and-secret-flow.md overstates where DOCKERHUB_PAT reaches. No finding of this group needs
a decision of the product owner. SR-186 touches his standard ADR-130 without changing the automerge, so he should be told.
