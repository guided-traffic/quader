# Security fixes · Low findings · group `sweeps-recent-auth`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-API-1 | SRL-RECENTSET-1 |
| SRL-REPOSITORY-1 | SRL-RECENTREPO-1 |
| SRL-IDENTITY-1 | SRL-IDLINK-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-251 | A repository write moves a remote's upstream, weakens its gates or adds a Bastion without a recent sign-in | holds as reported | fix | SRL-RECENTREPO-1 |
| SR-252 | The malware switch, link addresses, the assistant's endpoint and a Bastion's projects need no recent sign-in | holds as reported | fix | SRL-RECENTSET-1 |
| SR-253 | Deleting a group that marks its members external makes them internal without a recent sign-in or roles:write | holds differently | fix | SRL-RECENTSET-1 |
| SR-254 | A holder of identities:write links a login identity to a project Owner and signs in as it | holds as reported | fix | SRL-IDLINK-1 |
| SR-255 | Releases past the malware and signature gates and four more signing-key acts need no recent sign-in | holds differently | fix | SRL-RECENTSET-1 |
| SR-256 | The re-authentication start is a session-cookie GET that no origin guard protects | holds differently | document | documented, no code (written by SRL-IDLINK-1) |

## Packages

### SRL-RECENTREPO-1: Moving a remote repository to another upstream, weakening a repository's malware, signature or vulnerability gate, or adding a Bastion now asks for a recent sign-in.

