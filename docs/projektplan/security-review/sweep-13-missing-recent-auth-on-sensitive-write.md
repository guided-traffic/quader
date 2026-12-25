# Security review · sweep 13: A write that mints a credential, changes what is trusted or redirects where secrets go carries no recent-authentication mark although its siblings do

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

R-API-007 asks for a recent sign-in so that a stolen or unattended session cannot mint credentials or widen what a principal may
do. The central step asks `RecentAuth` only where the operation's declaration carries `x-quader-recent-auth: true`
(`internal/api/v1/authorize.go:317-320`); no handler asks on its own. 82 of 634 operations carry the mark. The mistake is a
declaration without it on an operation of the same weight as marked ones: `updateSignatureSettings` and every signing-identity
operation are marked, while trust anchors and signer blocks (which decide who counts as verified), outbound proxies (which carry
upstream credentials), repository signing key creation and promotion, log-level overrides and support bundles are not. A second
form of the same class: the mark applies to sessions only, so a token reaches the marked write without it (noted for
`updateUser`), and a guard that lists the ways to hold a privilege misses one (`guardRoleHolder` reads role bindings only, not
the local administrator by kind, a group that is Owner of a project, or a policy entry). The correct sibling carries the mark
and, for role holders, asks `roles:write`.

First seen in: [SR-001](module-02-authentication.md#sr-001), [SR-065](module-01-http-edge.md#sr-065),
[SR-070](module-02-authentication.md#sr-070), [SR-075](module-03-authorization-core.md#sr-075),
[SR-094](module-05-management-api-n-to-z.md#sr-094), [SR-149](module-12-bastion.md#sr-149),
[SR-184](module-16-sql-coordination-deployment-secrets.md#sr-184).

What the reviewer says it read: I listed all 318 write operations of the document (82 marked, 236 unmarked) plus the 11 call
sites of guardRoleHolder, the 13 session-cookie reads under internal/api and the one presence guard; of the unmarked writes I
read handler or domain code for about 22 and the declaration with its description for about 28 more, compared all 34 entries of
the classification test with their reasons, and read 5 guard call sites and 5 of the session-cookie reads, while the SCIM
writes, the limits, cleanup, delivery-rule and remote-download writes and the scim/role migrations were listed but not read.

## Findings

6 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-251](#sr-251) | Low | Confirmed | A repository write moves a remote's upstream, weakens its gates or adds a Bastion without a recent sign-in |
| [SR-252](#sr-252) | Low | Confirmed | The malware switch, link addresses, the assistant's endpoint and a Bastion's projects need no recent sign-in |
| [SR-253](#sr-253) | Low | Confirmed | Deleting a group that marks its members external makes them internal without a recent sign-in or roles:write |
| [SR-254](#sr-254) | Low | Confirmed | A holder of identities:write links a login identity to a project Owner and signs in as it |
| [SR-255](#sr-255) | Low | Confirmed | Releases past the malware and signature gates and four more signing-key acts need no recent sign-in |
| [SR-256](#sr-256) | Low | Suspicion | The re-authentication start is a session-cookie GET that no origin guard protects |
| [SR-327](#sr-327) | Info | Confirmed | Emptying every trash can for good needs no recent sign-in, deleting one repository does |

<a id="sr-251"></a>

### SR-251: A repository write moves a remote's upstream, weakens its gates or adds a Bastion without a recent sign-in

- **Severity / CWE:** Low / CWE-306
- **Status:** Confirmed (declarations, the one gate of the write and the three paths past it, read statically;
  nothing was run)
- **Fixed:** 2026-12-25, by the change "moving a remote repository to another upstream, loosening a repository's gate or adding
  a Bastion asks for a recent sign-in" (package SRL-RECENTREPO-1; R-AUTHZ-033, R-API-007, Q-AUTHZ-1300). The write asks before
  anything is stored, and only where the document widens. A unit test and a case of the integration area `repository` hold it. A
  remote added to a virtual repository's members, `remote.integrity` and `remote.privateAddresses` ask nothing, on purpose.
- **Module:** Sweep: A write that mints a credential, changes what is trusted or redirects where secrets go
  carries no recent-authentication mark although its siblings do
- **Location:** `api/openapi.yaml:12039` (`replaceRepository`), `:12111` (`updateRepository`), `:11728`
  (`batchUpdateRepositories`), all without `x-quader-recent-auth`; `internal/api/v1/repositories_api.go:102-121`
  (`writeCaller`, the gate at `:119`); `internal/repository/visibility.go:163-190` (`resolveLevels`, the only
  caller of `RaiseGate` for a repository document); `internal/repository/delegated.go:44-73`
  (`remoteWriteRules`), `:184` (`credentialHostsWiden`), `:211-231` (`restrictedVulnerabilities`), `:235`
  (`weakenedSignatures`), `:241` (`weakenedMalware`); `internal/repository/bastions.go:121-151`
  (`writeBastions`), `internal/repository/service.go:624`
- **Description:** The three writes of a repository document carry no mark, on purpose: the service asks the
  caller's `RaiseGate` inside the write, and `RaiseGate` is `requireRecentAuth`. It is asked in one place only,
  when a visibility level rises. The same document decides three more things of the weight the marked siblings
  have, and none of them asks:
  1. `remote.url` and `remote.extraHosts` of a remote repository. For a well-known repository the same change is
     the marked `setUpstreamRepositoryAddress`, and `docs/security/egress.md:351-357` names the recent
     authentication as what stands between "a compromised administrator session" and a host that "decides what
     every team installs". For every other remote the address moves through the document. The stored credential
     does not follow (`checkKeptCredential`, Q-REPO-503), so the flaw is the redirect, not a leak of the secret.
  2. The gates. The code already knows the order: `weakenedSignatures` (gate off, any anchor, a reference
     added), `weakenedMalware` (`malware.onlyChecked` off) and `weakenedVulnerabilities` are computed and decide
     that a project Owner needs `vulnerabilities:triage`. No path asks for a recent sign-in when one is true,
     while the instance's `updateSignatureSettings` is marked.
  3. The member `bastions`. `writeBastions` adds a row of `repository_bastion`, records
     `repository.bastion.added` and tells the area `authz`: the repository is then served beyond the
     installation's network. R-BAS-134 calls the writers "the people who set its levels"; a raised level asks,
     the added Bastion does not. Its removal is journaled as a narrowing, so the addition is a widening by the
     project's own order.
- **Trigger condition:** an unattended or hijacked session of a project Owner (1 and 3; 2 only to narrow) or of
  a holder of `repositories:write-config` (all three; an administrator or `repository-admin`). No special
  configuration; 3 needs a Bastion that allows the project.
- **Impact:** a lasting change of where a repository's packages come from, of whether unsigned, unscanned or
  vulnerable content is delivered, or of who outside the network is served, without the identity provider's
  round trip. Each is audited (`repository.updated`, `repository.bastion.added`).
- **Fix recommendation:** generalize the gate of `resolveLevels`: one function of the update that is true when
  the level rises, `credentialHostsWiden` or `pathHostsWiden` is true, any of the three `weakened*` is true, or
  `bastionsChanged` adds a name, and that then calls `c.RaiseGate(ctx)` once, after every other rule passed.

  ```go
  if c.RaiseGate != nil && (rises || movesUpstream(cur, nd) || weakensGates(cur, nd) || addsBastion(cur, nd)) {
      if err := c.RaiseGate(ctx); err != nil { return err }
  }
  ```
  Add the three cases to the table of R-API-007.
- **Regression test:** `internal/repository` (unit, the service with a fake store): four updates of one remote
  repository with a `RaiseGate` that returns an error (new `remote.url`; `signatures.onlyVerified` off;
  `malware.onlyChecked` off; one more name in `bastions`), each expects that error; an update that only narrows
  expects none. Bytes, milliseconds.
- **Dependencies:** [SR-094](module-05-management-api-n-to-z.md#sr-094) (same mark, other operations); R-API-007, R-AUTHZ-033
  rule 4, R-REPO-073, R-BAS-134,
  R-SIG-061, Q-MAL-31

<a id="sr-252"></a>

### SR-252: The malware switch, link addresses, the assistant's endpoint and a Bastion's projects need no recent sign-in

- **Severity / CWE:** Low / CWE-306
- **Status:** Confirmed for the declarations and for the handlers (none calls `requireRecentAuth`; its four
  callers are `authorize.go:320`, `repositories_api.go:119`, `upstream_repositories_api.go:89` and
  `bastion_registrations_api.go:373`). For the assistant: that a read tool runs with the turn's principal is
  taken from the module review of the assistant, not traced again here.
- **Fixed:** 2026-12-25, by the change "changing the malware switch, download links, the assistant's endpoint or the trash can's
  settings asks for a recent sign-in" (package SRL-RECENTSET-1; R-API-007, Q-API-1401). The four operations ask as whole
  operations. A unit test holds them.
- **Module:** Sweep: A write that mints a credential, changes what is trusted or redirects where secrets go
  carries no recent-authentication mark although its siblings do
- **Location:** `api/openapi.yaml:23917` (`updateMalwareSettings`), `:24313` (`updateDownloadLinkSettings`),
  `:20303` (`updateAgentSettings`), `:22640` (`allowBastionProject`); `internal/api/v1/malware_api.go:159`;
  `internal/api/v1/download_links_api.go:152-190`, `internal/downloadlinks/links.go:203-209` and `:323-326`
  (the public address is the address a link is signed for); `internal/api/v1/agent_api.go:193-218`,
  `internal/agent/settings.go:304-333` (`apply`); `internal/api/v1/bastion_projects_api.go:55`
- **Description:** The marked siblings are the instance's settings that decide trust or exposure:
  `updateAuthSettings`, `updateVisibilitySettings`, `updateSignatureSettings`, `updateLimitSettings` (the mode
  of the download limits), the four writes of exposure rules. Four writes of the same kind are not marked:
  1. `updateMalwareSettings`: `onlyChecked` off opens the malware gate of every repository at once
     (`settings:write`). The mode of the download limits is marked.
  2. `updateDownloadLinkSettings`: `publicAddresses` names, per storage connection, the https origin a
     download is redirected to. `decide` and `Link` take the address from the settings and sign for it; the
     link check proves the connection's endpoint, not the public address. A new address sends every later
     large download of that connection to another host, which then serves the bytes (a client that checks no
     digest installs them).
  3. `updateAgentSettings`: `endpointUrl` is the model endpoint every turn talks to; `access` decides who
     takes a turn, anonymous callers included. The stored key is bound to its host (`applyKey`), so it does
     not travel, but the conversations and the answers of the read tools the model asks for do.
  4. `allowBastionProject`: the administrator's half of what leaves the network through a Bastion (R-BAS-134,
     `endpoints:write`). The exposure rules of the same capability are marked.
- **Trigger condition:** an unattended or hijacked session of an administrator (1 to 3, `settings:write`) or of
  an administrator or security administrator (4, `endpoints:write`).
- **Impact:** lasting changes of what is delivered unchecked and of which host receives downloads or
  conversations, without the round trip. All four are audited.
- **Fix recommendation:** mark `updateMalwareSettings`, `updateDownloadLinkSettings`, `updateAgentSettings` and
  `allowBastionProject` with `x-quader-recent-auth: true`, or ask inside the write as `updateBastion` does for
  `limits.mode` (only when `onlyChecked` goes off, an address or the endpoint's host changes). Extend the
  classification test beyond the five capabilities it covers (`settings:write`, `security-settings:write`,
  `endpoints:write`, `repositories:write-config`), so a new write of these is classified as well.
- **Regression test:** `internal/api/v1`, beside
  `TestR_API_007_EveryWriteThatWidensAPrincipalsRightsAsksForARecentSignIn`: the four operation ids in the
  table of widening writes; the existing loop then proves 401 `reauthentication_required` for a stale session
  and no question for a token. Milliseconds.
- **Dependencies:** [SR-094](module-05-management-api-n-to-z.md#sr-094) (same fix: the declaration and the table of R-API-007);
  R-API-007, R-MAL-019,
  R-STOR-074, R-AGENT-001, R-BAS-134

<a id="sr-253"></a>

### SR-253: Deleting a group that marks its members external makes them internal without a recent sign-in or roles:write

- **Severity / CWE:** Low / CWE-863 (with CWE-306)
- **Status:** Confirmed (declaration, handler, domain function and the status rule read; nothing was run)
- **Fixed:** 2026-12-25, in two halves. The recent sign-in, by the same change as SR-252 (package SRL-RECENTSET-1; R-API-007,
  R-AUTH-044, Q-API-1401): deleting a group asks for it, and the audit event says when the group had marked its members
  external; a case of the integration area `identity` holds the event. The `roles:write` half, by the change "only who may bind
  roles makes a holder of a system role external or internal through a group" (package SRL-GROUPGUARD-1; Q-AUTHZ-1180): the
  deletion is `403` without `roles:write` when a user in such a group holds a system role.
- **Module:** Sweep: A write that mints a credential, changes what is trusted or redirects where secrets go
  carries no recent-authentication mark although its siblings do
- **Location:** `api/openapi.yaml:4371` (`deleteGroup`, no mark); `internal/api/v1/groups_api.go:165`;
  `internal/auth/principal/groups.go:425-456` (`DeleteGroup`, the guard at `:439`);
  `internal/auth/principal/external.go:16-29` (`externalOf`);
  `internal/api/v1/recent_auth_membership_test.go:93` (the classification "takes the group")
- **Description:** A user is external by its own flag or by membership of a group with `membersExternal`
  (R-AUTH-044). Clearing the flag is the marked `updateUser`, switching `membersExternal` off is the marked
  `updateGroup` (the test's reason: "membersExternal off widens"), removing the member is the marked
  `patchGroupMembers`. `docs/security/visibility.md:112` states the rule: whether a user is external is changed
  with `identities:write` "with recent authentication". `DeleteGroup` removes the group with its memberships in
  one statement and has no check of `MembersExternal`; its declaration has no mark, and the classification
  test files it under "takes the group". The members are internal from the next read of the principal cache.
  The guard is the same enumeration as in the reported group finding: `guardRoleHolder(g.ID)` asks about the
  group only, so a member that holds a system role changes status without `roles:write`, here in the widening
  direction.
- **Trigger condition:** a session of a holder of `identities:write` (administrator, security administrator)
  without a recent sign-in, or a token with that capability; a group of an origin other than `scim` that marks
  its members external and carries no system role.
- **Impact:** every member of the group that is not external by its own flag issues technical tokens, secrets
  and CI mappings again (`internal/api/v1/external_issue.go`), and the level `internal` admits it again
  (`internal/authz/visibility.go`). Audited as `group.deleted` only, not as `group.external_changed`.
- **Fix recommendation:** in `DeleteGroup`, when `g.MembersExternal` is set, call `guardRoleHolder` for each
  member (the fix of the reported group finding) and record the status change; mark `deleteGroup` with
  `x-quader-recent-auth: true`, as the removal of a deny is marked for policies ("a deleted deny widens").
- **Regression test:** `internal/api/v1`: move `deleteGroup` to the widening table of the classification test.
  `internal/auth/principal`: delete a group with `membersExternal` and one member that holds a role as a caller
  whose `RoleHolders` refuses; expect 403 and the group in place. One row, milliseconds.
- **Dependencies:** [SR-070](module-02-authentication.md#sr-070) (same
  guard, the opposite direction); R-API-007, R-AUTH-044, Q-AUTHZ-69

<a id="sr-254"></a>

### SR-254: A holder of identities:write links a login identity to a project Owner and signs in as it

- **Severity / CWE:** Low / CWE-269
- **Status:** Confirmed for the write (guard, link, lookup at sign-in read statically). Not verified: a run; the
  sign-in path after `resolveUser` was read for the lookup only.
- **Fixed:** 2026-12-24, by the change "whoever may manage users but not roles can no longer add a login to an account in use
  and sign in as that person" (package SRL-IDLINK-1; R-AUTHZ-011, R-AUTH-016, Q-AUTHZ-550). Once a user signs in with a linked
  identity, an identity at another provider, the subject of a waiting link and a new address while a link waits need
  `roles:write`, and `user.updated` names each login that was added. An integration test of the area `identity` holds it with
  eleven requests. What stays is in H-2881: who may manage identities still decides the first login of a user who never signed
  in, also of one who is an Owner already.
- **Module:** Sweep: A write that mints a credential, changes what is trusted or redirects where secrets go
  carries no recent-authentication mark although its siblings do
- **Location:** `internal/auth/principal/manager.go:688-714` (`UpdateUser`, the guard at `:712`), `:783-809`
  (`patchIdentity`); `internal/auth/principal/guards.go:24-33` (`guardRoleHolder`);
  `internal/meta/postgres/queries/identity.sql:457-464` (`IdentityHoldsRole`);
  `internal/auth/principal/provisioner.go:160-167` (`resolveUser`); `internal/api/v1/auth_services.go:116-131`
- **Description:** `guardRoleHolder` lists one way to hold a privilege: a row of `authz_role_binding` of the
  principal or of one of its groups. A user who is Owner of a project by a direct membership, who owns
  packages, who is named with `manage` in a policy or who holds a CI delegation has no such row. `UpdateUser`
  therefore lets a caller with `identities:write` alone add an identity entry with a subject, which
  `patchIdentity` links at once, and `resolveUser` returns that user for the next login of the subject. The
  reported group finding covers the membership of a group that is Owner; this is the other route to the same
  roles, through the account itself, and it also reaches a principal the group route cannot: a user who is a
  member directly. Q-AUTHZ-69 decided the guard for system roles and gives as its reason that taking over a
  role holder "reaches a capability the actor lacks"; `security-admin` holds neither `projects:write` nor
  `repositories:write-config`.
- **Trigger condition:** a caller with `identities:write` and no `projects:write` (the role `security-admin`,
  or a token scoped to it; a session needs a recent sign-in, a token is not asked) that controls a subject at a
  configured login provider not yet linked to a user. The target is any user without a system role that is not
  provisioned by SCIM (`guardSCIMUser`).
- **Impact:** the caller signs in as the target and administers its projects (members, level, repositories,
  service accounts), changes the owners of its packages and uses its delegations. No installation capability is
  gained. Audited as `user.updated` with the field `identities`, not as a change of a project.
- **Fix recommendation:** let the guard ask for every way to hold a privilege, in the transaction of the
  change: extend `IdentityHoldsRole` (or add `IdentityHoldsProjectRole`) by direct and group membership of a
  project with the role Owner or Maintainer, policy entries with `manage`, and CI delegations, and require
  `projects:write` (or `roles:write`) for an identity link, an enable and a profile change of such a user.
- **Regression test:** `internal/auth/principal` (database-backed): a caller whose `RoleHolders` refuses patches
  a user that is Owner of a project with one identity entry that has a subject; expect 403 and no row in
  `user_identity`. One row, milliseconds.
- **Dependencies:** [SR-075](module-03-authorization-core.md#sr-075) (same guard, the group route);
  [SR-001](module-02-authentication.md#sr-001) (same write, the administrator by kind); Q-AUTHZ-69, R-AUTHZ-011, H-394

<a id="sr-255"></a>

### SR-255: Releases past the malware and signature gates and four more signing-key acts need no recent sign-in

- **Severity / CWE:** Low / CWE-306
- **Status:** Confirmed for the declarations and the missing question in the handlers; the handlers' own
  permission checks were not re-read
- **Fixed:** 2026-12-25, by the same change as SR-252 (package SRL-RECENTSET-1; R-API-007, Q-API-1401, Q-API-1402). Returning a
  withheld key to signing asks for a recent sign-in. Promoting, signing again and retiring do not, because the next key's
  creation asks. A release past the malware or the signature gate asks for nothing, by the package's decision: the gap H-5050 of
  [login-and-sessions.md](../../security/login-and-sessions.md). A unit test holds the classification.
- **Module:** Sweep: A write that mints a credential, changes what is trusted or redirects where secrets go
  carries no recent-authentication mark although its siblings do
- **Location:** `api/openapi.yaml:24118` (`createMalwareRelease`), `:25385` (`createSignatureRelease`),
  `:27909` (`reinstateSigningKey`), `:27873` (`retireSigningKey`), `:27661` (`promoteTerraformSigningKey`),
  `:27616` (`resignTerraformSigningKey`); `internal/api/v1/malware_api.go:563`,
  `internal/api/v1/signatures_gate.go:422`, `internal/api/v1/signing_keys.go:151` and `:164`,
  `internal/api/v1/terraform_keys.go:111` and `:126`
- **Description:** The reported finding lists the anchors, the blocks and the create and promote of a
  repository key. The same resources have further writes that change what a client is handed as trusted, none
  marked: a release passes one blob through the malware gate in every repository that holds it
  (`vulnerabilities:triage`, the roles `admin` and `auditor`), or one artifact through a repository's signature
  gate whatever its signatures say (`admin`, `security-admin`, `auditor`); `reinstateSigningKey` returns a key
  the journal replay withheld to `primary` or `next`; `promoteTerraformSigningKey` makes the next key the one
  every download answer names, and Terraform trusts the key the answer names; `resignTerraformSigningKey`
  signs every provider version with the next key; `retireSigningKey` erases the next key's private key.
- **Trigger condition:** an unattended or hijacked session of a holder of `vulnerabilities:triage` with read
  (releases) or of `manage` on the repository (keys).
- **Impact:** one refused artifact is delivered, or the key a repository's clients trust changes, without the
  round trip. Each is audited.
- **Fix recommendation:** mark the six operations, in the same change as the reported finding's list; the
  withdrawals (`deleteMalwareRelease`, `deleteSignatureRelease`) narrow and stay unmarked.
- **Regression test:** `internal/api/v1`: the six ids in the table the reported finding's test compares with
  the document; a stale session answers 401 `reauthentication_required`. Milliseconds.
- **Dependencies:** [SR-094](module-05-management-api-n-to-z.md#sr-094); R-API-007, R-MAL-021, R-SIG-070, R-REPO-080, R-TF-021

<a id="sr-256"></a>

### SR-256: The re-authentication start is a session-cookie GET that no origin guard protects

- **Severity / CWE:** Low / CWE-352
- **Status:** Suspicion for the effect, Confirmed for the route: the handler, `StartFlow`, the authorization
  request and the callback's checks were read. Not verified: that a provider answers without a prompt (the
  specification says so, R-AUTH-011: "an IdP with a live session answers silently"); nothing was run.
- **Documented:** 2026-12-24, in H-18 of [identity-and-authentication.md](../../spec/identity-and-authentication.md), with the
  change of SR-254 (package SRL-IDLINK-1). No code was changed, so the finding is not counted as fixed. H-18 says now that any
  site can start a sign-in or a re-authentication by a navigation, that the user's own browser then gets a new session with a
  new sign-in time where the identity provider answers silently, and why a check of the origin on `purpose=reauth` alone would
  close nothing. A README's link to it is SRF-READMEAUTH-1's.
- **Module:** Sweep: A write that mints a credential, changes what is trusted or redirects where secrets go
  carries no recent-authentication mark although its siblings do
- **Location:** `internal/api/login/login.go:116-134` (`HandleStart`); `internal/auth/oidc/flow.go:63-98`
  (`StartFlow`), `:105-125` (`authorizationURL`), `:227-253` (the callback's re-authentication branch),
  `:428-446` (`reauthSession`); `internal/auth/session/cookie.go:58` (the session cookie is `SameSite=Lax`);
  `internal/api/login/connect.go:39` (the sibling's guard)
- **Description:** `GET /auth/oidc/{providerId}/start?purpose=reauth` reads the session cookie itself, outside
  the authentication stage, so neither the CSRF token nor the start-up check `SessionMethodGaps` sees it. The
  reported sibling, the connect start, refuses two values of `Sec-Fetch-Site`; the local login checks `Origin`
  or `Sec-Fetch-Site` (`login.go:220`, `:245`). This start checks nothing: a top-level navigation from any
  site carries the cookie, `StartFlow` seals a flow for that session and redirects to the provider, and the
  authorization request carries no `prompt` and no `max_age`. Where the provider answers silently, the callback
  finds the flow cookie, the binding and the same session (`reauthSession`), ends the session with
  `reauth_rotated` and creates a new one with a fresh `authenticated_at`. A plain start (`purpose` absent)
  from another site ends the cookie's session as well (`ReplaceCookie`, `internal/auth/session/store.go:567`)
  and opens a new one.
- **Trigger condition:** a signed-in user opens a page of any other site (or a link from a mail) that navigates
  to the start route; a login provider with a live session for that user that does not prompt. No credential
  of the attacker.
- **Impact:** the mark R-API-007 rests on is renewed without an act of the user: `recent_auth_window` (1 h by
  default) can be held open by a page that repeats the navigation, so a session left open stays able to make
  every marked write. The attacker gains no request of its own (the CSRF check of the writes stands), a stolen
  cookie is ended by the rotation, and the old session's access to connected CI accounts ends (R-AUTH-011).
  It adds to H-18 only the remote trigger.
- **Fix recommendation:** refuse a start with `purpose=reauth` whose `Sec-Fetch-Site` is present and not
  `same-origin` (the UI starts it from its own origin), and send `max_age=0` with a check of `auth_time` for
  this purpose once H-18 is taken up.

  ```go
  if reauth && r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin" { /* 403 */ }
  ```
- **Regression test:** `internal/api/login`: `HandleStart` with `purpose=reauth`, a valid session cookie and
  `Sec-Fetch-Site: cross-site` answers 403 and sets no flow cookie; with `same-origin` it redirects. No
  provider, milliseconds.
- **Dependencies:** [SR-065](module-01-http-edge.md#sr-065)
  (same class of route, shared guard); H-18, R-AUTH-011, R-AUTH-012

<a id="sr-327"></a>

### SR-327: Emptying every trash can for good needs no recent sign-in, deleting one repository does

- **Severity / CWE:** Info / CWE-306
- **Status:** Confirmed for the declarations; the purge job itself was not read
- **Fixed:** 2026-12-25, by the same change as SR-252 (a rider of the package SRL-RECENTSET-1; R-STOR-022, R-STOR-023,
  Q-API-1401): emptying the trash can for the installation and changing its settings ask for a recent sign-in. Removing named
  entries does not. A unit test holds it.
- **Module:** Sweep: A write that mints a credential, changes what is trusted or redirects where secrets go
  carries no recent-authentication mark although its siblings do
- **Location:** `api/openapi.yaml:17357` (`purgeTrash`), `:17229` (`deleteTrashItems`), `:20183`
  (`putStorageSettings`); `internal/api/v1/trash_api.go:290` and `:324`,
  `internal/api/v1/storage_settings_api.go:143`
- **Description:** R-API-007 marks the delete of a repository, one or several, because it cannot be taken back.
  The trash can is what makes every other deletion reversible, and its three ends are unmarked: `purgeTrash`
  removes every entry of every repository for good (role `admin`), `deleteTrashItems` removes named entries
  for good (`delete` or `manage`), and `putStorageSettings` with `trash.retentionDays: 0` removes every entry
  at the next collection run and, with the trash can off, sends later deletions straight to removal.
- **Trigger condition:** an unattended or hijacked administrator session (`purgeTrash`, `putStorageSettings`)
  or a session with `delete` on a path (`deleteTrashItems`).
- **Impact:** irreversible loss of everything deleted within the retention, by one request. No confidentiality
  or integrity effect.
- **Fix recommendation:** mark `purgeTrash`; ask inside `putStorageSettings` when the retention falls to 0 or
  the trash can is switched off. `deleteTrashItems` may stay as it is if the owner counts it as the second
  half of a deletion the caller already made.
- **Regression test:** `internal/api/v1`: `purgeTrash` with a stale session answers 401
  `reauthentication_required`. Milliseconds.
- **Dependencies:** [SR-094](module-05-management-api-n-to-z.md#sr-094) (the same table); R-API-007, R-API-022, R-STOR-023

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-18 (`docs/spec/identity-and-authentication.md:8263`, R-AUTH-011 at `:1164`) | The re-authentication round trip sends no `prompt` and no `max_age` and reads no `auth_time`: a provider with a live session answers silently, so a browser left open passes every marked write after one redirect | Low | `internal/auth/oidc/flow.go:105-125` |
| R-API-007 (`docs/spec/api-and-ui.md:376`), not an H id | A token is never asked for a recent sign-in: every marked write is reached by a token that holds the capability; `requireRecentAuth` returns nil for every method but the session | Low | `internal/api/v1/tokens_api.go:196-200` |
| Q-BAS decision (`docs/spec/bastion.md:8576`, `:13402`), not an H id | Enabling a disabled Bastion registration and switching its handover on ask no recent sign-in, while enabling a user or a service account does | Low | `internal/api/v1/bastion_registrations_api.go:373` |
| H-394 (`docs/spec/authorization.md:9154`) | Whoever fills a group that is a member of a project holds its role; the neighbour of the identity-link finding above | Low | `internal/auth/principal/guards.go:24` |

## Checked and found sound

| Defence | Where |
|---|---|
| The mark is enforced in one place, after the permission, for all 82 marked operations; an undeclared operation is denied | `internal/api/v1/authorize.go:289-326` |
| A personal token is created for the caller only; the local administrator holds none; a derived token is bound to its parent | `internal/api/v1/tokens_api.go:427-476` |
| A technical token's secret is issued by an administrator, an Owner of the account's project or a token of the account only; `identities:write` alone issues none, whatever the account holds | `internal/api/v1/technical_tokens_api.go:313-343` |
| The PATCH of a technical token changes the description only (the classification's claim holds) | `internal/api/v1/technical_tokens_api.go:241-285` |
| Nobody rotates another user's token; a service account's token rotates by an administrator or its own line only | `internal/api/v1/tokens_api.go:960-995` |
| `rotateCurrentToken` answers a token only, never a session | `internal/api/v1/tokens_api.go:1000-1010` |
| The upload token a stale session can mint lives five minutes with `read` and `deploy` on one repository; it reaches no marked write (`createFileLink` takes a session only, an owner change needs `manage` in the scope) | `internal/api/v1/upload_tokens_api.go:27-64`, `internal/authz/ownership.go:901-928` |
| A connected CI account is the caller's own provider access, sealed with the session cookie, and grants nothing in Quader | `internal/api/v1/ci_accounts_api.go:32-43` |
| A stored credential of a remote repository does not follow a new `url`, a new host with `sendCredentials`, `forwardAuthOnRedirect` or `ansible.authUrl`, for every writer | `internal/repository/delegated.go:44-110`, `:184-191` |
| The assistant's stored key is kept and tested only for the host it was given for | `internal/agent/settings.go:351-382`, `:611-627` |
| An outbound proxy's stored password is bound to its host (read at the refusal only) | `internal/outboundproxies/proxies.go:187-215` |
| A raised level asks inside the write, for a repository document (eight callers of `writeCaller`) and for the three well-known writes that set a level (`upstreamCaller` at `:323`, `:356`, `:427`) | `internal/repository/visibility.go:185-189`, `internal/api/v1/upstream_repositories_api.go:83-91` |
| Switching the clients of `upstream/clamav` on asks inside the write | `internal/repository/upstream_ops.go:750-753` |
| A change of a Bastion's `limits.mode` asks inside the write | `internal/api/v1/bastion_registrations_api.go:371-374` |
| The registry presets hold no credential and no repository follows them; a client certificate has no change operation | `api/openapi.yaml:20656`, `:3372` (declarations and descriptions) |
| An auto-join group takes no administration role and no project membership, so `createUser` hands only the base of a signed-in user (noted by module 2, round 1) | `internal/auth/principal/groups.go:356-375` |
| A policy has no deny effect per principal (include and exclude patterns only), so deleting a principal lifts no deny | `internal/authz/store.go:476-513`, `internal/meta/postgres/migrations/00024_projects_policy_entries.sql:13` |
| A package owner entry grants no action by itself: an owner changes owners only while it may deploy and its scope admits `manage`; a Bastion, `anonymous` and `authenticated` own nothing | `internal/authz/ownership.go:822-858`, `:901-918` |
| The patch guard that decides on raw presence exists once (`bastionPatchAllowed`, reported); no other handler of `internal/api/v1` mixes two capabilities by presence | `internal/api/v1/bastion_registrations_api.go:407-424` |
| The 34 unmarked writes the classification test lists as not widening were compared with their reasons; all hold but `deleteGroup` (finding above) | `internal/api/v1/recent_auth_membership_test.go:65-100` |
| Configuration as code (`config/apply`, named in R-API-007's table) is not built: no operation exists to mark | `docs/spec/api-and-ui.md:4167-4176` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| The eight SCIM writes (`internal/api/v1/scim_api.go`, `internal/scim`) and the triggers of `internal/meta/postgres/migrations/*scim*`, `*role*` | time; module 16 read migration 00215 |
| The 20 unmarked writes of `limits:write` (profiles, assignments, maxima, quotas, `liftLimitBlock`) | time; declarations listed only |
| The delivery rules and requests of remote curation (10 writes, `manage` decided in the handler) | time; declarations and two descriptions read |
| The cleanup rules (17 writes), remote downloads and syncs (12 writes), property sets, deprecation, yank | not of the class by their declarations; handlers not read |
| `createBastion`, `deleteBastion`, `removeBastionProject`, `revokeBastionToken`, the `egress` member | declarations and descriptions only |
| `createClientCertificate`, `setRegistryPresets`, `putOciSettings`, `testDownloadLink`, `testAgentEndpoint` beyond the key | declarations and descriptions only |
| Whether a virtual repository's member list (a remote member added) should count as moving the upstream | not traced |
| The logout route and the local login's use of the session cookie outside the stage | time; module 1 and 2 |
| The effect of each finding at run time | no test or server was run |

## Notes

- The pass over `api/openapi.yaml` (identical to `internal/api/v1/openapi.yaml`): 634 operation ids, 318 writes,
  82 marked, 236 unmarked. Unmarked writes by declaration: `authenticated: true` with the decision in the handler
  71, `settings:write` 24, an action on a repository 24, `identities:write` 22, `limits:write` 20,
  `repositories:write-config` 18, `role: admin` 14, `security-settings:write` 9, `tokens:revoke` 7, public 7,
  `vulnerabilities:triage` 6, `endpoints:write` 4, `ci:read` 4, the Bastion interface 3, `ci:write` 2,
  `endpoints:read` 1.
- The classification test covers five capabilities (`identities:write`, `roles:write`, `policies:write`,
  `projects:write`, `ci:write`). Every finding above but the group delete lies outside them: a write of
  `settings:write`, `security-settings:write`, `endpoints:write`, `repositories:write-config`, of a repository
  action or of `role: admin` is not classified by any test.
- `createUser` and `unlockBreakGlass` carry no mark; module 2 (round 1) noted both, and they are not repeated.
- The check of finding 5 of the earlier list (the SCIM connector in a policy) left open whether package
  ownership can name the connector: `ownerRef` admits an instance service account, so it can; the owner entry
  alone grants no action (see the table above).
