# The security gaps of 2026-12-01, H-1052 and Q-SIG-53

> **State (2026-12-09):** planned, not started. Item 2 of [open.md](../open.md). The owner's order of 2026-12-09: "Die "Sieben
> Sicherheitslücken vom 2026-12-01" können jetzt bearbeitet und geschlossen werden. Arbeite alles ab (außer die ausstehenden Formate)
> was wir vorher noch erledigen sollten." Nine packages; eight start without a question, one (P-PUB) waits for the one item for the
> owner at the end of this page.

Written by the development agent's planner on 2026-12-09 against `main` at `aba2cead0`. Marks: **[V]** read in the spec or the code;
**[I]** inferred. Line numbers are those of that commit.

| Gap | Choice in one line | Package |
|---|---|---|
| H-2513 | A link is made only by a person through a session with a recent sign-in, opens only while its creator may still deploy to its path, and is shown again only to its creator | P-LNK |
| H-2514 | An external caller issues no technical token or secret and writes no project-tier or delegated CI mapping | P-EXT |
| H-2515 | Every writer gives the upstream secret again when the URL, a credential host, the redirect forwarding or `ansible.authUrl` changes | P-REM |
| H-2516 | At a public login issuer a pending link needs the subject or a verified e-mail equal to the stored one, never the name alone | P-PEND |
| H-2517 | Registry token payload version 3 derives its keys with the installation's incarnation; versions 1 and 2 are refused (closes H-2463) | P-RGT |
| H-2518 | Every caller gets the anonymous caller's rule: an advisory exists for a caller only where it names a finding the caller reads | P-ADV |
| H-2519 | A query in a remote's URL is refused for every remote, not for mirrors only | P-REM |
| H-1052 (b) | No fork pipeline ever gets a token (Q-CI-9 option (c), the owner's); GitLab tokens need `job_project_id`; `pull_request_target` is refused | P-FORK |
| H-1052 (a) | A public CI's token is no longer `internal` only if the owner says yes: it changes his definition of Q-AUTHZ-268 | P-PUB |
| Q-SIG-53 | Option (b): an identity key may be ECDSA P-256 or P-384 or RSA 2048/3072/4096; npm signs only with P-256 | P-SIG |
| Ceph, Alertmanager | Nothing to build; recorded in [decisions.md](../decisions.md) | — |

## 1 · H-2513 · A link outlives the token and the access of whoever created it

### What is specified [V]

- The owner's request (`docs/spec/storage.md:6395-6399`): files "die nur mit dem richtigen Link gefunden werden können". R-STOR-112
  (`storage.md:6417-6470`) and R-API-088 (`api-and-ui.md:3055-3085`): whoever may `deploy` to the path creates, lists, shows again and
  revokes; no expiry (Q-STOR-539); a link follows its item through an overwrite (Q-STOR-536).
- The gap (`docs/security/file-links.md:106-117`) asks three things: what ends a link, who may create one, who may see one again.
- R-AUTH-027 (`identity-and-authentication.md:2792-2832`): "A token can never mint a credential that outlives or outranks itself". A link
  made by a token today does both: it has no expiry and survives the token.

### What exists [V]

| Area | Where | State |
|---|---|---|
| Create | `internal/api/v1/file_links_api.go:43-72` | `deploy` on the path (`mayLink`), `security-settings:write` while `public` is restricted; every credential, no recent sign-in |
| Show again | `file_links_api.go:156-171` (`GetFileLink`) | the link's `url` to every holder of `deploy` on the file |
| Row | `internal/meta/postgres/migrations/00173_file_links.sql`; `filelinks.go` `Create` | `created_by` (uuid, no foreign key) is stored and never read at use |
| Use | `internal/auth/link.go:73-115` (`byLink`) → `internal/app/m1_convert.go:81` → `internal/httpserver/principal.go:154` (`LinkReach`) → `internal/api/edge/subject.go:70` → `internal/authz/link.go` (`decideLink`) | the link's own facts only; nothing about its creator |
| Recent sign-in | `internal/api/v1/tokens_api.go:194` (`requireRecentAuth`) | applies to a session only; "a caller that presents a token is not asked" |
| Session only | `internal/api/v1/ci_accounts_api.go:30-35` (`accountCaller`) | the existing pattern: `403 session_required` to every token |
| Clients | `web/src/app/features/file-links/*`; no command of `cmd/` calls the operations | only the web creates links |
| `GET` with recent sign-in | `api/openapi.yaml` | 74 operations carry `x-quader-recent-auth`, none of them a `GET` |

### Options

| Question | Option | For | Against |
|---|---|---|---|
| What ends a link | (a) its creator's live access: it opens only while the creator is an active user who may `deploy` to its path (chosen) | one rule for removal from the project, a group change, a policy change, disable and delete; no event to miss; no migration (`created_by` exists) | one more decision per link request |
| | (b) the end of the token that made it (`derived_from`, as R-AUTH-027 for tokens) | the derivation rule word for word | a session-made link has no token; rotation and retention of token rows decide a link's life |
| | (c) an expiry on every link | bounds every leak | against the owner's purpose: a published download stops by itself (Q-STOR-539 chose none) |
| | (d) revoke by event (member removed, user disabled) | a revoked link never comes back | misses changes of groups and policies, which have no per-user event |
| Who creates | (a) a person through a session with a recent sign-in, as R-AUTH-011 asks of every act that mints a long-lived credential (chosen) | a leaked token, a CI job and a narrow token mint no permanent public credential | a pipeline cannot publish a link; nothing shipped does so today |
| | (b) every credential, the link derived from its token | pipelines publish links | a CI token lives minutes, so its link would too; a personal token's link ends with the token, which the publisher did not choose |
| Who sees it again | (a) its creator, through a session with a recent sign-in, holding the creation's rights now (chosen) | one token or one deploy holder no longer collects every publisher's links | another deploy holder who wants the link makes one of their own |
| | (b) the creator and the project's Owners | an Owner recovers a link of a departed publisher | that link stops anyway, by (a) of the first question |

### Design

- **Create** (`createFileLink`): `x-quader-recent-auth: true`; a caller whose credential is not a session gets `403 session_required`
  before anything is read (the `accountCaller` pattern). Rights unchanged: `deploy`, and `security-settings:write` while `public` is
  restricted.
- **Show again** moves to `POST …/links/{linkId}/reveal` (`revealFileLink`) with `x-quader-recent-auth: true`: a session only; the caller
  must be the link's creator and hold the creation's rights now; anyone else who may manage the link gets `403 forbidden` ("Only the
  person who created a link is shown it again"). `GET …/links/{linkId}` stays and never carries `url` or `address`. A `POST` keeps the
  validator as it is (no `GET` carries the flag today) and keeps a credential out of every `GET` answer.
- **Use**: `filelinks.ResolveLink` returns `CreatedBy`; the stage resolves it through the principal cache it already asks
  (`auth/stage.go:535-566`: status, groups, external) into the link's credential; `LinkReach` and `authz.LinkTarget` carry the creator;
  `decideLink` opens the file only while the creator is an active user and the creator's own decision (grants, roles, capabilities; no
  token scope, no endpoint rule, no Bastion ceiling, which belong to a request, not to a person) allows `deploy` on the path. A creator who
  is not a user (a service account, a CI mapping, a link made before this change by a token) or who is unknown never opens the file. The
  refusal is the one refusal of an unknown link (R-STOR-113), byte for byte.
- **The list** (`listFileLinks`) shows a new state `creatorWithoutAccess` beside `active`, `revoked`, `fileDeleted`, decided once per
  distinct creator of the page. A link in that state opens again when its creator's access returns, as the creator's personal tokens do
  (R-AUTH-021: a dormant user's tokens fail and come back with the next sign-in). Every deploy holder still lists and revokes it.
- **A Bastion** serves a link by the main installation's answer [I]; it keeps that answer until its answer period ends (R-BAS-020), as
  for a revoke (H-2502).
- Q-STOR-536 (a link follows its item through an overwrite) stays: it is the publisher's purpose; it becomes a residual H of its own.

### Decision blocks

```markdown
### Q-STOR-644 · Only a person makes a link, through a session with a recent sign-in

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A session with a recent sign-in; every token `403 session_required` (chosen) | R-AUTH-011's rule for an act that mints a long-lived credential | A leaked, narrow or CI token mints no permanent public credential (R-AUTH-027) | A pipeline cannot make a link |
| (b) Every credential, the link derived from its token | | Pipelines make links | A CI token's link would live minutes; a personal token's link ends with a token the publisher rotates |

**Choice:** (a). **Applied in the spec:** R-STOR-112, R-API-088, R-UI-278; closes H-2513 with Q-STOR-645 and Q-STOR-646.

### Q-STOR-645 · A link opens only while its creator may deploy to its path

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decided at every request: the creator is an active user whose own decision allows `deploy` on the path (chosen) | The link is as alive as its creator's access | Removal, group and policy changes, disable and delete all end it; no event can be missed | One decision more per link request |
| (b) The end of the creating token | | R-AUTH-027 word for word | A session has no token |
| (c) An expiry | | Bounds a leak | Against the owner's purpose (Q-STOR-539) |
| (d) Revoked by events | | Never comes back | Misses group and policy changes |

**Choice:** (a). A creator who is not a user, or is unknown, opens nothing; the list names the state `creatorWithoutAccess`, and the
link opens again when the access returns, as the creator's personal tokens do.

### Q-STOR-646 · A link is shown again to its creator only

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The creator, through a session with a recent sign-in, with the creation's rights now; `POST …/links/{linkId}/reveal` (chosen) | | One credential no longer collects the links of every publisher | Another publisher makes a link of their own |
| (b) The creator and the project's Owners | | An Owner recovers a departed publisher's link | That link stops by Q-STOR-645 anyway |
| (c) Every holder of `deploy` (built until 2026-12-09) | | | The gap H-2513 |

**Choice:** (a). `GET …/links/{linkId}` never returns the link.

### Q-STOR-647 · A link whose creator lost access stays and comes back with the access

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) It stays, shown as `creatorWithoutAccess`, and opens again when the access returns (chosen) | | A dormant publisher's links come back with the next sign-in, as the personal tokens do (R-AUTH-021) | A link stays in the list until someone revokes it |
| (b) Revoked for good on the first refusal | | Never comes back | A request decides a revoke; a short disable ends every published link |

**Choice:** (a).
```

Q-UI-1865: the list shows `creatorWithoutAccess` with its sentence ("The person who created it can no longer publish here"). Q-UI-1866:
"Show link" appears only on the caller's own links; every other row offers revoke. Residual gaps on `file-links.md`: H-2877 (a link opens
every later version written in place while its creator may deploy, Q-STOR-536); H-2878 (a Bastion serves a link whose creator lost
access until its kept answer's period and grace end). The heading H-2513 goes.

### Tests

| Test | Tier | Time, data |
|---|---|---|
| `TestR_STOR_112_ALinkOpensOnlyWhileItsCreatorMayDeploy` (`internal/authz`): creator allowed opens; without `deploy`, disabled, unknown, a service account or CI mapping as creator: no file | unit | milliseconds, none |
| `TestR_STOR_113_AnUnknownCreatorIsTheRefusalOfAnUnknownLink` (`internal/auth`, fake principal cache) | unit | milliseconds |
| `TestR_API_088_OnlyASessionMakesAndRevealsALink` (`internal/api/v1`): a personal, a service-account and a CI token get `403 session_required`; a second deploy holder's reveal `403`; `GET` has no `url` | unit | milliseconds |
| `TestR_STOR_112_ALinkOpensOneFile…` (`test/integration/files`) extended: create and reveal through a session, a token's create refused, the list's `creatorWithoutAccess` after the creator leaves the group | integration | +1 s, bytes |
| `test/integration/bastion/revocation_test.go`: its link is created through a session | integration | 0 s |
| the list's state and the reveal act (`web/src/app/features/file-links/*.spec.ts`) | web unit | +1 s |

Each fails with the fix removed: the authz test opens with a creator without `deploy`; the API test gets `201` for a token. The files
environment presents a session by the header `X-Test-Session` (`test/integration/files/env_test.go:244-276`) but has no session store, and
`requireRecentAuth` answers a session without one `unavailable` (`tokens_api.go:198-200`): the package adds a fake validator to that
environment.

## 2 · H-2514 · An external project Owner issues a credential that reads every `internal` repository

### What exists [V]

- `technicalIssuer` (`internal/api/v1/technical_tokens_api.go:310-338`) admits an administrator, an Owner of the account's project
  (`pa.Owns`) or the account's own token; nothing asks `External` (`internal/httpserver/principal.go:272`).
- `Subject.Internal` (`internal/authz/visibility.go:70-75`) is true for every service account and every CI subject: Q-AUTHZ-268 (d), the
  owner's: "Ein Service-Account für ein Projekt ist IMMER ein direkter Zugang zum Projekt" (`authorization.md:7152-7178`); he rejected a flag
  on service accounts.
- Owners and Maintainers write project-tier mappings (Q-CI-97); delegates write delegated mappings (R-CI-023, `ci-federation.md:2490`).
- `internal/errs/codes.go` has no code about external callers.

### Options

| Option | For | Against |
|---|---|---|
| (a) An external caller issues no credential that reads as internal: no technical token, no new secret of one, no project-tier or delegated CI mapping write (chosen) | his definition stays as he wrote it; the account itself, its grants and every other act of an Owner stay | an external Owner asks an internal one or an administrator to issue |
| (b) What an external caller issues carries the external mark | the external Owner works alone | a flag on service accounts, which he rejected (Q-AUTHZ-268); a token would read differently from its account |
| (c) No external user may be Owner | simplest | the partner who runs their own project is a purpose of the role |

### Decision block

```markdown
### Q-AUTHZ-428 · An external caller issues no credential that reads as internal

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refused: a technical token, a new secret and a CI mapping of the project or a delegation tier answer an external caller `403 external_cannot_issue` (chosen) | | Q-AUTHZ-268 unchanged; the account, its grants and the role stay | An external Owner asks an internal one |
| (b) Marked: what an external caller issues is external | | The external Owner works alone | The flag on service accounts the owner rejected |
| (c) No external Owner | | Simplest | A partner's own project needs the role |

**Choice:** (a). It holds for every external caller, through a session or a token. **Applied in the spec:** R-AUTHZ-026, Q-AUTHZ-177,
R-CI-023; closes H-2514.
```

Q-AUTHZ-429 is reserved for the problem text and the role page's sentence. Residual H-2879 on `visibility.md`: a credential an Owner issued
before being marked external keeps reading as internal until it is revoked.

### Tests

| Test | Tier | Time |
|---|---|---|
| a step in `TestR_AUTHZ_026_OwnerServiceAccountsAndTokens` (`test/integration/identity/projects_test.go:395`): the Owner, flagged external, gets `403 external_cannot_issue` for a token and a secret; the account's create answers `201` | integration | +0.3 s |
| the project-tier mapping write of an external caller (`internal/api/v1`, beside `ci_delegations_api_test.go`) | unit | milliseconds |

## 3 · H-2515 and H-2519 · A remote's URL and its stored credential

### What exists [V]

- `restrictedRemote` (`internal/repository/delegated.go:36-113`) returns early unless the caller is restricted (an Owner); only then does
  `credentialHostsWiden` (URL changed, `forwardAuthOnRedirect` switched on, a new `sendCredentials` host) ask for the value again
  (`secret_value_required`). Callers: `service.go:337` (create), `service.go:663` (update), `upstream.go:203` (the unsaved test, which
  refuses `{"set":true}` already, `upstream.go:205-214`).
- `validateAnsible` checks only the host of `ansible.authUrl` (`validate_ansible.go`); `credentialHostsWiden` does not count it.
- Q-REPO-127 (`repositories-and-proxy.md:7094-7124`): "any change of url counts, a path on the same origin included", for Owners.
- `NormalizeUpstreamURL` (`validate_remote.go:245-278`) refuses user info and a fragment and keeps a query. Q-REPO-195
  (`repositories-and-proxy.md:8393-8406`) chose (a), refuse for mirrors only; its option (b), refuse for every remote, was set aside only
  for existing configurations. `probeURL` (`proxy/upstream/probe.go:228-239`) keeps the base's query.
- The web already says `problem.secret_value_required` ("Enter the password or token of this upstream again.").

### Options

| Gap | Option | For | Against |
|---|---|---|---|
| H-2515 | (a) the rule for every writer, `ansible.authUrl` counted (chosen) | one rule; a token with `repositories:write-config` no longer redirects a secret it cannot read | an administrator types the secret again when moving a remote |
| | (b) as today, Owners only | no retyping | the gap |
| H-2519 | (a) refuse a query, and a lone `?`, in every remote's URL (Q-REPO-195 (b)) (chosen) | no credential in a configuration every reader of it sees; one rule; the formats drop a query anyway | an upstream that takes its token in the query needs a header or a reference |
| | (b) keep it and treat the query as a secret | such an upstream works | a second secret field in a URL, redacted everywhere a URL is shown |

### Decision blocks

```markdown
### Q-REPO-503 · Every writer gives an upstream secret again where it would go somewhere new

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every writer: a kept sealed value with a changed `url`, a new `sendCredentials` host, `forwardAuthOnRedirect` switched on or a changed `ansible.authUrl` answers `422 secret_value_required` (chosen) | | No writer sends a secret it cannot read to a host it chose | An administrator types the secret again |
| (b) Owners only (Q-REPO-127 until 2026-12-09) | | | H-2515 |

**Choice:** (a). Amends Q-REPO-127; a mounted reference stays bound to its domain (Q-REPO-493). Closes H-2515.
```

Q-REPO-195 is changed in place: "Status: **Decided by the development agent on 2026-12-09** — option (b), replacing (a)"; rationale: (a)'s
only reason against (b) was existing configurations, which the stage rule removes; the claim that "the formats' requests drop the query"
did not hold for the upstream test (`probe.go:228-239`), whose query handling goes. Q-REPO-504 is reserved for the `ansible.authUrl` member's
text in the Ansible remote's settings, should the builder need a decision of its own there. Rows stored with a query are refused at their next write; no migration (stage rule). The headings H-2515 and
H-2519 go.

### Tests

| Test | Tier | Time |
|---|---|---|
| `internal/repository/restricted_test.go` → `TestQ_REPO_503_EveryWriterGivesTheSecretAgainWhereItWouldGoSomewhereNew`: an administrator's `{"set":true}` with a new path, a new host, a new `sendCredentials` host, `forwardAuthOnRedirect`, a new `authUrl` path; an unchanged URL keeps the value | unit | milliseconds |
| a query and a lone `?` refused for a remote of every class that has a URL (`validate_remote` test) | unit | milliseconds |
| `test/integration/upstream` and `projects`: existing assertions of `secret_value_required`; a test that moves a URL with `{"set":true}` as an administrator changes | integration | 0 s |

## 4 · H-2516 · A pending account is claimed by its username alone

### What exists [V]

- `resolveUser` (`internal/auth/principal/provisioner.go:158-220`): by (issuer, subject); SCIM by claim; `IdentityClaimPendingLink` by
  provider and username (`queries/identity.sql:233-243`); the name taken; JIT or not provisioned.
- The user create refuses a subject (`users_api.go:100-118`, `must_be_null`; `PendingIdentity.subject` is of type `null`,
  `api/openapi.yaml:32559`).
- Login providers carry `public_issuer` (`internal/config/login.go:62-65`), forced for gitlab.com and accounts.google.com (`121-125`); the
  start-up refuses `public` with `jit: true` and no `login_requires_groups` (`335`), and admits `jit: false` with pending links as the only
  gate. SCIM's `link_by` is `username` by default (`internal/config/auth_identity.go:166-193`).
- The archived proof (`671c0633c`, branch `archive/worktree-agent-a8a11e39a3ece5cd2`):
  `TestR_AUTH_007_APendingLinkIsClaimedByTheUsernameClaimAlone` claims Carla's account by the name with another subject and an unverified
  e-mail, and replaces her address.

### Options

| Option | For | Against |
|---|---|---|
| (a) At a public issuer the name is not enough: the subject when the administrator gave one, otherwise `email_verified: true` with an address equal to the user's stored one; at a private issuer the name as today (chosen) | the administrator's plain path is unchanged (name and address); a stranger needs the mailbox | an administrator who knows neither subject nor address uses SCIM or `login_requires_groups` |
| (b) The subject always | exact | an administrator rarely knows a subject; a private IdP's names are its administrators' |
| (c) A verified address always | one rule | Entra and other private IdPs send no `email_verified`, so their pending links would stop |

### Decision blocks

```markdown
### Q-AUTH-667 · At a public login issuer a pending link needs more than the name

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Public issuer: the subject, or a verified address equal to the stored one; private issuer: the name (chosen) | | Nobody signs up at a public service with a chosen name and takes an account | Pre-provisioning at a public issuer needs the address or the subject |
| (b) The subject always | | Exact | Administrators rarely know it |
| (c) A verified address always | | One rule | Private IdPs without `email_verified` |

**Choice:** (a). The user create accepts a `subject` per identity and links it at once; a pending identity at a public provider without a
subject and without a stored address answers `422`. **Applied in the spec:** R-AUTH-007 (first login), the provider rule at
`identity-and-authentication.md:649-660`.

### Q-AUTH-668 · SCIM links by name only behind a private login provider

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The start-up refuses `auth.scim.link_by: username` when `auth.scim.login_provider` is public; `external_id_claim` stays (chosen) | | The same rule as Q-AUTH-667 for SCIM's users | One configuration more to set |
| (b) Allowed | | | H-2516 for SCIM |

**Choice:** (a).
```

Q-AUTH-669 is reserved for the guidance on `public_issuer` of a login provider: true wherever users choose or change their names, a
connector of a public service behind a private issuer included. Residual H-2881 on `login-and-sessions.md`: at a private issuer the name
still claims a pending link, so whoever the IdP gives that name claims the account. The heading H-2516 goes.

### Tests

| Test | Tier | Time |
|---|---|---|
| the archived integration test turned around (`test/integration/identity`): at a public issuer the name with another subject and an unverified address claims nothing and the address stays; a verified equal address claims; a given subject claims by the subject; at a private issuer the name claims | integration | ≈ 1 s, bytes |
| `TestQ_AUTH_668_SCIMLinksByNameOnlyBehindAPrivateProvider` (`internal/config`) | unit | milliseconds |
| the user create with a `subject`, and the `422` at a public provider (`internal/api/v1`) | unit | milliseconds |
| the subject field behind "More options" of the user dialog (`web/src/app/features/users`) | web unit | +0.5 s |

## 5 · H-2517 · A registry token is valid on a second installation (and H-2463)

### What exists [V]

- Payload 2, MAC key by HKDF info `quader registry token v1`, seal key `quader registry token seal v2`
  (`internal/auth/registrytoken/token.go:52-54`); `NewSigner` (`208`), `Verify` (`329`); version 1 still verified (H-2463,
  `docs/security/oci-registry.md:339-346`).
- The incarnation: "a random ID for one life of an installation's database. A restore starts a new incarnation"
  (`backup-and-restore.md:46`); read by `postgres.SystemFacts` and set by `setSystemFacts` (`internal/app/app.go:367-372`), which also sets
  the hop mark; `internal/app/facts.go:52` reads it fresh because "the incarnation changes with a restore".
- The signer is built in `wire_identity.go:252-262` and also signs the scanners' scan and blob tokens (`ForScans`, `ForBlobs`); no non-test
  code of `internal/bastion*` or `cmd/quader-bastion` imports `registrytoken`.

### Options

| Option | For | Against |
|---|---|---|
| (a) Payload 3: both keys derived with the incarnation in the HKDF info (chosen) | a copy refuses at the MAC step, no query; a restore in place ends registry tokens of a life that no longer exists | every registry token in flight fails once after a restore; clients ask again on `401` |
| (b) The incarnation as a sealed claim compared at verify | readable reason | the same input, one compare more, a claim more |
| (c) A copy runs with a key ring of its own (documented) | no code | nothing enforces it |

### Decision block

```markdown
### Q-OCI-282 · A registry token is bound to the installation's incarnation

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Payload 3: the MAC and the seal key are derived with `quader registry token v3`, `… seal v3` and the incarnation (chosen) | | A restored copy refuses the original's tokens at step 2 | Tokens in flight fail once after a restore |
| (b) A sealed claim compared at verify | | | One more claim for the same effect |
| (c) A copy with its own ring | | | Unenforced |

**Choice:** (a). Versions 1 and 2 are refused (Q-OCI-283, pre-alpha), which closes H-2463. Closes H-2517.
```

The signer follows `setSystemFacts`, as the hop mark does. New gap H-2883 on `backup-and-restore.md`: a copy restored from a backup accepts
the original's Quader tokens and sessions directly, since their rows came with it; binding those to the incarnation would end every token
after a restore in place, so a repair has to decide what a copy does with them.

### Tests

`internal/auth/registrytoken`: a token signed under incarnation A fails under B with the same ring; versions 1 and 2 refused; version 3 round
trip with the scan and blob lifetimes. Unit, milliseconds. The `registry` and `oci*` integration areas exercise version 3 unchanged.

## 6 · H-2518 · A signed-in caller learns which advisories a scan of any image found

### What exists [V]

`GetVulnerabilityAdvisory` (`internal/api/v1/vulnerabilities_api.go:729-768`) answers the `404` of a missing advisory only to an anonymous
caller (`c.Anonymous`); Q-VULN-281 (`vulnerability-scanning.md:8466-8481`) chose that for anonymous callers. The web reaches an advisory only
from a finding (`vulnerability-finding.html:112`, `vuln-context.ts:39`).

### Decision block

```markdown
### Q-VULN-341 · An advisory exists for a caller only where it names a finding the caller reads

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every caller: an advisory of which the caller reads no finding answers the `404` of a missing one, with the same statements (chosen) | | No caller learns which advisories the private images have; one rule | A typed address of an advisory without a finding of the caller's is `404` |
| (b) External users only | | | An internal user who reads no image learns the same |
| (c) As built | | | H-2518 |

**Choice:** (a). Amends Q-VULN-281 to every caller; what a caller reads decides which findings count. Closes H-2518.
```

Test: `internal/api/v1/vulnerabilities_public_test.go`, a signed-in caller who reads no finding of an `OCI` advisory gets the missing
advisory's `404`; one who reads one gets `200`. Unit, milliseconds.

## 7 · H-1052 · CI tokens and fork pipelines

### (b) No mapping admits a fork's pipeline

The owner, 2026-12-09: "Lässt ein Mapping Pipelines aus Forks zu? Nein, natürlich nicht." That is Q-CI-9's option (c), "Always deny, no
opt-in" (`ci-federation.md:3874-3900`), which the development agent had set aside for (d).

What exists [V]:

| Area | Where |
|---|---|
| The guard | `internal/ci/select.go:140-185`: a cross-project token skips a mapping without `read_only`, caps one with it to `read`; `CrossProjectSourceDenied` |
| The option | `claims/roles.go:110-125`, `check.go:318-323`, `493-494`; `grants.go:243-251`, `291-292` (`Frozen.CrossProject`); `FrozenVersion = 4` (`grants.go:260`) |
| Elsewhere | `ci/issuance.go:43`, `services.go:24`, `exchange_tx.go:268`, `351`, `358`, `journal_replay.go:590-595`, `mappings_store.go:60`, `mappings_evaluate.go:84`, `158`, `issuances.go:177`, `330`; `reason/reason.go:50`, `119`, `140`; `api/v1/ci_issuances_api.go:135`, `ci_mappings_api.go:165`, `199`, `450`, `463`; the column `ci_token_issuances.cross_project` (`00026_ci_oidc.sql:142`); the web's `mapping-editor`, `pipeline-list.ts`, `ci-model.ts`, `claim-tester.ts` |
| GitLab | profile `internal/ci/profile/table.go:10-32`: `Fork` = `project_id`, `job_project_id`, `source_project_id`; `job_project_id` is not required, and GitLab before 18.4 does not send it; the fixtures of `test/oidcstub/testdata` (GitLab 19.0.1) all carry it |
| GitHub, Forgejo | `table.go:60-78`, `128-141`: no fork claim; `event_name` is required; the spec notes `pull_request_target` (`ci-federation.md:2705-2713`): its job runs on the base's ref with the base's identity while it may check out the fork's code |
| Tests | `test/integration/ci/dryrun_test.go:224-233`, `exchange_errors_test.go:159`, `exchange_mappings_test.go:195` |

Design: the guard refuses every cross-project token before any mapping is evaluated, `400 invalid_request` with the reason
`fork_pipeline_refused` (renamed from `cross_project_source_denied`); the option `options.crossProjectSource`, the warning
`cross_project_read_only`, its comparator rule, the store default, the API member, the web toggle, `Frozen.CrossProject` (bundle version 5),
the issuance's and dry run's `crossProject` and the column go. The GitLab profile requires `job_project_id`, so a GitLab before 18.4 fails
`required_claim_missing` and no fork pipeline in the parent passes unclassified. GitHub and Forgejo refuse `event_name:
pull_request_target` with `fork_pipeline_refused` (a profile list `ForkEvents`).

```markdown
### Q-CI-9 · Default for cross-project (fork) pipelines

Status: **Decided by the owner on 2026-12-09** — option (c), replacing the development agent's choice (d).

The owner: "Lässt ein Mapping Pipelines aus Forks zu? Nein, natürlich nicht."

**Choice:** (c), the owner's. No configuration gives a fork's code a token; the per-mapping opt-in of (d) goes.

### Q-CI-109 · A GitLab token without `job_project_id` is refused

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `job_project_id` is a required claim of the GitLab profile (chosen) | | Every token can be classified; Q-CI-9 holds on every version | GitLab before 18.4 gets no token |
| (b) A token without it counts as a fork | | Same effect | A second reading of a missing claim |
| (c) A token without it passes | | | A fork pipeline in the parent passes unclassified |

**Choice:** (a).

### Q-CI-110 · `pull_request_target` is refused on GitHub and Forgejo

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The profile's `ForkEvents` refuse it with `fork_pipeline_refused` (chosen) | | The event that runs a fork's code under the base's identity gets no token | A maintainer's own use of the event needs another trigger |
| (b) A mapping's `event_name` condition decides | | Flexible | Every mapping must remember it; Q-CI-9 says no configuration |

**Choice:** (a).
```

Q-CI-111 records what the owner's first answer settles without a question: R-CI-005's criterion follows his words "Ein öffentliche CI ja
eine private wie ein internes Gitlab natürlich nicht": `public_issuer: false` is for a CI of the organization itself, an internal GitLab
included, and the sentence "Closed sign-up is not that criterion" goes; the default stays `true` (a wrong `false` would let an every-job
mapping reach strangers, a wrong `true` only asks for a pin), and the issuer form's hint (`web/src/locale/messages.de.xlf:14712`) says it in
his terms. Residual gaps on `ci-federation.md`: H-2884 (`workflow_run` on GitHub runs after a fork's workflow with the base's identity; not
refused, since it serves the base's own runs too); H-2885 (GitHub's setting that sends write tokens to fork pull requests of a private
repository, not observed). H-1052 loses its bullets on `read_only` and on GitLab before 18.4; its heading stays, since a service account
reading `internal` is the owner's definition.

Tests: unit in `internal/ci` and `internal/ci/claims` with the recorded fixtures (bytes): a cross-project token refused before evaluation
whatever the mappings; a token without `job_project_id`; `pull_request_target`; the option unknown. Integration `ci`: the three tests above
lose their `read_only` cases and assert the new reason, net about −0.5 s.

### (a) Is a public CI's token `internal`?

His answer classifies CI systems; R-CI-005 already does that per issuer (`public_issuer`, forced for gitlab.com). It says nothing about what a
public CI's job reads. Q-AUTHZ-268 (d), his, lists "CI tokens" among the internal subjects, without a distinction of issuers, and rejects
leaving CI tokens out (option (c) of that question). So making a public CI's token non-internal **changes his definition**, and it is the one
item for him below. The case for it: on a public CI the maintainers of a pinned namespace invite any account of the service, and that
account's pipeline reads every `internal` repository; on a private CI the accounts are the organization's.

If he says yes, P-PUB builds it after R-CI-024 P3: the exchange records the issuer's `public_issuer` in the frozen bundle (Q-CI-112, one
more bundle version), and `Subject.Internal` is false for a CI subject of a public issuer; Q-AUTHZ-268 is changed in place with his words;
the last bullet of H-1052 on public issuers goes. Tests: unit `internal/authz` (milliseconds); one step in integration `ci` (+0.5 s).

### Interlock with the R-CI-024 plan

| Package | Shares with R-CI-024 | Order |
|---|---|---|
| P-FORK | P1: `claims/grants.go`, `check.go`, `ci/mappings_store.go`, `journal_replay.go`, `reason/reason.go`; P2: `select.go`, `exchange_tx.go`, `mappings_evaluate.go`, `grants.go` (bundle) and a migration | after P1 lands, before P2. It takes bundle version 5; P2 then writes 6, and the R-CI-024 plan's "bundle v5" reads 6 |
| P-PUB | P3: `authz/visibility.go`, `auth/stage.go`, `api/edge/subject.go`, `grants.go` | after P3 and the owner's yes |
| P-EXT | P3: `api/v1/ci_mappings_api.go` | before P3; P3's lander rebases |
| P-LNK | P3: `auth/stage.go`, `app/m1_convert.go`, `api/edge/subject.go`, `authz/authz.go` | before P3; P3's lander rebases |

## 8 · Q-SIG-53 · The signing key's type

The owner, 2026-12-09: "Das hier ist OpenSource, Free 4 all, es gibt keine "Firma", aber ich hoffe natürlich dass es andere Firmen nutzen
werden. Diese können dann ggf. auch interne Zertifikate ausstellen." Q-SIG-53 (`signatures.md:4612-4629`) chose (a) and would "revisit it if
the owner's CA issues RSA only": the CAs are now any organization's, so that case is the normal one.

What exists [V]: `Chain.Check` (`internal/signing/material.go:138-163`) refuses every leaf key but ECDSA P-256 (`P256`, `167-181`); the
intermediates and the root may be of any type (`crypto/x509` builds the path). `bundle.Sign`, `npm.go` (`NPMKeyType`,
`NPMKeyID(*ecdsa.PublicKey)`), `request.go` (`NewKey`, P-256), `importkey.go`, `key/key.go`, `store/store.go` and `signingtest` are typed
`*ecdsa`. The verifier of a certificate's key in `github.com/sigstore/sigstore` v1.11.1 (the module's pin, `go.mod:37`;
`pkg/signature/algorithm_registry.go:300-330`) takes RSA PKCS#1 v1.5 at 2048, 3072 and 4096 bits with SHA-256, ECDSA P-256 with SHA-256,
P-384 with SHA-384; sigstore-go v1.4.0 loads that default (`pkg/verify/signature.go:160-205`).

