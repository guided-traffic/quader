# Security fixes · Low findings · group `authz`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-PROJECT-1 | SRL-PROJECTREAD-1 |
| SRL-OWNER-1 | SRL-OWNERORACLE-1 |
| SRL-EXPLAIN-1 | SRL-EXPLAINHIDDEN-1 |
| SRL-VIS-1 | SRL-VISDEFAULT-1 |
| SRL-WIKI-1 | SRL-WIKIGATE-1 |
| SRL-NAMES-1 | SRL-PATTERNFOLD-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-071 | An anonymous caller tells an existing project key from a missing one by GET /projects/{key} | holds as reported | fix | SRL-PROJECTREAD-1 |
| SR-072 | An Owner's policy write and validation tell another project's service account from a missing principal | holds as reported | fix | SRL-OWNERORACLE-1 |
| SR-073 | The explanation of a caller's own access is decided without the exposure of the endpoint it arrives on | holds as reported | fix | SRL-EXPLAINHIDDEN-1 |
| SR-074 | A wiki read addressed to a virtual repository is admitted by the artifacts gate alone | holds differently | fix | SRL-WIKIGATE-1 |
| SR-075 | A holder of identities:write alone reaches the role Owner of a project through a member group | holds as reported | document | documented, no code (written by SRL-OWNERORACLE-1) |
| SR-076 | A stored default level public is given to new projects and repositories while public is unavailable | holds as reported | fix | SRL-VISDEFAULT-1 |
| SR-077 | An Owner's remote write tells the names of client certificates and outbound proxies, and a certificate's hosts | holds as reported | fix | SRL-OWNERORACLE-1 |
| SR-078 | An Ansible name pattern with an upper-case letter is not folded and matches no name | holds as reported | fix | SRL-PATTERNFOLD-1 |
| SR-079 | An anonymous caller reads the Owner references and the creator of every public project | holds as reported | fix | SRL-PROJECTREAD-1 |

## Packages

### SRL-EXPLAINHIDDEN-1: On an endpoint with exposure rules, Explain access no longer describes a repository that the endpoint hides.

- **Findings:** SR-073
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. In Ownership.Explain, after the repository is looked up: when the repository exists and the request's own endpoint does not expose it to the caller (Engine.ExposedOn(idx, caller, [repository]) is empty, asked with the original caller, not the explained subject), the explanation takes the existing branch of a missing repository. For every caller (the holder of policies:read and identities:read included) and for self, principal and token explanations alike. Reason: R-EP-013 and R-EP-014 bind every subject, and lists and reads of the same endpoint already answer 404.
  2. The body's `endpoint` keeps its meaning (the what-if exposure of a named endpoint); nothing else of the explanation changes. On an endpoint without rules ExposedOn returns the key and nothing changes.
  3. The answer for a hidden repository equals the answer for a missing one byte for byte: decide it before the package name is normalized with the repository's format, or show by the test that the two are equal.
  4. ExposedOn counts the metric of a hidden item; that is the right count here (a hidden item was asked for).
- **Where:** internal/authz/explain_service.go (Explain)
- **Tests:** Unit, internal/authz/explain_test.go beside TestR_AUTHZ_024_ExplainGate (its fixture has the endpoint customers with a rule on npm-internal), bytes, milliseconds: a caller on customers explains, without naming an endpoint, a repository it reads elsewhere and customers does not expose, and gets the same explanation as for a repository that does not exist; once as a plain caller explaining itself, once as a holder of policies:read and identities:read explaining another principal; the same callers on an endpoint without rules get the known repository. No integration test. CI gain: milliseconds.
- **Gate:** IT=authz endpoints api
- **Docs:** docs/spec/authorization.md R-AUTHZ-024 (who may ask about what: the request's endpoint decides whether the repository exists for the asker), docs/security/endpoints-and-exposure.md (the explanation among the management reads the ceiling binds), docs/security/permissions.md (the explainer's paragraph).
- **Depends on / collides with, by its decider:** Collides with SRF-EXPLAIN-1 (queued, last of the queue) on internal/authz/explain_service.go: another function (mappingOf), the later landing rebases. Note the similar name: SRF-EXPLAIN-1 is the plan's package, this is SRL-EXPLAIN-1.
- **What a user or administrator notices:** On an endpoint with exposure rules, Explain access answers for a repository the endpoint hides as for a missing one, for administrators too; they ask from an endpoint without rules.
- **Shares files with** (not built side by side): SRF-EXPLAIN-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-073** (holds as reported): The explanation of a caller's own access is decided without the exposure of the endpoint it arrives on

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the request's endpoint decides existence, for everyone | In Explain, a repository the request's own endpoint does not expose (ExposedOn for the original caller is empty) takes the existing branch of a missing repository. The endpoint in the body only narrows further. | On a restricted endpoint a hidden repository explains as missing. On an endpoint without rules nothing changes. | One condition; the same rule R-EP-014 gives lists and reads, for administrators too. | An administrator must ask from an unrestricted endpoint. ExposedOn also counts a metric, which the builder has to look at. |
  | B: the report's fix, own questions only | readsRepository is asked with the original caller for callers without the full right. | As A, but holders of the configuration read still see hidden repositories. | Smallest change. | Leaves the explanation wider than the read of the same repository on that endpoint. |
  | C: document as a gap | Say in endpoints-and-exposure.md that the explanation ignores the endpoint it is asked on. | None. | No code; the caller holds the rights anyway. | The endpoint's promise that a hidden repository looks missing stays broken. |

  **Chosen:** Package SRL-EXPLAIN-1: in Ownership.Explain a repository that the request's own endpoint does not expose to the
  caller (ExposedOn for the original caller returns nothing) takes the existing branch of a missing repository, for every caller
  and every kind of explanation. The endpoint in the body stays the what-if it is. Not a ride with SRF-EXPLAIN-1: that package
  is last in the queue and may end without a code change.

  **Why:** One condition, and it is the rule R-EP-014 already gives lists and reads for everybody. The report's narrower fix
  would leave the explanation wider than the read of the same repository on the same endpoint.

  **Checked in the code by the decider:** internal/authz/explain_service.go: explainSubject returns
  caller.explained(eq.Endpoint) (:179, :269), which replaces the request's endpoint by the body's, none when absent; the hiding
  test (:117) runs readsRepository on that subject and is skipped for in.full and for every explanation of another principal or
  token. ExposedOn (ceiling.go:81) is what lists and GetRepository apply to every caller, configuration readers included
  (repositories_api.go GetRepository, R-EP-013/014). The pre-assessment is right in substance; its phrase 'callers with the
  configuration read' is wrong: the skip is in.full, which is policies:read and identities:read, and the same holds for
  explanations of others. Confirmed by reading only, no run.


### SRL-PROJECTREAD-1: Without signing in, nobody can find out which project keys exist or read the names of a public project's Owners and creator.

