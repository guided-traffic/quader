# Security review · module 4: Management API handlers, files a to m

Part of the [security review report](../SECURITY_REPORT.md): what 2 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: The non-test, non-generated files of `internal/api/v1` from `a` to `m` that no other module names: `ansible_*.go`,
`answer_marks.go`, `attestation_api.go`, `audit_*.go`, `avatar_api.go`, `backups_api.go`, `cache_api.go`, `claims_api.go`,
`cleanup*.go`, `conntest_stream.go`, `copy_api.go`, `deb_*.go`, `delivery_*.go`, `dependents_api.go`, `deprecation_api.go`,
`docs_search_api.go`, `document*.go`, `download_links_api.go`, `download_syncs_api.go`, `encryption_api.go`, `endpoints_api.go`,
`external_issue.go`, `file_links_api.go`, `generic_latest.go`, `guide_api.go`, `index_state.go`, `items_api.go`, `jobs_api.go`,
`legal_api.go`, `limits_*.go`, `malware_*.go`, `migrations_api.go`, `mirror_api.go`.
Focus, per handler: the caller is authorized for the exact object addressed (ids from path, query and body against the project
the permission was checked on); administrator-only operations gated; secrets in answers; mass assignment; unbounded lists and
expensive queries for low-privileged callers; formula injection in exports; SSRF through user-supplied URLs and the egress
policy; streaming endpoints leaking answers of internal services; copy and move checking both ends; download and file links
(entropy, expiry, scope, revocation); who reads whose audit events.
The file list is of an earlier commit: also take every non-test, non-generated file of `internal/api/v1` in your letter range
that exists today and that no other module's scope names (list the directory).

## Findings