```markdown
### Q-SIG-53 · The signing key is ECDSA P-256 or P-384, or RSA; npm signs with P-256 only

Status: **Decided by the development agent on 2026-12-09 after the owner's answer** — option (b), replacing (a). The owner: "Das hier ist
OpenSource, Free 4 all, es gibt keine "Firma", aber ich hoffe natürlich dass es andere Firmen nutzen werden. Diese können dann ggf. auch
interne Zertifikate ausstellen."

**Choice:** (b). An identity's key is ECDSA P-256 (SHA-256) or P-384 (SHA-384), or RSA of 2048, 3072 or 4096 bits (PKCS#1 v1.5,
SHA-256): the types sigstore's verifier takes. With a key other than P-256 the npm packages carry no registry signature and the keys
document lists no key of that identity; the identity page says so. **Rationale:** with (a) an installation whose CA issues RSA code-signing
leaves only signs nothing at all; with (b) it signs everything but npm.
```

Q-SIG-425: the certificate request's key type is chosen behind "More options", default P-256, choices P-384 and RSA 3072. Q-SIG-426: the
three RSA sizes and no others (sigstore's registry). Q-SIG-427: an import of another type is refused with the list of the accepted ones.
Q-SIG-428 spare. Q-UI-1867 to Q-UI-1869: the key type field, the identity page's npm sentence, the request page's hint. H-2886 on
`artifact-signatures.md`: with a key other than P-256 local npm packages are unsigned.

Tests: unit `internal/signing` and `internal/signing/bundle`: a bundle signed with each of P-256, P-384 and RSA-3072 verifies with
sigstore-go; `Chain.Check` takes the three and refuses Ed25519 and RSA-1024; a request per type; `NPMKeys` skips a non-P-256 identity. Keys
come from `testdata` (PEM, about 3 KiB), not from key generation, so the tests stay in milliseconds. Web unit for the field, +1 s.

## 9 · Ceph and Alertmanager

- **Signed links and the handover with his Ceph:** "Ceph-Objektgateway machen wir NICHT public!" Signed download links (R-STOR-070 to 074,
  off by default, `docs/security/download-links.md`) and a Bastion's direct reads from the store (R-BAS-070 to 079, off per registration,
  `docs/security/bastion-handover.md`) stay off on his installation, so the advice to run the gateway at 19.2.7 (commit `2bd36468e`)
  does not apply there. Recorded in [decisions.md](../decisions.md) of 2026-12-09 and removed from open.md. Nothing to build.
