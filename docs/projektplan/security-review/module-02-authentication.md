# Security review · module 2: Authentication

Part of the [security review report](../SECURITY_REPORT.md): what 2 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/auth` with every subpackage (session, oidc, token, principal, clilogin, registrytoken, jws, downloadgrant,
ollamakey, scope), `internal/scim`, `internal/clientcerts`, of `internal/api/v1`: `auth_patch.go`, `auth_services.go`,
`authsettings_api.go`, `cli_login_api.go`, `sessions_api.go`, `tokens_api.go`, `technical_tokens_api.go`,
`upload_tokens_api.go`, `users_api.go`, `groups_api.go`, `scim_api.go`, `client_certificates_api.go`, `preferences_api.go`; the
handlers of `internal/api/login`.
Focus: session creation, fixation, rotation, expiry, revocation; entropy, storage and comparison of session ids and tokens; the
local administrator's password (hash, parameters, brute force, enumeration); OIDC login (state, nonce, PKCE, redirect and return
URL, issuer, audience, algorithm allow-list and confusion, JWKS fetch, claim mapping, account linking by e-mail); the
hand-written JWS; registry tokens, scan tokens, download grants (scope, replay); the CLI login; client certificates; SCIM (what
its token may do); a token minting a broader token; IDOR on tokens and sessions of another user; credentials in URLs or logs;
lockout as denial of service. Every use of RSA with file and line, and whether it verifies third-party material or is Quader's
own key.

## Findings

1 High · 1 Medium · 5 Low · 4 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-001](#sr-001) | High | Confirmed | A holder of identities:write links a login identity to the local administrator and signs in as it |
| [SR-006](#sr-006) | Medium | Confirmed | Shared session lookup drops the security key of a local administrator session |
| [SR-066](#sr-066) | Low | Confirmed | The failed-credential throttle counts an IPv6 client per address, not per /64 |
| [SR-067](#sr-067) | Low | Confirmed | `email_verified` is read from the fixed claim while the address comes from the configurable e-mail claim |
| [SR-068](#sr-068) | Low | Confirmed | An approved command-line login still mints its token after the approver's sessions ended and tokens were revoked |
| [SR-069](#sr-069) | Low | Confirmed | RSA (RS256) is accepted for the local administrator's security key |
| [SR-070](#sr-070) | Low | Confirmed | A group that marks its members external takes a role holder without roles:write |
| [SR-261](#sr-261) | Info | Confirmed | The ID token's payload is decoded without the duplicate-member check its header gets |
| [SR-262](#sr-262) | Info | Suspicion | Without `server.base_url` the URL of Ollama's signed token request is built from the request's Host header |
| [SR-263](#sr-263) | Info | Confirmed | The return path after sign-in admits dot segments and leaves /ui/ |
| [SR-264](#sr-264) | Info | Confirmed | A token lifetime in seconds overflows before its bounds are checked |

<a id="sr-001"></a>

### SR-001: A holder of identities:write links a login identity to the local administrator and signs in as it

- **Severity / CWE:** High / CWE-269 (with CWE-863)
- **Status:** Confirmed (whole path traced statically in today's tree; nothing was run)
- **Fixed:** 2026-12-23, by the change "a sign-in through an identity provider can no longer act as the local administrator"
  (R-AUTH-014, Q-AUTH-695 to Q-AUTH-698, Q-AUTHZ-465). The builder traced the finding first: it held as written. The local
  administrator takes no change, identity or group through the user and group operations from any caller
  (`409 break_glass_immutable`); a trigger on `user_identity` refuses a row for it; the sign-in, the session's write and read
  and the CI exchange each refuse a link that is there anyway.
- **Module:** Authentication
- **Location:** `internal/auth/principal/manager.go:688` (`UpdateUser`, guard at `:712`, identity loop at `:731`,
  `patchIdentity` at `:783`); `internal/auth/principal/guards.go:24` (`guardRoleHolder`);
  `internal/meta/postgres/queries/identity.sql:457` (`IdentityHoldsRole`), `:299` (`IdentityInsertIdentity`);
  `internal/auth/principal/provisioner.go:85` (`signInOnce`), `:160` (`resolveUser`);
  `internal/auth/oidc/flow.go:235` (`callback`); `internal/auth/session/store.go:238` (`entryFrom`), `:259`
  (`Validate`), `:123` (`keyUndeclared`); `internal/api/v1/users_api.go:268` (`UpdateUser`), `:308` (`patchIdentities`)
- **Description:** Q-AUTHZ-69 says that a principal that holds a system role is changed only by who may bind roles
  (`roles:write`), and names the case "add a pending identity link to an administrator and claim it at the next login".
  The guard `guardRoleHolder` asks `IdentityHoldsRole`, which reads `authz_role_binding` only (a binding of the
  principal or of one of its groups). The local administrator (break-glass, `app_user.is_break_glass`) has no binding:
  it is administrator by its kind (`internal/authz/decide.go:254`). So the guard lets a caller with
  `identities:write` alone through. `Manager.UpdateUser` has no check of `IsBreakGlass` (only `setExternal` at
  `:822`, `disableUserTx` at `:885` and `DeleteUser` at `:997` have one), and `patchIdentity` links an entry that
  carries a `subject` at once. `IdentityInsertIdentity` has no condition on the flag and no trigger on
  `user_identity` refuses the row. At the next OIDC login `resolveUser` returns the user of `(issuer, subject)`
  whatever its kind, `signInOnce` returns `KindFromRow(pr.Kind, pr.IsBreakGlass)`, and `flow.callback` opens an
  ordinary session (`auth_method = 'oidc'`). When the session is read, `entryFrom` takes `breakGlass` from the
  principal's row, not from the session's method, so `info()` gives the kind break-glass and the request is decided
  as the administrator. `Validate` refuses such an entry only if the local administrator is disabled or a security
  key is declared (`keyUndeclared`: empty key and at least one declared key). With the default configuration
  (`auth.break_glass.enabled` true at `internal/config/login.go:397`, no declared keys, H-17) the session passes.
  `newBreakGlass` (`internal/auth/oidc/breakglass.go:92`) creates the user row even without a password file, so the
  target exists in every default installation. The first round's row "Role holders: a change of a principal that
  holds a system role needs `roles:write`" called this guard sound; it misses the one administrator that has no
  binding.
- **Trigger condition:** A caller whose session or token carries `identities:write` without `roles:write` (the role
  `security-admin`, `internal/authz/roles.go:112`), who knows the local administrator's username and controls an
  account at a configured login provider whose subject is not linked to a user yet. A session needs recent
  authentication (`x-quader-recent-auth` of `updateUser`); a token is not asked. Configuration: at least one OIDC
  provider, the local administrator enabled, no `auth.break_glass.security_keys` declared.
- **Impact:** Escalation from `identities:write` to the instance administrator, with a session that carries the
  normal OIDC timeouts. Neither a rotation of the administrator's password nor `break-glass end-sessions` ends it:
  `EndBreakGlassSessions` (`internal/meta/postgres/queries/login.sql:171`) ends only `auth_method = 'break_glass'`.
  The login also overwrites the administrator's e-mail and display name (`IdentityRecordLogin`, `:138`) and, with
  `sync_username` and a free name, renames its principal (`rename`, `:251`) until `ensureUser`
  (`internal/auth/oidc/breakglass.go:277`) restores it at the next start. Bounds: the session mints no token
  (`refuseBreakGlass`, `internal/api/v1/tokens_api.go:465`), and the change is audited as `user.updated`.
- **Fix recommendation:** Refuse at the three places the path crosses, so that each holds alone.
  (1) `Manager.UpdateUser`: `if pr[0].IsBreakGlass && (p.Identities != nil || p.Email != nil || p.DisplayName != nil)`
  return a conflict; the same in `PatchUserGroups` and `enableUserTx`.
  (2) `signInOnce`: `if pr.IsBreakGlass { return ErrUserDisabled }` (a login provider never signs in the local
  administrator).
  (3) `entryFrom` or `Validate`: refuse a row with `r.IsBreakGlass != (r.AuthMethod == MethodBreakGlass)`.
  Also let `IdentityHoldsRole` answer true for the break-glass user, and consider a trigger on `user_identity`
  that refuses a row for it.
- **Regression test:** Package `internal/auth/principal` (database-backed tests): a caller with `RoleHolders` that
  denies `roles:write` patches the local administrator with one identity entry that has a subject; expect the
  refusal and no row in `user_identity`. A second case inserts that row directly and calls `SignIn` with its
  issuer and subject; expect an error. Package `internal/auth/session`: a session row of method `oidc` whose
  principal is break-glass is refused by `Validate`. Each is one row and milliseconds.
- **Dependencies:** [SR-006](#sr-006) (same
  `entryFrom` and `keyUndeclared` code); Q-AUTHZ-69, R-AUTHZ-011, H-17. First reported as SEC-006.

<a id="sr-006"></a>

### SR-006: Shared session lookup drops the security key of a local administrator session

- **Severity / CWE:** Medium / CWE-665
- **Status:** Confirmed (read `copyForRequest`, `sharedFill`, `lookup`, `peekLookup`, `keyUndeclared`, `Validate`,
  `entryFrom`; not run; no test of the package names `copyForRequest` or `breakGlassKey` on the shared path)
- **Fixed:** 2026-12-23, by the change "the local administrator stays signed in with a security key while a replica reads
  sessions from the database" (package SRF-AUTH-1; R-AUTH-048, R-AUTH-023, Q-AUTH-700). It held in both directions: on the
  shared read the session of a declared key was refused, and the session of a removed key was admitted once no key was declared.
  The session's fields live in one struct (`entryRow`, `internal/auth/session/store.go`) that the cache's entry embeds and the
  shared read copies whole, and a test by reflection fails when a field is left out. A correction of this finding's impact (c):
  the audit actor names no security key on either path (`audit.Actor` has no field for it); only `whoami` reads the key's name
  from the session, and the sign-in event `auth.breakglass.login`, which names the key, is not written from the shared read.
- **Module:** Authentication
- **Location:** `internal/auth/session/store.go:457` (`copyForRequest`), `:450` (`sharedFill`), `:348` (`lookup`),
  `:336` (`peekLookup`), `:123` (`keyUndeclared`), `:285` (`Validate`)
- **Description:** `entryFrom` fills `breakGlassKey` from the row. `copyForRequest`, which every answer of a shared
  lookup passes through, copies every field of the entry except `breakGlassKey`. `lookup` takes the shared path
  whenever the session cache is not used: no cache, no freshness gate, or the change log older than
  `auth.revocation_bound`. `keyUndeclared` then sees a local administrator session with an empty key name and returns
  `len(s.keys) > 0`.
- **Trigger condition:** At least one key in `auth.break_glass.security_keys`, a local administrator session opened
  with a declared key, and a request that reaches a replica whose change-log poll is stale (Valkey or PostgreSQL
  trouble), or a cache miss of `Peek` while the log is fresh.
- **Impact:** (a) Fail-closed: every request of the session is answered as `ErrInvalid` (401) for as long as the
  replica bypasses the cache. The local administrator is the recovery account, and a stale change log is the state of
  an incident, so the account is unusable exactly when it is needed; a new sign-in does not help, the next request
  takes the same path. (b) Fail-open, small: with every key removed from the values, a session opened with a key that
  is no longer declared is admitted on the bypass path (`len(s.keys) == 0`) although the cached path refuses it, until
  `EndBreakGlassOfUndeclaredKeys` ends it at a replica's start. (c) `Info.BreakGlassKey` is empty on that path, so
  whoami and the audit actor lose the key's name.
- **Fix recommendation:** Copy the field, and make the copy impossible to forget: `c := &entry{..., breakGlassKey:
  e.breakGlassKey, ...}`; better, keep the immutable part in an embedded struct that is copied by value and leave only
  `mu` and `lastSeen` outside it.
- **Regression test:** package `internal/auth/session`, unit, milliseconds, no data: build an `entry` with every field
  set (reflection over the fields except `mu`), call `copyForRequest`, require equality. Second case: a store with
  `keys = {"k1"}` and `fillHook` returning a break-glass entry with `breakGlassKey: "k1"`, `Fresh` not fresh;
  `Validate` must return the session with `BreakGlassKey == "k1"`.
- **Dependencies:** R-AUTH-048, R-AUTH-023

<a id="sr-066"></a>

### SR-066: The failed-credential throttle counts an IPv6 client per address, not per /64

- **Severity / CWE:** Low / CWE-307
- **Status:** Confirmed (read every place that builds the bucket and `AddressBucket`; the limiter behind it in
  `internal/kv` was not read)
- **Fixed:** 2026-12-24, by the change "changing the address inside one IPv6 network no longer escapes the limits on rejected
  credentials and CI token exchanges" (package SRL-THROTTLE-1; R-AUTH-038, R-CI-021, Q-AUTH-704). One constructor builds the
  bucket, an IPv6 address as its `/64`, for every rejected credential, npm's legacy login and a Bastion's tokens; the CI token
  exchange counts the same way. Both exempt lists are judged on the full address, before the fold. Shown by the builder in unit
  tests only, no client was run over IPv6. What stays: the audit events of refused CI exchanges still count by the full address
  (SRF-IPV6FOLD-1).
- **Module:** Authentication
- **Location:** `internal/auth/stage.go:549`, `:573` (`countFailure`), `:772`; `internal/auth/grant.go:83`;
  `internal/auth/link.go:109`; `internal/auth/limiter.go:133` (`NewAddressThrottle`) against `:141` (`AddressBucket`)
- **Description:** The bucket of `auth.credential_failures` is `addr.String()`, the full address. The flow-start
  limiter and the revocation-by-value limiter use `AddressBucket`, which folds an IPv6 address to its /64 for the
  reason its own comment gives: one host commonly holds a whole /64. The failed-credential throttle has no such fold.
- **Trigger condition:** A client with an IPv6 /64 sends each rejected credential from another address of its network.
- **Impact:** The budget `failures_per_address` never fills for that client. Token values are not guessable (256
  bits), so this is not a guessing risk; what the throttle bounds is the cost of rejected credentials: each
  well-formed fake token is one indexed PostgreSQL read, each rejected download grant, link or signed Ollama request
  one verification. An IPv6 client sends them without a bound. H-82 documents the opposite direction only (a shared
  address is counted together).
- **Fix recommendation:** Build the bucket once through `AddressBucket(addr.String())` in a helper of `limiter.go` and
  use it at the five places and in `NewAddressThrottle`; update R-AUTH-038's table (`auth.credential_failures`: client
  address, an IPv6 address as its /64).
- **Regression test:** package `internal/auth`, unit with the `LocalLimiter`, milliseconds: `failures_per_address + 1`
  rejected Bearer tokens from addresses `2001:db8::1` … of one /64 must end in 429.
- **Dependencies:** R-AUTH-038, Q-AUTH-90, H-82

<a id="sr-067"></a>

### SR-067: `email_verified` is read from the fixed claim while the address comes from the configurable e-mail claim

- **Severity / CWE:** Low / CWE-345
- **Status:** Confirmed for the code path (`mapClaims` to `pendingClaimable`); the trigger needs a configuration with
  `claims.email` set to another claim than `email`, and no provider was checked for such a claim
- **Fixed:** 2026-12-24, by the change "an e-mail address read from a custom claim is no longer treated as verified by the
  provider" (package SRL-OIDCEMAIL-1; R-AUTH-007, Q-AUTH-667, Q-AUTH-703). An address read from any claim but `email` is stored
  as not verified, so at a public issuer an account created ahead is linked by its subject only; a configuration that also sets
  `require_verified_email: true` does not start and names both keys. It holds from the next sign-in: an address stored as
  verified keeps the mark until then. Not verified by anyone: whether a common public provider offers an e-mail claim its users
  set freely.
- **Module:** Authentication
- **Location:** `internal/auth/oidc/claims.go:84` and `:87` (`mapClaims`), `:158` (`emailVerified`);
  `internal/auth/principal/pending.go:33` (`pendingClaimable`); `internal/config/login.go:73` (`AuthOIDCClaims.Email`)
- **Description:** The address of a login is read from `cfg.Claims.Email`, any claim or dotted path the operator
  names. The flag that vouches for it is always the top-level claim `email_verified`, which by OpenID Connect speaks
  of the claim `email` only. With a mapped claim the flag and the address are about two different values. The
  configuration's validation does not tie the two.
- **Trigger condition:** A provider with `public_issuer` (or a known public issuer) whose `claims.email` names a claim
  the account holder can set (a secondary or public address, a profile field), and a pre-provisioned user with a
  pending link and a stored address.
- **Impact:** At a public issuer the pending link is claimed by "`email_verified` true and the address equal to the
  stored one". An account whose primary address is verified and whose mapped claim holds the victim's stored address
  claims the pending account with the roles and memberships it was given ahead. The same pair feeds
  `require_verified_email` and the stored `email_verified` the administrators' search shows.
- **Fix recommendation:** Treat the address as verified only when it is the standard claim: `verified :=
  cfg.Claims.Email == "email" && emailVerified(...)`, or add `claims.email_verified` and require it at start-up when
  `claims.email` is not `email`; refuse `public_issuer` with a mapped e-mail claim and no mapped flag.
- **Regression test:** package `internal/auth/oidc`, unit, milliseconds: a provider config with `claims.email:
  contact`, claims `{email: a@x, email_verified: true, contact: b@y}`; `mapClaims` must give `EmailVerified == false`.
- **Dependencies:** R-AUTH-007, Q-AUTH-667, H-2881

<a id="sr-068"></a>

### SR-068: An approved command-line login still mints its token after the approver's sessions ended and tokens were revoked

- **Severity / CWE:** Low / CWE-613
- **Status:** Confirmed (read `Approve`, `mint`, the three polls, `CLILoginConsume`, `CLILoginDecider`, `lockOwner`;
  no statement outside `login.sql`'s `CLILogin*` queries touches `cli_login`)
- **Fixed:** 2026-12-24, by the change "revoking all tokens, ending sessions or disabling a user also ends the command-line
  logins that user approved" (package SRL-CLILOGIN-1; R-AUTH-010, R-AUTH-016, R-AUTH-029, R-AUTH-034, R-AUTH-036, Q-AUTH-701).
  Revoking all tokens, ending one or more sessions and disabling a user end, in the same transaction, the logins that user
  approved and no tool collected; the waiting tool is told that its login expired. A plain sign-out keeps them. The withdrawal
  sets `expires_at` to `created_at` and not to `now()`, as proposed above: `now()` is the start of the transaction, and the
  builder's test showed a poll begun before the withdrawal that still counted the login valid. What stays is H-4981, an approval
  given in the very moment of the withdrawal. No real npm or Terraform client was run.
- **Module:** Authentication
- **Location:** `internal/auth/clilogin/service.go:287` (`mint`), `internal/auth/clilogin/decide.go:75` (`Approve`),
  `internal/meta/postgres/queries/login.sql:520` (`CLILoginConsume`), `internal/auth/token/revoke.go:181`
  (`RevokeAll`), `internal/auth/session/end.go:101` (`EndPrincipalSessions`)
- **Description:** An approval stores `status = 'approved'` and the deciding user. The token is created later, at the
  poll or the code exchange, as that user. `mint` checks only that the row is approved and not expired and, through
  `lockOwner`, that the owner is active. The end of the approving session, the end of all the user's sessions and the
  revocation of all the user's tokens leave the approved row as it is.
- **Trigger condition:** A login approved through a session that is then withdrawn (sign-out everywhere, an
  administrator's end of the sessions, `revokeOwnTokens`, `revokeUserTokens`) before the starter collects; the starter
  polls afterwards, within `auth.cli_login.ttl` (10 minutes by default).
- **Impact:** The response to a stolen session or to a mistaken approval (H-15) ends every credential the person has,
  and a new personal access token of that person still appears afterwards, with the approved scope and lifetime. A
  disabled user is refused at the mint; nothing else is.
- **Fix recommendation:** End the approved logins of a principal where its credentials are withdrawn, in the same
  transaction: `UPDATE cli_login SET expires_at = now() WHERE decided_by = $1 AND status = 'approved'` in
  `EndPrincipalSessions`, `EndExcept` and `RevokeAll`; or store the approving session's ID and let `mint` require that
  it was not withdrawn (`session.Held`).
- **Regression test:** package `internal/auth/clilogin`, integration against the stack, one row: start, approve, call
  `RevokeAll` for the approver, poll; the poll must answer gone (npm) or `invalid_grant` (device, code).
- **Dependencies:** R-AUTH-034, R-AUTH-036, H-15

<a id="sr-069"></a>

### SR-069: RSA (RS256) is accepted for the local administrator's security key

- **Severity / CWE:** Low / CWE-327
- **Status:** Confirmed (read the verification and the parser of the declared key)
- **Fixed:** 2026-12-24, closed by documentation, by the same change as SR-064 (package SRL-CRYPTODOC-1; R-AUTH-048,
  Q-AUTH-750). An RSA security key of at least 2048 bits stays admitted as a stated exception for a device that offers nothing
  else, and is asked for last. Whoever wants none declares ES256 or EdDSA keys only. Nothing in the product changed.
- **Module:** Authentication
- **Location:** `internal/auth/oidc/securitykey.go:207` (`verifySignature`), `internal/config/login.go:482`
  (`AuthSecurityKey.Parse`, `SecurityKeyRS256`)
- **Description:** A declared security key may be an RSA key of at least 2048 bits, verified with RSASSA-PKCS1-v1_5
  and SHA-256. This is Quader's own choice of accepted material for its own recovery account, not third-party material
  it must take as it comes. ES256 and EdDSA are admitted beside it, and every FIDO2 hardware key offers ES256.
- **Trigger condition:** An operator declares an RSA public key in `auth.break_glass.security_keys`.
- **Impact:** A deviation from the owner's cryptography policy (no RSA). No weakness at 2048 bits today. The one case
  that speaks for it is a TPM-backed platform authenticator that offers RS256 only.
- **Fix recommendation:** Refuse `*rsa.PublicKey` in `Parse` and drop the RSA branch of `verifySignature`; if a TPM
  authenticator must stay possible, say so in R-AUTH-048 as a decided exception.
- **Regression test:** package `internal/config`, unit, milliseconds: `Parse` of an RSA SubjectPublicKeyInfo returns
  an error that names ES256 and EdDSA.
- **Dependencies:** R-AUTH-048

<a id="sr-070"></a>

### SR-070: A group that marks its members external takes a role holder without roles:write

- **Severity / CWE:** Low / CWE-863
- **Status:** Confirmed for the path (API to stored membership to the external status); the full extent of what an
  external administrator loses in the authorization module was not traced
- **Fixed:** 2026-12-25, by the change "only who may bind roles makes a holder of a system role external or internal through a
  group" (package SRL-GROUPGUARD-1; R-AUTHZ-011, R-AUTH-044, Q-AUTHZ-1180). Adding or removing a member of such a group, turning
  its switch and deleting it answer `403` without `roles:write` when a user concerned holds a system role. A case of the
  integration area `identity` holds it. The groups an identity provider fills at a sign-in or through SCIM ask nobody: the gap
  H-5030 of [permissions.md](../../security/permissions.md).
- **Module:** Authentication
- **Location:** `internal/auth/principal/groups.go:582` (`changeMembers`, guard at `:591`), `:259` (`UpdateGroup`,
  guard at `:293`, `MembersExternal` at `:398`); `internal/auth/principal/manager.go:1083` (`PatchUserGroups`);
  `internal/auth/principal/external.go:14` (`externalOf`); `internal/auth/principal/manager.go:712`, `:814`
  (the guarded own flag)
- **Description:** A user's own flag `external` is changed through `UpdateUser`, behind `guardRoleHolder`: on a role
  holder it needs `roles:write`. R-AUTH-044 gives the same status through membership of a group with
  `membersExternal`. `changeMembers` and `UpdateGroup` guard only the group (`guardRoleHolder(g.id)`): a group that
  carries no role is free, whoever the member is. So a caller with `identities:write` creates a group, turns
  `membersExternal` on and adds an administrator (or any other role holder); the member is external from the next
  read. Q-AUTHZ-69's rule ("who holds a role is changed only by who may bind roles") covers membership "from either
  side" only for a group that carries a role.
- **Trigger condition:** A caller with `identities:write` and no `roles:write` (role `security-admin` or a token
  scoped to it); `createGroup`, `updateGroup`, `patchGroupMembers` and `patchUserGroups` all ask that permission
  only. The local administrator is never external, so it is not a target.
- **Impact:** A narrowing of another role holder that the rule reserves to `roles:write`: the member issues no
  technical token, secret or CI mapping (`internal/api/v1/external_issue.go:15`), every credential it issued reads
  as external (`internal/auth/issuer.go:19`), and the level `internal` no longer admits it
  (`internal/authz/visibility.go:74`). No gain of access; audited (`group.members.changed`,
  `group.external_changed`).
- **Fix recommendation:** In `changeMembers`, when the group marks its members external, call `guardRoleHolder`
  for each member that is added; in `UpdateGroup`, when the patch turns `membersExternal` on, call it for each
  current member (or ask `roles:write` once if any member holds a role).
- **Regression test:** Package `internal/auth/principal`: a caller whose `RoleHolders` denies `roles:write` adds a
  user with a role binding to a group with `membersExternal`; expect 403 naming `roles:write`. A second case turns
  the switch on for a group that already has such a member. Two rows, milliseconds.
- **Dependencies:** Q-AUTHZ-69, R-AUTH-044, Q-AUTH-230; shares the guard with
  [SR-001](#sr-001)

<a id="sr-261"></a>

### SR-261: The ID token's payload is decoded without the duplicate-member check its header gets

- **Severity / CWE:** Info / CWE-694
- **Status:** Confirmed (read `decodeClaims` and `jws.DecodeObject`); no path was found on which the two readings of a
  payload differ inside Quader
- **Fixed:** 2026-12-24, by the change "a sign-in always ends on a page of the web interface, and a token lifetime too large to
  store is refused instead of shortened" (package SRI-AUTH-1; R-AUTH-006, Q-AUTH-810). The ID token's payload and the userinfo
  answer are read by the reader of the header: one JSON object that names each member once, at any depth.
- **Module:** Authentication
- **Location:** `internal/auth/oidc/idtoken.go:73` (`decodeClaims`), `internal/auth/jws/parse.go:179` (`DecodeObject`)
- **Description:** The protected header is read with `DecodeObject`, which refuses a member name given twice. The
  payload and the userinfo answer go through a plain `json.Decoder` into a map, where the last of two equal names wins
  silently.
- **Trigger condition:** A signed ID token whose payload names `iss`, `aud`, `sub` or a mapped claim twice.
- **Impact:** None inside Quader: validation and mapping read the same map. The token is the provider's signed
  statement, so only the provider can produce it. It matters where another party (a proxy, a log pipeline) reads the
  first value.
- **Fix recommendation:** Decode the payload with `jws.DecodeObject` (it keeps numbers exact already, or add
  `UseNumber`).
- **Regression test:** package `internal/auth/oidc`, unit, bytes: a payload with `"sub"` twice is refused as
  malformed.
- **Dependencies:** R-AUTH-006

<a id="sr-262"></a>

### SR-262: Without `server.base_url` the URL of Ollama's signed token request is built from the request's Host header

- **Severity / CWE:** Info / CWE-346
- **Status:** Suspicion (read `signedURL`, `registrytoken.Realm`, the default branch of `Resolver.resolve`; not
  verified: the endpoint branch `resolveHost` of `internal/httpserver`, and whether an installation that holds Ollama
  keys can run without `server.base_url`: a login provider requires it at start-up, so a key can only be left from an
  earlier configuration or registered through a personal access token)
- **Fixed:** 2026-12-24, by the same change as SR-261 (package SRI-AUTH-1; R-AUTH-050, R-OPS-005, Q-AUTH-811). A signed token
  request is verified only against a configured address; without one it is `401`, names `server.base_url`, and is not counted as
  a failed credential.
- **Module:** Authentication
- **Location:** `internal/auth/stage.go:824` (`signedURL`), `:787` (`byOllamaKey`);
  `internal/httpserver/clientaddr.go:255` (base URL from `req.Host`)
- **Description:** Ollama signs `GET,<url>,…` where the URL is the realm of the registry it talks to. Quader verifies
  the signature over the realm it would issue for the request. With `server.base_url` empty that realm is derived from
  the request's own `Host` header, so the host inside the signed URL is whatever the sender of the request writes.
- **Trigger condition:** An installation without `server.base_url` that holds a registered Ollama key, and a registry
  under another party's control that the key's Ollama server pulls from: that registry receives a request signed for
  its own host and sends it on with its own host name in `Host`, within the five minutes of H-3117.
- **Impact:** The forwarding party gets a registry token with the key owner's rights for the scope it named in its own
  challenge. With `server.base_url` set the host is fixed and the forwarded request does not verify.
- **Fix recommendation:** Refuse a signed token request when the base URL's source is the request (`BaseURLSource ==
  "request"`), or verify only against configured origins.
- **Regression test:** package `internal/auth`, unit, bytes: a stage without a realm and a request with `Host:
  other.example` and a signature over `https://other.example/v2/_token?...` must be refused.