10 Low.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-080](#sr-080) | Low | Confirmed | The cleanup run report (CSV) is written without formula protection |
| [SR-081](#sr-081) | Low | Confirmed | Posting or removing an Ansible version's signature skips the package ownership rule |
| [SR-082](#sr-082) | Low | Confirmed | One Ansible import task of a virtual repository's deployment target is read without a read decision on the target |
| [SR-083](#sr-083) | Low | Confirmed | The repository filter of the malware finds tells an existing hidden repository from a missing one |
| [SR-084](#sr-084) | Low | Confirmed | The latest-version lookup of a generic repository lists every version folder without a bound |
| [SR-085](#sr-085) | Low | Confirmed | A limit rule's `who` resolves technical tokens and CI projects of other projects for a project Owner |
| [SR-086](#sr-086) | Low | Confirmed | The claims of a repository name a reservation's owners and who added them to every reader |
| [SR-087](#sr-087) | Low | Confirmed | A project Owner creates limit rules without a bound on their number, and every limits call loads all of them |
| [SR-088](#sr-088) | Low | Confirmed | The rule list of a repository shows an instance-wide cleanup rule whole, with its selectors and totals |
| [SR-089](#sr-089) | Low | Confirmed | The index state wait takes a change number the unit never reaches, so any reader holds a request and polls |

<a id="sr-080"></a>

### SR-080: The cleanup run report (CSV) is written without formula protection

- **Severity / CWE:** Low / CWE-1236
- **Status:** Confirmed (handler and `Service.Report` read whole; no `csvSafe` or equivalent on the path; the
  other three CSV exports of the package apply `csvSafe`)
- **Fixed:** 2026-12-25, by the change "a cleanup run's CSV report holds no spreadsheet formula, and a repository's cleanup tab
  shows of an instance-wide rule only what it does there" (package SRL-CLEANVIEW-1; R-STOR-042, Q-STOR-1220). Every cell of a
  data row passes the guard the other three exports use. A unit test holds it. An npm scope therefore reads `'@acme/ui` in the
  report, as in the other exports.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/cleanup_api.go:934` (`GetCleanupRunReport`),
  `internal/cleanup/run.go:1272` (`Service.Report`); the helper that is missing: `internal/api/v1/audit_api.go:537`
  (`csvSafe`)
- **Description:** `GetCleanupRunReport` streams the items of a cleanup run through `encoding/csv` with
  `cw.Write` as the callback of `Service.Report`. The cells `repository`, `package`, `version`, `path`,
  `message` and `reasons` are written as stored. Package names, versions and paths are chosen by whoever
  deploys to the repository (or by an upstream of a remote repository), so a cell can start with `=`, `+`,
  `-` or `@`. The audit export, the vulnerability export and the usage export defuse such a cell with
  `csvSafe`; this export does not.
- **Trigger condition:** a caller with `deploy` on a repository (or an upstream a remote repository caches)
  stores an item whose path, package name or version starts with a formula character; a cleanup run lists
  the item; a repository manager or an administrator downloads the report and opens it in a spreadsheet.
- **Impact:** formula execution in the spreadsheet of a manager or administrator (data exfiltration through
  a formula's request, command execution where the spreadsheet still allows it). The victim holds more
  rights than the author of the cell.
- **Fix recommendation:** pass every text cell through `csvSafe` in the write callback of the handler, e.g.
  `svc.Report(ctx, run.ID, func(row []string) error { for i := range row { row[i] = csvSafe(row[i]) };`
  `return cw.Write(row) })` (the header row is unaffected), or move `csvSafe` to a shared package and apply
  it in `Service.Report`.
- **Regression test:** unit test in `internal/api/v1` (beside the cleanup handler tests): a fake cleanup
  service whose run holds one item with package `=1+1` and path `@x`; assert that the report's row holds
  `'=1+1` and `'@x`. Bytes, milliseconds.
- **Dependencies:** none (R-STOR-042 specifies the report; R-VULN-020 is the only place the specification
  names formula protection)

<details>
<summary>The same flaw as module 10 (Stored content and file serving) reported it: "The cleanup run's CSV report writes client-chosen names without the formula guard"</summary>

The duplicate check's note: Same missing `csvSafe` in `GetCleanupRunReport` (cleanup_api.go:934) over `Service.Report`
(cleanup/run.go:1272); take over `rowOf` (run.go:312-324), that `CheckPath` (repository/path.go:70-97) admits a segment starting
with a formula character, that a file unit's package cell is its path, and tab and carriage return as guarded leading
characters.

- **Severity / CWE:** Low / CWE-1236
- **Status:** Confirmed in code (not verified: which spreadsheet evaluates the cell)
- **Module:** Stored content and file serving
- **Location:** `internal/api/v1/cleanup_api.go:934-950` (`GetCleanupRunReport`),
  `internal/cleanup/run.go:1272-1299` (`Report`), `:312-324` (`rowOf`); the guard that exists:
  `internal/api/v1/audit_api.go:533-545` (`csvSafe`); `internal/repository/path.go:70-97` (`CheckPath`)
- **Description:** The report of a cleanup run is a CSV download with the repository, the package, the
  version, the path, the message and the reasons of every item. The cells are written as stored. The
  other CSV exports of the API (audit, vulnerabilities, usage) pass every text cell through `csvSafe`,
  which defuses a cell that starts with `=`, `+`, `-`, `@`, a tab or a carriage return. The path rule
  accepts a path or a segment that starts with these characters, and a file unit's package cell is its
  path.
- **Trigger condition:** A principal with `deploy` stores a file whose path, package or version begins
  with a formula character; a cleanup rule selects it; a manager or an administrator opens the run's
  report in a spreadsheet.
- **Impact:** A formula of the uploader's is evaluated in the spreadsheet of a more privileged person
  (data of the sheet sent out through a link formula; on old settings a command).
- **Fix recommendation:** Pass every text cell of `Report` through `csvSafe` (move the helper to a shared
  package so that the cleanup package and the API use one).
- **Regression test:** Package `internal/cleanup` or `internal/api/v1`: a run with an item whose path
  starts with `=`; the row's cell must start with the guard's prefix. Bytes, microseconds.
- **Dependencies:** none

</details>

<a id="sr-081"></a>

### SR-081: Posting or removing an Ansible version's signature skips the package ownership rule

- **Severity / CWE:** Low / CWE-862
- **Status:** Confirmed for a local repository (declaration, handler and store read whole: no ownership
  check anywhere on the path). Suspicion for the path through a virtual repository: whether
  `ansible.SignatureTarget` (`Host.Authorize`) includes the ownership rule was not verified.
- **Fixed:** 2026-12-25, by the change "adding or removing the signature of an Ansible collection version needs the collection's
  ownership, as publishing the version does" (package SRL-ANSSIG-1; R-SIG-031, R-AUTHZ-018, Q-SIG-610). Both ask the ownership
  rule in the transaction of the change, directly and through a virtual repository.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/ansible_signatures.go:30` (`AddAnsibleVersionSignature`), `:63`
  (`signatureTarget`, the local branch returns without an ownership check), `:112`
  (`RemoveAnsibleVersionSignature`); `internal/formatdata/ansible/signatures_store.go:76` (`AddSignature`),
  `:205` (`RemoveSignature`)
- **Description:** the two operations declare `deploy` and `delete` on the repository with
  `package: path.collection`, and the shared step decides exactly that. The specification
  (`docs/spec/signatures.md`, R-SIG-031) asks for `deploy` on the version's path "and its ownership, as a
  publish". The publish (`internal/formats/ansible/publish.go:86`) and the deprecation
  (`internal/formats/ansible/deprecation.go:99`) check the package ownership rule (R-AUTHZ-018); Ansible
  Galaxy repositories enforce ownership by default (`OwnershipDefault: catalog.OwnershipEnforce`). Neither
  the handlers nor the store functions of the signatures call `CheckOwnership`, `Claim` or
  `owners.EnforceTx`. The declaration also decides on the collection only, not on the version's path.
- **Trigger condition:** a principal that holds `deploy` (to add) or `delete` (to remove) on a local Ansible
  repository for the collection's name, but does not own the collection: a second team's member, or a CI
  token whose grant matches the name (CI tokens are admitted on action-form operations). Ownership set to
  `enforce`, the default.
- **Impact:** a non-owner attaches a signature of its own key to another owner's version, or removes the
  owner's signatures. A removal makes the version fail a consumer's or a gate's signature requirement
  (denial of the artifact); an added signature is served in `signatures[]` of the version document beside
  the owner's. The archive itself is not changed.
- **Fix recommendation:** enforce ownership in the same transaction as the write, as
  `internal/api/v1/deb_coordinates.go:82` does: `owners.EnforceTx(ctx, tx, coordinate, subject)` before the
  insert in `AddSignature` and before the delete in `RemoveSignature` (pass the subject in
  `rows.SignatureInput`), or call the format's ownership check in both handlers before the store.
- **Regression test:** unit test in `internal/api/v1`: repository with `packageOwnership: enforce`, a
  collection owned by A, caller B with `deploy` and `delete` on the name; POST and DELETE of a signature
  answer 403 and the store's rows are unchanged. Bytes, milliseconds.
- **Dependencies:** R-SIG-031, R-AUTHZ-018

<a id="sr-082"></a>

### SR-082: One Ansible import task of a virtual repository's deployment target is read without a read decision on the target

- **Severity / CWE:** Low / CWE-639
- **Status:** Confirmed (the missing check; declaration, `ansibleTarget` and both handlers read). Not
  verified: how a caller without read on the target learns a task's UUID (the list does not show it to
  them); the UUID is random, so the flaw is a missing check, not a practical read of foreign data by itself.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/ansible_upload.go:15` (`GetAnsibleImportTask`),
  `internal/api/v1/ansible_api.go:47` (`ansibleTarget`, `virtual=true` swaps in `v.DeployTarget()`);
  the sibling that checks: `internal/api/v1/ansible_tasks.go:57` (`ListAnsibleImportTasks`,
  `readsRepository`)
- **Description:** the operation declares `read` on the repository of the path. For a virtual repository
  `ansibleTarget` replaces it with its deployment target and the handler reads the task of the target by
  ID. The list operation asks `s.readsRepository(target)` first and answers an empty page to a caller who
  may not read the target; the single read has no such question. A task carries the collection's name,
  the version, the state and the import's messages of the target repository.
- **Trigger condition:** a caller with `read` on the virtual repository but not on its deployment target,
  who knows the UUID of an import task of the target (from a log, a shared link, a publisher's output).
- **Impact:** the caller reads name, version, state and messages of an import into a repository it may not
  read. Bounded by the UUID.
- **Fix recommendation:** in `GetAnsibleImportTask`, when `holder.Name` differs from the path's repository,
  ask `s.readsRepository(ctx, holder.Name)` and answer the same 404 as for an unknown task when it is false.
- **Regression test:** unit test in `internal/api/v1`: virtual repository with a deployment target the
  caller cannot read, a task stored for the target; GET by its ID answers 404; with read on the target 200.
- **Dependencies:** R-ANS-009, R-ANS-024, R-ANS-061

<a id="sr-083"></a>

### SR-083: The repository filter of the malware finds tells an existing hidden repository from a missing one

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed (declaration `authenticated`; `malwareFindsQuery` read whole; the lookup runs before
  any decision)
- **Fixed:** 2026-12-24, by the change "filtering the malware finds or the signature lists by a repository no longer tells a
  hidden repository from one that does not exist" (package SRL-REPOFILTER-1; R-AUTHZ-016, R-API-011, R-MAL-022, Q-API-630). A
  name no repository has becomes an ID that matches nothing and the list runs as for a hidden one: both answer 200 with no
  items. A text that is no `<project>/<key>` stays refused. The integration area `malware` holds one case. The time of the
  first request for a name is not promised to be equal (Q-AUTHZ-152). Read by the builder and not run: a repository the
  caller reads only in part (SRF-FINDPLACE-1, closed on 2026-12-26).
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/malware_api.go:350` (`malwareFindsQuery`, the `repository` filter)
- **Description:** `GET /api/v1/malware/finds` is open to every signed-in caller and filters its rows by
  what the caller reads. The `repository` filter is resolved with `m.Repos.ByName` before any decision: a
  name no repository has answers a refused parameter ("names no repository"), a repository that exists but
  that the caller may not read answers 200 with an empty page. R-AUTHZ-016 and R-AUTHZ-017 ask that a
  hidden repository answers like one that does not exist.
- **Trigger condition:** any signed-in caller (also a token) sends the filter with candidate names
  `<project>/<key>`.
- **Impact:** enumeration of the names of projects and repositories the caller cannot see. No content.
- **Fix recommendation:** resolve the name only among the repositories of the caller's read scope
  (`malwareScopeOf`), or answer the empty page for an unknown name as well, so both cases are the same
  answer.
- **Regression test:** unit test in `internal/api/v1`: a caller without read on `p/hidden`; the answers for
  `repository=p/hidden` and `repository=p/missing` are equal in status and body.
- **Dependencies:** R-AUTHZ-016, R-AUTHZ-017

<a id="sr-084"></a>

### SR-084: The latest-version lookup of a generic repository lists every version folder without a bound

- **Severity / CWE:** Low / CWE-400
- **Status:** Confirmed for the missing bound (`genericLatest`, `lister.names`, `lister.holds` read).
  Suspicion for the cost: the files service's listing cost per folder and the effect of
  `api.handler_timeout` on a request in flight were not measured.
- **Fixed:** 2026-12-24, by the change "the latest-version lookup of a generic repository ends after 100 listings however many
  version folders a module has" (package SRL-SLOWREADS-1; R-GENERIC-012, Q-GENERIC-49, Q-GENERIC-52). One lookup makes at most
  100 listings of up to 1,000 entries, the pages of the version folders and of the folders it tries together, and then answers
  `404 not_found` with a sentence that says so. A module whose newest folders hold no file of it answers `404` although an older
  version exists. The builder's unit test counts the listings; the cost of one was not measured, and a listing that meets
  entries the caller may not read still reads up to 100,000 rows for its page.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/generic_latest.go:38` (`genericLatest`), `:149` (`lister.names`,
  `lister.holds`, `lister.each`)
- **Description:** the lookup reads every child folder of the module's folder page by page (1000 entries
  each, no cap on pages) and then lists each candidate version folder, newest first, until one holds a file
  of the module. A module with many version folders none of which holds a matching file costs one listing
  per folder for every request of a reader. Only the handler's time bound ends it.
- **Trigger condition:** a caller with `deploy` on a generic local repository with a module layout prepares
  a module folder with very many version folders without a matching file; any reader (anonymous for a
  public repository) then requests the latest version repeatedly.
- **Impact:** each request holds a database connection and runs listings until the handler bound; a few
  parallel requests can occupy the pool. No data is disclosed.
- **Fix recommendation:** cap the candidates examined per request (for example the 100 newest by the
  layout's order) and the pages read by `lister.names`; answer 404 `not_found` beyond the cap, or keep the
  newest version of a module as a row maintained at deploy.
- **Regression test:** unit test in `internal/api/v1` with a fake files service that counts calls: a module
  with 5000 empty version folders costs at most the cap of listings. Bytes, milliseconds.
- **Dependencies:** none

<a id="sr-085"></a>

### SR-085: A limit rule's `who` resolves technical tokens and CI projects of other projects for a project Owner

- **Severity / CWE:** Low / CWE-639
- **Status:** Confirmed (declaration, `whoOf`, `whoRep`, `nameRefs.rule`, `Store.Names` and both queries read
  whole: no check that the subject belongs to the place's project). Not verified: how an Owner learns a
  technical token's UUID (the branch needs one; the CI branch needs only an issuer name and a project ID).
- **Fixed:** 2026-12-25, by the change "a project's Owner can write download limit rules only for tokens and CI projects the
  project knows, and a project holds at most 1,000 rules" (package SRL-LIMITRULES-1; R-LIM-032, Q-LIM-660, Q-LIM-50 amended). A
  caller without `limits:read` and `limits:write` names only a technical token of the project's own accounts, or a token or CI
  project that used the project's repositories in the last 30 days. Everything else, an unknown token or issuer included, is one
  `404`. An integration test of the area `limits` holds it. A rule stored before keeps its caller's names for every reader of
  the place.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/limits_api.go:488` (`whoOf`, branch `technicalToken`), `:494` (branch
  `ciProject`), `:556` and `:561` (`whoRep`), `:782` (`ruleBody`); `internal/api/v1/limits_names.go:30`
  (`nameRefs.rule`), `:51` (`ciNames`); `internal/limits/store/names.go:74` (`Store.Names`);
  `internal/meta/postgres/queries/limits.sql:187` (`LimitTechnicalTokenNames`), `:207` (`LimitCIProjects`);
  the boundary that is kept elsewhere: `internal/api/v1/usage_api.go:577` (`SuggestLimitSubjects`)
- **Description:** the rule operations of a project and of its repositories are declared
  `permission: limits:write` (or `limits:read`) with `projectRole: owner`, so an Owner of the project of the
  path passes without any instance capability. On a create `whoOf` takes any UUID as `technicalToken` and
  any `projectId` with an existing issuer name as `ciProject`; nothing asks whether the token's account
  belongs to the project of the place, or whether the CI project ever fetched from it. The answer of the
  create (and every later read of the rule) renders `who` through `whoRep`, which reads the names with
  queries that have no project condition: a token's `name` and `account` (`sa:<principal name>`, which
  starts with the project and, for a repository's account, the repository key), and for a CI project the
  `projectPath` of its newest token issuance. `SuggestLimitSubjects` narrows an Owner to the accounts of its
  own project and to the CI projects that downloaded from its repositories (Q-LIM-50); the rule write goes
  around that narrowing. The `ciProject` branch also answers 404 "No CI issuer has this name." against a
  success, which tells an Owner which issuer names exist.
- **Trigger condition:** a caller who is Owner of one project (a session, a token with `admin: true`, or a
  CI provisioning token of the project: `x-quader-ci: provisioning`) creates a rule at its own project or
  repository and reads the answer. For a CI project it needs an issuer's name and the CI system's
  repository ID, a small number on the common CI systems; for a technical token the token's UUID.
- **Impact:** names across projects: the external repository path of every CI project that ever exchanged
  a token at the installation, and for a known token ID the token's name and its service account with the
  project and repository key it belongs to, hidden repositories included. No content and no credential.
- **Fix recommendation:** for a caller without `limits:read`, accept a `who` of kind `technicalToken` or
  `ciProject` only inside the place's project, with the narrowing `SuggestLimitSubjects` uses, and answer
  the 404 of a name nobody holds otherwise; in `whoRep` leave `name`, `account` and `projectPath` out when
  the reader is an Owner and the subject lies outside its project.
  `if !reader && !s.subjectOfProject(ctx, l, place.ProjectKey, kind, ref) { return "", "", notFoundWho() }`
- **Regression test:** unit test in `internal/api/v1` (beside the limits handler tests): an Owner of
  project A posts a rule naming (a) a technical token of an account of project B and (b) an issuer with a
  project ID whose issuances belong to project B only; both answer 404, or a rule whose `who` holds no
  `name`, `account` or `projectPath`. The same call with `limits:write` resolves. Bytes, milliseconds.
- **Dependencies:** shares the handler with
  [SR-087](#sr-087);
  Q-LIM-50, R-LIM-032, R-LIM-034;
  `docs/security/usage-and-limits.md:101` states only that an Owner cannot see rules of other projects.
  First reported as SEC-016.

<a id="sr-086"></a>

### SR-086: The claims of a repository name a reservation's owners and who added them to every reader

- **Severity / CWE:** Low / CWE-359
- **Status:** Confirmed (declaration `action: read`, handler, `Service.Claims`, `toClaims` and
  `reservationRep` read: no narrowing by the caller). Not verified: whether the UI shows the owners to an
  anonymous reader; the API answers them in any case.
- **Fixed:** 2026-12-24, by the change "for whom a name prefix is reserved, and who set it, is shown only to those who manage
  the repository or read its configuration" (package SRL-CLAIMOWNERS-1; R-REPO-023, R-UI-087, Q-API-629). Every other reader
  gets `owners: null`, which says that they are not shown, and an ETag of its own that no write takes (`412`); the pattern, the
  source, the scope and the time stay. The section **Names** of the web is read-only then. The builder's HTTP test uses a
  stand-in for the rights engine, and the integration area `repository` holds one case with the real one. A manager whose rights
  cannot be read at that moment sees the section read-only without a reason (SRF-NAMESWHY-1).
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/claims_api.go:99` (`GetRepositoryClaims`), `:57` (`reservationRep`:
  `Owner`, `Display`, `AddedBy`); `internal/repository/claims.go:382` (`Service.Claims`),
  `internal/repository/reservations.go:86`; `api/openapi.yaml:21387` (the declaration)
- **Description:** `GET …/repositories/{repoKey}/claims` is decided as `read` on the repository, which on a
  public repository includes the anonymous caller and on an internal one every signed-in user. The answer
  holds, for each claim with a reservation, the references of its owners (a user, a group, a service
  account or a CI repository), their display names, and the reference of the principal who added each
  owner. Only a holder of `manage` writes claims; a reader needs the patterns at most, not who owns them.
- **Trigger condition:** any reader of a local repository that has a claim with a reservation; no
  credential on a public repository.
- **Impact:** account, group and CI repository names, and which administrator or manager set them, leave
  the circle of the repository's managers: names for password guessing and for choosing whom to
  impersonate when asking for a publish right.
- **Fix recommendation:** in `GetRepositoryClaims` answer `reservation.owners` (or at least `addedBy`) only
  to a caller who holds `manage` on the repository or `repositories:read-config`; every other reader gets
  the patterns, the scope and a reservation without owners.
- **Regression test:** unit test in `internal/api/v1`: the claims of a public repository read without a
  credential hold no `owner`, `display` or `addedBy`; read by a manager they hold all three.
- **Dependencies:** same class and same fix shape as
  [SR-141](module-10-stored-content-and-file-serving.md#sr-141);
  R-REPO-023, R-AUTHZ-018. First reported as SEC-020.

<a id="sr-087"></a>

### SR-087: A project Owner creates limit rules without a bound on their number, and every limits call loads all of them

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the missing bound and for what is loaded (handlers, `checkRule`,
  `Store.CreateRuleTx`, `Store.Snapshot`, `NewIndex`, `resolveAt` and the table's constraints read).
  Suspicion for the size of the effect: the request rate limit in front of the POST and the memory of a
  large index were not measured.
- **Fixed:** 2026-12-25, by the same change as SR-085 (package SRL-LIMITRULES-1; R-LIM-011, Q-LIM-661). A project and its
  repositories hold at most 1,000 rules together, for every writer; the next is `409 assignment_limit_reached`. A CI project's
  ID in a rule is 1 to 256 visible ASCII characters. Unit tests hold both. Creates at the same moment may pass the bound by a
  few. The list of rules has no pages, because the bound holds it.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/limits_api.go:693` (`createRuleLimit`), `:744` (`checkRule`), `:89`
  (`snapshot`), `:622` (`listRulesLimit`, no page), `:765` (`answerRule`);
  `internal/limits/store/store.go:384` (`CreateRuleTx`), `:118` (`Snapshot`);
  `internal/app/wire_limits.go:301` (`limitsIndex.load`); `internal/limits/index.go:314` (the scan of
  `addrs`); `internal/meta/postgres/migrations/00081_limits.sql:78` (the only bound: one rule per `who`)
- **Description:** a place takes one rule per `who`, and nothing bounds how many `who` there are. An Owner
  may write `address` prefixes (every IPv4 prefix from /8 to /32, every IPv6 prefix from /32 to /64),
  `ciProject` references with any `projectId` text of an existing issuer (no length or character rule;
  the text goes into `who_ref` and its unique index), and `technicalToken` references with any UUID (only
  those are removed again, by `limits-cleanup`, `limits_usage.sql:248`). Every operation of the limits API
  reads all profiles and all rules of the installation and builds an index from them (`snapshot`; a create
  does it twice, once inside its transaction), every replica reloads the whole set after each change, and
  the list of a place answers every rule in one body. The address rules of a place are a slice that is
  walked for each anonymous request at that place.
- **Trigger condition:** an Owner of one project (session, `admin: true` token or CI provisioning token)
  posts rules in a loop at its project or its repositories, each with a new prefix or a new CI project ID.
- **Impact:** the rule table grows without limit; each further limits call, each reload on every replica
  and each list answer costs time and memory in proportion; the index is held in memory by every replica.
  A tenant-level role degrades an installation-wide function. No data is disclosed.
- **Fix recommendation:** bound the rules of a place (for example 1000) in `checkRule` and answer 409 or
  422 beyond it; give `ciProject.projectId` a length and character rule in `whoOf`; page
  `listRulesLimit`; let a single read load its rule, not the snapshot.
  `if countAt(snap, rule.Place) >= maxRulesPerPlace { return errs.E(errs.Conflict, codeTooManyRules, …) }`
- **Regression test:** unit test in `internal/api/v1` with the fake limits store: the create that would be
  rule 1001 of a project's place answers the refusal and stores nothing; a `projectId` of 4 KiB answers
  422. Bytes, milliseconds.
- **Dependencies:** shares `whoOf` with
  [SR-085](#sr-085);
  R-LIM-011, R-LIM-016, R-LIM-032

<a id="sr-088"></a>

### SR-088: The rule list of a repository shows an instance-wide cleanup rule whole, with its selectors and totals

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed (`cleanupListRules`, `cleanupRuleRep`, `cleanupRunRep`, `Service.List`, `reaches`,
  `selects` and `MarkCount` read). The listing itself is specified (`docs/spec/storage.md:7291`); what the
  specification does not say is that the selectors and the totals go with it.
- **Fixed:** 2026-12-25, by the same change as SR-080 (package SRL-CLEANVIEW-1; R-STOR-037, R-UI-282, Q-STOR-1221). A
  repository's list gives an instance-wide rule in one reduced form, to an administrator too: without the selectors, the authors
  and the last run, and with the marks and warnings of this repository. A unit test and a case of the integration area `cleanup`
  hold it. The tab was rendered before and after and looked at.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/cleanup_api.go:325` (`cleanupListRules`, `:357`), `:247`
  (`cleanupRuleRep`: `Spec`, `Marks`, `LastRun`, `CreatedBy`), `:226` (`cleanupRunRep`: the counters and
  `Rule: run.Snapshot`); `internal/cleanup/service.go:188` (`List`), `internal/cleanup/marks.go:47`
  (`MarkCount`), `:272` (`selects`)
- **Description:** `GET …/repositories/{repoKey}/cleanup-rules` needs `manage` on that repository and lists
  its own rules and, read only, each instance-wide rule that reaches it. Such a rule is rendered with the
  same function as for the administrator: `spec.repositories.include` and `exclude` (selectors that name
  other projects and repositories, exact or by pattern), `marks` (the count of marks of the rule in every
  repository), `lastRun` with `evaluated`, `selected`, `removed`, `bytes` and `bytesFreed` over every
  repository of the run and the rule's snapshot, and the names of the administrators who wrote it.
  `docs/security/permissions.md:542` says that anything of an instance-wide rule needs the role `admin`.
- **Trigger condition:** a caller with `manage` on one local or remote repository that an instance-wide
  rule reaches; no configuration beyond such a rule.
- **Impact:** a repository manager reads the names of projects and repositories of other teams that an
  administrator wrote into the selectors (hidden ones included), and how much content the rule marks and
  frees across the installation.
- **Fix recommendation:** for `readOnly` rules answer a reduced form to a caller without the role `admin`:
  key, description, conditions, patterns, schedule and action; leave out `spec.repositories`, `marks`,
  `lastRun`, `createdBy` and `updatedBy`, or count marks and runs for the listed repository only.
- **Regression test:** unit test in `internal/api/v1`: an instance-wide rule with
  `repositories.include: ["a/x", "b/secret"]`; the list of `a/x` read by a manager of `a/x` holds the rule
  with `readOnly: true` and without `b/secret`, `marks` and `lastRun`; read by an administrator it holds
  them. Bytes, milliseconds.
- **Dependencies:** none (R-STOR-037 to R-STOR-042; the specification is completed with the fix)

<details>
<summary>The same flaw as module 10 (Stored content and file serving) reported it: "A repository's rule list shows instance-wide cleanup rules with their selectors and counters"</summary>

The duplicate check's note: Same `cleanupListRules`/`cleanupRuleRep` answer (cleanup_api.go:325, :247) of an instance-wide rule
to a repository manager; take over the handler `ListRepositoryCleanupRules` (cleanup_api.go:600-607), `Spec`
(cleanup/model.go:171-182) and the dependency H-2578.

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed in code
- **Module:** Stored content and file serving
- **Location:** `internal/api/v1/cleanup_api.go:600-607` (`ListRepositoryCleanupRules`),
  `:325-365` (`cleanupListRules`), `:247-289` (`cleanupRuleRep`);
  `internal/cleanup/service.go:188-219` (`List`, `reaches`); `internal/cleanup/model.go:171-182` (`Spec`)
- **Description:** The rule list of one repository needs `manage` on that repository. It holds the
  repository's own rules and every instance-wide rule that reaches it, read only
  (`docs/spec/storage.md:7291`). An instance-wide rule is answered whole by `cleanupRuleRep`: its
  `Spec` with the repository selectors (`repositories.include` and `exclude`, which name projects and
  repository keys or patterns of them), its mark count over all repositories, and its last run with the
  instance-wide counters and the rule's snapshot. A repository manager is not an instance administrator
  and may not read the instance's rule list.
- **Trigger condition:** A principal with `manage` on one repository that an instance-wide rule reaches.
- **Impact:** The manager reads which other repositories and projects the administrators' rules name,
  and how many items and bytes a rule marked and removed in all of them.
- **Fix recommendation:** For an instance-wide rule in a repository's list, answer the selection and the
  schedule without `repositories`, and the marks and the last run counted for this repository only.
- **Regression test:** Package `internal/api/v1`, in process: an instance rule that includes two
  repositories; the list of one of them, read by its manager, must not hold the other's key and must
  count this repository's marks only. No bytes.
- **Dependencies:** H-2578 (the same rules' reach); same class as the property-set finding above.

</details>

<a id="sr-089"></a>

### SR-089: The index state wait takes a change number the unit never reaches, so any reader holds a request and polls

- **Severity / CWE:** Low / CWE-400
- **Status:** Confirmed for the missing bound (`GetIndexState`, `indexWaitEnd`, `ParseWaitFor`,
  `indexjob.Wait` and the deb and rpm callers read). Suspicion for the effect: whether the request limits
  of an anonymous caller count a held request, and the cost of the unit read, were not measured.
- **Fixed:** 2026-12-24, by the change "waiting for an index with a change number that was never given out is answered at once"
  (package SRL-SLOWREADS-1; R-API-090, R-DEB-014, Q-API-628). A number above the unit's `changeSeq` answers the state after one
  read, for Debian, RPM and Alpine. A caller without a credential may still wait, against the recommendation below: a pipeline
  step on a public repository does. What stayed was H-5010, a wait behind a build that keeps failing; GAP-94 closed it on
  2026-12-28: such a wait ends at once when no build of the repository runs or is due before its end. How many waits a replica
  holds was not measured.
- **Module:** Management API handlers, files a to m
- **Location:** `internal/api/v1/index_state.go:172` (`GetIndexState`, the loop at `:195`), `:232`
  (`indexWaitEnd`); `internal/formatdata/indexjob/units.go:45` (`Wait`, `pollEvery` 250 ms at `:41`);
  `internal/formats/indexbuild/waitfor.go:27` (`ParseWaitFor`); `internal/config/deb.go:12`
  (`index_wait_max`, default 30 s, up to 120 s)
- **Description:** `GET …/repositories/{repoKey}/index?waitFor=<unit>:<changeSeq>` is decided as `read` on
  the repository, so on a public Debian, RPM or apk repository it needs no credential. The wait compares
  the unit's published number with the number of the query and nothing else: a number above the unit's
  current `changeSeq`, which no build can reach, is waited for until `index_wait_max` (or nine tenths of
  the handler bound). For that time the request holds a goroutine and reads the unit's row four times a
  second. A CI job only ever waits for a number a write gave it, which is at most `changeSeq`.
- **Trigger condition:** any reader of a local repository of a format that builds its index (anonymous
  for a public one) sends the read with an existing unit and a number that is too high, many times in
  parallel.
- **Impact:** each cheap request becomes up to 120 database reads and 30 seconds of a held handler by
  default (480 reads and 120 seconds at the configuration's maximum); parallel requests add up on the
  request pool. No data is disclosed.
- **Fix recommendation:** end the wait at once when the number is above the unit's `changeSeq`
  (`if seq > cur.ChangeSeq { return cur, true, nil }` in the read of `Wait`, or 422 in the handler), and
  admit the wait to signed-in callers only, since no anonymous caller holds a change number.
- **Regression test:** unit test in `internal/formatdata/indexjob` (or `internal/api/v1` with a fake state
  service): a wait for `changeSeq + 1` of a unit returns after one read, not after the maximum; a wait for
  a number at or below `changeSeq` still waits. Milliseconds.
- **Dependencies:** R-API-090, R-DEB-014, Q-DEB-167

Reported here as well and kept with another module's finding of the same flaw: "The download statistics of a file name the last
downloader to every reader" in [SR-141](module-10-stored-content-and-file-serving.md#sr-141).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-2487 | A file link is a bearer credential for as long as it lives (no expiry) | Medium | `internal/api/v1/file_links_api.go`, `docs/security/file-links.md:67` |
| H-2488 | An ingress access log keeps a file link in the clear | Low | `docs/security/file-links.md:74` |
| H-121 | A secret the scrubber does not recognise is stored in event details, and shown and exported by the audit API | Medium | `internal/api/v1/audit_api.go`, `docs/security/audit.md:176` |
| H-39 | Audit records are not tamper-evident | Medium | `docs/security/audit.md:160` |
| H-529 | The message of a failed mirror attempt is reduced for URLs only (`lastMessage` of the mirror state) | Low | `internal/api/v1/mirror_api.go`, `docs/security/mirror.md:119` |
| H-1725 | A holder of `manage` can make Quader fetch up to a bulk's bound without a ceiling (download syncs) | Low | `internal/api/v1/download_syncs_api.go`, `docs/security/remote-curation.md:376` |
| H-1729 | A reader learns what is being examined | Low | `internal/api/v1/delivery_requests_api.go`, `docs/security/remote-curation.md:412` |
| H-3701 | An asker learns of its examination through what the examination is not | Low | `internal/api/v1/delivery_requests_api.go`, `docs/security/remote-curation.md:512` |
| H-1281 | A download link names the store's address, bucket, object key and signing key's ID (also the test link) | Low | `internal/api/v1/download_links_api.go`, `docs/security/download-links.md:138` |
| H-1354 | A probe of a test link outlives its minute when the replica stops | Low | `internal/api/v1/download_links_api.go`, `docs/security/download-links.md:204` |
| H-559, H-560 | An avatar's picture is not inspected, and it is decoded inside the API process | Low | `internal/api/v1/avatar_api.go`, `docs/security/user-avatars.md:137` |
| H-2400 | An administrator can stretch the rescans to a year | Low | `internal/api/v1/malware_lists.go`, `docs/security/malware-scanning.md:390` |
| Q-API-215 | A narrowed token lists and reads the jobs its owner started | Low | `internal/api/v1/jobs_api.go`, `docs/security/tokens-and-credentials.md:232` |
| Q-MAL-132 | The signature state of the malware scanner is public by decision | Info | `internal/api/v1/malware_api.go` (`GetMalwareSignatures`) |
| Q-API-215 (`docs/security/tokens-and-credentials.md:229`) | A narrowed token lists and reads every job its owner started, with `result` and `error`; only the cancel refuses it. Written down as a decision ("Reading the job stays open to it"), so no finding (SEC-021) | Info | `internal/api/v1/jobs_api.go:127`, `:241` |
| no id (`docs/security/ansible.md:126`) | The single import task read through a virtual repository is "guarded by its random id": the page accepts what round 1 reports as a finding (SEC-019) | Low | `internal/api/v1/ansible_upload.go:15` |
| R-SIG-031 (`docs/security/ansible.md:129`) | The page describes a signature through a virtual repository as decided "as a publish": deploy on the archive and the patterns. It does not name the ownership rule, which the code does not ask (see Notes) | Low | `internal/formats/ansible/virtual_gate.go:42` |
| H-1354 (`docs/security/download-links.md:204`) | A test link's probe is deleted by a timer of the replica (`time.AfterFunc`); a stopped replica leaves it for the next test's sweep after an hour | Low | `internal/downloadlinks/testlink.go:97`, `:121` |
| H-722 (`docs/spec/formats/debian.md:5561`) | A suite whose build fails keeps serving its last generation; the index state shows the failure's reason | Info | `internal/api/v1/index_state.go:117` |

## Checked and found sound

| Defence | Where |
|---|---|
| Copy and move decide both ends per item: read (delete for a move) on each source path, deploy and overwrite on each target path, patterns, quota, ownership on removal; the job keeps the subject and decides again per batch; a virtual source is refused | `internal/api/v1/copy_api.go`, `internal/files/copy.go` (`prepareCopy`, `decideUnits`, `checkRemoval`) |
| Jobs: only `settings:read` or the starter sees a job; cancel needs `settings:write` or the starter with a token that is not narrowed | `internal/api/v1/jobs_api.go` |
| Repository cleanup rules: read needs `manage`, a write `manage` and `delete`; a rule's key is looked up inside the repository's scope; a run by ID is decided on the run's repository or needs the administrator; an exception's ID is bound to its rule; keeping a mark decides `delete` on the marked version | `internal/api/v1/cleanup_api.go` (`cleanupDecide`, `cleanupRun`, `KeepCleanupMark`), `internal/cleanup/service.go` |
| Audit: every read needs `audit:read`, records `audit.read`; an export records `audit.exported` before the first byte; CSV cells go through `csvSafe`; the row of a single export is verified before its ID reaches `Content-Disposition` | `internal/api/v1/audit_api.go`, `audit_rows_api.go`, `audit_source.go` |
| Delivery rules and requests: reader, writer and decider checks; rule and request IDs are bound to the repository's ID in the store queries; a withdrawal is bound to the caller's principal; askers' identities are hidden from non-managers | `internal/api/v1/delivery_rules_api.go`, `delivery_requests_api.go` |
| Mirror: read and run decided per repository with `hiddenOr` and `exposed`; a run by a caller without the configuration right is limited to one in ten minutes | `internal/api/v1/mirror_api.go` |
| Download syncs: every act needs `manage`; a sync's ID is bound to the repository | `internal/api/v1/download_syncs_api.go` |
| Cache entries: list needs read-config with exposure or `manage`; invalidate and delete by declaration | `internal/api/v1/cache_api.go` |
| Deprecation and Debian coordinates: `deploy` or `delete` decided per package before the repository is looked up; ownership enforced in the write's transaction | `internal/api/v1/deprecation_api.go`, `deb_coordinates.go` |
| Public reads of package contents, dependents and Ansible documentation run under the caller's read scope; virtual members are filtered by what the caller holds; wiki parts need `MayReadWiki`; limit, offset, depth and query terms are bounded; prose goes through the readme sanitiser | `internal/api/v1/deb_contents.go`, `dependents_api.go`, `ansible_docs.go`, `docs_search_api.go` |
| The list of import tasks of a virtual repository's target is empty for a caller who may not read the target | `internal/api/v1/ansible_tasks.go` |
| Claims: read by declaration; a write needs `manage`, recent authentication and `If-Match`; a global claim needs `repositories:write-config` | `internal/api/v1/claims_api.go` |
| Avatars: owner-rights gate, type and size bounds before the read, sandboxing headers on the image; removal of another user's avatar needs `identities:write` | `internal/api/v1/avatar_api.go` |
| File links: create and reveal only from a signed-in session with recent authentication; reveal only to the creator while it still holds the right; a link is fetched by repository and ID and then `mayLink`; 404 for a link of another repository; the list is capped; any manager revokes | `internal/api/v1/file_links_api.go` |
| Endpoints: read and write by declaration with recent authentication; the exposure check decides `read` on the repository the body names and filters versions through the read scope; lists capped at 1000 | `internal/api/v1/endpoints_api.go` |
| Malware finds and blobs are filtered through the caller's read scope per row and path; the controller hides replica addresses from callers without the internal right; releases need `vulnerabilities:triage` and `content:metadata-read` | `internal/api/v1/malware_api.go`, `malware_controller_api.go`, `malware_lists.go`, `malware_member.go` |
| Encryption status answers key IDs and counts only, no key material | `internal/api/v1/encryption_api.go` |
| Limits: an assignment's ID is found only at the place of the path (`findRule` with `samePlace`); a repository's place is read by the project and key of the path the declaration decided on; a Bastion's place needs `limits:read` or `limits:write`; a rule written without `limits:write` is marked capped and checked against the cap; `every administrator` only at the instance; figures, note and key lengths validated; settings need recent authentication and `If-Match`; the project maximum needs `limits:write` | `internal/api/v1/limits_api.go` (`limitPlace`, `findRule`, `checkRule`, `capCheck`), `limits_names.go` |
| Ceilings of a remote repository: `repositories:write-config` or Owner of the path's project; the repository is read under that project; values at least 1 | `internal/api/v1/limits_api.go` (`ceilingsOf`, `ReplaceLimitCeilings`) |
| Index state: `read` by declaration; the wait is bounded by the count of units, the format's maximum and nine tenths of the handler bound; a virtual repository's member release dates go to readers of its configuration only | `internal/api/v1/index_state.go` |
| The served OpenAPI document sets `servers[0].url` through `json.Marshal`, so a base URL cannot break out of the scalar | `internal/api/v1/document_served.go` (`spliced`) |
| Answers that can hold a secret are never compressed; an undeclared token in an answer is sent uncompressed and logged | `internal/api/v1/answer_marks.go` (`AnswerStage`) |
| The stages of a failed download show the exchange through `exchangeView` with what the caller may read (redirect host and address only to who reads them) | `internal/api/v1/downloadstages.go` |
| The repository guide decides through `requestHolder`; a virtual repository is named only when the caller reads it; certificate URLs only where a certificate subject reads the repository | `internal/api/v1/guide_api.go` |
| Backup runs, summary and verifications need `settings:read`; the answers hold counts, times, IDs and states, no location secrets | `internal/api/v1/backups_api.go` (skimmed, see Not covered) |
| The streamed connection test only renders `outbound.Stage`; the exchange type documents a URL without query values, redacted credential headers and a capped body | `internal/api/v1/conntest_stream.go`, `internal/outbound/conntest.go:58` |
| The attestation of a file: the path is checked, the item is read through the files service with the caller (a path the caller may not read is 404), the bundle is fetched by the item's own repository ID and path, the file name goes through `strconv.Quote` into `Content-Disposition`, `nosniff` and `private, no-cache` are set | `internal/api/v1/attestation_api.go` |
| Ansible tombstones: list and clear need `manage` by declaration; `ansibleTarget(…, false)` admits a local Ansible repository only; the version is validated; the clear is bound to the repository ID and audited in its transaction | `internal/api/v1/ansible_tombstones.go` |
| A signature posted through a virtual repository is decided on the deployment target (deploy on the version's archive path, the target's patterns) after the dispatcher's decision on the virtual repository; the body is bounded at 80 KiB; a version takes at most 16 signatures; the version row is locked and its digest compared before the insert | `internal/api/v1/ansible_signatures.go`, `internal/formats/ansible/virtual_gate.go:42`, `internal/formatdata/ansible/signatures_store.go:76` |
| Download link settings: read `settings:read`, write `settings:write` with `If-Match`; only the addresses a write changes are validated again, with the host rule; the switch for signed-in callers answers a boolean and format names only | `internal/api/v1/download_links_api.go` |
| The test link: `settings:write`; the address is parsed and checked against the host rule before anything is written to the store; the probe's key has a random suffix under a fixed prefix; the link lives a fixed time | `internal/downloadlinks/testlink.go:62` |
| Backups: four reads, `settings:read` by declaration; `operation`, `state` and `trigger` are checked against fixed sets; the cursor is a parsed time and UUID; the answers hold run rows, counts and the target's name, no credential | `internal/api/v1/backups_api.go` |
| Migration status: `settings:read`; the answer holds step versions, names, classes and times of the answering replica | `internal/api/v1/migrations_api.go` |
| Legal pages: public by decision (R-AUTH-037); the locale is checked against two values; the HTML is rendered at start from the installation's texts, no request input reaches it | `internal/api/v1/legal_api.go` |
| An external caller issues no technical token and no CI mapping; the refusal comes before any lookup | `internal/api/v1/external_issue.go` |
| The idempotency cleanup is a scheduled job without request input | `internal/api/v1/cleanup.go` |
| A repository's cleanup rule is looked up by repository ID and key (`COALESCE(repo_id, 0) = $1`), so a repository path never reaches an instance-wide rule for a write, a run or an exception; a repository rule that names `spec.formats` or `spec.repositories` is refused, also in the preview of a draft; a run of an instance-wide rule answers 404 to a caller without the role `admin` | `internal/api/v1/cleanup_api.go:302`, `:830`, `internal/meta/postgres/queries/cleanup.sql:20`, `internal/cleanup/validate.go:259`, `internal/cleanup/draft.go:90` |
| Limits: a built-in rule is refused at delete; a capped rule with an unlimited figure against a finite cap is refused (`capCheck`); a rule's `who` is immutable on replace; a repository's place is read under the project of the path; rules of deleted users, groups and technical tokens are removed by `limits-cleanup` | `internal/limits/store/store.go:487`, `internal/api/v1/limits_api.go:660`, `:842`, `:376`, `internal/meta/postgres/queries/limits_usage.sql:248` |
| The format guide is public behind the anonymous gate; format, class and client are checked against the format's own lists; a snippet or section that holds a token shape fails the answer; the repository guide names a virtual repository only if the caller reads it | `internal/api/v1/guide_api.go:160`, `:299`, `:352`, `:124` |
| Cache: the list needs `repositories:read-config` with exposure or `manage`; the deletion needs `delete` by declaration, a disabled remote repository, one job per repository and is audited in the job's transaction | `internal/api/v1/cache_api.go:140`, `:261` |
| File links (read again, round 1 holds the row): a link is fetched by repository ID and link ID, then `mayLink` on its path; reveal needs a session, the creator and an active link; a deleted creator leaves the link without access | `internal/api/v1/file_links_api.go` |
| Index state: a virtual repository refuses `waitFor`; at most 64 units per read; member release dates go to readers of the configuration only | `internal/api/v1/index_state.go:188`, `:213`, `internal/formats/indexbuild/waitfor.go:10` |
| Jobs (read again for SEC-021): a caller without `settings:read` sees a job only if `created_by` is its principal; cancel refuses a narrowed token | `internal/api/v1/jobs_api.go:127`, `:241`, `:317` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/limits` beyond `NewIndex` and `resolveAt` lines 296 to 330 (`Index.CapFor`, `Index.EffectiveOf`, `apply`): whether a capped rule is clamped again at enforcement | Module 10's package; only what the two limits findings needed was read |
| `internal/cleanup/run.go` (the executor: how a repository rule's selection is bound to its repository ID at run time), `dispatch.go`, `served.go`, `cachedtags.go`, `select.go` | Module 10's package; `service.go` 148 to 218, `marks.go` 47 and 272, `validate.go` 255 to 300 and `draft.go` 90 to 124 were read |
| The request limits and any bound on parallel requests in front of `GET …/index` for an anonymous caller | Module 1; decides the size of the index wait finding |
| `internal/outbound` and the callers of `streamConnectionTest` (`upstream_api.go`, `agent_api.go`, `ci_issuers_api.go`) | Modules 9, 5 and 15, as in round 1 |
| `internal/files` (`LinkTarget`, `MayLink`, `ItemInfo`, `Delete`, `Stats`), `internal/filelinks`, `internal/downloadlinks` beyond `testlink.go:62-99` | Module 10 |
| `remote_downloads_api.go` helpers used by `download_syncs_api.go` and `downloadstages.go`; the `upstreamUrl` of a cache entry (whether a stored upstream address can hold a credential in its query) | Modules 5 and 9 |
| The Ansible protocol route of an import task through a virtual repository | Format code, module 8 or 18 |
| `internal/api/v1/document.go` (function bodies) | Reads the embedded OpenAPI document only, no request input |
| `internal/api/v1/ansible_docs.go` rendering helpers (lines 380 to 455 and 565 to 955) | Round 1 lists the file as read; not read again in this round |
| What each job kind writes into `result` and `error` of a job (the open part of SEC-021) | Job kinds live in other modules' packages |
| `SetLimitProjectMaximum` passes `overrides` to the store without `Figures.Validate`; whether the store or the index refuses invalid figures was not traced | Needs `limits:write` (administrator); `internal/limits` is module 10 |

## Notes

**Round 1.**

- Every operation of the scope has a declaration in `api/openapi.yaml`; the shared step (`authorize.go`) enforces it before
  the handler. Operations declared `authenticated` or `public` decide in the handler; each of those in scope was traced
  and is listed under "Checked and found sound" or in the findings.
- OpenPGP signatures of Ansible collections accept whatever key algorithm the signer used, RSA included. The ecosystem
  forces the format; restricting the accepted algorithms at verification is a question for the signature store's module.
- `whoOf` of the limits answers 404 for an unknown user or group name and so tells a project Owner whether a name exists;
  an Owner manages members by name anyway, so this is no finding.
- The index state answers the `reason` of a failed index build to every reader of the repository; the text comes from the
  build and was not traced for internal details.
- `docs/projektplan/SECURITY_REPORT.md` was not opened, as the task asks.
- Two helper lists were written beside this file in the scratchpad (`m04-ops.txt`, `m04-handlers.txt`); nothing in the
  repository was changed and nothing was built or run.

**Round 2.**

- The virtual path of [SR-081](#sr-081),
  which round 1 left as a suspicion, holds: `ansible.SignatureTarget` (`internal/formats/ansible/virtual_gate.go:42`)
  calls `Host.Authorize` only, and `Host.Authorize` (`internal/formathost/host.go:341`) decides the action and the
  include and exclude patterns; the ownership rule is the separate `Host.CheckOwnership` (`host.go:484`), which the
  publish calls (`internal/formats/ansible/publish.go:86`) and the signature path does not.
- The failure reason of a virtual Debian suite is `<reason>: <member name>` (`internal/formatdata/deb/build.go:195`,
  `virtual_build.go:44`) and goes to every reader of the repository (`index_state.go:117`), while the same handler
  gives the members' release dates to readers of the configuration only. A virtual Debian repository serves its
  members' files below `members/<memberKey>/`, so a reader of its index knows the member keys anyway; no finding.
- `SetLimitProjectMaximum` (`limits_api.go:1324`) does not run `Figures.Validate` on the overrides, as `checkRule`
  does for a rule. The operation needs `limits:write`, so this is a robustness question for module 10, not a finding.
- `GetItem` and `ListChildren` show a file's scheduled deletion (mark ID, rule key, scope, execution time) to every
  reader of the file (`cleanup_api.go:1015`); specified in Q-STOR-798 and needed for the "keep" action, no finding.
- Nothing in the repository was changed, nothing was built or run; the two helper lists of round 1 in the scratchpad
  were read.