- **Alertmanager:** his alerts go to a Telegram channel. Nothing in Quader depends on where an alert goes. Recorded in the same entry.
  Nothing to build.

## 10 · Packages

Identifier blocks are reserved here; a package uses only its own. Highest in use on 2026-12-09 [V], the R-CI-024 plan's included: Q-STOR-643,
Q-AUTHZ-424, Q-AUTH-666, Q-REPO-502, Q-VULN-340, Q-OCI-281, Q-CI-108, Q-SIG-424, Q-UI-1864, H-2861. Held by running builders: Q-AUTHZ-425
to 427, H-2862 to H-2876.

| Package | What | Days | Files | Depends on | Identifiers | Tests, tier | Areas to run |
|---|---|---|---|---|---|---|---|
| P-LNK | H-2513 | 2.5 | `api/v1/file_links_api.go`; `filelinks/filelinks.go`, `pg.go`; `queries/file_links.sql` + sqlc; `auth/link.go`, `stage.go`; `app/m1_convert.go`; `httpserver/principal.go`; `api/edge/subject.go`; `authz/authz.go`, `link.go`; `api/openapi.yaml`; `web/src/app/features/file-links/*`, i18n; `test/integration/files/*`, `bastion/revocation_test.go`; storage.md, api-and-ui.md, file-links.md, manual files.md and api.md | — | Q-STOR-644 to 647, Q-UI-1865 to 1866, H-2877 to 2878 | unit authz, auth, api/v1; integration files +1 s; web +1 s | `files`, `bastion`, `authz`, `api`; renders of the links list, en/de, both schemes, wide and narrow |
| P-EXT | H-2514 | 1 | `api/v1/technical_tokens_api.go`, `ci_mappings_api.go`; `errs/codes.go`; `openapi.yaml`; web i18n; authorization.md, ci-federation.md, visibility.md, delegated-administration.md | — | Q-AUTHZ-428 to 429, H-2879 | integration identity +0.3 s; unit api/v1 | `identity`, `ci`, `projects` |
| P-REM | H-2515, H-2519 | 1 | `repository/delegated.go`, `validate_ansible.go`, `validate_remote.go`, `restricted_test.go`; `proxy/upstream/probe.go`; repositories-and-proxy.md, data-and-secret-flow.md | — | Q-REPO-503 to 504 | unit repository | `upstream`, `projects`, `importer`, `conventions` |
| P-PEND | H-2516 | 1.5 | `auth/principal/provisioner.go`; `queries/identity.sql`; `config/auth_identity.go`, `login.go`; `api/v1/users_api.go`; `openapi.yaml`; `web/src/app/features/users/*`; identity-and-authentication.md, login-and-sessions.md, scim-provisioning.md | — | Q-AUTH-667 to 669, H-2881 (H-2882 spare) | integration identity ≈ 1 s; unit config, api/v1; web +0.5 s | `identity`, `login`, `idapi`; render of the user dialog |
| P-RGT | H-2517, H-2463 | 1 | `auth/registrytoken/token.go`; `app/wire_identity.go`, `app.go`; oci.md, oci-registry.md, backup-and-restore.md (spec and security) | — | Q-OCI-282 to 283, H-2883 | unit registrytoken | `registry`, `oci`, `ocilocal`, `vulnimage`, `malware` |
| P-ADV | H-2518 | 0.5 | `api/v1/vulnerabilities_api.go`, `vulnerabilities_public_test.go`; vulnerability-scanning.md (spec and security) | — | Q-VULN-341 (342 spare) | unit api/v1 | `vulnapi` |
| P-FORK | H-1052 (b) | 2 | `ci/select.go`, `exchange_tx.go`, `issuance.go`, `issuances.go`, `services.go`, `journal_replay.go`, `mappings_store.go`, `mappings_evaluate.go`; `ci/claims/roles.go`, `check.go`, `grants.go`; `ci/profile/table.go`, `profile.go`; `ci/reason/reason.go`; a migration; queries + sqlc; `api/v1/ci_issuances_api.go`, `ci_mappings_api.go`; `openapi.yaml`; `web/src/app/features/ci/*`; `test/integration/ci/*`; ci-federation.md, visibility.md, decisions.md row | R-CI-024 P1 landed; before P2 | Q-CI-109 to 111, H-2884 to 2885 | unit ci, claims; integration ci −0.5 s; web unit −0.5 s | `ci`, `postgres`, `conventions`; render of the mapping editor and the issuer form |
| P-PUB | H-1052 (a) | 1 | `ci/claims/grants.go`; `ci/exchange_tx.go`; `authz/visibility.go`; authorization.md, ci-federation.md, visibility.md | R-CI-024 P3; the owner's yes | Q-CI-112 (113 spare) | unit authz; integration ci +0.5 s | `ci`, `authz` |
| P-SIG | Q-SIG-53 | 2.5 | `signing/material.go`, `bundle/bundle.go`, `npm.go`, `npmsign/npmsign.go`, `request.go`, `importkey.go`, `key/key.go`, `store/store.go`, `signing.go`, `signingtest/signingtest.go`, `testdata`; `api/v1/signing_api.go`; `openapi.yaml`; web identity screens, i18n; signatures.md, artifact-signatures.md, manual | — | Q-SIG-425 to 428, Q-UI-1867 to 1869, H-2886 | unit signing, bundle; web +1 s | `signing`, `signatures`, `npm`; renders of the identity screens |