- **Dependencies:** R-AUTH-050, H-3117

<a id="sr-263"></a>

### SR-263: The return path after sign-in admits dot segments and leaves /ui/

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed (`SafeReturnTo` and the redirect were read; what a browser does with an encoded dot
  segment was not run)
- **Fixed:** 2026-12-24, by the same change as SR-261 (package SRI-AUTH-1; R-AUTH-005, Q-AUTH-812). A return address with a dot
  segment before its query, plain or percent-encoded and the fragment included, becomes `/ui/`.
- **Module:** Authentication
- **Location:** `internal/auth/oidc/service.go:285` (`SafeReturnTo`); `internal/api/login/login.go:169`
  (`http.Redirect` of the callback); `internal/ci/account/service.go:268` (the connect flow's return path)
- **Description:** `SafeReturnTo` keeps a `return_to` that starts with `/ui/`, has no `//`, no backslash, no
  control character, no scheme and no host. It does not refuse a `.` or `..` segment, plain or percent-encoded.
  `http.Redirect` cleans a path without scheme and host with `path.Clean`, so `/ui/../<path>` is sent as
  `/<path>`; an encoded segment passes the server and is resolved by the browser. The redirect after a sign-in
  can therefore name any path of the same origin, not only a page of the UI, which is what the function's
  contract states. The first round listed `SafeReturnTo` as sound; the origin check holds, the `/ui/` bound does
  not.
- **Trigger condition:** Anyone who gives a user a link to `GET /auth/oidc/{providerId}/start` with a chosen
  `return_to`; the user completes the sign-in.
- **Impact:** A same-origin GET navigation of the signed-in browser to a path outside `/ui/` (an API or download
  URL instead of the page the user expected). No redirect to another origin. State-changing GET routes are few:
  the connect start (`internal/api/login/connect.go:35`) is refused by its `Sec-Fetch-Site` check where the
  browser sends the header.
- **Fix recommendation:** After the existing checks, unescape the path and require that it is clean:
  `p, err := url.PathUnescape(u.Path); if err != nil || path.Clean(p) != strings.TrimSuffix(p, "/") ||
  !strings.HasPrefix(path.Clean(p)+"/", "/ui/") { return fallback }`; also refuse `%2f` and `%5c` in `u.RawPath`.
- **Regression test:** Package `internal/auth/oidc`, a table test of `SafeReturnTo` with a plain and an encoded
  dot segment, both expected to give `/ui/`. Microseconds.
- **Dependencies:** the earlier report's SEC-003 (connect start by GET, module 1) is the state-changing target
  this would reach; none in this module

<a id="sr-264"></a>

### SR-264: A token lifetime in seconds overflows before its bounds are checked

- **Severity / CWE:** Info / CWE-190
- **Status:** Confirmed (handler and validation read; no run)
- **Fixed:** 2026-12-24, by the same change as SR-261 (package SRI-AUTH-1; R-AUTH-040, Q-AUTH-813). The number of seconds is cut
  to just outside the bounds before it becomes a duration, so the existing refusal answers it, for a rotation's overlap as well;
  the API description states the bounds.
- **Module:** Authentication
- **Location:** `internal/api/v1/authsettings_api.go:213` (`duration`); `internal/auth/token/settings.go:262`
  (`validate`); `internal/api/v1/openapi.yaml:41638` (patch schema without a maximum)
- **Description:** `duration` turns the request's integer of seconds into `time.Duration(*n) * time.Second`. The
  product is an int64 of nanoseconds and wraps for a value above about 9.2e9 seconds. The bounds (at least one
  minute, at most the ceiling of the configuration) are compared after the multiplication, so a huge value can
  wrap to a small positive duration that passes instead of being refused with 422. The request schema carries no
  maximum and no run-time schema validation stands in front of the handler. The replay of the same setting
  (`internal/auth/token/journal_replay.go`, `readMax`) and `token/lifetime.go` compare the seconds first.
- **Trigger condition:** A caller with `settings:write` and recent authentication on `PATCH /api/v1/settings/auth`.
- **Impact:** A lifetime is stored that the caller did not send (always within the allowed range, so only
  narrower than the ceiling); the audit entry shows the stored value. No gain of access.
- **Fix recommendation:** Compare the seconds before multiplying:
  `if *n < 0 || int64(*n) > int64(config.MaxTokenLifetime/time.Second) { refuse }`, and give the schema a `maximum`.
- **Regression test:** Package `internal/api/v1`: a patch with a number of seconds above 2^34 is answered 422 and
  the stored setting is unchanged. Bytes, milliseconds.
- **Dependencies:** none

Reported here as well and kept with another module's finding of the same flaw: "A JWK's RSA modulus has no upper bound" in
[SR-286](module-11-cryptography-and-signing.md#sr-286).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-15 | Consent phishing of the command-line login: who starts a login and has it approved gets the token | Medium | `docs/spec/identity-and-authentication.md:8217` |
| H-16 | A deactivation at the IdP reaches Quader only with SCIM; tokens live on | Medium | `docs/spec/identity-and-authentication.md:8230` |
| H-17 | Without a declared security key the local administrator signs in with the password alone | Medium | `docs/spec/identity-and-authentication.md:8246` |
| H-18 | No `acr`, `amr`, `max_age` or `prompt`; the re-authentication is whatever the IdP's session allows | Medium | `docs/spec/identity-and-authentication.md:8263` |
| H-19 | Tokens are bearer credentials | Low | `docs/spec/identity-and-authentication.md:8275` |
| H-20 | npm's poll secret travels in a URL path outside Quader | Low | `docs/spec/identity-and-authentication.md:8283` |
| H-2720 | The login start tells an unauthenticated caller whether a repository key exists | Low | `docs/spec/identity-and-authentication.md:8301` |
| H-2721 | Starts from many addresses fill `cli_login` without a cap | Low | `docs/spec/identity-and-authentication.md:8311` |
| H-3117 | A signed Ollama token request can be replayed for five minutes | Low | `docs/spec/identity-and-authentication.md:8321` |
| H-3654 | A Terraform login's code reaches whatever listens on the loopback port | Low | `docs/spec/identity-and-authentication.md:8331` |
| H-3655 | A Terraform login's token reads every Terraform repository of the person | Low | `docs/spec/identity-and-authentication.md:8343` |
| H-91 | Provisioning and the session commit are two transactions | Low | `docs/security/login-and-sessions.md:271` |
| H-93 | An enabled local administrator without a password file starts silently | Low | `docs/security/login-and-sessions.md:282` |
| H-328 | Random well-formed session cookies each cost a query and are not counted as failures | Low | `docs/security/login-and-sessions.md:297` |
| H-210 | Anyone who reaches the local login can keep the local administrator locked | Medium | `docs/security/login-and-sessions.md:311` |
| H-3593 | A tab left open keeps its session until the absolute deadline | Low | `docs/security/login-and-sessions.md:326` |
| H-2588 | A cloned security key is not detected (no signature counter) | Low | `docs/security/login-and-sessions.md:364` |
| H-2881 | At a private issuer whoever the provider gives the name claims the pending account | Medium | `docs/security/login-and-sessions.md:398` |
| H-82 | Rejected credentials of one shared address are counted together | Low | `docs/security/tokens-and-credentials.md:477` |
| H-85 | Group names from the login are applied as given | Medium | `docs/security/tokens-and-credentials.md:486` |
| H-400 | A project Owner issues tokens up to the installation's limits | Low | `docs/security/tokens-and-credentials.md:504` |
| H-3003 (closed by GAP-10 on 2026-12-26) | A holder of the key ring mints a download grant for any token whose ID it knows | Medium | `docs/security/tokens-and-credentials.md:520` |
| H-2730 | A leaked SCIM token can make an account a role holder through a role-bound SCIM group | Medium | `docs/security/scim-provisioning.md:85` |
| H-595 | A registry token is a bearer credential for its whole lifetime | Low | `docs/security/oci-registry.md:281` |
| H-1041 | A scan token is a bearer credential for one image until it runs out | Low | `docs/security/oci-registry.md:335` |
| H-1108 | With `tls.enabled: false` the scan listener's links are not authenticated | Medium | `docs/security/malware-scanning.md:351` |
| H-17 (`docs/spec/identity-and-authentication.md:8246`) | without a declared security key the local administrator is a password-only account; the same default lets an OIDC session of that principal pass `keyUndeclared` | Medium | `internal/auth/session/store.go:123` |
| H-2730 (`docs/security/scim-provisioning.md:85`) | the SCIM caller carries no `RoleHolders`, so the connector's token can put an account into a role-bound SCIM group | Medium | `internal/auth/principal/groups.go:591` |
| H-85 (`docs/security/tokens-and-credentials.md:486`) | group names of the login's claim are applied as given by `syncGroups` | Medium | `internal/auth/principal/provisioner.go:301` |
| H-2881 (`docs/security/login-and-sessions.md:398`) | at a private issuer whoever the provider gives the name claims the pending account | Medium | `internal/auth/principal/provisioner.go:160` |
| H-2460 (`docs/security/visibility.md:354`) | a restore replays only the narrowing side of external changes (`replayUserExternal`, `replayGroupExternal` skip a widening entry; memberships are only removed) | Low | `internal/auth/principal/journal_replay.go` |
| H-93 (`docs/security/login-and-sessions.md:282`) | an enabled local administrator without a password file starts silently; `newBreakGlass` still creates the user row | Low | `internal/auth/oidc/breakglass.go:92` |
| H-82 (`docs/security/tokens-and-credentials.md:477`) | rejected credentials of one address are counted together | Low | `internal/auth/stage.go:549` |

## Checked and found sound

| Defence | Where |
|---|---|
| A present credential that is invalid never falls through to a weaker one or to anonymous | `internal/auth/stage.go` (`Authenticate`, `noCredential`) |
| Token entropy (32 random bytes), SHA-256 storage, checksum and syntax before any lookup | `internal/auth/token/format.go` |
| Session ID and CSRF secret from `crypto/rand`, stored as SHA-256; cookies `__Host-`, Secure, HttpOnly, SameSite | `internal/auth/session/ids.go`, `cookie.go` |
| CSRF: header hash compared in constant time, Origin and Sec-Fetch-Site, on every unsafe method of a session | `internal/auth/session/csrf.go`, `internal/auth/csrf_routes.go` |
| Fixation: a sign-in always issues a new session and ends the one the browser presented; limit under the principal's row lock | `internal/auth/session/store.go` (`Create`), `end.go` |
| Sessions and tokens of another user: every end and read is scoped by the caller's principal ID; a foreign ID answers 404 | `internal/auth/session/end.go`, `internal/api/v1/sessions_api.go`, `tokens_api.go` (`loadVisible`) |
| OIDC flow: state, nonce hash, PKCE S256, browser binding cookie, flow cookie sealed with AES-256-GCM bound to the state, cleared at the callback | `internal/auth/oidc/flow.go`, `flowcookie.go` |
| ID token: algorithm allow-list without `none` and HMAC, key type and curve fit the algorithm, `iss`, `aud`, `azp`, `exp`, `nbf`, `iat`, `nonce`, `sub`; RFC 9207 `iss`; userinfo `sub` equal | `internal/auth/oidc/idtoken.go`, `internal/auth/jws/verify.go` |
| JWS header: no `jku`, `x5u`, `jwk`, `x5c`; `crit` refused; strict base64url; duplicate header members refused | `internal/auth/jws/parse.go` |
| Discovery and JWKS: https only, issuer equality, 1 MiB bound, no redirect followed at the token endpoint | `internal/auth/oidc/provider.go` |
| Return URL: only a local path, no scheme, host, backslash or `//` | `internal/auth/oidc/flow.go` (`SafeReturnTo`) |
| No account linking by e-mail for a returning identity; a taken name is refused, never merged | `internal/auth/principal/provisioner.go` (`resolveUser`) |
| Username mapping: NFC, ASCII only before the fold, reserved names and the local administrator's name refused | `internal/auth/oidc/claims.go` (`normalizeUsername`) |
| Local administrator: Argon2id with a floor (64 MiB, t=3, p=4), plaintext of at least 20 characters, constant-time compare, the hash is computed for an unknown username too | `internal/auth/oidc/argon.go`, `breakglass.go` |
| Lockout: the attempt is counted in PostgreSQL before the password is verified; one answer for a wrong password and a wrong key | `internal/auth/oidc/breakglass.go`, `internal/meta/postgres/queries/login.sql` |
| Security key: type, challenge in constant time and claimed once in the database, origin, `rpIdHash`, user-present flag, signature | `internal/auth/oidc/securitykey.go` |
| Local login: same-origin check, 16 KiB body bound, unknown members refused, flow-start limit per address (/64) | `internal/api/login/login.go` |
| Login error page: `html/template`, a content security policy, no reflected markup | `internal/api/login/page.go` |
| Derivation: a token mints only a token within its own scope and expiry, under the lineage lock; rotation keeps the chain | `internal/auth/token/service.go`, `rotate.go`, `internal/auth/scope/scope.go` (`Within`) |
| Session-minted credentials and widening changes need a recent sign-in, declared per operation and checked in one place | `internal/api/v1/authorize.go:320`, `tokens_api.go:196`, `internal/api/v1/openapi.yaml` |
| Revocation by value: no credential, one answer for live, dead and unknown, its own limiter per address (/64) | `internal/api/v1/tokens_api.go`, `internal/auth/token/revoke.go` |
| Registry token: key ID and MAC before any parse, constant-time compare, strict JSON, lifetime and endpoint bound, sealed claims with the head as additional data | `internal/auth/registrytoken/token.go` |
| Scan and blob tokens: one entry, pull only, digest and scan ID required, own lifetime, endpoint `scan` only | `internal/auth/registrytoken/scan.go`, `internal/auth/scan.go` |
| Download and upload grant: MAC over host, escaped path, expiry and token ID with NUL separators, each parameter once, separate keys per kind, then the token's own check | `internal/auth/downloadgrant/grant.go`, `internal/auth/grant.go` |
| Ollama key: ssh-ed25519 only, 64-byte signature, timestamp window, signature before the database lookup | `internal/auth/ollamakey/ollamakey.go`, `internal/auth/stage.go` (`byOllamaKey`) |
| Command-line login: 256-bit poll secret and code stored as SHA-256, consumed once under the row lock, PKCE S256 with constant-time compare, loopback-only redirect, a wrong exchange spends the code | `internal/auth/clilogin/code.go`, `device.go`, `npm.go` |
| Command-line approval: UI session only, CSRF, recent sign-in (`x-quader-recent-auth` on approve and deny), never the local administrator | `internal/api/v1/cli_login_api.go` (`approver`), `internal/auth/clilogin/decide.go` |
| User codes: uniform draw by rejection, wrong codes counted per user before the lookup | `internal/auth/clilogin/codes.go`, `decide.go` (`Verify`) |
| SCIM: only a Bearer token of the marked connector account; never the local administrator or a system user; never adopts a group; filter and PATCH grammar closed | `internal/scim/service.go`, `filter.go`, `patch.go`, `internal/auth/principal/scim.go` |
| Role holders: a change of a principal that holds a system role needs `roles:write`; a CI token never | `internal/auth/principal/guards.go`, `internal/api/v1/auth_services.go` (`caller`) |
| Client certificate of a request: the subject only from the verified chain | `internal/auth/certificate.go` |
| Outbound client certificates: 64 KiB bound, one unencrypted key that must match the leaf, sealed under the row's name, never returned | `internal/clientcerts/parse.go`, `store.go` |
| Runtime token lifetimes: at least a minute, at most the values file's ceiling | `internal/auth/token/settings.go` (`validate`) |
| Group, service-account and preference handlers take the caller from `s.caller(r)` (with `RoleHolders`); a project account is 404 on the global routes | `internal/api/v1/groups_api.go` |
| A change of a group that carries a role (members from either side, name, auto-join, delete) asks `roles:write`; SCIM groups are refused to other callers; project accounts and the SCIM connector join no group | `internal/auth/principal/groups.go` |
| Service accounts: update, disable, enable and delete call `guardRoleHolder`; delete also refuses a declared binding; repository actions pass `NormalizeActions`; project and repository accounts hold no system role | `internal/auth/principal/serviceaccounts.go`, `repoaccounts.go`, `projectaccounts.go` |
| A technical token's secret is issued only by an administrator, a project Owner or a token of the account itself; external callers are refused; the decision precedes the account lookup; names are matched by pattern | `internal/api/v1/technical_tokens_api.go`, `internal/auth/token/technical.go` |
| The SCIM connector token: issuing needs `settings:write` and recent authentication; a declared token is 409; a reissue revokes the previous one; a revoked or expired value's hash is never stored again | `internal/api/v1/scim_api.go`, `internal/auth/token/scim.go` |
| SCIM never sees or changes the local administrator or a system user (`ScimUsers`, `ScimUserState`) | `internal/meta/postgres/queries/scim.sql:48` |
| Preferences are written for the caller's own ID only, with allow-listed values and a length bound | `internal/api/v1/preferences_api.go` |
| A client certificate's key is sealed and never returned; a failing entry of the snapshot stays unusable; the idempotency store keeps only the SHA-256 of the request body and the answer without the key | `internal/api/v1/client_certificates_api.go`, `internal/clientcerts/snapshot.go`, `internal/api/v1/idempotency.go:126` |
| Registry, blob and Xet tokens: closed rules in `checkBlob` and `checkXet`; the scope parser is bounded (16 entries, 255 bytes) and an unknown entry grants nothing; challenge values are quoted | `internal/auth/registrytoken/blob.go`, `xet.go`, `grant.go`, `scope.go`, `challenge.go` |
| A job's standing re-reads the token or session by ID, the owner and the kind must match, the chain of successors is bounded at 1000 | `internal/auth/standing.go`, `internal/auth/session/standing.go`, `internal/auth/token/standing.go` |
| Token validation: the type is bound to the hash, a Bastion token and a link are refused before the lookup, a CI bundle must decode, a TTL is compared before it is multiplied | `internal/auth/token/validate.go`, `cit.go`, `bastion.go`, `lifetime.go` |
| The lookup by secret hash is one indexed read that returns state, expiry and revocation for the Go check | `internal/meta/postgres/queries/identity.sql:623` |
| The restore replay of identity and token entries only narrows (disable, remove a membership, revoke, lower a maximum, set external); IDs are checked as UUIDs, lists are bounded at 1000, the local administrator is not replayed, a widening entry is skipped | `internal/auth/principal/journal_replay.go`, `journal_replay_actions.go`, `internal/auth/token/journal_replay.go` |
| The session cache drops a named session by its hash and flushes on every change it cannot read | `internal/auth/session/changes.go` |
| A request's client certificate gives a subject only from `r.TLS.VerifiedChains`, of kind certificate, mapped to no user | `internal/auth/certificate.go` |
| `end_session_endpoint` and `userinfo_endpoint` of a provider must be https; the base URL must be https (http only for loopback) | `internal/auth/oidc/provider.go:224`, `internal/auth/oidc/service.go` (`CheckBaseURL`) |
| `SafeReturnTo` never yields another origin (no scheme, host, `//` or backslash); its `/ui/` bound is the finding above | `internal/auth/oidc/service.go:285` |
| The break-glass ledger stores a keyed fingerprint of the password file, not the password | `internal/auth/oidc/breakglass_ledger.go:164` |
| `unlockBreakGlass` needs the role `admin`; the connect start refuses a request another site started (`Sec-Fetch-Site`); the command-line login's poll is bound to the address that started it by the configured mode | `internal/api/v1/openapi.yaml:4127`, `internal/api/login/connect.go:39`, `internal/auth/clilogin/binding.go` |
| A declared user or service account that does not exist stops the declaration run, so no account can be created ahead of a declared role | `internal/authz/declared.go` |
| The test authenticator with RSA-2048 is imported by test files only | `internal/auth/oidc/securitykeytest/authenticator.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| Database triggers named by the code (SQLSTATE AI002, AI012; migration `00224_credential_issuer.sql`) and the token queries of `internal/meta/postgres/queries` beyond `IdentityTokenBySecret`, `IdentityHoldsRole`, `IdentityInsertIdentity` and the SCIM reads | another module's files; the Go callers were read |
| Project and repository service-account API handlers (who may act on an account of a project or repository) | not among the module's files; the domain calls were read |
| `resolveHost` of `internal/httpserver/clientaddr.go`; the limiter of `internal/kv`; the listener's TLS configuration for client certificates; `internal/ci/account` (connect flow) | other modules |
| What an external administrator loses in detail (`internal/authz`) | other module; bounds the Low finding above |
| `internal/auth/principal/principal.go`, `db.go`, `errors.go`; `internal/auth/session/session.go`, `metrics.go`; `internal/auth/token/token.go`; `internal/auth/registrytoken/metrics.go` | types, error values and metrics only; skimmed |
| The lines of SEC-008 and SEC-009 in today's tree | taken from round 1's findings, not traced again |
| Behaviour at run time (the browser's handling of an encoded dot segment included) | static review only |

## Notes

**Round 1.**

- The raw ID token of a session is stored in plaintext in `ui_session.id_token` for `id_token_hint`
  (`internal/meta/postgres/queries/login.sql`, `InsertSession`); `docs/security/login-and-sessions.md:55` lists it among the
  places credentials live, so it is a stated design fact, not a finding.
- The claim mapping reads each claim from the ID token first and from userinfo only when the ID token lacks it (`merged`), so
  `email` and `email_verified` can come from two documents of the same subject. Both are the provider's, so no finding; it is
  one more reason to bind the flag to the address explicitly.
- `createUser` and `unlockBreakGlass` carry no `x-quader-recent-auth`. A created user holds nothing but the auto-join groups,
  and every later widening (groups, roles, identity patch) does ask; an unlock re-opens the password guessing of H-210 for a
  holder of an administrator's session. Neither was raised to a finding.
- `H-18` weakens every "recent sign-in" gate named above: the gate proves a round trip to the provider, not a fresh
  credential entry.
- The scope's files were read once; the first half of this round (stage, session, oidc, jws, token, scope, the SCIM path,
  `tokens_api.go`, `sessions_api.go`, `auth_patch.go`, `upload_tokens_api.go`, the login handlers) is recorded here from that
  reading, and the line numbers of the findings were checked again against the files before this file was written.

**Round 2.**

- Round 1's open questions: the idempotency store keeps only the canonical SHA-256 of a request body and stores the
  certificate's representation without the key, so a private key in a request is not kept; the `securitykeytest` package
  is test-only.
- `unlockBreakGlass` asks the role `admin` (`internal/api/v1/openapi.yaml:4127`), consistent with round 1's note.
- The path of the High finding is closed by any one of: a declared `auth.break_glass.security_keys` entry,
  `auth.break_glass.enabled: false`, no OIDC provider. The default configuration has none of the first two.
- The session cache does not act on a membership or group change (`internal/auth/session/changes.go`): the external
  status and groups of a subject are read elsewhere (`internal/auth/principal/store.go`), which was read.