- **Findings:** SR-251
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built:**
  - Rule: a repository write through a session that widens where packages come from, what is delivered unchecked or who outside the network is served asks for a recent sign-in inside the write (Q-AUTHZ-281's form), after every other rule passed and before anything is stored.
  1. A pure function in a new file of internal/repository (delegated.go is not edited): an update widens when the remote's url differs or an extra host pattern is new (pathHostsWiden; a stored remote section that does not load counts as widening), when weakenedSignatures, weakenedMalware or weakenedVulnerabilities reports a weakening, or when the new document names a Bastion the stored one does not. Decision: pathHostsWiden, not credentialHostsWiden, because a credential that would move is already refused for every writer.
  2. updateTx calls c.RaiseGate when the function is true, behind allowedBastions and checkTerms and before UpdateRepositoryConfig, so a 422 (bastion_not_allowed included) is answered first. The level's own question in resolveLevels stays; a write that also raises a level is asked the same question twice with the same answer.
  3. A create asks only when it names a Bastion, in createBastions behind allowedBastions; a new upstream or a gate left off on a create asks nothing (nothing stored to compare with).
  4. A nil RaiseGate asks nothing (the product's reconcile, the admin command). The batch update ends on the refusal as it does for a level. The builder verifies in the area upstream that the unmarked operations of a well-known repository (switch on, switch all on, lower a level, clients off) do not trip the question; no special case unless the area shows one.
  5. UI: the main form keeps its draft already. The sections that save on their own and hold more than one input (the signature gate, the vulnerability settings) keep their unsaved input across the sign-in; DraftStore gets a key per section of a route for that. The single malware switch and the visibility section (which already asks for a level) keep nothing new; the builder checks that the Bastion choice returns as the level does.
  6. Not covered on purpose: a remote added to a virtual repository's members, remote.integrity, remote.privateAddresses.
- **Where:** internal/repository: a new file with the function, service.go (updateTx), bastions.go (createBastions); api/openapi.yaml (descriptions and 401 of replaceRepository, updateRepository, batchUpdateRepositories, the creates) with the generated copies; web/src/app/shared/drafts.ts, web/src/app/features/repositories/repository-signatures.ts and the vulnerability section of repository-detail.ts with their specs.
- **Tests:** Unit, internal/repository, documents of a few hundred bytes, milliseconds: a table over the function (new url, added extra host, onlyVerified off, any anchor in place of a list, onlyChecked off, a vulnerability block off, a Bastion added: true; description, a removed Bastion, a removed extra host, a tightened gate, the same document: false). Integration, area repository, one test of four small cases with a Caller whose RaiseGate returns a marked error, under a second in total (not measured): a patch of remote.url returns the error and stores nothing; a patch of the description never calls the gate; a create that names an allowed Bastion returns the error and leaves no repository; a Bastion that does not allow the project answers its 422 without the gate being called. Web unit, two specs, milliseconds: each section keeps and takes back its draft under its own key. Renders, looked at and not committed: the signature and vulnerability sections with a restored draft, both schemes, wide and narrow. No format's client and no end-to-end case; no leg grows by more than a second.
- **Gate:** make test, generate-check; integration conventions, api, repository, upstream, bastion, bastionreg, signatures, malware, vulnblock, virtual; web gate with web-test, web-i18n-check and the renders of the repository settings.
- **Docs:** docs/spec/api-and-ui.md R-API-007 (row Repositories), R-API-057; docs/spec/authorization.md R-AUTHZ-033 rule 4 with a decision block beside Q-AUTHZ-281; docs/spec/repositories-and-proxy.md R-REPO-004, R-REPO-011, R-REPO-033; bastion.md R-BAS-134; signatures.md R-SIG-061; malware-scanning.md R-MAL-020; vulnerability-scanning.md R-VULN-002; docs/developer/repository-documents.md; docs/security/repository-model.md, egress.md (beside H-1023: a remote's address), bastion.md; docs/manual/administer/repositories.md, remote-repositories.md and the Bastion page.
- **Depends on / collides with, by its decider:** SRF-KEEP-1 (queue 45) changes internal/repository/delegated.go (remoteWriteRules, credentialMoves) and the upstream screen; this package only calls pathHostsWiden and edits other files, so no order is needed, but if its builder ends up editing delegated.go it lands after SRF-KEEP-1. SRF-NUM-1 (in work) and SRF-PROXY-1 (queue 46) work in internal/repository in other files. SRL-API-1 and SRL-IDENTITY-1 edit the table of R-API-007 and api/openapi.yaml in other places: one after the other.
- **What a user or administrator notices:** In the UI, changing a remote's address or adding a further host, weakening one of a repository's gates, or adding a Bastion more than an hour after signing in shows 'Confirm it is you'; the entered values are there again afterwards. Other edits ask nothing; tokens, the Terraform provider and CI are never asked.
- **Shares files with** (not built side by side): SRL-RECENTTRUST-1, SRL-RECENTSET-1, SRF-KEEP-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-251** (holds as reported): A repository write moves a remote's upstream, weakens its gates or adds a Bastion without a recent sign-in

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: ask inside the write, only when the document widens | One function in internal/repository, evaluated in the update after every other rule passed. It is true when credentialHostsWiden or pathHostsWiden holds, when one of the three weakened* functions reports a weakening, or when a Bastion name is added. It then calls c.RaiseGate once. For a create it covers only a named Bastion (relative to an absent member, the rule of Q-AUTHZ-281); a new upstream or a gate left off on a create does not ask. Calls without a gate (the product's reconcile) stay as they are. | An Owner who changes a remote's address, weakens a gate or adds a Bastion more than an hour after signing in sees 'Confirm it is you' and comes back to a kept draft (repository-detail.ts keeps it already, without the password). Every other edit asks nothing. Tokens, the Terraform provider and CI are never asked. | Uses the mechanism and the comparators that are there; only the widening edit asks; the same rule as the well-known repositories. | The document's mark does not show it, so the operations' descriptions and the table of R-API-007 must say it, as for levels. |
  | B: mark the three operations | x-quader-recent-auth: true on replaceRepository, updateRepository and batchUpdateRepositories. | Every edit of a description or a cache time asks for a sign-in after an hour. | One line per operation, enforced by the shared step. | Asks an Owner on harmless everyday edits, against 'simple by default'; Q-AUTHZ-281 chose the question inside the write for this very document. |
  | C: no code, document | A gap on docs/security/repository-model.md: only a raised level asks. | Nothing changes. | No work; the acts are audited. | egress.md (H-1023) names the recent sign-in as a protection of the same act on a well-known repository; the difference has no reason. |

  **Chosen:** Option A, in SRL-REPOSITORY-1, with three changes. One pure function in a new file of internal/repository says
  whether an update widens: remote.url differs or an extra host pattern is new (pathHostsWiden only; a stored remote section
  that does not load counts as widening), or weakenedSignatures, weakenedMalware or weakenedVulnerabilities reports a weakening,
  or the new document names a Bastion the stored one does not. updateTx calls c.RaiseGate when it is true, after allowedBastions
  and checkTerms passed and before the first write. A create asks only when it names a Bastion (in createBastions, after
  allowedBastions). A nil RaiseGate (the product's reconcile, the admin command) asks nothing; a token is never asked. Not
  covered on purpose: adding a remote as a member of a virtual repository, remote.integrity and remote.privateAddresses (not in
  the finding; the function is the one place to add them).

  **Why:** The same act on a well-known repository is the marked setUpstreamRepositoryAddress, and Q-REPO-491 calls distribution
  through a Bastion 'at least as wide as Public', whose raise already asks. The gate, the comparators and the main form's draft
  exist, so the rule costs one function. Marking the three operations whole would ask on every description edit, against
  Q-AUTHZ-281 and 'simple by default'. All three edits are rare for an Owner.

  **Checked in the code by the decider:** Read in the checkout: api/openapi.yaml has no x-quader-recent-auth on
  replaceRepository, updateRepository, batchUpdateRepositories. internal/api/v1/repositories_api.go:119 sets c.RaiseGate =
  requireRecentAuth; the gate has two callers only (internal/repository/visibility.go:186 for a rising level,
  upstream_ops.go:750). internal/repository/service.go updateTx -> updatedDocument (:701-745) -> resolveLevels,
  remoteWriteRules, restrictedVulnerabilities; none asks for a moved url, a weakened gate or an added Bastion; writeBastions at
  :624. The comparators exist (delegated.go pathHostsWiden, weakenedSignatures, weakenedMalware; vuln_weaken.go
  weakenedVulnerabilities; bastions.go bastionNames). Pre-assessment right on all of that and on the kept credential
  (checkKeptCredential runs for every writer, delegated.go:60-63). Where it is imprecise: (1) allowedBastions runs in updateTx
  after updatedDocument (:582), so 'after every other rule passed' means the question belongs in updateTx behind
  allowedBastions, not in updatedDocument, or a Bastion that does not allow the project would ask before its 422. (2)
  credentialHostsWiden adds nothing to pathHostsWiden for this purpose: what it adds (forwardAuthOnRedirect on, sendCredentials
  on a known host) only moves a credential, and a kept credential is refused there for everyone. (3) The UI keeps only the main
  form (repository-detail.ts:1041-1046, password dropped); the gates and the visibility with its Bastions are saved by section
  patches of their own (repository-detail.ts:1349, :1417, :1511, :1545) that keep nothing, and DraftStore keys a draft by route
  alone (shared/drafts.ts:24). No unit test drives the service with a fake store; test/integration/repository drives it with a
  repository.Caller (env_test.go:413).


### SRL-IDLINK-1: Whoever may manage identities but not roles can no longer add a login to an account that is already in use and sign in as that person.

- **Findings:** SR-254, SR-256
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  - Rule: once a user has a linked login identity, giving it another way to sign in needs roles:write.
  1. internal/auth/principal/manager.go UpdateUser, in its transaction, after guardRoleHolder, with the rows of the existing query IdentityUserIdentities: when the user has at least one linked identity and the patch (a) names a provider where the user has no row, (b) gives a subject at a provider where the user has only a pending link, or (c) changes the e-mail address to another one while a pending link remains after the patch, the caller's RoleHolders is asked. A patch that repeats the stored identities, or only removes pending links, asks nothing. A user without a linked identity is unchanged (first login stays with identities:write). A nil RoleHolders (SCIM, the admin command) passes.
  2. The refusal is 403 with a sentence of its own: adding a login to an account that already signs in needs roles:write. For a CI token the existing refusal is used with a sentence that fits this act (today's speaks of a system role); the builder passes the reason into the hook or adds a second one, whichever is smaller.
  3. user.updated carries identitiesAdded: the provider of each identity the write added, and the subject when one was given. No secret is in it.
  4. Before building, the builder confirms case (c) with one run: a user linked at one provider with a pending link at a public issuer, the address changed, is claimed by a login with that verified address.
  5. Written down, not closed: a user who never signed in (whoever manages identities decides who its first login is) on docs/security/permissions.md beside H-394; the group route stays SR-075.
  6. SR-256, documentation only: the gap on docs/security/login-and-sessions.md (any site can start a sign-in or a re-authentication by navigation; it renews the sign-in time in the user's own browser and adds only the remote trigger to H-18) and one sentence at R-AUTH-011.
- **Where:** internal/auth/principal/manager.go (UpdateUser, the event's details), guards.go (the check as a guard beside guardRoleHolder); internal/api/v1/auth_services.go (the caller's hook, if the reason is passed in); api/openapi.yaml (description and 403 of updateUser) with the generated copies. No migration and no new query.
- **Tests:** Integration, area identity, one table in guards_test.go with a caller whose RoleHolders refuses, rows of bytes, under a second in total (not measured); it needs the database, so no cheaper tier shows it: a second provider on a linked user is 403 and writes no row; a subject on a linked user's pending link is 403; an address change with a pending link on a linked user is 403; the stored identities sent again pass; a first link on a user without one passes; with a RoleHolders that allows, the link is written and user.updated names provider and subject. Unit, internal/api/v1, milliseconds: the document's 403 for updateUser is declared (the existing declaration test, one row). No UI change, no render. The identity leg gains under a second.
- **Gate:** make test, generate-check; integration conventions, api, identity, authz, login, tfprovider.
- **Docs:** docs/spec/authorization.md R-AUTHZ-011 and a decision block extending Q-AUTHZ-69; docs/spec/identity-and-authentication.md R-AUTH-016, Q-AUTH-671, R-AUTH-011 (SR-256's sentence); docs/security/permissions.md (the rule, and the gap for a user who never signed in), login-and-sessions.md (SR-256's gap), tokens-and-credentials.md ('No impersonation' names this rule); docs/developer/identity.md; docs/manual/administer/sign-in-and-identity.md and provisioning-pipelines.md (a pipeline does not add a login to accounts in use).
- **Depends on / collides with, by its decider:** Of the other groups of this judgement: whatever takes SR-070 or SR-075 changes internal/auth/principal/guards.go and groups.go; build after or in the same slot. SRL-API-1 changes groups.go (DeleteGroup) and the same spec pages: one after the other. Of the existing plan: none in the queue touches manager.go; SRF-GROUPUI-1 (web only) and SRF-AUTH-1 (internal/auth/session) are neighbours without a shared file. The landed fix of SR-001 (ecd594a97e) is the base.
- **What a user or administrator notices:** A security administrator, or a token with identities:write alone, gets 403 naming roles:write when adding a login at another provider, fixing the subject of a waiting link, or changing the address while a link waits, on an account that already signs in; an administrator does these. A CI token cannot do them. Creating users and giving a new user its first login are unchanged. The audit event of a changed user names the provider and subject that were added.
- **Lands after:** SRL-GROUPGUARD-1
- **Shares files with** (not built side by side): SRL-CLILOGIN-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-254** (holds as reported): A holder of identities:write links a login identity to a project Owner and signs in as it

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a new login identity on an account in use needs roles:write | In UpdateUser, in the same transaction: when the patch would add a link or a pending link, or change the e-mail address while a pending link exists, and the user already has a linked identity, ask the same RoleHolders check as for a role holder. A patch that repeats the stored links asks nothing. user.updated names the provider and subject that were added. | A security-admin still creates users, gives a new user its first login and edits names. Adding a second login to somebody who already signs in answers 403 naming roles:write and is an administrator's act. SCIM and the admin command are not affected; Terraform without a change sends nothing that is refused. | One rule independent of what the user holds, so no list of ways to hold a privilege can miss one; it protects package owners and CI delegates as well. | Moving everyone to a second provider by hand is done by an admin. A user who was made an Owner before ever signing in stays reachable: whoever manages identities decides who that first login is, and that is documented. |
  | B: widen the role-holder guard to project roles, ownership, manage entries and delegations | IdentityHoldsRole or a sibling query also reads memberships with Owner or Maintainer, policy entries with manage, package owners and CI delegations; every change of such a user needs projects:write or roles:write. | A security-admin can no longer correct, enable, disable or delete any project Owner or Maintainer, which in many installations is a large share of the users. | The report's proposal; the same query would serve SR-075. | Empties the role security-admin of its purpose, and is again an enumeration that the next kind of right escapes. |
  | C: document the gap, name the subject in the audit event | A gap beside H-394 on docs/security/permissions.md: whoever holds identities:write can become any user without a system role. The event names provider and subject. | Only the audit log changes. | Least work; identities:write is a trusted capability. | Leaves impersonation to a token scoped only for provisioning, against the page that says there is none. |

  **Chosen:** Option A, in SRL-IDENTITY-1. Rule: once a user has a linked login identity, giving it another way to sign in needs
  roles:write. In UpdateUser, in the transaction, with the user's rows of IdentityUserIdentities: if the user has at least one
  linked identity and the patch (a) names a provider where the user has no row, (b) gives a subject at a provider where the user
  has only a pending link, or (c) changes the e-mail address to another one while a pending link remains after the patch, the
  caller's RoleHolders is asked (403 naming roles:write). A patch that repeats what is stored or only removes pending links asks
  nothing; a user without a linked identity is unchanged; SCIM and the admin command (no RoleHolders) are unchanged.
  user.updated names each identity added: provider, and the subject when one was given.

  **Why:** The harm is signing in as a person who already uses the account; the rule sits at that act and does not depend on
  what the person holds, so no list of ways to hold a privilege can miss one. Option B (widen the role-holder guard to project
  roles, ownership, policy entries, delegations) would take most users out of the security-admin's reach. It follows Q-AUTH-7
  and Q-AUTHZ-69, so it is not the owner's choice. Left open and written down: a user who never signed in (whoever manages
  identities decides who its first login is, beside H-2881) and the group route (SR-075, H-394).

  **Checked in the code by the decider:** internal/auth/principal/manager.go UpdateUser (:688-775): refuses the local
  administrator, guardSCIMUser, guardRoleHolder (:715), then patchIdentity (:783-809) links a given subject at once or adds a
  pending link. guards.go guardRoleHolder -> IdentityHoldsRole reads role bindings and the break-glass kind only. provisioner.go
  resolveUser returns the linked user for (issuer, subject), then claimPendingLink (pending.go) by user name, at a public issuer
  with the verified address equal to the stored one. user.updated records fields only. Pre-assessment right. Added by my
  reading: (1) a subject given at a provider where the user has only a pending link is the same takeover (patchIdentity replaces
  the pending link by the caller's subject); (2) no new query is needed, IdentityUserIdentities (identity.sql:228) returns
  provider and linked; (3) no operation removes a linked identity (IdentityReplaceIdentities deletes pending links only), so
  'has a linked identity' cannot be undone by the caller; (4) the API's RoleHolders refuses every CI token with a sentence about
  system roles (auth_services.go:125), which would be the wrong sentence here; (5) Q-AUTH-7 ('there is no impersonation',
  administrators included for tokens) and Q-AUTHZ-69 ('taking over ... reaches a capability the actor lacks') are the standing
  rules this follows.

  **SR-256** (holds differently): The re-authentication start is a session-cookie GET that no origin guard protects

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: no code, document | One sentence at the re-authentication in docs/security/login-and-sessions.md and at R-AUTH-011: the start is a plain navigation that any site can begin, it renews the sign-in time and adds nothing to H-18. | Nothing changes. | Honest, and costs minutes; no guard that only looks like one. | The route stays the one cookie-reading start without an origin check beside the connect start. |
  | B: refuse a cross-site re-authentication start | HandleStart refuses purpose=reauth unless Sec-Fetch-Site is same-origin, with the helper SR-065 needs for the connect start. | None in the UI, whose navigation is same-origin. A client that sends no fetch metadata, such as the browser of the integration and e2e tests, must send the header or be let through. | Two lines once SR-065's helper exists; uniform with the sibling. | Bypassed by the plain start and by the login page, so the finding is not closed; closing those too would break a portal tile of an identity provider that links to the start. |
  | C: max_age=0 and a check of auth_time on every re-authentication | The provider must ask for the credential again, and the callback refuses an old auth_time. | Everybody types password and second factor at each 'Confirm it is you'; a provider that sends no auth_time can no longer confirm at all. | The only option that makes the recent sign-in a fresh one, and it would close this part of H-18. | R-AUTH-011 defers it with H-18, and H-18 is decided as not built; it changes every user's day for a Low finding. |

  **Chosen:** No code. docs/security/login-and-sessions.md, under 'What this does not cover', one gap with an H identifier: any
  site a signed-in user opens can start a sign-in or a re-authentication by a plain navigation; where the provider answers
  silently the browser's own session gets a new sign-in time and the old session ends (its connected CI accounts with it); the
  site gains no request of its own, and it adds to H-18 only the remote trigger. One sentence at R-AUTH-011 of
  docs/spec/identity-and-authentication.md pointing to it. Written by SRL-IDENTITY-1's builder, who edits both pages. If
  SR-065's fix builds an origin helper, it is not called here as a fix of this.

  **Why:** A check on purpose=reauth is bypassed by the plain start and by the login page; closing those too would break an
  identity provider's portal tile that links to the start. max_age=0 with auth_time is H-18, decided as not built.

  **Checked in the code by the decider:** internal/api/login/login.go HandleStart (:116-134) reads the session cookie and checks
  no origin; connect.go:39 is the only start with a Sec-Fetch-Site check. Pre-assessment right that the report's guard closes
  nothing: a start without purpose=reauth also ends in a new session (session/store.go:645-656, ReplaceCookie continues the same
  principal's session), and web/src/app/features/login/login.ts (:284-291, :316) starts the provider by itself on
  /login?reauth=1 whenever autoRedirect is set, as a same-origin navigation. Right also that nobody gains: the marked writes
  keep their CSRF check, the rotation ends a stolen cookie, and a person at the open browser presses 'Confirm it is you' with
  the same silent answer (H-18). Not run against a provider.


### SRL-RECENTSET-1: Changing the malware switch, the addresses of download links, the assistant's endpoint or a Bastion's projects, deleting a group, and reinstating a withheld signing key now ask for a recent sign-in.

- **Findings:** SR-252, SR-253, SR-255
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  - Rule: these nine operations answer 401 reauthentication_required to a session whose sign-in is older than the window; a token is never asked; the shared step enforces it (Q-API-40).
  1. api/openapi.yaml: x-quader-recent-auth: true and the 401 on updateMalwareSettings, updateDownloadLinkSettings, updateAgentSettings, allowBastionProject, deleteGroup, promoteTerraformSigningKey, reinstateSigningKey. The mark is on the whole operation (Q-API-350): a change of the rescan figures or of the assistant's limits asks too. Generated copies regenerated.
  2. Not marked, on purpose, each with its reason in R-API-007: createMalwareRelease, createSignatureRelease (a decision about one artifact, as a triage status), retireSigningKey (takes a key), resignTerraformSigningKey (repeats a job), deleteMalwareRelease, deleteSignatureRelease (take a release back). A decision block at R-API-007 records it with the option 'mark the two releases' beside it; it stands until the owner objects.
  3. internal/auth/principal/groups.go DeleteGroup: group.deleted carries membersExternal: true when the group marked its members external. No new refusal, no member query.
  4. Tests' tables: recentAuthOperations gains the seven ids. recent_auth_membership_test.go: deleteGroup moves to the widening table; the classified capabilities gain endpoints:write (the four exposure-rule writes, createBastionToken and allowBastionProject widening; createBastion 'a new Bastion allows no project and has no token', deleteBastion and removeBastionProject 'takes'); the three settings writes and the two key acts join the widening table by id. settings:write, security-settings:write, repositories:write-config and vulnerabilities:triage are not classified here.
  5. UI, R-UI-042: the assistant's settings (never the key), the rescan figures and the link addresses keep their unsaved input in DraftStore when the save answers 401 and take it back after the sign-in. The malware switch, the Bastion's project pick, the group's delete and the two key acts are single acts and keep nothing; the builder checks that each ends on the screen it started from after the sign-in.
  6. Documentation as listed, with one gap on docs/security/login-and-sessions.md: a decision about one artifact or finding (a triage status, a release past the malware or signature gate) asks for no recent sign-in.
- **Where:** api/openapi.yaml and its generated copies; internal/api/v1/recent_auth_test.go, recent_auth_membership_test.go; internal/auth/principal/groups.go; web/src/app/features/settings/agent-settings.ts, malware-rescans.ts, storage/download-links-section.ts (and their specs); the screens of the single acts only if one does not return properly.
- **Tests:** Unit, internal/api/v1, no data, milliseconds: the exact set of declared marks (TestR_API_007_DocumentDeclaresRecentAuth) with seven more ids; the classification test with endpoints:write and the new rows, whose loop proves 401 reauthentication_required for a stale session and no question for a token on each widening id. Integration, area identity, one case of bytes, well under a second (not measured): deleting a group that marks its members external writes group.deleted with membersExternal true, an unmarked group without it. Web unit, one spec per form (three), milliseconds: a 401 keeps the draft, the load takes it back, the assistant's key is not in it. Renders, looked at and not committed: each of the three forms with a restored draft, both schemes, wide and narrow. No new end-to-end case; CI gains under a second in unit tests and under a second in the identity leg.
- **Gate:** make test, generate-check; integration conventions, api, identity, login, malware, agent, bastion, bastionreg, blob, repokeys, terraformlocal, deblocal, querybudget (the areas that call the nine operations); web gate with web-test, web-i18n-check and the renders of the three settings forms.
- **Docs:** docs/spec/api-and-ui.md R-API-007 (rows Settings, Identities, Endpoints, signing keys; the sentence and decision block on decisions about one artifact); docs/spec/malware-scanning.md R-MAL-019, storage.md R-STOR-014/R-STOR-074, agent.md R-AGENT-001, bastion.md R-BAS-134, identity-and-authentication.md R-AUTH-018/R-AUTH-044, repositories-and-proxy.md R-REPO-080, formats/terraform.md R-TF-021; docs/developer/api-operations.md; docs/security/login-and-sessions.md (the gap), visibility.md (the row 'Whether a user is external' names the delete), malware-scanning.md, download-links.md, agent.md, bastion.md, repository-signing-keys.md (one sentence each where the write is described); docs/manual/security/malware-scanning.md, administer/download-links.md, administer/assistant.md, the Bastion page, administer/sign-in-and-identity.md.
- **Depends on / collides with, by its decider:** Of this result: SRL-REPOSITORY-1 and SRL-IDENTITY-1 edit the same table of R-API-007 in docs/spec/api-and-ui.md and api/openapi.yaml in other places; land one after the other, order free. Of the other groups of this judgement: whatever takes SR-094 (trust anchors, signer blocks, outbound proxies, createNextSigningKey, promoteSigningKey, createTerraformSigningKey) and SR-327 edits the same two test tables and the marks; build them in one slot or one after the other. If SR-094's group does not mark the create and promote of a repository's keys, take promoteTerraformSigningKey and reinstateSigningKey out of this package so that the key acts stay alike. Whatever takes SR-070 changes internal/auth/principal/groups.go. Of the existing plan: no order needed; SRF-GROUPUI-1 (the group screens of web/), SRF-MALWARE-1 and SRF-SCAN-1 (malware, other files) are neighbours; api/openapi.yaml is touched by several queued packages in other places, the later landing rebases and regenerates.
- **What a user or administrator notices:** An administrator who saves the malware settings, the download-link settings or the assistant's settings, allows a project for a Bastion, deletes a group, promotes a Terraform signing key or reinstates a withheld key more than an hour after signing in sees 'Confirm it is you' once and finds the form as it was (the assistant's API key is typed again). Scripts with a token notice nothing.
- **Lands after:** SRL-RECENTTRUST-1, SRL-GROUPGUARD-1
- **Shares files with** (not built side by side): SRL-RECENTREPO-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. Settled between the groups (see SRL-RECENTTRUST-1): promoteTerraformSigningKey is not marked and is classified as not widening with the reason promoteSigningKey gets (the next key signs since its create, which is marked); reinstateSigningKey stays marked (it returns a withheld key to signing). Its marks are therefore updateMalwareSettings, updateDownloadLinkSettings, updateAgentSettings, allowBastionProject, deleteGroup and reinstateSigningKey; the source package's title still named promoting a key, the title here does not. DeleteGroup of internal/auth/principal/groups.go is changed after SRL-GROUPGUARD-1 added the roles:write requirement to it.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-252** (holds as reported): The malware switch, link addresses, the assistant's endpoint and a Bastion's projects need no recent sign-in

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: mark the four operations and classify the capabilities | x-quader-recent-auth: true on the four; the shared step enforces it. The classification test takes in settings:write, security-settings:write, endpoints:write, repositories:write-config and vulnerabilities:triage, so each write of these is listed as widening or not with a reason, and a new one fails until it is. The three settings screens keep their non-secret input as a draft (R-UI-042); none of them uses DraftStore today. | An administrator saving one of these four more than an hour after signing in confirms the sign-in once and finds the form as it was. The assistant's API key has to be typed again, because secrets are never kept. | The document is what runs (Q-API-40), and Q-API-350 settled the same question for the download limits in favour of the whole operation; the test ends the class instead of four cases. | A change of the rescan figures or of the assistant's daily limits asks too; about sixty writes get a one-line reason. |
  | B: ask inside the write only on the dangerous member | onlyChecked going off, a changed address, a changed endpoint host or wider access call requireRecentAuth in the handler, as updateBastion does for the mode. | Harmless edits of the same screens never ask. | Fewest prompts. | Four hand-written conditions that a new member can miss, for screens an administrator saves rarely; Q-API-350 rejected this form. |
  | C: no code, document | A gap on docs/security/login-and-sessions.md that lists the unmarked settings. | Nothing changes. | No work. | The mode of the download limits asks and the malware gate does not; that cannot be explained. |

  **Chosen:** Option A, in SRL-API-1: x-quader-recent-auth: true on the four operations, whole (Q-API-350's form). The
  classification test takes in endpoints:write only (allowBastionProject and the exposure rules widening; createBastion,
  deleteBastion, removeBastionProject not, each with its reason); the three settings writes join the declared set and the
  widening table by id. settings:write and security-settings:write join the classification with whatever package takes SR-094.
  The forms with typed input (the assistant's settings without the key, the rescan figures, the link addresses) keep their draft
  across the sign-in.

  **Why:** One line per operation, enforced by the shared step, and the same form the download limits got. Asking only on the
  dangerous member would be four hand-written conditions for screens an administrator saves rarely. The classification is
  extended only where this group can decide every row.

  **Checked in the code by the decider:** api/openapi.yaml: updateMalwareSettings, updateDownloadLinkSettings,
  updateAgentSettings (settings:write) and allowBastionProject (endpoints:write) carry no mark; updateSignatureSettings,
  updateVisibilitySettings, updateLimitSettings do. Handlers go straight to their stores (malware_api.go:159-187,
  bastion_projects_api.go:55-63); requireRecentAuth is called only from authorize.go:320, the two RaiseGate closures and
  bastion_registrations_api.go:373. agent/settings.go applyKey binds the stored key to the endpoint's host (:369).
  recent_auth_membership_test.go classifies five capabilities. Pre-assessment right on all of it. Where I differ: I counted the
  writes it wants classified: settings:write 26 (2 marked), security-settings:write 17 (8), endpoints:write 9 (5),
  repositories:write-config 25 (7), vulnerabilities:triage 6 (0). Classifying settings:write and security-settings:write means
  deciding the trust anchors, signer blocks, outbound proxies and log-level overrides, which are SR-094 and belong to another
  group of this judgement; repositories:write-config is mostly the repository documents, which ask inside the write. Also: the
  screens of the settings that are marked today (signature-settings.ts, the visibility settings) use no DraftStore either, so
  R-UI-042's kept draft is already missing there; that is not a reason to add three more.

  **SR-253** (holds differently): Deleting a group that marks its members external makes them internal without a recent sign-in or roles:write

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: mark deleteGroup, guard the members, say it in the audit event | x-quader-recent-auth: true on deleteGroup. In DeleteGroup, when the group marks its members external, one query in the same transaction asks whether any member holds a system role; if so roles:write is required. group.deleted carries membersExternal: true. | Deleting any group asks for a recent sign-in after an hour. A security-admin gets 403 for a marked group that contains a role holder. SCIM and the admin command are not affected (no RoleHolders check there). | The same three rules as the two sibling writes; one existence query instead of a guard call per member. | A harmless group's deletion asks too, as the removal of a member does already. |
  | B: refuse to delete a group that marks its members external | 409 until membersExternal is switched off through updateGroup, which asks and records everything. | Two steps to delete such a group. | One condition; the existing path does the checks. | An obstacle in the standard flow, a new refusal with its texts, and Terraform would need two applies to remove such a group. |
  | C: no code, document | A sentence at the row 'Whether a user is external' of docs/security/visibility.md. | Nothing changes. | The caller holds the capability anyway. | The page promises recent authentication for this change; the fix is a few lines. |

  **Chosen:** In SRL-API-1: x-quader-recent-auth: true on deleteGroup; it moves to the widening table ('deleting a group that
  marks its members external makes them internal'). group.deleted carries membersExternal: true when the group marked its
  members, as group.members.changed does. No refusal of the delete (option B) and no member query: the roles:write check for
  role-holding members is not built here.

  **Why:** The mark makes docs/security/visibility.md true ('with recent authentication') and puts deleteGroup level with its
  two siblings. The member check would make the delete stricter than the siblings without closing a path; if SR-070's package
  (another group) adds a member check to changeMembers and UpdateGroup, DeleteGroup calls it too.

  **Checked in the code by the decider:** deleteGroup has no mark; updateGroup and patchGroupMembers have.
  internal/auth/principal/groups.go DeleteGroup (:425-461) refuses origin scim, asks guardRoleHolder for the group's own ID and
  guardDeclaredBinding, deletes, and records group.deleted with membershipsDeleted only; it never reads MembersExternal.
  external.go externalOf: the last marked group's deletion makes the member internal. The test lists deleteGroup as 'takes the
  group'. Pre-assessment right so far. Wrong: 'the same three rules as the two sibling writes'. The siblings have no roles:write
  check for a member that holds a role: UpdateGroup (:293) and changeMembers (:591) call guardRoleHolder with the group's ID
  only, so switching membersExternal off or removing the member makes a role-holding member internal without roles:write today.
  A member check in DeleteGroup alone closes nothing; the caller takes the sibling.

  **SR-255** (holds differently): Releases past the malware and signature gates and four more signing-key acts need no recent sign-in

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: mark the four that widen, list the others with their reason | x-quader-recent-auth: true on createMalwareRelease, createSignatureRelease, promoteTerraformSigningKey and reinstateSigningKey, together with SR-094's createNextSigningKey, promoteSigningKey and createTerraformSigningKey. The retirements, the re-signing and the withdrawal of a release stand in the not-widening table with their reason. The two release dialogs keep the typed reason as a draft. | Releasing a refused artifact or promoting a key more than an hour after signing in asks for the sign-in once; the typed reason is still there afterwards. Scripts with a token are not asked. | The rule 'what widens asks' stays exact; promoting a repository key and a Terraform key behave alike. | An auditor working through finds confirms the sign-in about once an hour. |
  | B: mark all six, as the report says | The mark also on retireSigningKey and resignTerraformSigningKey. | Two more prompts. | No distinction to explain. | Asks before taking a key away or repeating a job; retireTerraformSigningKey would then have to follow, and the table's meaning blurs. |
  | C: mark the key acts only | The releases stay without the question. | Triage is never interrupted. | A release concerns one artifact and carries a reason. | The settings switch would ask and the way past the same gate would not. |

  **Chosen:** The pre-assessment's option C, in SRL-API-1: x-quader-recent-auth: true on promoteTerraformSigningKey and
  reinstateSigningKey. Not marked, each with its reason in R-API-007: retireSigningKey (takes a key away),
  resignTerraformSigningKey (repeats a job), createMalwareRelease and createSignatureRelease (a decision about one artifact,
  like a triage status: it names its reason, is audited and is taken back by its withdrawal). The rule is written as a decision
  block at R-API-007 with the option 'mark the releases' beside it, and as one gap on docs/security/login-and-sessions.md: a
  decision about one artifact or finding asks for no recent sign-in.

  **Why:** The key acts change what every client of a repository trusts, have no typed input (no draft to keep) and match the
  marked signing-identity operations. The releases stay unmarked because the consistent alternative interrupts triage hourly for
  a Low finding, and a stolen session that wants unchecked content delivered has the marked switch and its own uploads; the
  release adds little. The first reader recommended marking the releases; the decision block leaves the owner the place to
  object.

  **Checked in the code by the decider:** None of the six operations is marked, and the handlers do not ask
  (terraform_keys.go:109-135, the release handlers check their permission only). Pre-assessment right that two do not widen:
  repokeys/custody.go Retire (:437) erases the next key or confirms a withheld key's retirement, and resignTerraformSigningKey
  only queues the job, whose ResignStep signs with the existing next key and ends quietly without one
  (formatdata/terraform/resign.go:17-20, :44-99). reinstateSigningKey returns a withheld key to primary or next
  (custody.go:467); promoteTerraformSigningKey changes the key every download answer names. Where I differ on the releases:
  updateVulnerabilityFinding and setVulnerabilityFindingsStatus (vulnerabilities:triage, unmarked, not in the finding) lift a
  download block the same way ('confirmed or dismissed on a blocked finding lifts it', up to 500 findings in one request,
  openapi.yaml:23263, :23369). A rule 'what lets refused content through asks' would have to mark triage too, the daily work of
  that role; marking only the two releases draws a line the code does not have. docs/spec/signatures.md:1097 already states that
  of the signature writes only the switch asks.


## Not fixed by a change of its own

### SR-256: document

The re-authentication start is a session-cookie GET that no origin guard protects (holds differently).

**Chosen:** No code. docs/security/login-and-sessions.md, under 'What this does not cover', one gap with an H identifier: any
site a signed-in user opens can start a sign-in or a re-authentication by a plain navigation; where the provider answers
silently the browser's own session gets a new sign-in time and the old session ends (its connected CI accounts with it); the
site gains no request of its own, and it adds to H-18 only the remote trigger. One sentence at R-AUTH-011 of
docs/spec/identity-and-authentication.md pointing to it. Written by SRL-IDENTITY-1's builder, who edits both pages. If SR-065's
fix builds an origin helper, it is not called here as a fix of this.

**Why:** A check on purpose=reauth is bypassed by the plain start and by the login page; closing those too would break an
identity provider's portal tile that links to the start. max_age=0 with auth_time is H-18, decided as not built.

**Checked in the code by the decider:** internal/api/login/login.go HandleStart (:116-134) reads the session cookie and checks
no origin; connect.go:39 is the only start with a Sec-Fetch-Site check. Pre-assessment right that the report's guard closes
nothing: a start without purpose=reauth also ends in a new session (session/store.go:645-656, ReplaceCookie continues the same
principal's session), and web/src/app/features/login/login.ts (:284-291, :316) starts the provider by itself on /login?reauth=1
whenever autoRedirect is set, as a same-origin navigation. Right also that nobody gains: the marked writes keep their CSRF
check, the rotation ends a stolen cookie, and a person at the open browser presses 'Confirm it is you' with the same silent
answer (H-18). Not run against a provider.

## Notes

The decider: Read only; nothing was built, run or tried against a provider or client. Where I left the first reader's
recommendation: - SR-255: the two releases are not marked. A triage status lifts a download block the same way and is unmarked
(and not reported), so marking only the releases draws a line the code does not have, and marking triage too interrupts that
role's daily work. The decision block at R-API-007 carries the other option, so the owner can turn it with one word; it then
costs the two release dialogs a kept reason. - SR-253: no roles:write check for role-holding members. The two marked siblings do
not have it either (groups.go:293, :591), so it would close nothing here. It belongs to SR-070. - SR-252: the classification
test is extended by endpoints:write only, not by all five capabilities. The other four cannot be classified without deciding
SR-094. - SR-251: the question sits in updateTx behind allowedBastions, and uses pathHostsWiden alone. For the orchestrator,
across groups: SR-094, SR-327, SR-070, SR-075 and SR-065 are Low or Info findings of other groups that touch the same code.
SR-094 and SR-327 share the two test tables and the marks of SRL-API-1; the repository's key acts (createNextSigningKey,
promoteSigningKey, createTerraformSigningKey of SR-094; promoteTerraformSigningKey, reinstateSigningKey here) should end alike,
marked or not. SR-070 and SR-075 share guards.go and groups.go with SRL-IDENTITY-1 and SRL-API-1. What bounds every severity
here: the recent sign-in proves a round trip to the provider, not a fresh credential (H-18), and a token is never asked. It
helps against a copied Quader cookie and hardly against an open browser. That is why a mark is chosen where it costs a line, and
not where it would interrupt everyday work. Existing gap seen, not part of these packages: the screens of settings that are
marked today (signature settings, visibility settings, download limits) do not use DraftStore, so R-UI-042's kept draft is
missing there too. Not checked: whether adding a remote to a virtual repository's members should count as moving the upstream;
whether internal/api/v1/repository_defaults_api.go (which builds its caller with writeCaller) can reach the level's question on
a read of defaults.

The first reader: Read only: nothing was built or run, and no client or identity provider was tried. What the recent sign-in
protects bounds every severity here. It proves a round trip to the provider, not a fresh credential (H-18), and a token is never
asked (R-API-007). It helps against a stolen Quader cookie and hardly against an unlocked browser. That is why I recommend it
where it costs a line and a draft, and not where it would interrupt everyday edits. UI cost: a 401 reauthentication_required
leaves the page. A form that does not use DraftStore loses its input, and agent-settings, malware-settings, malware-rescans,
download-links-section and the two release dialogs do not use it today. R-UI-042 requires it, so marking an operation includes
its screen, and each such change is rendered and looked at. SR-094, SR-070, SR-075, SR-065 and SR-327 are not in this group; I
read them only as far as they share code. No package of the fix plan names any of them as taken. Left as they are: enabling a
Bastion registration and switching its handover on, which earlier decisions keep without the question (Q-BAS-232 for the
handover). The extended classification test should list them with that reason. Not checked: whether adding a remote to a virtual
repository's members should count as moving the upstream, which the report also left open. My proposal for SR-251 leaves it out
as an Owner's everyday act.
