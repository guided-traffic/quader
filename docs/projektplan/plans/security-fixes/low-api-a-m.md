# Security fixes · Low findings · group `api-a-m`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-CLEANUP-1 | SRL-CLEANVIEW-1 |
| SRL-ANSIBLE-1 | SRL-ANSSIG-1 |
| SRL-FILTER-1 | SRL-REPOFILTER-1 |
| SRL-LIMITS-1 | SRL-LIMITRULES-1 |
| SRL-CLAIMS-1 | SRL-CLAIMOWNERS-1 |
| SRL-READS-1 | SRL-SLOWREADS-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-080 | The cleanup run report (CSV) is written without formula protection | holds as reported | fix | SRL-CLEANVIEW-1 |
| SR-081 | Posting or removing an Ansible version's signature skips the package ownership rule | holds as reported | fix | SRL-ANSSIG-1 |
| SR-082 | One Ansible import task of a virtual repository's deployment target is read without a read decision on the target | holds differently | document | documented, no code |
| SR-083 | The repository filter of the malware finds tells an existing hidden repository from a missing one | holds as reported | fix | SRL-REPOFILTER-1 |
| SR-084 | The latest-version lookup of a generic repository lists every version folder without a bound | holds as reported | fix | SRL-SLOWREADS-1 |
| SR-085 | A limit rule's `who` resolves technical tokens and CI projects of other projects for a project Owner | holds as reported | fix | SRL-LIMITRULES-1 |
| SR-086 | The claims of a repository name a reservation's owners and who added them to every reader | holds as reported | fix | SRL-CLAIMOWNERS-1 |
| SR-087 | A project Owner creates limit rules without a bound on their number, and every limits call loads all of them | holds differently | fix | SRL-LIMITRULES-1 |
| SR-088 | The rule list of a repository shows an instance-wide cleanup rule whole, with its selectors and totals | holds as reported | fix | SRL-CLEANVIEW-1 |
| SR-089 | The index state wait takes a change number the unit never reaches, so any reader holds a request and polls | holds as reported | fix | SRL-SLOWREADS-1 |

## Packages

### SRL-CLAIMOWNERS-1: For whom a name prefix is reserved, and who set it, is shown only to those who manage the repository or read its configuration.

- **Findings:** SR-086
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. Rule: a reservation's owners (owner, display, addedAt, addedBy) are part of the repository's configuration. GET …/claims answers them to a caller who holds manage on the repository or reads its configuration (repositories:read-config, repositories:write-config, or Owner of its project, readsConfig); every other reader gets the claim with reservation {"owners": null}. Pattern, source, scope and createdAt stay for every reader.
  2. null means 'not shown to you'. An empty list keeps its meaning (closed, the last owner was deleted), so it is never used for withholding.
  3. The decision is asked once per request, as a question without an audit event of a refusal. A decision that fails withholds.
  4. The ETag of the reduced form carries the view (ETag(version, "reader")), so a caller whose rights change gets no 304 on the other form; the full form keeps "<claims_version>", which the PUT takes.
  5. Invariant: every caller who can pass PUT …/claims gets the owners. The web model (names-model.ts) reads owners null as withheld and builds no write from such a row, so a reduced answer can never be saved back as a closed reservation.
  6. The PUT's answer and the namespace page are unchanged. A package's own owners stay visible to its readers (R-AUTHZ-019).
  - Decision: the configuration's consumer view (option A), not 'addedBy only': the namespace page already limits the same reservation to configuration readers.
- **Where:** internal/api/v1/claims_api.go (GetRepositoryClaims, toClaimsRep, reservationRep); api/openapi.yaml (ClaimReservation.owners nullable, the description of getRepositoryClaims) with the generated Go and TypeScript types; web/src/app/api/claims-api.ts and web/src/app/features/repositories/names-model.ts (null is withheld)
- **Tests:**
  - Unit, internal/api/v1: toClaimsRep of a set with one reservation: the reduced form has owners null and no owner name anywhere in its JSON, the full form holds owner, display and addedBy; a reservation with no owners stays [] in both. In memory, milliseconds.
  - Unit, web: names-model reads owners null as withheld and produces no write body for it. Milliseconds.
  - Integration, area repository, one sub-case in TestClaimsAPI: a plain reader of the repository reads the claims with owners null and the ETag of the reader's view; its manager and a holder of repositories:read-config read the owners. One claim, no payload, under a second. CI gain: about 1 s in the shard of repository.