- **Findings:** SR-071, SR-079
- **Size:** M (up to a day)
- **Wave:** 1
- **Landed:** 2026-12-23 (Q-AUTHZ-469, Q-AUTHZ-470), released by the owner with "Vorschau Projektnamen freigeben". What was
  built is the rule settled across the groups: `owners`, `createdBy` and `updatedBy` are shown to an internal caller at the main
  installation's own door, to a member and to a holder of `projects:read`; `managedBy` to the last two only. Withheld members
  are `null` and stay required.
- **What is built:**
  1. Gate before lookup (SR-071): GetProject and GetProjectStorageQuota call anonymousGate before the project is read (in the quota handler before quotaProject). Reason: the order of every other handler; a stored and a missing key then answer the same 401 and cost no database read.
  2. Names by who asks (SR-079), in toProject, the one place every Project answer is rendered: projectReads gets whether the caller is signed in (from the request's principal). owners is set only for a signed-in caller; createdBy and updatedBy only where rd.members(key) holds (member or projects:read); GetProject and the write answers attach managedBy under the same condition and skip the marker read otherwise. Absent, never empty or "".
  3. The fallback of projectFigures after a committed write (projectReads{}) marks the caller as signed in, since no write is anonymous, so that answer keeps owners.
  4. api/openapi.yaml, schema Project: owners, createdBy and updatedBy leave `required`; each description says who gets it. Regenerate the Go and the web types. No alias and no empty default (pre-alpha rule).
  5. Callers of the generated type: internal/tfprovider/project_data.go reads an absent owners as an empty list; web projects-home.ts ownerSummary and project-settings.ts read an absent list as empty; repository-list.ts already shows the description alone when there are no owners.
  6. A decision block for the rule (next free Q-AUTHZ identifier, reserved by the orchestrator) with the three options, noting that it narrows the agent-decided Q-UI-323 for visitors without an account.
  7. UI: the visible change is the missing sentence for an anonymous visitor. Render the repository list of a public project and the project list as a visitor without an account, both schemes, wide and narrow, and look at them (rules.md hard rule 11).
- **Where:** internal/api/v1/projects_api.go (GetProject, toProject, projectReads, projectFigures), internal/api/v1/storage_quota_api.go (GetProjectStorageQuota); api/openapi.yaml (Project) and the generated code; internal/tfprovider/project_data.go; web/src/app/features/projects/projects-home.ts, project-settings.ts, web/src/app/features/repositories/repository-list.ts
- **Tests:** Unit, internal/api/v1 (fixture of projects_visible_test.go / projects_api_test.go, in-memory project service), bytes, milliseconds each: (a) anonymous caller with PublicContent false: GET of a stored and of a missing key answer the same 401 body and the project service's Get is not called; the same for the storage quota. (b) a public project with an Owner user and an Owner group, PublicContent true: list and get as anonymous carry none of owners, createdBy, updatedBy, managedBy; a signed-in non-member carries owners only; a member carries all. Web unit (one spec case, milliseconds): a project without `owners` renders the description alone in the repository list's header line. tfprovider: one unit case for an absent owners list if the existing tests do not reach it. No integration test, no e2e. CI gain: under 1 s in the unit jobs.
- **Gate:** IT=projects quota api tfprovider; the OpenAPI and generated-code checks; renders: repository list of a public project and the project list, as a visitor without an account and as a signed-in reader
- **Docs:** docs/spec/authorization.md (R-AUTHZ-026's table of what a Project carries to whom: the owners row, a new row for createdBy, updatedBy and managedBy; R-AUTHZ-035 rule 8; the new decision block), docs/spec/api-and-ui.md (Q-UI-323: a line that the sentence is for signed-in readers; R-API-047), docs/decisions.md index, docs/security/visibility.md (what public gives a caller without a credential: no names of a project's people), docs/manual: the page that describes a project's repository list and the API reference, if they mention the Owners line.
- **Depends on / collides with, by its decider:** None must land first. api/openapi.yaml is edited by several queued packages in other places (the later landing rebases). Shares no file with a package in work.
- **What a user or administrator notices:** A visitor without an account sees no Owner names under a public project and gets 401 for every project key while nothing is public. Signed-in readers still see whom to ask. API clients: owners, createdBy and updatedBy of a project are optional; non-members no longer get createdBy, updatedBy and managedBy.
- **Settled across the groups (this holds where it differs from the points above):** No merge. Settled between groups (who reads a person's name, and how a withheld member looks): owners, createdBy and updatedBy go to an internal caller at the main installation's own door (internalCaller of internal/api/v1/malware_controller_api.go: R-AUTHZ-030, not through a Bastion) or to a member of the project, not to every signed-in caller: an external user who is no member is an outsider like a visitor without an account. managedBy stays as decided (member or projects:read). A withheld member is null and stays in `required` (the API's members are required and nullable throughout, as scannerInstance of Q-MAL-131), so point 4 becomes: the three members become nullable, null means 'not shown to you', an empty owners list keeps meaning 'no Owner'; tfprovider and the web read null as empty.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-071** (holds as reported): An anonymous caller tells an existing project key from a missing one by GET /projects/{key}

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: gate before the lookup | In both handlers anonymousGate runs before the project is read, as in every other handler. | An anonymous caller gets 401 for every key, stored or missing, while nothing is public. Signed-in callers notice nothing. | Two moved lines, one rule for all handlers, also saves the database read. | Nothing found. |
  | B: document as a gap | Name the key oracle in the security page on visibility. | None. | No code. | The fix is smaller than the text, and the two handlers stay the exception among about 17. |

  **Chosen:** Package SRL-PROJECT-1: in GetProject and GetProjectStorageQuota the anonymous gate runs before the project is read
  (in the quota handler before quotaProject), as in every other handler.

  **Why:** Two moved calls restore the order every other handler has, and save a database read per unauthenticated request.
  Nothing speaks against it.

  **Checked in the code by the decider:** Read internal/api/v1/projects_api.go GetProject (svc.Get at :530, anonymousGate at
  :534) and storage_quota_api.go GetProjectStorageQuota (quotaProject -> svc.Get, then the gate at :60); anonymousGate
  (repositories_api.go:81) answers 401 while PublicContent is false. I read the other 19 call sites of anonymousGate: all ask it
  before any lookup that depends on the key (only parameter parsing comes first). The pre-assessment is right.

  **SR-079** (holds as reported): An anonymous caller reads the Owner references and the creator of every public project

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: names by who asks | An anonymous caller gets none of the four fields. A signed-in caller gets owners; createdBy, updatedBy and managedBy go only to who may list the members. The fields become optional in the schema, absent and not empty. | A visitor without an account sees no names. Signed-in people still see whom to ask. | Keeps the purpose of Q-UI-323, which needs an account anyway, and uses a rule the handler already evaluates. | API schema, generated code and the UI's handling of an absent list change; the UI change has to be rendered. |
  | B: only the anonymous caller loses them | Anonymous gets none of the four, signed-in callers all as today. | As A for visitors, no change for signed-in callers. | Smaller rule, closes the finding. | Every external user still reads creator, last editor and pipeline of each public or internal project. |
  | C: document as a gap | Say in visibility.md that a public project shows its Owners' names. | None. | No code; some public registries show maintainers. | The names are sign-in names, and wikis already hide them from anonymous readers. |

  **Chosen:** Package SRL-PROJECT-1, option A: the Project answer names people by who asks. A caller without a credential gets
  none of owners, createdBy, updatedBy and managedBy. A signed-in caller who sees the project gets owners (Q-UI-323). createdBy,
  updatedBy and managedBy go only to a caller who may list the members (a member, or projects:read). The members are absent, not
  empty; the schema makes them optional.

  **Why:** The names are sign-in names of the accounts with the most rights in a project, readable from the internet without a
  rate limit. 'Whom to ask for access' needs an account, so the purpose of Q-UI-323 is kept; creator, last editor and pipeline
  have no use for a non-member and no screen shows them. The schema and the UI change either way, so the narrower rule for
  signed-in callers costs one condition more than option B.

  **Checked in the code by the decider:** toProject (internal/api/v1/projects_api.go:50) writes owners, createdBy and updatedBy
  for every caller; GetProject adds managedBy (:558), which the report does not name. levelAdmits answers true for every caller
  on a public project, and both operations are public in the declaration. The UI shows the names to a visitor without an account
  today: repository-list.ts:246-249 builds 'Ask <owners> for access or a new repository.' for everybody who is not administrator
  or more than a reader. The pre-assessment is wrong on one point: Q-UI-1004 and Q-UI-1006 do not keep names from anonymous
  readers; they chose the username over the display name, and a file's creator is still shown to every reader. The precedents
  that do keep an administrator's name from an anonymous caller are Q-VULN-280 and Q-MAL-131 (and SR-225 asks the same for
  releases). Q-UI-323 was decided by the development agent for 'a plain user', not by the owner for visitors.


### SRL-WIKIGATE-1: A NuGet package's README is served only to who may read the wiki of the repository that holds it, also through a virtual repository.

- **Findings:** SR-074
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. NuGet's handleEmbedded, for the file readme only: after Authorize it asks rq.Host.WikiReadable for the package's target and answers the 404 of a missing resource when it says no. Icon and licence stay artifacts metadata (R-NUGET-024).
  2. virtualEmbedded, for the readme: each member's request is asked WikiReadable first; a member whose wiki the caller may not read is passed over as a miss, and the next member that holds the package answers. Same pattern as ansible/handlers_docs.go. The gate of the virtual repository in evaluateWith is not touched (Q-AUTHZ-274).
  3. Format kit, check 15 (checks_wiki.go): a content case whose route is declared Wiki is no longer skipped. It is served for a caller who may not read the wiki (WikiDenied) and fails when the answer holds a wiki sample. The kit's Host answers Authorize for a target with the wiki part as refused under WikiDenied, as WikiReadable already does, so a format may use either form. The test format gets a variant whose Wiki route does not ask, to show the check fails on it.
  4. The comment in checks_wiki.go and the rule text of R-ARCH-010 check 15 say why: the dispatcher's coarse check names no package and, for a virtual repository, decides the artifacts gate only.
- **Where:** internal/formats/nuget/handlers_embedded.go; internal/formats/formattest/checks_wiki.go, internal/formats/formattest/host.go (Authorize under WikiDenied), internal/formats/formattest/testformat/format.go (the failing variant)
- **Tests:** Unit, the format kit (runs for every format; only Ansible and NuGet declare a Wiki route today): one served case per Wiki route, bytes, well under a millisecond per format; the kit's own test that the non-asking variant of the test format fails check 15. Unit, internal/formats/nuget with the kit's host: a virtual repository over two members that hold the package, the first with the wiki denied: the README comes from the second; with both denied 404; icon and licence unaffected. Bytes, milliseconds. No integration case and no client run: NuGet clients read the README through the same route and a 404 is what they get for a package without one. CI gain: milliseconds in the unit job.
- **Gate:** IT=nuget virtual ansiblelocal ansiblevirtual; the full unit run (every format's kit)
- **Docs:** docs/security/visibility.md (the paragraph on the README: the NuGet route decides the wiki at the package and at each member; the sentence that the dispatcher alone refuses goes), docs/spec/authorization.md R-AUTHZ-034 and one sentence at R-AUTHZ-035 rule 5 (a virtual repository's own wiki level decides nothing; content is decided on the member), docs/spec/architecture.md R-ARCH-010 check 15, docs/spec/formats/nuget.md R-NUGET-024, docs/developer page on the format kit's checks.
- **Depends on / collides with, by its decider:** Collides with SRF-OWN-1 (in work) and SRF-HOST-1 (queued) on internal/formats/formattest/host.go and formattest/testformat/format.go, and with SRF-BASKIT-1 on the kit in another file: land after SRF-OWN-1, the later landing rebases. No shared file with SRF-NUGET-1 (nuget/remote, handlers_remote.go).
- **What a user or administrator notices:** The README of a NuGet package answers 404 through the protocol for a caller who may read the package and not the wiki; through a virtual repository the README of the next member with an open wiki is served. Nothing changes where the wiki level equals the artifacts level.
- **Shares files with** (not built side by side): SRL-SEARCHGUARD-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-074** (holds differently): A wiki read addressed to a virtual repository is admitted by the artifacts gate alone

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the host carries the part for every wiki route | coordinate in internal/formathost/host.go:302 sets the wiki part when the route is marked Wiki, and descriptorOf (formathost/virtual.go:88), virtual.Descriptor and the plan's coordinate carry it. Authorize and Plan then decide the wiki, and members with a closed wiki are left out. | The NuGet README of a closed wiki answers as missing or refused; in a virtual the next member with an open wiki serves it. | No handler has to remember; a future format with a wiki route is covered. The route table already carries the mark. | Touches the shared host, so all formats' virtual areas are in the gate. The builder must check the populate decision in MemberUsableOn with the part set, since a fill of a remote is decided with the same coordinate. |
  | B: NuGet only | The handler sets the part in its target and asks WikiReadable for each member. | As A, for NuGet. | Smallest blast radius; the same pattern as Ansible and VSX. | The next format can forget it again. |
  | C: document as a gap | Say in visibility.md that the NuGet README follows the artifacts level. | None. | The README is readable from the package anyway. | visibility.md:193 says the dispatcher refuses it, and a client-visible setting would silently not hold for one format. |
  | D: the report's fix, the part in the virtual's gate | The gate asks the virtual's own wiki level. | A virtual with a closed wiki hides the wikis of all members. | The virtual's wiki level would mean something. | Contradicts Q-AUTHZ-274 and does not close the NuGet route. |

  **Chosen:** Package SRL-WIKI-1, a variant of option B with the kit holding the rule: (1) NuGet's README route asks
  Host.WikiReadable for the package it serves, and in a virtual repository for each member's request, and skips or answers 404
  where it says no, exactly as Ansible's documentation route does. Icon and licence stay artifacts metadata. (2) Check 15 of the
  format kit no longer skips a route declared Wiki: it serves it for a caller who may not read the wiki and fails on a wiki
  sample in the answer. The gate of the virtual repository is not changed.

  **Why:** The rule already stands in ansible/wikigate.go; NuGet did not follow it and the kit looked away. The handler fix is a
  few lines in one file; the kit check keeps the next format from forgetting, at no cost per format. Option A (the part through
  the shared host and the plan) touches every format's virtual path and the populate decision, where a wiki coordinate with
  populate is refused as a programming error: more risk than a README that also lies in the .nupkg (H-880) is worth. The
  report's fix contradicts Q-AUTHZ-274.

  **Checked in the code by the decider:** evaluateWith (internal/authz/decide.go:609-651) asks the gate of a virtual repository
  without the part and skips the read on it: decided (Q-AUTHZ-274, R-AUTHZ-035 rule 5), not the flaw. Only Ansible
  (routes.go:93) and NuGet (routes.go:107) declare a Wiki route. Ansible's handlers ask Host.WikiReadable for the target and for
  each member (handlers_docs.go:94, :127, :148). NuGet's handleEmbedded (handlers_embedded.go) authorizes a target without Part
  and never asks WikiReadable; virtualEmbedded serves the first member that holds the package. The dispatcher's coarse check
  (dispatcher.go:515) carries the wiki part but no package, so on a local or remote repository any grant in the repository
  passes it and the package is then decided by the artifacts level. The kit's check 15 skips Wiki routes (checks_wiki.go,
  'refused by the coarse check'), which is why nothing noticed. The pre-assessment is right. Grants are not split by part; only
  the level is, so the real case is a level reader, or a reader with a grant on another package, of a repository whose wiki
  level is below its artifacts level.


### SRL-OWNERORACLE-1: A refusal or a policy list no longer tells a project's Owner which users, groups, service accounts, client certificates and outbound proxies exist elsewhere in the installation, or who is in which group

- **Findings:** SR-072, SR-075, SR-077, SR-214
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built (the part `authz/SRL-OWNER-1`):**
  1. Policy writes (SR-072): one helper in internal/api/v1 replaces delegateWriteOpts and decides from who asks: holder of the capability -> no option; Owner of the project -> authz.AsProjectOwner(project); otherwise -> authz.AsDelegate(project). CreateProjectPermissionPolicy, Replace, Patch and Delete use it with policies:write. Reason: Q-AUTHZ-197 and Q-AUTHZ-199 are decided; AsProjectOwner had no caller.
  2. validate-policy: after mayValidate admitted the caller, a body with a project whose caller does not hold policies:read carries AsProjectOwner(project); the delegate branch stays.
  3. Owner paths (SR-072, second place): refuseOtherRepositoryAccount and refuseForeignAccount take whether the caller may be told. Without it they return exactly the problem ownerRef returns for a missing principal (pointer /owner, reason unknown, the same text). AddOwnerTx decides it with Engine.HoldsOn(idx, sub, identities:read). ResolveReservationOwner becomes a constructor that takes the flag; the claims handler (claims_api.go input()) sets it from s.holds(identities:read). Reason: the same rule as Q-AUTHZ-197; the holder of the capability can list the accounts anyway and keeps the helpful reason.
  4. Remote references (SR-077): a helper on repository.validation reports whether a field already holds outbound_path_restricted; checkClientCertificate (/remote/clientCertificate) and checkOutboundProxy (/remote/outboundProxy/mode) return before the lookup when it does. This covers create, update and the unsaved upstream test, which all run remoteWriteRules first; the test holds that order. An unchanged stored reference is still checked.
  5. Documentation only (SR-075, no code): the sentences named under that finding (H-394 widened to holders of identities:write; R-AUTHZ-011; the guard paragraph of permissions.md; the H-394 line of delegated-administration.md). Before writing, the builder confirms in internal/auth/principal/manager.go that an identity link on a user without a system role needs identities:write alone.
- **Where (the part `authz/SRL-OWNER-1`):** internal/api/v1/project_policies_api.go (the helper, the four writes), internal/api/v1/authz_api.go (ValidatePermissionPolicy), internal/api/v1/claims_api.go; internal/authz/ownership.go (refuseOtherRepositoryAccount, refuseForeignAccount, AddOwnerTx), internal/authz/reservation.go; internal/repository/outbound_proxy.go, internal/repository/validate.go (helper)
- **Tests (the part `authz/SRL-OWNER-1`):** Unit, internal/api/v1, milliseconds: a table over the helper's three cases (capability, Owner, delegate). Integration, test/integration/authz (API fixture, bytes, under 1 s each, in an existing area): (a) an Owner of project web without a policies capability validates, creates and replaces a project policy that names an existing account of project shop and one that names a missing account: same reason unknown and same detail shape; a holder of policies:read still reads outside_project. (b) a package owner without identities:read adds an existing account of another project and a missing one as owner: identical 422; with identities:read outside_project; the same pair for a claim reservation. Integration, test/integration/projects/owner_repositories_test.go (bytes, under 1 s): an Owner's create, update and unsaved test naming a stored certificate with a foreign host, a missing certificate, a stored proxy and a missing proxy answer the same errors[], holding outbound_path_restricted and neither unknown nor certificate_host_refused. The existing tests that expect outside_project on the owner paths for a plain caller are changed, not doubled. CI gain: about 3 s in the integration shards that hold authz and projects.
- **Gate (the part `authz/SRL-OWNER-1`):** IT=authz projects repository upstream roles api
- **Docs (the part `authz/SRL-OWNER-1`):** docs/spec/authorization.md (R-AUTHZ-019 and R-AUTHZ-026: the answer for an account outside the project or repository by caller; Q-AUTHZ-197's 'Applied' line names the owner paths and the wiring; H-394; R-AUTHZ-011), docs/security/permissions.md (the Write rules row, the Account grants row, the guard paragraph), docs/security/delegated-administration.md (principals of a project policy; what an Owner may name on a remote; the H-394 line), docs/spec/repositories-and-proxy.md where R-REPO-034 and R-REPO-037 describe the reference checks. No manual page: nothing a plain user does changes.
- **Depends on / collides with, by its decider (the part `authz/SRL-OWNER-1`):** None must land first. SRF-KEEP-1 (queued) edits internal/repository/delegated.go and may add cases to test/integration/projects/owner_repositories_test.go: different functions, the later landing rebases. SRL-EXPLAIN-1 and SRL-PROJECT-1 edit docs/spec/authorization.md and docs/security/permissions.md in other sections.
- **What a user or administrator notices (the part `authz/SRL-OWNER-1`):** An Owner without a policies capability, and a package owner without identities:read, reads 'No principal ... exists' for a service account of another project. An Owner who names a client certificate or outbound proxy reads only that an administrator sets the field. Administrators notice nothing.
- **What is built (the part `sweeps-gates/SRL-POLICIES-1`):**
  - The rule (Q-AUTHZ-197, decided and unbuilt): a caller who lists a project's policies without `policies:read` learns nothing of principals outside what the policies name.
  1. `ListProjectPermissionPolicies` asks `s.holds(ctx, capPoliciesRead)`. Without it, `filter.ProjectOwner = true`: an unknown principal selects nothing instead of 422, and groups are not expanded.
  2. An explicit `expandGroups=true` from such a caller answers `403 forbidden`.
  3. The stale code names in Q-AUTHZ-197 (`ListFilter.Delegated`, `narrowPolicyList`) are corrected.
  - Not in this package: `AsProjectOwner` on the write and validation side (SR-072), the same cause in the same file.
- **Where (the part `sweeps-gates/SRL-POLICIES-1`):** `internal/api/v1/project_policies_api.go` (`ListProjectPermissionPolicies`), `api/openapi.yaml` (the text of `expandGroups` on this list) with the generated copies.
- **Tests (the part `sweeps-gates/SRL-POLICIES-1`):** Integration `authz`, one case beside the project tests on the running stack: an Owner filters by a missing user and by an existing user whose group a policy names (both 200 with an empty list), sends `expandGroups=true` (403); an administrator still gets 422 and the expansion. Four requests, bytes, well under a second. The service's cases stay in `internal/authz/project_oracle_test.go`. The unit harness of `internal/api/v1` has no policy service (it answers 503 there), so this is the cheapest tier.
- **Gate (the part `sweeps-gates/SRL-POLICIES-1`):** Integration `authz`, `api`, `conventions`; `generate-check`.
- **Docs (the part `sweeps-gates/SRL-POLICIES-1`):** Spec: `authorization.md` R-AUTHZ-021 (the filters), R-AUTHZ-026, Q-AUTHZ-197 (code names). Developer: `authorization.md`. The API reference follows the OpenAPI text.
- **Depends on / collides with, by its decider (the part `sweeps-gates/SRL-POLICIES-1`):** Whatever package takes SR-072 changes the same file (`policyWriteOpts`, the write handlers): not side by side.
- **What a user or administrator notices (the part `sweeps-gates/SRL-POLICIES-1`):** An Owner filtering by a principal sees the policies that name it directly; an unknown name gives an empty list. No screen sends `expandGroups` on this list.
- **Shares files with** (not built side by side): SRL-CLAIMOWNERS-1, SRL-AUTOCLAIM-1, SRF-KEEP-1, SRL-CURSOR-1
- **Settled across the groups (this holds where it differs from the points above):** Both parts build Q-AUTHZ-197 in internal/api/v1/project_policies_api.go, where delegateWriteOpts and policyWriteOpts both stand today. Each operation asks the capability it declares, as the parts have it: the four writes (create, replace, patch, delete) ask policies:write (authz's helper: holder no option, Owner of the project AsProjectOwner, otherwise AsDelegate); validate-policy and the list ask policies:read (validate: AsProjectOwner for a body with a project; list: without it filter.ProjectOwner = true, an unknown principal selects nothing instead of 422, groups are not expanded, an explicit expandGroups=true answers 403). The stale code names in Q-AUTHZ-197 are corrected once. The owner paths, SR-077 (remote references) and SR-075 (documentation only) stay as authz cut them. Gate: authz, projects, repository, upstream, roles, api, conventions, generate-check.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-072** (holds as reported): An Owner's policy write and validation tell another project's service account from a missing principal

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: wire the policies and close the owner paths | One helper beside delegateWriteOpts adds AsProjectOwner(project) when the caller lacks policies:write (policies:read for validate) and is no delegate; used by create, replace, patch, delete and validate. In ownership.go an account outside the project or repository answers unknown with the text of a missing principal unless the caller holds identities:read. | An Owner who names a foreign account reads that no such principal exists. Administrators keep the precise reason. | Applies the accepted decision Q-AUTHZ-197 as written and closes both places with the same rule. | An Owner who mistypes loses the hint that the account belongs to another project; the spec lines of authorization.md that document outside_project for owners need a change. |
  | B: policies only | Only the helper for the policy handlers and validate. | As A for policies; adding a package owner or a reservation still tells. | Smallest change that makes the documentation true for policies. | The same names stay readable through the owner paths. |
  | C: unknown for everybody | Drop the outside_project and outside_repository reasons altogether. | Administrators lose the helpful reason too. | One answer, no flag, least code. | Contradicts Q-AUTHZ-197, which keeps the reason for holders of the capability; UI wording for the reasons becomes dead. |

  **Chosen:** Package SRL-OWNER-1. (1) One helper in internal/api/v1 decides the option of a project policy write from who asks:
  holder of the declared capability -> none; Owner of the project -> authz.AsProjectOwner(project); otherwise ->
  authz.AsDelegate(project). Create, replace, patch and delete use it with policies:write, validate-policy with policies:read.
  (2) In internal/authz/ownership.go the two refusals of an account outside the repository or project answer exactly as ownerRef
  answers a missing principal (reason unknown, same text) unless the caller holds identities:read: AddOwnerTx asks
  Engine.HoldsOn, the claims handler passes the flag into the reservation's resolver.

  **Why:** Q-AUTHZ-197 is decided and documented as built; only its wiring is missing. The owner paths get the same rule so that
  the same names are not readable one operation further. The capability holder keeps the precise reason, as Q-AUTHZ-197 keeps
  it.

  **Checked in the code by the decider:** AsProjectOwner (internal/authz/validate.go:119) has no caller outside tests
  (internal/authz/project_oracle_test.go, test/integration/authz/projects_test.go:549). The project policy handlers pass
  policyWriteOpts and, for replace and patch only, delegateWriteOpts (project_policies_api.go:213, :291-294, :340-343); the
  delete passes no option; ValidatePermissionPolicy adds only AsDelegate (authz_api.go:381). projectRule (validate.go:571, :588)
  hides only when o.owner is set. Q-AUTHZ-197 decided the hiding, and docs/security/permissions.md and
  delegated-administration.md describe it as built. Second place read: ownerRef, refuseOtherRepositoryAccount and
  refuseForeignAccount (internal/authz/ownership.go:822-893), reached from AddOwnerTx and ResolveReservationOwner
  (reservation.go:141). The pre-assessment is right. It does not say that ownerRef already tells a package owner whether any
  user, group or own-project account exists (the add succeeds); only accounts outside the project or repository are the oracle
  here.

  **SR-075** (holds as reported): A holder of identities:write alone reaches the role Owner of a project through a member group

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: no code, say it | H-394, R-AUTHZ-011 and docs/security/delegated-administration.md state that whoever holds identities:write can become Owner of every project that has a group as Owner, and that the audit event shows it. | An administrator reads what the right really includes. Nothing changes in the product. | Matches R-AUTHZ-011 and H-22; managing groups is what the role is for. | The step stays possible. |
  | B: guard the membership change | changeMembers requires projects:write or Owner of each project the group is a member of. | A security-admin and a provisioning pipeline can no longer add a person to a team group that owns a project. | Closes the direct way. | Breaks the main job of the role and of provisioning; the same reach through an identity link of an Owner stays, so it is half a guard. |
  | C: widen the role guard to Owners everywhere | IdentityHoldsRole also counts project Owners. | A security-admin could not disable a leaver who owns a project. | One guard for all paths. | Blocks an act that security needs quickly. |

  **Chosen:** No code. Written with package SRL-OWNER-1: (1) H-394 in docs/spec/authorization.md is widened: a holder of
  identities:write in Quader (security-admin, a token with that scope, a provisioning pipeline) reaches the role Owner of every
  project that has a group as Owner or names a group with manage, by a membership or by an identity link on an Owner; the
  role-holder guard protects system roles only; the change is audited as group.members.changed or as the link, not as a change
  of the project's Owners. (2) R-AUTHZ-011's sentence that security-admin cannot change repository configuration gets the
  pointer to H-394. (3) docs/security/permissions.md, the paragraph on guardRoleHolder: one sentence that the guard does not
  cover a project's roles. (4) The H-394 line under 'What this does not cover' of docs/security/delegated-administration.md
  names identities:write beside the identity provider.

  **Why:** Every guard found removes the role's daily work (adding a person to a team group, disabling a leaver who owns a
  project) and still leaves the identity-link way open. The reach follows from decisions already made; what is missing is that
  the pages say it.

  **Checked in the code by the decider:** guardRoleHolder (internal/auth/principal/guards.go:24) asks IdentityHoldsRole, system
  role bindings only; changeMembers (groups.go:582-591) asks nothing else. R-AUTHZ-011 and Q-AUTHZ-69 limit the guard to holders
  of a system role by decision; H-22 accepts that one security-admin grants itself any content right; H-394 names the group's
  controller. All twelve call sites of guardRoleHolder guard role holders only, so by R-AUTHZ-011's own text identities:write
  can also put an identity link on a user who is Owner and sign in as that user. The pre-assessment is right. What is new
  against H-22: as Owner a security-admin changes the repositories' configuration, which R-AUTHZ-011 says the role cannot.

  **SR-077** (holds as reported): An Owner's remote write tells the names of client certificates and outbound proxies, and a certificate's hosts

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: no lookup for a refused field | checkClientCertificate and checkOutboundProxy return at once when the field already carries outbound_path_restricted. | An Owner reads only that an administrator sets this field, whether the name exists or not. An unchanged stored reference is still checked. | One small helper; covers create, update and the unsaved test; also saves the row locks. | Depends on the order of the checks, which the test has to hold. |
  | B: stop validation after the delegate rules | The collected errors are returned before any lookup. | An Owner sees other mistakes of the same form only in a second attempt. | Hard cut, hard to get wrong later. | Worse form errors, and the unsaved test needs its own cut. |
  | C: document as a gap | Name the oracle in delegated-administration.md. | None. | No code. | Host lists of internal systems stay readable for a fix of a few lines. |

  **Chosen:** Package SRL-OWNER-1, option A: checkClientCertificate and checkOutboundProxy return before the lookup when the
  validation already holds outbound_path_restricted at their field (a small helper on validation). A stored reference sent back
  unchanged is not refused by the delegate rule and is still checked.

  **Why:** It closes create, update and the unsaved test at the two functions they share, and the refused write takes no row
  lock. Not a ride with SRF-KEEP-1: that package is far back in the queue and edits another file (delegated.go).

  **Checked in the code by the decider:** internal/repository/outbound_proxy.go: checkClientCertificate and checkOutboundProxy
  look the name up for every caller and add unknown for a missing row, and certificate_host_refused with the certificate's whole
  host list for a host that does not fit. remoteWriteRules (delegated.go) adds outbound_path_restricted first in all three paths
  (createTx via createRules before checkInTx at service.go:375; updatedDocument :723 before :736; UpstreamTestUnsaved
  upstream.go:183 before :197), and v.err() returns every field. The pre-assessment is right.

  **SR-214** (holds as reported): The policy list of a project never sets the Owner's hiding, so its principal filter is an oracle

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: build what Q-AUTHZ-197 decided | In the handler, a caller without `policies:read` gets `filter.ProjectOwner = true`; an explicit `expandGroups=true` from such a caller answers 403. The capability question is the one `policyDelegate` already asks. With SR-072 the same mark goes on create, replace, patch and validate. | An Owner who filters by a principal sees the policies that name it directly; an unknown name gives an empty list. A holder of `policies:read` notices nothing. No screen sends `expandGroups` on this list. | The decision, the service code and its tests exist; only the call is missing. | An Owner can no longer find through this filter that a person holds a right by way of a group. |
  | B: change the decision and document it with H-392 | Remove `ProjectOwner`, widen H-392 by memberships and foreign service accounts. | None. | Less code. | Lets every project creator test the group membership of anyone, against R-AUTHZ-016 and a recorded decision. |

  **Chosen:** SRL-POLICIES-1. In the handler a caller without `policies:read` (an Owner or a delegated manager) gets
  `filter.ProjectOwner = true`; an explicit `expandGroups=true` from such a caller answers `403 forbidden`, as Q-AUTHZ-197
  decided.

  **Why:** A decided rule that lost its call; the service code and its tests exist. About ten lines.

  **Checked in the code by the decider:** `grep` over `internal` and `cmd`: `ListFilter.ProjectOwner` is set only in
  `internal/authz/project_oracle_test.go`. `ListProjectPermissionPolicies` (`internal/api/v1/project_policies_api.go:143`)
  builds the filter with `policyFilter` (`ExpandGroups: true`) for every caller; `policy_list.go` then answers 422 for an
  unknown principal and expands groups. Q-AUTHZ-197 chose the opposite and names code that no longer exists (`narrowPolicyList`,
  `ListFilter.Delegated`). Pre-assessment right. `s.holds(ctx, capPoliciesRead)` is the question `policyDelegate` already asks.


### SRL-PATTERNFOLD-1: An Ansible name pattern written with capital letters now matches the collections it names.

- **Findings:** SR-078
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. internal/formats/ansible/names.go Normalize: a string with a pattern character is lowered (strings.ToLower) and returned, as Terraform, NuGet and Ollama do; the comment 'A pattern is left as it is' goes. Reason: the contract of catalog.Names, and the pattern failed open as exclude, claim and pin.
  2. Format kit, names check (formattest/checks.go names()): for every sample spelling a pattern is made of its first half and '*'; it is folded as authz.fold does (Normalize's result, or the text as written where the format answers ok false, as npm does); the compiled pattern must match the normalized name. A format with one-letter samples is given a longer sample, not an exemption.
  3. If the check fails for another format, that format has the same flaw: it is fixed in this package the same way (one line each) and named in the report; a format whose fix is more than that is reported to the orchestrator and its check is not weakened.
  4. No rewrite of stored patterns (pre-alpha: no migration); a pattern is folded where it is compiled and at its next write.
- **Where:** internal/formats/ansible/names.go; internal/formats/formattest/checks.go (names)
- **Tests:** Unit, internal/formats/ansible: Normalize("Acme.*") is "acme.*" and the compiled pattern matches Normalize("Acme.Tools"); microseconds. Unit, the kit's names check for every format with package names (Ansible's fixture already has the spelling Community.General): a few string operations per sample, microseconds per format, a constant per future format. No integration test: the three users (authz/pattern.go, repository/store.go foldAll, claims.go parseFolded) all call Normalize and are covered by their own tests. CI gain: none measurable.
- **Gate:** IT=ansiblelocal ansibleremote ansiblevirtual repository; the full unit run (every format's kit)
- **Docs:** docs/spec/formats/ansible.md R-ANS-002 (patterns are folded like names), docs/security/permissions.md (the paragraph near line 97 on case in patterns: name patterns of every format are folded with the name), docs/spec/architecture.md at the kit's names check, docs/manual/formats/ansible.md only if it speaks of patterns.
- **Depends on / collides with, by its decider:** Collides with SRL-WIKI-1, SRF-OWN-1 and SRF-BASKIT-1 only in the directory internal/formats/formattest (other files). SRF-ANSDOC-1 (queued) edits internal/formats/ansible/docgen, no shared file.
- **What a user or administrator notices:** Acme.* in an Ansible repository's include or exclude patterns, a policy, a token scope, a claim or a pin now works as written and is stored as acme.*.
- **Shares files with** (not built side by side): SRL-SNIPPET-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-078** (holds as reported): An Ansible name pattern with an upper-case letter is not folded and matches no name

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: fold the pattern, and let the format kit check it | Normalize lowers a pattern as it lowers a name; the names check of internal/formats/formattest/checks.go also asks for every spelling that a pattern made of its beginning matches the normalized name. | Acme.* works as written and is stored in lower case. | One line plus a check that covers every present and future format. | Nothing found; the check must take a pattern as it is where a format refuses it, as npm does. |
  | B: refuse upper case in a pattern | The write answers with a field error, as path patterns do. | The administrator has to retype it in lower case. | No silent change of what was typed. | Exact names are folded without an error, so names and patterns would behave differently, and against the contract. |

  **Chosen:** Package SRL-NAMES-1: Ansible's Normalize lowers a pattern as it lowers a name. The names check of the format kit
  additionally asks, for every sample spelling, that a pattern made of its first half and '*' (folded as authz.fold does:
  Normalize's result, or the text as written where the format refuses it) matches the normalized name.

  **Why:** One line meets the written contract. The pattern failed open as exclude, claim or pin, the dangerous direction. The
  kit check holds every present and future format to it for microseconds.

  **Checked in the code by the decider:** internal/formats/ansible/names.go:18-23 returns a string with a pattern character
  unchanged; normalizeName lowers names. The contract (internal/formats/catalog/catalog.go:409-423) says the pattern characters
  stay and a pattern is folded with the function that folds a name. Read the Normalize of terraform, pypi, cargo, composer,
  nuget, vsx, ollama (fold a pattern) and hex, conda, rubygems, pub, helm, conan, cran, huggingface (fold nothing, names
  neither): Ansible is the only one that folds names and not patterns. npm refuses a pattern (ok false), so authz.fold keeps it
  as written; whether npm lowers a name was not read, the kit check will show it.


### SRL-VISDEFAULT-1: While anonymous access is switched off, a new project or repository is never created public, even when the default visibility is still public.

- **Findings:** SR-076
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. One method on visibility.Rules gives the default that applies to a create: the stored default, and when that is public while public is unavailable, the highest level at or below internal the caller may choose (Rules.Highest), "" when there is none. Reason: the plain create keeps working and gets no more than was asked, as Q-AUTHZ-286 already falls back.
  2. project.chosenLevel uses it for an unnamed level; with no level left it answers the refusal Q-AUTHZ-286 gives (visibility_level_restricted for internal at /visibility). A named public keeps its 409.
  3. repository levelChoice.decide: on a create (cur == nil) while publicOK is false the baseline of both parts is capped at internal before fallBack runs. An unnamed part then stores at most internal, and a named public rises above the baseline and answers 409 public_not_allowed. An update is unchanged: a level stored public stays (R-AUTHZ-033 rule 5), and a product repository's declared level is capped the same way (none is public today).
  4. visibility.Service.Choices returns the applied default for the caller, so the project dialog preselects what a create stores; the repository forms read the defaults document, which goes through decide. No web code changes; the settings screen keeps showing and editing the stored default.
  5. Nothing rewrites the stored default when anonymous access is switched off; it applies again when public is available again.
- **Where:** internal/visibility/visibility.go (the new method, Choices), internal/project/visibility.go (chosenLevel), internal/repository/visibility.go (decide)
- **Tests:** Unit, no data, milliseconds: internal/visibility: the method over default x publicOK x restricted levels x admin. internal/repository/visibility_test.go, rows in TestR_AUTHZ_037_TheLevelsAWriteStores: default and project public with publicOK false and nothing named stores internal/internal; the same with internal restricted for a non-administrator stores private/private; named public answers public_not_allowed; an update of a repository stored public/public stays. The table sets publicOK true for every row that does not expect the 409 today: the new rows set it themselves. Project create: a unit test if chosenLevel is reachable without a database, otherwise one case in test/integration/projects/visibility_test.go (a create without a level with the default public and public unavailable is stored internal; bytes, under 1 s). CI gain: at most 1 s in the shard that holds projects.
- **Gate:** IT=projects repository api
- **Docs:** docs/spec/authorization.md (R-AUTHZ-033 rules 1 and 5, R-AUTHZ-037 rule 3, a line at Q-AUTHZ-286), docs/security/visibility.md ('Who decides': the row of the installation's default and the bound of public), docs/spec/api-and-ui.md R-API-076 (Choices.defaultLevel is the level a create stores for the caller), docs/manual: the administrator page on visibility levels, one sentence on what a create stores while anonymous access is off.
- **Depends on / collides with, by its decider:** None. Shares internal/repository with SRL-OWNER-1 and SRF-KEEP-1 in other files.
- **What a user or administrator notices:** With the default visibility public and anonymous access off, a create without a level gives internal (or the highest level below it the caller may choose) instead of public; the New project dialog preselects that level and no longer fails; naming public answers 409.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-076** (holds as reported): A stored default level public is given to new projects and repositories while public is unavailable

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the default counts as at most internal while public is unavailable | One method in internal/visibility lowers the default to the highest level at or below internal the caller may choose; project create, repository create and the choices the UI shows use it. A named public answers 409. | A plain create keeps working and gives internal; the dialog shows internal; naming public answers 409. | The plain path stays free of errors and the result is only more closed, as Q-AUTHZ-286 falls back. | The stored default and the applied one differ while public is off; the choices must show the applied one. |
  | B: 409 also for an unnamed level | The check runs after the default is taken. | Every plain create fails until an administrator changes the default. | Literal reading of the rule, two lines. | People who chose nothing get an error they cannot fix. |
  | C: lower the stored default when anonymous access goes off | The start writes the visibility rules when the configuration changed. | The default does not return when anonymous access does. | No difference between stored and applied. | The configuration file writes a setting an administrator owns. |

  **Chosen:** Package SRL-VIS-1, option A: while public is unavailable a create stores public for no part. An unnamed level
  takes the highest level at or below internal that the caller may choose; a named public answers 409 public_not_allowed. One
  method on visibility.Rules gives the default that applies; chosenLevel, decide and Choices (what the dialogs preselect) use
  it. Stored levels and the stored default stay.

  **Why:** The plain create keeps working and never opens more than was asked, as Q-AUTHZ-286 already falls back for a
  restricted level. Option B would fail every plain create with an error its caller cannot fix; option C would let the
  configuration file rewrite an administrator's setting.

  **Checked in the code by the decider:** internal/project/visibility.go chosenLevel returns rules.Default for an unnamed level
  before publicAvailable is asked (:37). internal/repository/visibility.go decide takes Lower(default, project level) as the
  baseline of a create and refuses only what rises above it, so with default and project public neither an unnamed nor a named
  public is refused. The settings write refuses only a change of the default to public (visibility.go:349). The pre-assessment
  is right. It missed: the project dialog sends the default as a named level (project-dialog.ts:240, from Choices.DefaultLevel),
  so in this state the dialog's create already fails with 409 today; only an API create without a level, and every repository
  create, store public.


## Not fixed by a change of its own

### SR-075: document

A holder of identities:write alone reaches the role Owner of a project through a member group (holds as reported).

**Chosen:** No code. Written with package SRL-OWNER-1: (1) H-394 in docs/spec/authorization.md is widened: a holder of
identities:write in Quader (security-admin, a token with that scope, a provisioning pipeline) reaches the role Owner of every
project that has a group as Owner or names a group with manage, by a membership or by an identity link on an Owner; the
role-holder guard protects system roles only; the change is audited as group.members.changed or as the link, not as a change of
the project's Owners. (2) R-AUTHZ-011's sentence that security-admin cannot change repository configuration gets the pointer to
H-394. (3) docs/security/permissions.md, the paragraph on guardRoleHolder: one sentence that the guard does not cover a
project's roles. (4) The H-394 line under 'What this does not cover' of docs/security/delegated-administration.md names
identities:write beside the identity provider.

**Why:** Every guard found removes the role's daily work (adding a person to a team group, disabling a leaver who owns a
project) and still leaves the identity-link way open. The reach follows from decisions already made; what is missing is that the
pages say it.

**Checked in the code by the decider:** guardRoleHolder (internal/auth/principal/guards.go:24) asks IdentityHoldsRole, system
role bindings only; changeMembers (groups.go:582-591) asks nothing else. R-AUTHZ-011 and Q-AUTHZ-69 limit the guard to holders
of a system role by decision; H-22 accepts that one security-admin grants itself any content right; H-394 names the group's
controller. All twelve call sites of guardRoleHolder guard role holders only, so by R-AUTHZ-011's own text identities:write can
also put an identity link on a user who is Owner and sign in as that user. The pre-assessment is right. What is new against
H-22: as Owner a security-admin changes the repositories' configuration, which R-AUTHZ-011 says the role cannot.

## Notes

The decider: Read only: nothing was built, run or requested, so every HTTP answer named here is derived from the code at
49a4e7d59a. Where the pre-assessment was wrong or incomplete: - SR-079: Q-UI-1004 and Q-UI-1006 do not keep names from anonymous
readers; they chose the username over the display name, and a file's creator is shown to every reader. The UI shows 'Ask
<owners> for access' to a visitor without an account today (repository-list.ts:246-249). The fix narrows the agent-decided
Q-UI-323 for such visitors. I did not make it an owner question: the names are sign-in names, Q-VULN-280 and Q-MAL-131 already
keep an administrator's name from anonymous callers, and Q-UI-323 was written for 'a plain user'. He can object when he sees the
render. - SR-073: the skip is for holders of policies:read and identities:read and for every explanation of another principal,
not for 'the configuration read'. - SR-076: from the project dialog the create already fails with 409 in this state, because the
dialog sends the default as a named level; only API creates without a level, and repository creates, store public. - SR-074: I
chose the per-handler fix with a kit check instead of the recommended change of the shared host. Reason: a wiki coordinate with
populate is refused in evaluateWith as a programming error, so carrying the part through the plan touches every format's fill
decision. - SR-072: the owner path is an oracle only for accounts outside the project or repository; that any user, group or
own-project account exists is told by design (the add succeeds). Not verified: - that grantsFor(...).matchesIn with repoLevel
true lets a grant on one package pass the coarse wiki check (read from the call, not from matchesIn); - whether npm lowers a
name (the new kit check of SRL-NAMES-1 will show it); - whether chosenLevel and the two reference checks can be unit-tested
without a database (each package names the integration case to use otherwise); - that an identity link on a user without a
system role needs identities:write alone: taken from R-AUTHZ-011 and the call sites of guardRoleHolder, the link code itself was
not read. SRL-OWNER-1's builder confirms it before writing the SR-075 sentence. SR-075 is document-only and is listed in
SRL-OWNER-1's findings so that its sentences are written; that package builds no code for it. No owner question in this group.
New decision blocks and identifiers (a Q-AUTHZ for SR-079; none for the others unless a builder finds a choice) are reserved by
the orchestrator; no new H identifier is needed, H-394 is widened. Six packages: SRL-PROJECT-1 (M), SRL-OWNER-1 (M),
SRL-EXPLAIN-1 (S), SRL-VIS-1 (S), SRL-WIKI-1 (S), SRL-NAMES-1 (S). All can run side by side except that SRL-WIKI-1 lands after
SRF-OWN-1 (formattest/host.go). Run times of the proposed tests are estimates.

The first reader: Read only: no build, test or request was run, so every HTTP answer named here is derived from the code. Not
verified: how the populate decision in MemberUsableOn behaves once the wiki part is set (SR-074, option A), and whether
chosenLevel (SR-076) and the two reference checks (SR-077) can be reached by a unit test without a database. Run times of
proposed tests are estimates. Integration area names in gate are to be checked against test/integration by the builder. No
product owner's question was found: SR-075 is settled by R-AUTHZ-011, H-22 and H-394, SR-079 by the purpose of Q-UI-323 with
Q-AUTHZ-277. In two findings the report's own fix is not recommended: SR-074 (it contradicts Q-AUTHZ-274 and misses the NuGet
route) and SR-075 (it would block the role's everyday work).