**Side by side (at most four builders, R-CI-024's included).** Now, beside R-CI-024 P1: P-LNK, P-REM, P-PEND. As builders come free:
P-RGT, P-ADV, P-EXT, P-SIG. P-FORK takes the CI files after P1 lands and before P2 starts. P-PUB waits for P3 and the owner.

**Conflicts.** P-LNK, P-EXT, P-PEND, P-FORK and P-SIG each edit `api/openapi.yaml` in their own operations and schemas; the later lander
regenerates `internal/api/v1/gen/api.gen.go` and `web/src/app/api/generated/schema.d.ts` and the i18n files. P-EXT and P-FORK both touch
`ci_mappings_api.go` (P-EXT the write's caller check, P-FORK the option's member). P-LNK and P-EXT land before R-CI-024 P3. P-REM, P-RGT
and P-ADV share no file with any other package.

**Cost per CI leg [I].** Go unit about +2 s wall; web unit about +2 s; integration: `files` +1 s, `identity` +1.3 s, `ci` 0 (−0.5 s, +0.5 s
with P-PUB), every other area 0; UI layout renders +20 to 30 s (links list, user dialog, mapping editor and issuer form, identity screens; en
and de). Every e2e leg and the nightly: 0. No test depends on the number of formats.

## 11 · What goes to the owner

One item, H-1052 (a). Today a job's token from a public CI service (gitlab.com, github.com) reads every `internal` repository, as a
signed-in person does; his definition of `internal` (Q-AUTHZ-268, 2026-11-20) names CI tokens among the internal subjects. His answer of
2026-12-09 classifies CI systems, which the spec already does; it does not say what a public CI's job reads. Proposal: a token of a public CI
reads only what a mapping grants it and what is `public`; a private CI, an internal GitLab, stays internal. Reason: on gitlab.com the
maintainers of a pinned namespace invite any gitlab.com account, and its pipeline then reads everything `internal`. Yes or no.

## Not verified

- CI systems: whether GitHub sends an ID token to a fork's `pull_request` workflow of a private repository with write tokens switched on;
  Forgejo's `pull_request_target` and its claims; Bitbucket's fork pipelines; that every GitLab token from 18.4 on carries
  `job_project_id` (only fixtures of 19.0.1 were read); whether GitLab and a GitHub connector behind a private issuer send
  `email_verified`; whether Google Workspace's SCIM `externalId` equals the login's `sub`.
- Signing: cosign's acceptance of P-384 and RSA leaves was not run; only sigstore's verifier code at the pinned version was read; where the
  chart's cert-manager certificate sets its key type.
- Code: whether the files environment's authz is the production one for the list's new state; how a Bastion decides a link (assumed: by
  the main installation's answer); whether a running replica sees a new incarnation without a restart; whether an administrator can be
  flagged external; whether the login-provider listing gives the web `publicIssuer`; which integration tests in `upstream` move an
  administrator's URL with `{"set":true}`; the user dialog's identity rows.
- The owner's installation: whether a remote there holds a query in its URL (its next write would be refused).
- Every test time is an estimate from recorded neighbours.