- **Gate:** Integration areas repository, authz, conventions; the web unit tests. No render: the section Names is shown only to callers who still get the owners.
- **Docs:** docs/spec/repositories-and-proxy.md R-REPO-023 (the API table row of the GET and the acceptance sentence 'lists its owner') with a decision entry; docs/security/repository-model.md (who sees a reservation's owners); docs/manual/administer/repositories.md where it describes reserved names; api/openapi.yaml.
- **Depends on / collides with, by its decider:** None in the existing plan (SRF-CLAIM-1 concerns what a claim hides in the vulnerability views, other code, and waits for the owner). Same class as SR-141, SR-224, SR-225, SR-226 and SR-313 of other groups: their packages should use the same pair 'manages or reads the configuration' where the data is configuration.
- **What a user or administrator notices:** A plain or anonymous reader who calls the claims API sees that a prefix is reserved but not for whom; the screens are unchanged for everyone who can open the section Names.
- **Shares files with** (not built side by side): SRL-OWNERORACLE-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. Its audience stands under the rule settled for the class (one rule per kind of data): a reservation with its owners and addedBy is configuration of the repository and goes to who manages it or reads its configuration; null means 'not shown to you'. SRL-AUTOCLAIM-1 lands after it on the same answer.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-086** (holds as reported): The claims of a repository name a reservation's owners and who added them to every reader

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the owners go to whoever manages or reads the configuration | GetRepositoryClaims decides once whether the caller holds manage on the repository or readsConfig (repositories:read-config or the project's Owner), the pair failureReader uses for upstream addresses. For any other reader a reservation is answered with owners null. An empty list must not be used, since it means 'closed, the last owner was deleted'. The ETag takes the variant 'reader'. | Managers, project Owners and administrators see no difference, the screen Names included. A plain or anonymous reader sees the pattern and that it is reserved, not for whom. | It is the rule the namespace page has for the same data; one decision, one nullable member. | A developer refused with name_reserved cannot look up through this answer whom to ask; it has to ask a manager. |
  | B: leave out addedBy only | The owners stay for every reader, who added them goes to managers. | Readers still see whom a prefix is reserved for. | Matches the package's owners, which every reader sees. | The account names, the larger half of the finding, still go to anonymous callers, and the namespace page would stay stricter than the claims themselves. |

  **Chosen:** Option A, in package SRL-CLAIMS-1: the claims are configuration, so a reservation's owners follow the
  configuration's consumer view. They go to a caller who holds manage on the repository or reads its configuration
  (repositories:read-config, write-config or the project's Owner); every other reader gets the reservation with owners null.
  Whoever can pass the PUT always gets the owners, and the web model never turns null into a closed reservation.

  **Why:** The same reservation is already limited to configuration readers on the namespace page, and the pair 'manages or
  reads the configuration' is the owner's rule for an upstream's address (Q-CUR-325). A reservation without a published name
  shows its owners nowhere else.

  **Checked in the code by the decider:** Read claims_api.go GetRepositoryClaims and reservationRep (owner, display, addedAt,
  addedBy for every caller), the declaration (action read) and namespace_api.go (the same reservationRep goes only to a reader
  of the configuration, Q-UI-1292). The only screen that reads the claims is the section Names (repository-names.ts). One thing
  the pre-assessment does not weigh: a package's own owners, with addedBy, go to every reader by design (R-AUTHZ-019,
  authz/ownership.go Owners; SR-313 calls it a decision), so the same people are visible wherever a name under the reservation
  was published. And one hazard it misses: names-model.ts reads a reservation without owners as 'closed' and writes it back as
  [], so a withheld list must never reach a caller who can write.


### SRL-REPOFILTER-1: Filtering the malware finds or the signature lists by a repository no longer tells a hidden repository from one that does not exist

- **Findings:** SR-083, SR-091
- **Size:** S (half a day)
- **Wave:** 1
- **What is built (the part `api-a-m/SRL-FILTER-1`):**
  1. Rule: a list that every signed-in caller may ask and that narrows its rows to what the caller reads answers a repository filter the same way for a name no repository has and for a repository the caller cannot read: 200 with no items.
  2. One helper in internal/api/v1 reads the filter: a name that is not <project>/<key> stays the refused parameter of today; a name no repository has gives the id -1, which matches no row (0 means 'no filter' in the statements); any other error of the reader passes on.
  3. The helper replaces the four identical blocks: malwareFindsQuery (SR-083) and, as the same code, signatureFindingsQuery, refusalsQuery and releasesQuery (SR-091 of group n to z).
  4. Decision: the empty page, not 'refuse a hidden name like a missing one'. It is what the vulnerability list does (findingRepos), and both cases then run the same code.
- **Where (the part `api-a-m/SRL-FILTER-1`):** internal/api/v1/malware_api.go (malwareFindsQuery); internal/api/v1/signatures_findings.go (signatureFindingsQuery); internal/api/v1/signatures_gate_lists.go (refusalsQuery); internal/api/v1/signatures_gate_releases.go (releasesQuery); the description of the repository parameter of the four operations in api/openapi.yaml
- **Tests (the part `api-a-m/SRL-FILTER-1`):**
  - Unit, internal/api/v1: a table over the helper with a fake repository reader: malformed name refused, missing name gives -1 without an error, existing name gives its id, a reader's failure passes on. Milliseconds.
  - Integration, area malware, one sub-case: a signed-in caller without read on p/hidden asks the finds with repository=p/hidden and with repository=p/missing; status and body are equal. No payload, under a second.
  - Integration, area signatures, one sub-case that loops over the three lists with the same two names and compares status and body. No payload, under a second. CI gain: about 2 s in two shards.
- **Gate (the part `api-a-m/SRL-FILTER-1`):** Integration areas malware, signatures, conventions.
- **Docs (the part `api-a-m/SRL-FILTER-1`):** One sentence at R-MAL-022 (docs/spec, malware) and at the requirements of the three signature lists (docs/spec/signatures.md): an unknown or unreadable repository in the filter is an empty list; the parameter's description in api/openapi.yaml; docs/manual/reference/api.md if it names the refusal.
- **Depends on / collides with, by its decider (the part `api-a-m/SRL-FILTER-1`):** None in the existing plan (SRF-COPY-1 closes the same rule for the trash and copy targets in other files). It also closes SR-091; if group n to z cut a package for SR-091, the two are one package.
- **What a user or administrator notices (the part `api-a-m/SRL-FILTER-1`):** A filter with a repository name that does not exist answers an empty list instead of a refused parameter; only a hand-written API call sees it.
- **What is built (the part `api-n-z/SRL-SIGLIST-1`):**
  1. Rule: in the lists of signature findings, refused downloads and releases, a repository filter that names no repository answers exactly like one that names a repository the caller does not read: 200, no items, no cursor.
  2. One helper in internal/api/v1, repositoryFilter(ctx, repos, name) (int64, error): a name that does not parse stays 422 on repository; a missing snapshot stays 503 where it is checked today; a NotFound returns an ID no repository has (-1). signatureFindingsQuery, refusalsQuery and releasesQuery call it and lose their own copies. Decision: the query still runs, with that ID, so the unknown and the hidden case execute the same statements; no early return.
  3. The builder checks for each of the three statements that 0 means no filter and a negative value filters (the refusals statement does, queries/signature_releases.sql:99) and that the fakes of signatures_fakes_test.go behave the same.
  4. The descriptions of the three repository parameters in api/openapi.yaml say: a name no repository has, or one the caller does not read, matches nothing.
- **Where (the part `api-n-z/SRL-SIGLIST-1`):** internal/api/v1/signatures_findings.go (signatureFindingsQuery), signatures_gate_lists.go (refusalsQuery), signatures_gate_releases.go (releasesQuery), a small file for the helper; api/openapi.yaml with its embedded copy and docs/developer/api-operations.md if the generator rewrites it
- **Tests (the part `api-n-z/SRL-SIGLIST-1`):** Unit, internal/api/v1, one table over the three lists with the fakes of signatures_fakes_test.go: a caller without read asks with a missing name and with the name of an existing repository it does not read; status and body are equal (200, items empty, nextCursor null); a name that does not parse is still 422. Bytes, a few milliseconds. No integration test, no client.
- **Gate (the part `api-n-z/SRL-SIGLIST-1`):** signatures, api, conventions
- **Docs (the part `api-n-z/SRL-SIGLIST-1`):** api/openapi.yaml (the three filter descriptions); docs/spec/signatures.md where R-SIG-038 and R-SIG-073 describe the filter; docs/security/artifact-signatures.md: one sentence that the lists answer an unknown repository like an unreadable one; docs/manual/reference/api.md only if it names the 422.
- **Depends on / collides with, by its decider (the part `api-n-z/SRL-SIGLIST-1`):** No package of the existing plan touches these files. Collides with the package another group cuts for SR-083 (internal/api/v1/malware_api.go, malwareFindsQuery, the same block a fourth time): the helper is built once, that package only calls it. Lands before SRL-CURSOR-1, which changes the ParseList line of the same three files.
- **What a user or administrator notices (the part `api-n-z/SRL-SIGLIST-1`):** A mistyped repository name in an API call to these three lists gives an empty list instead of a 422. No screen changes.
- **Shares files with** (not built side by side): SRL-LISTTEXT-1, SRL-FINDS-1, SRL-ACTORNAMES-1
- **Settled across the groups (this holds where it differs from the points above):** The two parts are the same helper, built once (repositoryFilter(ctx, repos, name) of api-n-z) and called by malwareFindsQuery, signatureFindingsQuery, refusalsQuery and releasesQuery, which lose their four copies. Both decided alike: a name no repository has gives the ID -1 and the query still runs, so the unknown and the hidden case execute the same statements (200, no items, no cursor); a name that is not <project>/<key> stays the refused parameter; a missing snapshot stays 503. api-n-z's point 3 (per statement: 0 is no filter and a negative ID filters; the fakes behave the same) covers the malware statement too; api-a-m's two integration cases that compare the hidden with the missing answer are kept. The four parameter descriptions in api/openapi.yaml say the rule. Gate: malware, signatures, api, conventions.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-083** (holds as reported): The repository filter of the malware finds tells an existing hidden repository from a missing one

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: an unknown name is an empty page | One helper in internal/api/v1 reads the filter: a name that does not parse stays a refused parameter; a name no repository has gives a repository ID that matches nothing (-1), so the list runs as for a hidden one and answers 200 with no items. The malware finds and the three signature lists use it. | A mistyped repository in the filter answers an empty list instead of a refused parameter. The screens choose the repository from a list, so only a hand-written API call sees it. | The rule the vulnerability list has; the two cases are the same code path, so body and status are equal by construction. | A typo in a script is no longer pointed out. |
  | B: refuse a hidden name like a missing one | After the lookup the handler asks whether the caller reads the repository, and answers 'names no repository' otherwise. | A typo is still named; a hidden repository reads as a typo. | Helps a script author. | One more decision per list. A repository that the caller reads only in part needs care, and content:metadata-read holders are a case of their own. It differs from the vulnerability list. |

  **Chosen:** Option A, in package SRL-FILTER-1: one helper in internal/api/v1 reads the repository filter. A name that does not
  parse stays a refused parameter; a name no repository has gives an id that matches nothing (-1), so the list runs exactly as
  for a hidden repository and answers 200 with no items. The malware finds use it, and the three signature lists of SR-091 with
  it.

  **Why:** It is the answer the vulnerability list already gives, and it makes the two cases one code path. Option B needs a
  read decision per list and a rule for partly readable repositories.

  **Checked in the code by the decider:** Read malware_api.go malwareFindsQuery: Repos.ByName runs before malwareScopeOf; a
  missing name is the refusal 'names no repository', a hidden one runs the list and answers an empty page. The same block stands
  in signatures_findings.go:69-85, signatures_gate_lists.go:70-86 and signatures_gate_releases.go:91-104 (SR-091 of group n to
  z). findingRepos in vulnerabilities_api.go answers an unknown or unreadable place with an empty set. In malware.sql a repo_id
  of 0 means no filter, so an id that no repository has matches nothing. The pre-assessment is right.

  **SR-091** (holds as reported): Signature list filters tell any signed-in caller whether a repository exists

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: an unknown repository matches nothing | One helper in internal/api/v1, repositoryFilter(ctx, repos, name) (id, err), used by the four lists: a name that does not parse stays 422; a name no repository has gives an ID that matches no row (-1), so the list answers 200 with an empty page and no cursor, exactly as for a repository the caller does not read. | A mistyped name in an API call gives an empty list instead of an error, for an administrator too. The screens offer the repository in a select, so nobody using the UI sees a difference. | The rule the vulnerability and package lists already follow ('unknown, or not visible: nothing'). One helper replaces four copies. No extra decision per request. | A script with a typo in the filter gets an empty list and no hint. |
  | B: keep the message for who may see it | Resolve the name, decide read on it, and answer the 422 for both an unknown and an unreadable repository. A holder of content:metadata-read never meets the unreadable case. | A typo still says 'names no repository'; so does a repository the caller may not read. | Keeps the helpful message. | One more decision before the list, and a caller who reads a repository only in part has to be treated as a reader, a second rule to get right. It also differs from the other lists. |

  **Chosen:** Package SRL-SIGLIST-1, the pre-assessment's option A. One helper repositoryFilter(ctx, repos, name) (int64, error)
  in internal/api/v1: a name that does not parse stays 422; a name no repository has returns an ID no repository has (-1, IDs
  are positive), so the list runs the same statements as for a repository the caller does not read and answers 200 with no items
  and no cursor. The three signature lists call it.

  **Why:** It is the rule the search already follows (search_items_api.go:333, 'unknown, or not visible: nothing'), it needs no
  decision before the query, and the unknown and the hidden case take the same path, so neither status nor timing tells them
  apart. Option B keeps a nicer message but adds a second rule for callers who read a repository in part.

  **Checked in the code by the decider:** Read signatureFindingsQuery (internal/api/v1/signatures_findings.go:69-85),
  refusalsQuery (signatures_gate_lists.go:70-86) and releasesQuery (signatures_gate_releases.go:91-104): each calls
  sv.Repos.ByName before any decision and answers refusedParam(... "names no repository") on NotFound; an existing repository's
  ID goes into the query, and the page functions read only the repositories the caller reads (rq.RepoIDs), so a hidden one gives
  200 with no items. The three operations declare authenticated: true (api/openapi.yaml). The refusals statement treats repo_id
  0 as no filter and any other value as a filter (queries/signature_releases.sql:99), so an ID no repository has matches
  nothing. The pre-assessment is right, including its correction of the report: the answer for an unknown name is 422
  validation_failed today, not 400. malwareFindsQuery (malware_api.go:350-361) is the same block a fourth time; it is SR-083 of
  another group.


### SRL-SLOWREADS-1: Two reads that any reader could make last for seconds now end at once: the latest-version lookup of a generic repository and the wait for an index.

- **Findings:** SR-084, SR-089
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. Latest-version lookup (SR-084): one lookup makes at most 100 listings (pages of 1,000 entries) in all, counting the pages of the module's version folders and the pages of the version folders it tries. The lister counts every call of the files service; when the budget is spent the lookup answers 404 not_found with the sentence that it found no version within the 100 listings a lookup reads (the module has more version folders than that, or its newest hold no file of it that the caller may read). No new code, no setting. The lister takes a one-method interface instead of *files.Service so that a test can count. Decision: one budget for the whole lookup instead of keeping the 100 newest candidates; it also bounds the paging of the names. Q-GENERIC-49 is amended with the bound.
  2. Index wait (SR-089): indexjob.Wait takes the unit's change number beside its published number and returns the state at once when the asked number lies above the change number; WaitPublished (deb), WaitDir (apk) and WaitRoot (rpm) pass their row's ChangeSeq. The handler answers 200 with the state, as after a wait that ran out. No refusal, no sign-in requirement.
  3. Remainder, documented: the wait is open to every reader, so while a unit's build is pending or keeps failing a request can still wait up to the bound.
- **Where:** internal/api/v1/generic_latest.go (genericLatest, lister); internal/formatdata/indexjob/units.go (Wait); internal/formatdata/deb/build_store.go (WaitPublished); internal/formatdata/apk/index.go (WaitDir); internal/formatdata/rpm/index.go (WaitRoot); api/openapi.yaml (descriptions of getGenericLatestVersion and getIndexState)
- **Tests:**
  - Unit, internal/api/v1/generic_latest_test.go, with a fake lister that counts: 5,000 generated version folders without a module file cost exactly 100 listings and answer the bounded 404; a module file in the second newest folder is found with three listings; a folder list of 150 pages ends at 100. Names in memory, milliseconds.
  - Unit, internal/formatdata/indexjob: with a read function that counts, a wait for changeSeq + 1 returns after one read; a wait for changeSeq with an older published number reads again and returns when it is reached. In memory, about 250 ms (one tick).
  - No new integration case: the lookup's path through the stack (area cleanup, modules_test.go) and the waits of the three formats exist. CI gain: under half a second in the unit tests.
- **Gate:** Integration areas cleanup (the lookup's case), deblocal, rpmlocal, apklocal, conventions.
- **Docs:** docs/spec/formats/generic.md R-GENERIC-012 (the bound and its answer) and Q-GENERIC-49 (amended, with the date); docs/manual/formats/files.md (one sentence at the lookup); docs/spec/api-and-ui.md R-API-090 (a number the unit has not been given answers at once); docs/security/deb-index.md (the sentence, and under 'What this does not cover' the gap that a reader can wait while a build is pending or failing); docs/manual/formats/apt-packages.md at waitFor; api/openapi.yaml.
- **Depends on / collides with, by its decider:** SRF-FILES-1 (queued) changes internal/files/children.go, which the lookup calls; no shared file, the bound sits in the handler. SRF-APKIDX-1 and SRF-RPMMETA-1 work in the apk and rpm trees; if either touches internal/formatdata/apk/index.go or internal/formatdata/rpm/index.go, the later landing rebases one line.
- **What a user or administrator notices:** A made-up or outdated change number in waitFor is answered at once with the index state. A latest-version lookup of a module with more version folders than 100 listings can read answers 404 with a sentence that says so.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-084** (holds as reported): The latest-version lookup of a generic repository lists every version folder without a bound

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a budget of listings, the newest 100 | While the folder names are paged, only the 100 newest candidates by the layout's order are kept, which bounds the memory. The check of the candidates spends at most 100 listing pages in all, a large folder's further pages included. When the budget is spent the answer is 404 not_found with a sentence that the newest 100 version folders hold no file of the module that the caller may read. | Nobody with a real repository notices: the newest folder holds the file and the lookup ends after two listings. Only a module whose newest 100 folders are all without its files answers 404 although an older version exists, and the answer says why. | No table, no migration, no setting; the plain case costs what it costs today. | Paging the names still grows with the number of version folders (1,000 a page), bounded by the handler's time only. |
  | B: a row per module's latest version, kept at every deploy | The deploy, delete and reindex paths maintain the newest version of a module. | None visible. | One query per lookup. | Q-GENERIC-49 weighed and rejected it: a write path, a migration and a reindex for a setting that can change after the files are stored. A row also cannot follow the caller's read rights. |
  | C: no code, document it | An H entry: the lookup costs a listing per version folder without a module file. | None. | Needs a deployer with intent and an advanced setting; the handler's bound ends it. | The bound is about 20 lines. |

  **Chosen:** A variant of option A, in package SRL-READS-1: one budget instead of 'the newest 100 candidates'. A lookup makes
  at most 100 listings (pages of 1,000) in all, counting the pages of the module's version folders and the pages of the folders
  it tries. When they are spent it answers 404 not_found with a sentence that says so. No new error code, no setting.

  **Why:** One counter in the lister bounds the whole request, the paging of the names included, which the recommended option
  left to the handler's time. A real module (thousands of version folders, the file in the newest) needs a dozen listings.

  **Checked in the code by the decider:** Read generic_latest.go whole: lister.names pages every child folder (1,000 a page, no
  cap), latestCandidates sorts them, and lister.holds lists each candidate, paging through all files of a folder that does not
  match, until one holds a module file. files.Children costs a row lookup, a page query and a decision per row. Q-GENERIC-49
  names the cost ('a listing each') and sets no bound; only api.handler_timeout (25 s) ends it. generic.moduleLayout is none by
  default. The pre-assessment is right; the cost was measured by nobody.

  **SR-089** (holds as reported): The index state wait takes a change number the unit never reaches, so any reader holds a request and polls

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a number the unit has not reached yet ends the wait | indexjob.Wait takes, beside the published number, the unit's change number and returns the state at once when the asked number lies above it. The three callers pass their row's ChangeSeq. The handler answers 200 with the state, as after a wait that ran out. | A CI job waits as before. A made-up number, or one from before a restore, is answered immediately with the state. | One condition at the one shared place, every format at once, no new refusal. | While a build is really pending, a reader can still wait for its true number; that is the feature, and the build's end bounds it. Only an index whose build keeps failing stays waitable for the full time. |
  | B: refuse such a number with 422 | The handler reads the state first and refuses a number above changeSeq. | A CI job that waits with an old number after a restore fails instead of reading the state. | Names the mistake. | A new refusal and an extra read; R-API-090 says the answer is the state either way. |
  | C: also only signed-in callers may wait | As A, and an anonymous caller's waitFor is not waited for. | A pipeline step that waits without a credential on a public repository gets the state at once and has to poll. | Closes the remainder of a build that keeps failing. | Refuses a use the manual's CI example allows (the number comes from the upload job, the wait can run in another), for a rare remainder. |

  **Chosen:** Option A, in package SRL-READS-1: indexjob.Wait also takes the unit's change number and returns the state at once
  when the asked number lies above it; the three callers pass their row's ChangeSeq. The answer is 200 with the state, as after
  a wait that ran out. No new refusal and no sign-in requirement.

  **Why:** One condition at the one shared place closes the free choice of the number for every format. Refusing anonymous waits
  would break the manual's CI example for a rare remainder.

  **Checked in the code by the decider:** Read index_state.go GetIndexState and indexWaitEnd (the wait ends at the format's
  maximum or nine tenths of the handler's time), indexjob/units.go Wait (ends only when built >= seq, the unit is missing or the
  time passed; reads every 250 ms) and its three callers (deb build_store.go WaitPublished, apk index.go WaitDir, rpm index.go
  WaitRoot), whose rows all carry ChangeSeq beside BuiltSeq. indexjob/raise.go raises change_seq in the pre-commit step of the
  writer's transaction, and the upload answers after the commit, so an honest caller never holds a number above the row's. The
  pre-assessment is right. Not measured: how many parallel waits a replica holds.


### SRL-ANSSIG-1: Adding or removing the signature of an Ansible collection version needs the collection's ownership, as publishing the version does.

- **Findings:** SR-081
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Rule: whoever adds or removes a posted signature of a version passes R-AUTHZ-018 in the transaction of the change, for a local repository and for the deployment target of a virtual one.
  2. Store: rows.SignatureInput and RemoveSignature gain an Own callback (the shape of DebCoordinateChange.Own). AddSignature and RemoveSignature lock the package row first, then call Own, then lock the version row and write. That is the order of every publish (package row, then claim row) and it also ends today's reverse order against a version's removal. On remove the revision still rises only when a signature was removed.
  3. Handlers: the callback is built from s.ownership(...) and Ownership.EnforceTx with OwnershipWrite{} (as Deprecate: nothing is claimed), on the coordinate of the repository the signature is stored in, the collection name normalised by the format's rule, the archive's path (ArtifactPath) and the action deploy (add) or delete (remove). Decision: in the store's transaction, not a precheck in the handler, because R-AUTHZ-018 says the check runs in the writer's commit transaction.
  4. Both handlers also decide the action on the archive's path before the store, as SignatureTarget does for a virtual repository and R-SIG-021 says.
  5. Answers: a non-owner gets 403 package_owned_by_other_owner whether or not the version exists (R-AUTHZ-016); an owner or a holder of manage gets today's answers. A repository with packageOwnership off is unchanged (EnforceTx does not apply).
  6. Documentation only, for SR-082: the exact content of an import task and the gap of the single task through a virtual repository (see the finding).
- **Where:** internal/api/v1/ansible_signatures.go (AddAnsibleVersionSignature, signatureTarget, RemoveAnsibleVersionSignature); internal/formatdata/ansible/signatures_store.go (AddSignature, RemoveSignature); internal/formats/ansible/rows (SignatureInput); the AnsibleStore interface in internal/api/v1/ansible_api.go and its fakes; internal/meta/postgres/queries/ansible_local.sql only if a lock statement for the package row is added; api/openapi.yaml (the two descriptions and their 403)
- **Tests:**
  - Integration, area ansiblelocal, one sub-case in TestR_SIG_031_ASignaturePostedForALocalVersionIsServed: a second user with deploy and delete on the repository who does not own the collection gets 403 package_owned_by_other_owner on POST and on DELETE of the owner's signature, and signatures[] of the version document is unchanged. It reuses the test's collection and key (kilobytes); under a second.
  - Integration, area ansiblevirtual, one assertion in TestR_SIG_031_ASignaturePostedThroughAVirtualRepositoryIsStoredInItsTargetAndLetsTheGatePass: the same non-owner's POST through the virtual repository answers the same 403. Same data, under a second.
  - No unit test: the ownership service and the store need the database, and a fake would fake the rule itself. CI gain: about 2 s in the two Ansible areas.
- **Gate:** Integration areas ansiblelocal, ansiblevirtual, signatures, authz, conventions; postgres if a statement is added.
- **Docs:** docs/spec/signatures.md R-SIG-031 (decided as deploy or delete on the version's archive and the collection's ownership) and the API table row of the two operations, with a decision entry for 'in the store's transaction, claiming nothing'; docs/security/ansible.md ('What the management API adds'); docs/manual/formats/ansible-collections.md (who may add or remove a signature); api/openapi.yaml. For SR-082: docs/spec/formats/ansible.md R-ANS-009 and a gap entry there, the paragraph on import tasks and 'What this does not cover' of docs/security/ansible.md.
- **Depends on / collides with, by its decider:** Best after SRF-OWN-1 (queued), which states the same rule for commits and copies; no shared file (SRF-OWN-1: internal/formathost/copy.go, the formats' hooks and copy files, formattest). SRF-TEXT-1 (in work) changes internal/signatures/scheme, not the Ansible store.
- **What a user or administrator notices:** A person or CI token that may deploy or delete in an Ansible repository but does not own the collection can no longer add or remove a version's signature (403). A separate signing account needs manage or ownership of the collection.
- **Lands after:** SRF-OWN-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-081** (holds as reported): Posting or removing an Ansible version's signature skips the package ownership rule

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: ownership in the store's transaction, for both classes | SignatureInput and RemoveSignature gain an Own callback, as DebCoordinateChange has. The handler builds it from s.ownership and Ownership.EnforceTx on the target repository, with the collection, the version and the archive's path, and OwnershipWrite{} (as Deprecate uses: it claims nothing). The store takes the package row's lock first (it bumps that row today, but after the write), then asks Own, then writes. This keeps the lock order package row, then claim row of every publish. The local branch also decides deploy, and the removal delete, on the archive's path, as R-SIG-021 says. | A non-owner gets 403 package_owned_by_other_owner on add and remove. A signer who is not the publisher (a release-signing account) needs manage or is added as an owner of the collection. Repositories with packageOwnership off notice nothing. | It is what the spec already says; one rule for the local and the virtual road; no race with a change of owners. | A callback through the format's port, and the lock order has to be got right. |
  | B: a check in the handlers only | Both handlers call Ownership.PrecheckWrite before the store. | The same 403. | No change of the store. | The check runs outside the write's transaction, against R-AUTHZ-018 ('it runs in the writer's commit transaction'), so a change of owners can slip between. |

  **Chosen:** Option A, in package SRL-ANSIBLE-1: ownership (R-AUTHZ-018) is enforced in the store's transaction for add and
  remove, with Ownership.EnforceTx and OwnershipWrite{} (nothing is claimed), on the coordinate of the repository the signature
  is stored in, the normalised collection name and the archive's path. Lock order: package row, ownership, version row, write.
  Both handlers also decide deploy (add) or delete (remove) on the archive's path, as R-SIG-021 says.

  **Why:** The spec already demands it and deb_coordinates.go shows the shape. A check in the handler alone would run outside
  the write's transaction, against R-AUTHZ-018.

  **Checked in the code by the decider:** Read ansible_signatures.go (both handlers, signatureTarget),
  formatdata/ansible/signatures_store.go (AddSignature, RemoveSignature: version row FOR SHARE, write, bump of packages, no
  ownership), formats/ansible/virtual_gate.go SignatureTarget (Host.Authorize only) and formathost/host.go Authorize (decision
  and patterns, no ownership; CheckOwnership is a separate call). So the virtual road has the same hole; the pre-assessment is
  right. The siblings check it: publish.go (CheckOwnership), deprecation.go (pw.Claim with OwnershipWrite{} under the package
  lock), deb_coordinates.go (EnforceTx through an Own callback). docs/spec/signatures.md:1101 asks for 'deploy on the version's
  path and its ownership, as a publish'. judge() in authz/ownership.go with OwnershipWrite{}: an owner or manage passes, a name
  with versions and no owner needs manage. Also seen: the removal goes through ansibleTarget(virtual=false), so only the add
  exists through a virtual repository. And today's order (version row shared, then the packages update) is the reverse of a
  version removal's, so locking the package row first also removes a deadlock that exists now.


### SRL-CLEANVIEW-1: A cleanup run's CSV report can no longer carry a spreadsheet formula, and a repository's rule list shows of an instance-wide rule only what it does to that repository.

- **Findings:** SR-080, SR-088
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Report (SR-080): every cell of a data row of GetCleanupRunReport passes csvSafe before it is written; the header row does not. The guard is a small named function of the handler file so that a unit test reaches it. Decision: guard in the handler, as the audit, vulnerability and usage exports do; no shared writer.
  2. Rule list (SR-088): an instance-wide rule listed at a repository (readOnly: true) is reduced for every caller, the administrator included: spec.repositories is left out, createdBy and updatedBy are null, lastRun is null (and the query for it is not made). Key, id, description, enabled, lifetime, schedule, runAt, nextRunAt, action, execute, conditions, patterns, formats, revision and the two dates stay. Decision: one form per answer, no branch on the caller; docs/security/permissions.md already says every run of an instance-wide rule needs the role admin.
  3. marks of such an entry counts the rule's marks in the listed repository only: CleanupMarkCount takes a repository id (0: every repository) and Service.MarkCount passes it.
  4. warnings of such an entry are those of the listed repository (a remote repository: the remote-cache warning), not derived from the selectors.
  5. The direct reads of an instance-wide rule and of its runs (role admin) and the instance's own list are unchanged.
- **Where:** internal/api/v1/cleanup_api.go (GetCleanupRunReport, cleanupRuleRep, cleanupListRules); internal/cleanup/marks.go (MarkCount); internal/meta/postgres/queries/cleanup.sql (CleanupMarkCount) with its generated code; api/openapi.yaml (descriptions of listRepositoryCleanupRules and getCleanupRunReport; the rule schema if lastRun, createdBy or spec.repositories are not optional there already)
- **Tests:**
  - Unit, internal/api/v1: the report's row function with package =1+1, path @x, version 1.0 and a message that starts with a tab gives '=1+1, '@x, 1.0 and the guarded message. Bytes, microseconds.
  - Unit, internal/api/v1: the reduction of a rule in memory with repositories.include [a/x, b/secret]: the read-only form holds neither selector, no principal and no last run; the same rule not read-only keeps them. Milliseconds.
  - Integration, area cleanup, one sub-case on an existing instance-wide rule case: the rule marks one tiny version in each of two repositories; the list of one, read by its manager, names the other repository nowhere in the body, has lastRun null and marks 1. Two versions of a few bytes, under a second. CI gain: under 2 s in the shard of cleanup, nothing elsewhere.
- **Gate:** Integration areas cleanup, querybudget, postgres (changed statement), conventions. One render of a repository's cleanup tab with an instance-wide rule, both schemes, wide and narrow, to look at the empty last-run cell; web code changes only if that cell needs a word.
- **Docs:** docs/spec/storage.md R-STOR-037 (what a read-only entry holds and why) and R-STOR-042 (the formula guard of the report); docs/security/permissions.md 'The cleanup rules'; docs/manual/administer/cleanup-rules.md (the apostrophe in the report, what the tab shows of an instance-wide rule); docs/developer/cleanup.md where it describes the list; the two operation descriptions in api/openapi.yaml.
- **Depends on / collides with, by its decider:** No package of the existing plan changes these files. api/openapi.yaml is touched by several packages in separate places: the later landing rebases.
- **What a user or administrator notices:** A cell of the CSV report that a spreadsheet would read as a formula starts with an apostrophe. In a repository's cleanup tab an instance-wide rule shows this repository's scheduled deletions and no last run.
- **Shares files with** (not built side by side): SRL-CLEANQUEUE-1, SRL-CURSOR-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-080** (holds as reported): The cleanup run report (CSV) is written without formula protection

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: guard in the handler | The write callback of GetCleanupRunReport passes every cell of a row through csvSafe before cw.Write, as vulnerabilities_api.go:921 does for its rows. R-STOR-042 gains half a sentence: a cell that a spreadsheet would read as a formula gets a leading apostrophe. | A cell that begins with =, +, -, @, tab, CR or LF carries a leading apostrophe. Every npm scoped name (@acme/ui) shows as '@acme/ui, as in the vulnerability export today. | Three lines, the same rule as the other three exports, no move of code. | A fifth export could forget it again. |
  | B: one guarded CSV writer | A small writer type in internal/api/v1 wraps encoding/csv and guards every text cell. The four exports use it, and an architecture test forbids csv.NewWriter elsewhere in the package. | The same as A. | The omission cannot come back. | Four exports are rebuilt and an architecture test added for a Low finding with one missing call. |

  **Chosen:** Option A, in package SRL-CLEANUP-1: the row callback of GetCleanupRunReport passes every cell of a data row
  through csvSafe before cw.Write (a small named function, so it can be tested); the header row is untouched. No shared CSV
  writer and no architecture test.

  **Why:** One missing call of a helper three sibling exports already use. A shared writer rebuilds four exports for a Low
  finding.

  **Checked in the code by the decider:** Read internal/api/v1/cleanup_api.go GetCleanupRunReport (hands cw.Write straight to
  Service.Report), internal/cleanup/run.go Report and rowOf (a file unit's package cell is its path), and csvSafe in
  audit_api.go with its three users (audit, vulnerabilities_api.go:921, usage_api.go:1030). No guard on this export. The
  pre-assessment is right in every point.

  **SR-088** (holds as reported): The rule list of a repository shows an instance-wide cleanup rule whole, with its selectors and totals

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the entry says what the rule does to this repository | An instance-wide rule in a repository's list (readOnly) is answered, for every caller, without spec.repositories, createdBy, updatedBy and lastRun (null); marks counts the marks in this repository only (CleanupMarkCount takes a repository, 0 for all). Key, description, conditions, patterns, formats, schedule, action, next run and warnings stay. Warnings are computed before the selectors go. The administrator reads the whole rule under Admin, Cleanup, as today. | In the repository's tab the column 'Scheduled' of an instance-wide rule shows this repository's number, which is what a manager wants to know, and 'Last run' shows no value for it. An administrator follows the link for the rest. | No decision per caller, one form per answer; the count becomes truer. | A manager no longer sees when the rule last ran, only when it runs next. |
  | B: reduced for a manager, whole for an administrator | The same reduction only when the caller lacks the role admin. | An administrator keeps the instance-wide numbers in the repository's tab. | Nothing changes for administrators. | The same column means two things, depending on who looks; two forms to test. |
  | C: keep the last run's time and state | As A, but lastRun stays with status and times and its counts are computed from the run's items of this repository. | The manager sees the last run for its own repository. | The richest answer. | A run's items are pruned after a while and list kept versions only up to a bound, so the counts would be wrong later; one more query per rule. |

  **Chosen:** Option A, in package SRL-CLEANUP-1: an instance-wide rule in a repository's list is answered, for every caller,
  without spec.repositories, createdBy and updatedBy, with lastRun null, with marks counted in this repository only, and with
  the warnings of the listed repository. Key, description, conditions, patterns, formats, schedule, action and next run stay.
  The administrator reads the whole rule under Admin, Cleanup.

  **Why:** It closes the leak without a branch on the caller and makes the tab's number the one a manager wants. Per-repository
  counts of the last run would be wrong once a run's items are pruned.

  **Checked in the code by the decider:** Read cleanup_api.go cleanupListRules and cleanupRuleRep: an instance-wide rule in a
  repository's list is rendered with Spec (repositories.include and exclude), MarkCount over every repository (CleanupMarkCount
  has no repository condition; cleanup_marks has repo_id), createdBy, updatedBy and lastRun with the instance-wide counters and
  Rule: run.Snapshot. cleanupRun refuses a manager the direct read of such a run, and docs/security/permissions.md says anything
  of an instance-wide rule and every run needs the role admin. The tab's table (cleanup-tables.ts) shows key, description,
  sentence, time, last run and marks and falls back to 'no value' without a last run. cleanup.Warnings derives an instance-wide
  rule's warning from its selectors. The pre-assessment is right.


### SRL-LIMITRULES-1: A project Owner can write download limit rules only for tokens and CI projects its project knows, and a project holds at most 1,000 limit rules.

- **Findings:** SR-085, SR-087
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built:**
  1. Subjects (SR-085): at the create of a rule at a project or one of its repositories, a caller who holds neither limits:read nor limits:write (it came in as the project's Owner, a session, an admin token or a CI provisioning token) may name
  -    - a technical token whose account belongs to the place's project or one of its repositories (the account's name from Store.Names, the narrowing SuggestLimitSubjects uses), or that used the project's repositories in the last 30 days (usage.Reader.Subjects with the reference);
  -    - a CI project that used the project's repositories in the last 30 days.
  -    Anything else answers one 404 with the same status, code and sentence: an unknown token, a token of another project, an unknown issuer, a CI project the project never saw. The check is a helper beside ownerSeesSubject, called by createRuleLimit after whoOf; whoOf itself is not narrowed, because replaceRuleLimit calls it to compare. Users, groups, addresses and 'every' are unchanged. Reads render names as today, so a rule an administrator wrote at the project stays readable to its Owner.
  -    Decision: narrow the write, not the read. Q-LIM-50 is amended: its remark that an Owner names an unseen CI project by hand no longer holds; an administrator writes such a rule, or the rule for every CI caller applies until the first download.
  2. Bound (SR-087): a project place and the places of its repositories together hold at most 1,000 rules, counted in the snapshot the create already read (a repository place's rule carries its project's ID). The create that would exceed it answers 409 assignment_limit_reached. A fixed number, no setting, the same for every writer; the instance's and a Bastion's place are not bounded. Parallel creates may pass the bound by a few; that is accepted. Decision: per project, not per place, because an Owner controls how many repositories a project has. 1,000 follows MaxExposureRules.
  3. projectId (SR-087): whoOf refuses a ciProject whose projectId is not 1 to 256 characters of visible ASCII ([!-~], the CI side's own form in authz/ownership_ci.go) with 422 invalid_who. A number, a UUID in braces and a URL pass.
  4. No paging of the list and no single-rule reads: the bound makes them unnecessary.
- **Where:** internal/api/v1/limits_api.go (createRuleLimit, checkRule, whoOf); internal/api/v1/usage_api.go (the helper beside ownerSeesSubject); internal/errs/codes.go (assignment_limit_reached with its sentence); api/openapi.yaml and its copy under internal/api/v1 (the 409 and the 404 of the three create operations, the code's entry); web/src/app/core/http/problem-messages.ts with web/src/locale/messages.xlf and messages.de.xlf (the new code's words)
- **Tests:**
  - Unit, internal/api/v1: the count over a generated snapshot (999 rules at a project and its repositories pass, the 1,000th is refused, another project's and the instance's rules do not count) and a table for projectId (empty, 256 and 257 characters, NUL, space, DEL, a Bitbucket UUID in braces, a Jenkins URL). In memory, milliseconds.
  - Integration, area limits, one case beside explain_owner_test.go: an Owner of project A posts a rule for a token of project B's account, for a CI project only B's repositories saw, for a made-up token ID and for an unknown issuer; all four answer the same 404 and store nothing. A token of A's own account and a CI project that fetched from A are stored, and the first call repeated by an administrator is stored and named. A handful of rows and one tiny download, 1 to 2 s. The bound is not tested here: it would need 1,000 inserts.
  - Existing cases of the area that let an Owner name a subject by hand are moved to an administrator or get a download first. CI gain: about 2 s in the shard of limits.
- **Gate:** Integration areas limits, ci, conventions (the error code lists). The new code's sentence shows in the rule dialog's error line: one render of the dialog with that refusal, English and German.
- **Docs:** docs/spec/usage-and-limits.md R-LIM-011 (the bound, the form of projectId), R-LIM-032 (409 assignment_limit_reached, the one 404 of a subject an Owner may not name) and Q-LIM-50 (amended, with the date); docs/security/usage-and-limits.md 'Who can raise a limit' (what an Owner may name; the bound); docs/manual/administer/download-limits.md; docs/manual/reference/error-codes.md.
- **Depends on / collides with, by its decider:** No package of the existing plan changes limits_api.go or usage_api.go. internal/errs/codes.go, api/openapi.yaml and the locale files are touched by several packages in separate places: the later landing rebases. The helper of point 1 is the one SR-228, SR-093 and SR-227 (other groups) need; whoever builds those lands after this package.
- **What a user or administrator notices:** The screens offer the same subjects as before. By API, an Owner gets a 404 for a token or CI project its project does not know, a 409 at the 1,001st rule of a project, and a 422 for a malformed CI project ID.
- **Shares files with** (not built side by side): SRL-LISTTEXT-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. It lands before SRL-LIMITVIEW-1 and builds the read both use: 'the usage of the project's repositories in the last 30 days shows this subject' (usage.Reader.Subjects with the reference), as one helper beside ownerSeesSubject. Checked: the explanation's ownerSeesSubject reads Usage.Places over 24 hours (R-LIM-035) and is not that helper; SRL-LIMITVIEW-1 widens it to CI projects and keeps its window.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-085** (holds as reported): A limit rule's `who` resolves technical tokens and CI projects of other projects for a project Owner

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: an Owner names only subjects its project knows | createRuleLimit asks, for a caller without limits:read, one question after whoOf. A technical token passes when its account belongs to the project or one of its repositories. A token or CI project also passes when it used the project's repositories in the last 30 days (Usage.Subjects with the reference). Anything else, an unknown issuer included, answers one and the same 404. Reads render names as today, so a rule an administrator wrote at the project stays readable. The replace only compares who with the stored one. | The screens change nothing: they offer exactly these subjects. An Owner who writes by API a rule for a CI project that has never fetched from its project gets a 404 that says so. It uses the rule for every CI caller, or an administrator writes it. | One rule for suggesting, explaining and writing; the existing rows and queries answer it. | A rule by hand before a CI project's first download is no longer possible for an Owner, which Q-LIM-50 mentions in passing. |
  | B: accept every subject, leave the names out | whoRep drops name, account and projectPath for a caller without limits:read unless the subject belongs to the project or used it. | A rule for an unseen CI project can be written and shows its issuer and ID. A rule loses its name on the screen when the subject has not fetched for 30 days. | Refuses nothing. | Every read of rules needs the usage question for every subject; names that come and go confuse; the create still tells which issuer exists. |

  **Chosen:** Option A, in package SRL-LIMITS-1: at the create of a rule, a caller who holds neither limits:read nor
  limits:write (the project's Owner) may name a technical token only when its account belongs to the place's project or one of
  its repositories, or when it used the project's repositories in the last 30 days, and a CI project only when it used them in
  the last 30 days. Everything else (an unknown token, a foreign one, an unknown issuer, a CI project the project never saw)
  answers one and the same 404. Reads render names as today; the replace only compares.

  **Why:** One question at the write, with rows that exist, and the same narrowing the suggestions already apply. Option B needs
  the usage question on every read and makes names appear and vanish.

  **Checked in the code by the decider:** Read limits_api.go whoOf (any UUID as technicalToken; any projectId of an existing
  issuer; 404 'No CI issuer has this name'), whoRep and ruleBody (names read without a project condition:
  LimitTechnicalTokenNames, LimitCIProjects in limits.sql), usage_api.go SuggestLimitSubjects (narrows an Owner to its project's
  accounts and to CI projects of 30 days' usage) and ownerSeesSubject. replaceRuleLimit calls whoOf only to compare with the
  stored who, so the check must not sit in whoOf: the pre-assessment's warning is right. The rule dialog
  (web/src/app/features/limits/rule-dialog.ts) picks tokens and CI projects from the suggestions or from a usage row.
  usage.Reader.Subjects takes a ref, so 'used the project in 30 days' is one existing query; a token's account is in
  Store.Names, so 'of this project' needs no new statement. LimitsServices.Store is a concrete type, so a handler test is an
  integration test, as the pre-assessment says.

  **SR-087** (holds differently): A project Owner creates limit rules without a bound on their number, and every limits call loads all of them

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: at most 1,000 rules per project, and projectId held to its form | checkRule counts in the snapshot it already has the rules at the project and at its repositories together, and refuses the next one with 409 and a code of its own (as exposure_rule_limit_reached). A fixed number, no setting. It holds for whoever writes there; the instance's own place is not bounded. whoOf refuses a projectId that is not 1 to 256 visible ASCII characters with 422 invalid_who. | Nobody with a real rule set notices. A project that reaches 1,000 rules is told so and uses a group, an address range or a rule for every caller of a kind. | The number of rules per project is bounded whatever the number of repositories; the list then needs no pages; the walk over addresses stays short. | Parallel creates can pass the bound by a few; that does not matter. |
  | B: a bound per place, pages, single reads | 1,000 rules per place, a paged list, and reads of one rule instead of the snapshot, as the report proposes. | The list gains a cursor. | Each call becomes cheaper too. | An Owner with a hundred repositories may still write 100,000 rules; the pages and single reads are work that the bound makes unnecessary. |

  **Chosen:** Option A, in package SRL-LIMITS-1: a project and its repositories together hold at most 1,000 rules, a fixed
  number; the next create answers 409 with a code of its own, assignment_limit_reached. It holds for whoever writes there; the
  instance's and a Bastion's place are not bounded. whoOf refuses a ciProject whose projectId is not 1 to 256 visible ASCII
  characters with 422 invalid_who. No paging and no single reads.

  **Why:** A bound per place would still let an Owner with many repositories write without end; the bound per project is the one
  that limits an Owner, and with it the snapshot read needs no change.

  **Checked in the code by the decider:** Read limits_api.go checkRule and createRuleLimit (no count), snapshot (every rule of
  the installation per call, twice on a create), listRulesLimit (no page), migration 00081 (unique index on place and who only)
  and limits/store/store.go (a repository place's rule carries its project's ID, so a count per project is a loop over the
  snapshot). projectId: api/openapi.yaml says maxLength 256, but openapi3filter runs only in internal/api/v1/apitest, so
  production takes any text; the CI side has the form [!-~]{1,256} (authz/ownership_ci.go). The pre-assessment's difference is
  right in kind: an over-long or NUL-bearing projectId is an unchecked field that should end as a database error, not as growth.
  The database error itself was read, not run, by both readers. Precedent for the bound: MaxExposureRules = 1000 with 409
  exposure_rule_limit_reached.


## Not fixed by a change of its own

### SR-082: document

One Ansible import task of a virtual repository's deployment target is read without a read decision on the target (holds
differently).

**Chosen:** No code. Written by the builder of SRL-ANSIBLE-1, who edits the same section. (1) R-ANS-009 and the paragraph 'The
import tasks…' of docs/security/ansible.md say exactly what a task shows: collection, version, state and the import's messages,
and in the management answer the publisher's principal ID. (2) A gap entry in docs/spec/formats/ansible.md, linked under 'What
this does not cover' of docs/security/ansible.md as the page's other entries are: a reader of a virtual repository who knows an
import task's id reads that task of the deployment target without read on the target; the id is a random UUID that only the
publish answers.

**Why:** The id has 122 random bits and reaches the publisher only. Each code option can break a real publisher's poll
(ansible-galaxy retries a 404 until its timeout; the upload dialog polls right after the publish), and the Galaxy route would
keep the same read open.

**Checked in the code by the decider:** Read ansible_upload.go GetAnsibleImportTask (no readsRepository), ansible_tasks.go (the
list asks it), formats/ansible/virtual_gate.go virtualImport (the Galaxy route ansible-galaxy polls reads the target's task the
same way), R-ANS-009 (docs/spec/formats/ansible.md:447-452) and docs/security/ansible.md:123-127. Both pages state it as a
decision: the single task through a virtual repository is guarded by its random id. The pre-assessment is right that it is a
written decision and right about the inaccuracy: ansibleTaskRep also answers createdBy (publish.go stores the actor's principal
ID) and the messages, while the pages say 'the collection and the version and nothing else'. Not checked: whether a task id
appears in an audit event or a log.

## Notes

The decider: Everything was read in the landing checkout at 49a4e7d59a; nothing was built, run
or written. Verdicts: nine fix in six packages (five S, one M, about three and a half builder-days), one document (SR-082), none
for the owner. Where I differ from the pre-assessment: - SR-084: one budget of 100 listings for the whole lookup instead of
'keep the 100 newest candidates'. It is one counter and also bounds the paging of the folder names, which the recommended option
left to the handler's time. - SR-086: same option, two additions. The answer must never reach a caller who can write (the web
model reads an empty owner list as a closed reservation and would save it back), and a package's own owners stay public by
R-AUTHZ-019, so the fix hides only reservations. - SR-088: the warning of a read-only entry is the listed repository's, not
derived from the selectors. - SR-083: two small integration cases that compare the hidden and the missing answer, because the
unit test of the helper alone does not show that -1 matches nothing in four statements. - SR-081: the removal exists only for a
local repository (ansibleTarget with virtual=false); only the add runs through a virtual one. Two changes a person can notice in
daily work, both following existing rules and worth a release-note sentence: - SR-081: a signer who is not an owner of the
collection needs manage or ownership (R-SIG-021 says so already). - SR-085: a project Owner can no longer write, by API, a limit
rule for a CI project before its first download from the project. Q-LIM-50, a decision of the development agent, named that
hand-written road in passing; the screens never offered it. For the orchestrator, across groups: - SRL-FILTER-1 also closes
SR-091 (group n to z): the same block in three signature lists. One package, not two. - SRL-LIMITS-1 builds the helper 'what an
Owner's project knows of a subject' that SR-228, SR-093 and SR-227 need. - SRL-CLAIMS-1 uses the pair 'manages the repository or
reads its configuration'. SR-141, SR-224, SR-225, SR-226 and SR-313 are the same class; SR-225 and SR-226 propose 'internal
subject' instead. One rule per kind of data should be chosen for the class: configuration follows the consumer view, as here. -
The identifiers of the new decision and gap entries come from the plan's counter (reserved so far up to H-4809). Not verified: -
the cost of the listings of SR-084 and how many parallel waits of SR-089 a replica holds (nobody measured); - the database's
exact error for an over-long or NUL-bearing projectId (SR-087; read, not run); - whether an Ansible import task's id appears in
an audit event or a log (SR-082); - whether repositories:write-config implies read-config in the capability model (SR-086 names
both to be safe).

The first reader: Everything was read in the landing checkout at 49a4e7d59a; nothing was built
or run. Eight findings hold as reported. SR-082 holds in the code but is a decision written in R-ANS-009 and
docs/security/ansible.md, and the Galaxy polling route does the same. SR-087 holds with one difference: an over-long projectId
should fail in the database index, so it is an unchecked field and a 500 rather than endless growth through that field. Not
verified: - the cost of the listings of SR-084 - the exact database error for a long or NUL-bearing projectId in SR-087 - how
many parallel waits of SR-089 a replica holds in practice No finding needs the product owner: each choice follows from a rule or
decision that exists (R-SIG-021, R-ANS-009, the vulnerability list's filter, Q-LIM-50, R-UI-220, R-STOR-037, R-API-090). The one
change a person could notice in daily work is SR-081: a signer who is not an owner of the collection then needs manage or
ownership, which the spec already says. It deserves a sentence in the release note. A detail for the builder of SR-081: the
store bumps the package row after its write today. The ownership check locks the claim row, so the package row has to be locked
before it, as every publish does; otherwise the two orders can deadlock.
