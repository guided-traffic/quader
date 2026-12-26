# Login and sessions

Status: implemented in M1 (WP1.1) for the browser login through OpenID Connect, the server-side UI session, CSRF, logout and
the local administrator (its security key since R-AUTH-048), in [internal/auth/oidc](../../internal/auth/oidc) (the flow), [internal/api/login](../../internal/api/login)
(the routes under `/auth/`: cookies, redirects, the error page, the origin check) and [internal/auth/session](../../internal/auth/session).
The authentication stage that reads the session cookie on every request belongs to the identity area and calls
[`session.Validator`](../../internal/auth/session/session.go); the provisioner that creates users and synchronizes groups is the
identity area's too ([`principal.Provisioner`](../../internal/auth/principal/principal.go)). Requirements: R-AUTH-003 to R-AUTH-015,
R-AUTH-041 to R-AUTH-043 and R-AUTH-048 in [identity-and-authentication.md](../spec/identity-and-authentication.md).

This page says whom the login trusts with what, where each login secret lives, which checks a request passes, and how an end, a
lock or a rotation reaches every replica.

## Parties and what each is trusted with

```text
  browser ──(1) /auth/oidc/{p}/start──► Quader api replica (writes nothing)
     │◄──302 to the IdP (state, nonce, PKCE), binding cookie, sealed flow cookie
     ├──(2) sign-in at the IdP──► IdP
     │◄──302 code, state, iss────┘
     └──(3) /auth/oidc/{p}/callback + flow cookie──► any api replica (opens it with the key ring)
                                          │──token, JWKS, userinfo──► IdP (outbound client, 10 s each)
                                          │──provisioner (identity) + session row──► PostgreSQL
     ◄──__Host-qdr_session, __Host-qdr_csrf, flow cookie removed

  local administrator with a declared security key (R-AUTH-048):
  browser ──(a) POST /auth/local/challenge──► any api replica (writes nothing)
     │◄──challenge, rpId, credential IDs, sealed __Secure-qdr_local_challenge (2 min)
     ├──(b) navigator.credentials.get()──► security key or passkey (signs for the rpId)
     └──(c) POST /auth/local/login: username, password, assertion + challenge cookie──► any api replica
                                          │──lockout read, challenge claimed, attempt, session row──► PostgreSQL
     ◄──__Host-qdr_session, __Host-qdr_csrf, challenge cookie removed
  Without a declared key, (c) alone with username and password.
  Valkey: change messages only; never read for a session, a flow or a lock
```

| Party | Trusted with | Not trusted with |
|---|---|---|
| The IdP | the identity (`iss`, `sub`), the mapped claims, through group rules possibly administrator rights | the redirect target (Quader derives every URL from `server.base_url`), the algorithm (`allowed_signing_algs`, never `none` or `HS*`) |
| The browser | holding the three `__Host-` cookies and, for 10 minutes, the sealed flow cookie of each sign-in it started; for 2 minutes the sealed challenge cookie of a local sign-in | the `Host` header, `return_to` (only `/ui/…` paths), the origin of an unsafe request (checked) |
| PostgreSQL | every login state but the browser flow: sessions, lockout, the order of the local administrator's passwords | — |
| A declared security key or passkey | the second factor of the local administrator: its signature over the challenge, for the RP ID (the host of `server.base_url`) | user verification (a PIN or a biometric is not required, the password is the knowledge factor), its signature counter (not read, [H-2588](#h-2588--a-cloned-security-key-is-not-detected)), its attestation (never parsed: the operator declares the public key) |
| Valkey | nothing of the login: it carries the change messages of the area `auth` as early evictions | sessions, flows, locks; a lost or forged message neither hides nor delays an end |
| A sibling subdomain | nothing | planting or shadowing a cookie: the `__Host-` prefix refuses `Domain` and a path other than `/` (Q-AUTH-2) |

## Where the login secrets live

| Secret | Where it lives | Where it never is |
|---|---|---|
| Session secret (`__Host-qdr_session`, 32 random bytes) | the browser; PostgreSQL holds its SHA-256 (`ui_session.secret_sha256`) | logs, events, Valkey, the change log (a change names the hash of an ended secret, [changes.go](../../internal/auth/session/changes.go)) |
| CSRF token (`__Host-qdr_csrf`, readable by the UI) | the browser; its SHA-256 in `ui_session.csrf_sha256` | as above |
| Browser binding (`__Host-qdr_oidc_binding`, 10 min) | the browser; its SHA-256 sealed in each flow cookie | as above |
| `state` and `nonce` | the authorization request and the ID token; the nonce's SHA-256 sealed in the flow cookie, whose name and additional data derive from the state's | the request log: the query of the callback (code, `state`, `session_state`) is redacted whole, as is `id_token_hint` (Q-OPS-91, [redact.go](../../internal/observability/redact.go)); the `Cookie` header is redacted whole |
| PKCE `code_verifier` | the flow cookie (`__Secure-qdr_oidc_flow_*`, 10 min, `HttpOnly`, path the callback), sealed with AES-256-GCM under a key the key ring derives ([flowcookie.go](../../internal/auth/oidc/flowcookie.go), [Q-AUTH-611](../spec/identity-and-authentication.md#q-auth-611--a-browser-sign-ins-flow-state-lives-in-a-sealed-cookie-bound-to-the-browser)); the callback removes the cookie | PostgreSQL, backups, a replica after the callback |
| The provider's ID token | `ui_session.id_token`, the `id_token_hint` of RP-initiated logout (R-AUTH-013) | every API answer; backups (`transient`) |
| The provider's access and refresh token | the callback's memory until userinfo has answered | anywhere afterwards (INV-8) |
| OIDC client secret | a mounted file, read again when its modification time or size changes ([provider.go](../../internal/auth/oidc/provider.go), `secretSource`), or one environment variable | PostgreSQL, the configuration file |
| Local administrator password | a mounted file on `api` replicas; the replica keeps the Argon2id salt and key and the SHA-256 of the file, never the plaintext ([argon.go](../../internal/auth/oidc/argon.go)); PostgreSQL keeps the file's HMAC-SHA-256 under a random key the key ring seals (`break_glass_password`, Q-AUTH-610), which without the ring gives no offline guess | the password or an unkeyed hash of it in PostgreSQL, `packages` and `worker` pods, logs and events (an event records whether the presented username was the account's, never the value, so a password typed into the username field stays out; `TestR_AUTH_014_TheBreakGlassEventDoesNotKeepThePresentedUsername`) |
| Declared security keys (`auth.break_glass.security_keys`) | nothing secret: the values and the configuration hold each key's name, credential ID and public key (the base64 of its SubjectPublicKeyInfo); the settings status and `quader admin break-glass status` show name, credential ID and algorithm. The private key stays in the authenticator or the passkey's store ([login.go](../../internal/config/login.go), `AuthSecurityKey`) | a Secret: there is none to protect, and whoever may change the values may as well replace the password Secret |
| Challenge of a local sign-in with a key | the cookie `__Secure-qdr_local_challenge` (`Path=/auth/local/`, `HttpOnly`, `Secure`, `SameSite=Strict`, 2 minutes), 32 random bytes and their expiry sealed with AES-256-GCM under a key the key ring derives for `quader break-glass challenge v1` ([securitykey.go](../../internal/auth/oidc/securitykey.go)); the challenge route writes no row, and a sign-in removes the cookie whatever its outcome | PostgreSQL before it is answered; once answered, only its SHA-256 and expiry in `break_glass_challenge_used` (`transient` in backups), and the claim deletes expired rows (Q-AUTH-618) |

## Checks a login passes

- **Start** ([flow.go](../../internal/auth/oidc/flow.go), `StartFlow`; the route is `HandleStart` in [login.go](../../internal/api/login/login.go)): a known provider whose discovery succeeded;
  for `purpose=reauth` a live session; `state`, `nonce` and verifier from `crypto/rand`; `return_to` reduced to a `/ui/` path
  of at most 1,024 bytes without a dot segment ([service.go](../../internal/auth/oidc/service.go), `SafeReturnTo`); the flow sealed into its cookie.
  Nothing is written, so no number of addresses fills anything another sign-in needs ([Q-AUTH-611](../spec/identity-and-authentication.md#q-auth-611--a-browser-sign-ins-flow-state-lives-in-a-sealed-cookie-bound-to-the-browser)).
- **Rate limits** ([service.go](../../internal/auth/oidc/service.go), `allow` and `allowCallback`): `GET /auth/oidc/{providerId}/start`,
  `POST /auth/local/challenge` and `POST /auth/local/login` each take one count of the limiter `auth.flow_starts` per client address
  (a sign-in with a security key takes two)
  (`auth.rate_limit.starts_per_address` per minute) and answer 429 with `Retry-After` above it. The limiter is the cluster
  limiter set's, counted in Valkey and falling back to per-replica shares while Valkey is away
  (`wireLimits`, [wire_api.go](../../internal/app/wire_api.go)); a refused request still counts, so an address that keeps
  sending stays refused. `GET /auth/oidc/{providerId}/callback` takes one count of `auth.flow_callbacks`, the same rate in a
  bucket of its own, before its flow cookie is opened: a presented cookie costs an address at most that many token requests a
  minute, and an admitted start is never refused at its callback by its own count.
- **Callback**, in the order of R-AUTH-006: the flow cookie the `state` names opens under the key ring, for this `state`, before
  its sealed expiry (otherwise `flow_expired`), and no transaction is open while the IdP answers; the flow's provider is the
  path's (mix-up defense; in a browser the cookie's path already keeps another provider's flow away); the binding cookie's
  SHA-256 is the flow's (login CSRF: a flow cookie a sibling subdomain plants names its own browser's binding); `iss` per
  RFC 9207; then the code exchange with the verifier. The response removes the flow cookie, and the IdP redeems a code once,
  so a copied cookie with its used code passes no second time.
- **ID token** ([internal/auth/jws](../../internal/auth/jws), shared with the CI exchange since Q-CI-19;
  [jws.go](../../internal/auth/oidc/jws.go), [idtoken.go](../../internal/auth/oidc/idtoken.go)): compact JWS only, each part strict
  base64url, a header that is a UTF-8 JSON object with unique member names and a `kid` of at most 256 characters;
  `RS*`, `PS*`, `ES256`, `ES384` within `allowed_signing_algs`; the key by `kid` from the provider's JWK Set, of the algorithm's
  type and curve, RSA of 2048 to 8192 bits, `use` absent or `sig`, `key_ops` absent or holding `verify`, its own `alg` absent or
  the token's; a JWK that carries private key material is never used; `crit` refused; no key or URL from the token header; a payload,
  as the userinfo answer, that is one JSON object naming each member once (Q-AUTH-810); then `iss`, `aud` and `azp`, `exp`/`nbf` with
  `clock_skew`, `iat` within `max_id_token_age`, the nonce compared by hash in constant time, `sub` present (Q-AUTH-31).
- **Claims and gates** ([claims.go](../../internal/auth/oidc/claims.go)): the username in NFC, lower case, with the prefix,
  against the pattern and the reserved names (the local administrator username among them); `require_verified_email`;
  `login_requires_groups`; the group rules, whose results outside the group-name rule are dropped. All of this runs before the
  provisioner sees the login, so a gated identity creates no user (Q-AUTH-36). `email_verified` counts only for the claim `email`: an
  address of another `claims.email` is unverified, and the start-up refuses `require_verified_email` beside one (Q-AUTH-703).
  Without `require_verified_email` an account may claim any address: no decision reads it, and the administrators' user list and
  user page mark an address the provider did not verify **Not verified**, so a lookup by address cannot pass such an account off as
  the owner (R-UI-024). An address an administrator changes loses the flag.
- **The user of the login** (`resolveUser` in [provisioner.go](../../internal/auth/principal/provisioner.go)): the user linked to
  (`iss`, `sub`), which an administrator may give at the user's creation or by a patch of a pending user (Q-AUTH-671); else a pending
  link of the provider that the user of the name holds and the login may claim (`pendingClaimable` in
  [pending.go](../../internal/auth/principal/pending.go), Q-AUTH-667); else `pending_link_unverified` for a pending link the login
  may not claim, `username_taken` for a name that is taken, a new user under `jit`, and no user without it. `pending_link_unverified`
  tells whoever chose the name that an account of it waits for its first sign-in; the link still needs the mailbox or the subject.

  | Provider | Claims the pending link of the name | Who else can take the account |
  |---|---|---|
  | Private issuer | the name | whoever the provider gives the name ([H-2881](#h-2881--at-a-private-issuer-whoever-the-provider-gives-the-name-claims-the-pending-account)) |
  | Public issuer (`public_issuer`, gitlab.com, accounts.google.com) | `email_verified: true` and the stored address, from the claim `email` only | whoever reads the stored address's mailbox |
  | Either, with the subject given at the creation or by a patch | no pending link: (`iss`, `sub`) | nobody but that identity |

  A login that may not claim the link changes nothing of the user, its stored address included. `public_issuer` is true wherever users
  choose their own names, a connector of a public service (GitHub) behind an issuer the organization runs included (Q-AUTH-669): set
  false there, the name claims again. The start-up refuses `auth.scim.link_by: username` behind a public issuer (Q-AUTH-668).
- **Re-authentication**: the ID token's (`iss`, `sub`) must be linked to the session's user before anything is provisioned, and
  the provisioner's principal must be that user again (R-AUTH-011).

## The local administrator and the login providers

The local administrator is administrator by its kind, so a login identity on its row would turn a provider's subject into the
administrator, past its password, its lockout and its alert. It signs in with its own method only (R-AUTH-014), and each place on
the way refuses alone:

```mermaid
flowchart LR
  W["PATCH user, enable,<br/>groups, members"] -- "409 break_glass_immutable" --x R[("user_identity")]
  D["any other write"] -- "trigger, AI013" --x R
  R -- "a row that is there anyway<br/>(restore, tampering)" --> S["sign-in"]
  S -- "local_administrator,<br/>nothing written" --x E["session"]
  E -- "method is not break_glass:<br/>not written, not read" --x A["acts as the<br/>local administrator"]
```

| Place | Code |
|---|---|
| Write | `UpdateUser`, `enableUserTx`, `PatchUserGroups`, `memberRef` in [manager.go](../../internal/auth/principal/manager.go), for every caller; `IdentityHoldsRole` counts the account behind it (Q-AUTHZ-465) |
| Database | `user_identity_not_break_glass` of [00351](../../internal/meta/postgres/migrations/00351_local_administrator_no_login_identity.sql); a restore loads with the triggers off |
| Sign-in | `signInOnce` in [provisioner.go](../../internal/auth/principal/provisioner.go); `auth.login.failed` with the reason `local_administrator` is worth a look: only a restored or tampered table leads there |
| Session | `Create` and `entryFrom` in [store.go](../../internal/auth/session/store.go) |
| CI exchange | `triggeringUser` in [exchange_derived.go](../../internal/ci/exchange_derived.go): the account bounds no job (Q-AUTH-698) |

SCIM never reaches the account: its statements leave it out ([Q-AUTHZ-380](../spec/authorization.md#q-authz-380--the-identity-provider-reaches-every-user-but-the-local-administrator-through-scim)).
Tested by `TestR_AUTH_014_NoLoginProviderReachesTheLocalAdministrator`, which plants the row past the trigger, and
`TestR_AUTH_014_ASessionOfAnotherMethodIsNotTheLocalAdministrator`.

## Sessions and their end

- **Creation** ([store.go](../../internal/auth/session/store.go), `Create`): one transaction that locks the principal row, ends
  the session the browser presented (fixation) or the one a re-authentication replaces, ends the oldest over `max_per_user`, and
  inserts the new row. Concurrent logins of one user on several replicas cannot exceed the limit.
- **Validation** (`Validate`): a malformed cookie is refused without a query. The replica answers from its `auth_sessions` cache
  only while its last change-log poll started less than `auth.revocation_bound` ago; otherwise it reads PostgreSQL, sharing one
  query per credential, and a database that does not answer gives 503, never an acceptance (Q-AUTH-10). The idle and absolute
  deadlines are decided from the row: a replica whose own view has passed a deadline reads the row again and ends the session
  only if the row says so (Q-AUTH-13).
- **The end the UI warns of** (R-UI-002, Q-AUTH-686): `whoami` states the earlier deadline, counted from the replica's kept
  `last_seen_at`, a lower bound of the row's, so it is never later than the real end. The tab reads it again before it warns and at the
  end, and only while it is seen ([session-expiry.ts](../../web/src/app/core/session-expiry.ts)): a read of a hidden tab would itself
  move the idle deadline. What the shell's other reads of a seen tab do to that deadline is
  [H-3593](#h-3593--a-tab-left-open-and-seen-keeps-its-session-until-the-absolute-deadline).
- **Ends** (`Logout`, `EndForPrincipal`, `EndBreakGlass`, `EndAll`): the end and its change message of the area `auth` commit
  together, so every replica drops the session within the revocation bound whatever Valkey does.
- **A removed login provider** (R-AUTH-009): a replica that does not list the provider refuses its sessions (`unlisted` in
  [store.go](../../internal/auth/session/store.go)); `quader migrate` ends and withdraws them and deletes the provider's
  `oidc:<provider>` memberships in one transaction with the change of the area `auth` (`endRemovedLoginProviders` in
  [migrate_declared.go](../../internal/app/migrate_declared.go)). Its personal tokens lose those groups' rights with it. A replica
  refuses but never ends, so the older replicas of a rolling update that adds a provider cannot end its sessions. What an older
  replica syncs during the rollout that removes a provider stays until the next migration
  ([H-2521](#h-2521--a-sign-in-through-an-older-replica-during-the-rollout-that-removes-a-provider-keeps-its-synchronized-groups)).
- **The cookie of an ended session** ([stage.go](../../internal/auth/stage.go), `endedSessionAnswer`, Q-AUTH-410 to Q-AUTH-414):
  the browser keeps the `HttpOnly` cookie after a session ends without a sign-out, and every route that accepts it answers
  `401 session_expired`, never as a request without a credential (the sign-in screen's reads and the browser's start of Terraform's login
  do not accept it); every reader of the cookie validates it, so it opens nothing.
  The UI shows the sign-in screen with the notice that the session has ended (R-UI-004). No answer of a page's load clears the
  cookie, so none can remove the cookie a sign-in in another tab has just set:

  | What removes the cookie | When |
  |---|---|
  | `GET`/`HEAD /api/v1/auth/whoami?forgetEnded=true` | the person chose to go on without a session; only a refused cookie, with the sign-out's lines and `no-store` |
  | the sign-out (R-AUTH-013) | the person signs out |
  | the next sign-in | its cookie replaces the old one |
  | the browser | its browsing session ends (no `Max-Age`) |

  The clearing answer is the same for every cookie the validator refuses (malformed, unknown, ended, of a disabled user), so it
  tells nothing about which sessions exist. A live session's cookie is never cleared, so a sign-in completed in another tab before
  the choice is kept; one completed within that request's round trip is lost, as with a sign-out sent at the same moment. A 503
  clears nothing, and an endpoint or a replica that does not read the cookie does not clear it.
- **Withdrawals and successors** ([end.go](../../internal/auth/session/end.go), [standing.go](../../internal/auth/session/standing.go),
  Q-AUTHZ-262): a sign-out, the end of one or of the other own sessions, an administrator's end, a disable, the end of every session
  and a change or rotation of the local administrator's password mark every session they reach `withdrawn_at`, ended ones included, in a
  second statement of their transaction that reads anew, under the principal's row lock for one principal's sessions; a
  re-authentication and a sign-in of the same principal in the same browser name their successor on the session they replace, and a
  planted session of another principal that a sign-in ends is withdrawn. No request reads either: the delete job of R-STOR-018 does,
  so that a session that ended quietly (by a deadline, the session limit or a re-authentication) and then was withdrawn stops the job
  it queued. The end of the other own sessions keeps only the current session and withdraws the sessions it replaced too, so a stolen
  copy of the browser's earlier session loses its delete jobs (the user's own jobs queued before the sign-in stop with it). The end of
  every local administrator session takes the local administrator principal's row lock first. `auth.session.ended` names the sessions a withdrawal
  ended and, apart (`withdrawn_ids`), those it withdrew after they had ended. The end of one, of the other or of
  every session, an administrator's end and a disable also end the command-line logins the person approved and no tool collected
  ([command-line-login.md](command-line-login.md#what-binds-the-token-to-the-person-who-started-the-login)).

**What an open session cannot do alone.** An operation that mints a credential, widens rights, adds trust, an outbound route or a signing
key, opens the installation (the malware gate, the addresses of signed links, the assistant's endpoint, a Bastion's projects) or empties
the trash can asks a session for a sign-in within `auth.sessions.recent_auth_window` (`401 reauthentication_required`, the shared authorization step;
the table of [R-API-007](../spec/api-and-ui.md#r-api-007--recent-authentication-for-sensitive-actions)). What only takes away does not ask, so
that nothing delays the answer to an incident; nor does a decision about one artifact
([H-5050](#h-5050--a-decision-about-one-artifact-or-finding-asks-for-no-recent-sign-in)). A token is bounded by its scope instead.

## What answers without a credential on a closed installation

`endpoints.default.auth.anonymous: false` closes content, not the sign-in (R-AUTH-037,
[Q-AUTH-1290](../spec/identity-and-authentication.md#q-auth-1290--a-closed-endpoint-keeps-its-sign-in-open)). `noCredential` of
[stage.go](../../internal/auth/stage.go) admits the fixed list of `alwaysOpen` on the endpoint whose surface holds `ui`, and the start of a
browser login (`loginStart`) on an endpoint that offers it
([Q-AUTH-3980](../spec/identity-and-authentication.md#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential)).
Everything else is 401, the operations declared public included. What an opened route of a format reads is refused once more:
`Host.Authorize` of [host.go](../../internal/formathost/host.go) turns the anonymous subject away on an endpoint that admits none, before it
asks the decision point, which does not see the endpoint's door. A refused credential stays a 401 on an opened route, but at the starts of
npm's and Terraform's login ([command-line-login.md](command-line-login.md#what-an-anonymous-caller-can-do)).

A further endpoint cannot hold `ui`. By default it offers no browser login either and answers every request without a credential alike;
one that accepts unbound personal tokens and names a page opens the rows marked *login* below, and nothing else.

| Open on a closed default endpoint | What whoever reaches the address can do with it | Bound |
|---|---|---|
| The web interface, the login options, the banner, the legal pages, the theme, the form of a time | Read the application's files and the texts the operator and the administrators wrote for the sign-in screen | None: write nothing internal into the banner or a provider's display name |
| `/auth/…` | Start and end a provider login; try the local administrator's password where that account is on | `auth.flow_starts` and `auth.flow_callbacks` per address; the lockout ([H-210](#h-210--anyone-who-reaches-the-local-login-can-keep-the-local-administrator-locked)) |
| npm's legacy login | Try a token as a password; the refusal is the same for every repository name | The failed-credential throttle |
| Terraform's discovery on a bound host (*login*) | Learn that the host is bound to a Terraform repository and whether that repository is disabled, not which it is | None |
| npm's login start, the device authorization, Terraform's authorization request (*login*) | Fill rows of `cli_login` | `auth.flow_starts` per address, the rows' lifetime; [H-2721](../spec/identity-and-authentication.md#h-2721--distributed-starts-fill-cli_login-without-a-cap) |
| The revocation by value, npm's logout | Revoke a token whose value it holds | `auth.token_revocations` |
| The CI, npm and ovsx exchanges | Nothing without a valid ID token | [ci-federation.md](ci-federation.md) |

## CSRF

[csrf.go](../../internal/auth/session/csrf.go): an unsafe request authenticated by the cookie needs the `X-CSRF-Token` header
whose SHA-256 is the session's (constant-time compare) and an `Origin` equal to the base URL's origin, or no `Origin` and
`Sec-Fetch-Site: same-origin`; `null` and both headers absent are refused. The local login and the start of a connect at a CI provider
([connected-accounts.md](connected-accounts.md#who-can-start-a-connect)) apply the origin rule alone.
`POST /auth/logout` passes both; `GET /auth/logout` is not routed and answers 405. The error page and the redirects send
`Cache-Control: no-store`; the error page also `frame-ancestors 'none'`. The local login's origin check is made at the edge
([login.go](../../internal/api/login/login.go), `HandleLocalLogin`, and `HandleLocalChallenge` for its challenge), before anything else; the flow-start limit and the usable-account check
(`AdmitLocalLogin`, Q-AUTH-176) come before the body is read, so a request over the limit or to a disabled login never reaches the JSON
decoder. The tests `TestR_AUTH_014_LocalLoginEdge` pin the order.

## The local administrator

An administrator who does not sign in through OIDC: one local account with a password from a mounted Secret and, once one is
declared, a security key ([breakglass.go](../../internal/auth/oidc/breakglass.go),
[R-AUTH-048](../spec/identity-and-authentication.md#r-auth-048--second-factor-of-the-local-administrator)):

- Every attempt reads the `auth_lockout` row; a lock answers 429 even for the right password. An attempt is
  counted in one `INSERT … ON CONFLICT DO UPDATE` **before** its password is verified (`reserveAttempt`), so attempts on several
  replicas at the same moment are all counted and at most `lockout.threshold` are verified before a lock stands; the next one answers
  429 unverified. The failure that brings the count to the threshold sets the lock (`LockOnLockoutFailure`, one winner, one event),
  a success resets the count after the row was read once more, an attempt that was never verified is taken back, and a Valkey flush
  cannot reset the count (Q-AUTH-171).
- **The security key** (`checkKey`, [securitykey.go](../../internal/auth/oidc/securitykey.go)). With one or more keys in
  `auth.break_glass.security_keys` an attempt runs in this order: the lockout row; the disabled and rotation checks; then the key, before
  the attempt is reserved. A body without `securityKey` answers 401 `security_key_required`. The challenge cookie must open under the key
  ring before its sealed expiry; the assertion must name a declared credential, client data of type `webauthn.get` with the cookie's
  challenge, an `origin` equal to the origin of the base URL the request's endpoint resolved and `crossOrigin` false, authenticator data
  whose `rpIdHash` is the SHA-256 of the RP ID and whose user-present flag is set, and the key's signature (ES256, EdDSA or RS256) over the
  authenticator data and the SHA-256 of the client data. Then the challenge's SHA-256 is claimed in `break_glass_challenge_used` in one
  statement, so an assertion signs in once, on whichever replica it reaches; a replayed one is refused. Only then is the attempt reserved
  and the password verified. User verification is not required: the password is the knowledge factor (Q-AUTH-617). The signature counter
  is not read ([H-2588](#h-2588--a-cloned-security-key-is-not-detected)). An RSA key of at least 2048 bits is admitted as an exception, for
  an authenticator that offers neither ES256 nor EdDSA
  ([Q-AUTH-750](../spec/identity-and-authentication.md#q-auth-750--an-rsa-security-key-stays-admitted-as-a-stated-exception)). It is dormant
  until an operator declares such a key; declaring ES256 or EdDSA keys only avoids it.
- **A refused key costs nothing a guesser could use.** It is not counted toward the lockout and takes no Argon2id slot: forging an
  assertion is infeasible, so counting would protect nothing and would let anyone lock the account
  ([H-210](#h-210--anyone-who-reaches-the-local-login-can-keep-the-local-administrator-locked)), and a flood without a key costs no
  64 MiB verification. A wrong password, a refused key and a replay all answer the same 401 `invalid_credentials`, so the answer is no
  oracle for the password; `auth.breakglass.login` names the factor that failed (`factor`: `password` or `security_key`), for a key the
  check that refused it (`check`) and the key's name when the credential is a declared one, and a sign-in names its key (`securityKey`).
- **The RP ID** is the host of `server.base_url` (`RPID`), derived and not a setting; the configuration check refuses declared keys
  without a base URL. A key signs in at that host and the hosts below it only
  ([H-2587](#h-2587--a-security-key-signs-in-only-at-the-hosts-under-the-relying-party-id)). The registration page
  `/ui/login/security-key` needs no sign-in: it writes the entry for the values, and a key counts only once an operator declares it there.
  It registers for the host it is opened at, since no public answer names the RP ID
  ([H-2680](#h-2680--a-key-registered-at-another-host-than-the-relying-party-id-is-found-only-at-its-first-sign-in)); the private key
  never leaves the authenticator, and the page sends nothing to the server.
- **A key taken out** (`keyUndeclared` in [store.go](../../internal/auth/session/store.go)): a replica refuses a local administrator session
  opened with a key it does not declare, and one opened with the password alone while it declares any, but does not end it, so that during
  a rolling update a replica of the older configuration does not end what the newer one opened. A replica ends such sessions at its start
  (`EndBreakGlassOfUndeclaredKeys` in [end.go](../../internal/auth/session/end.go): under the local administrator principal's row lock,
  withdrawn, `auth.session.ended` with reason `revoked`), so the first replica of the rollout that takes a key out ends what it opened.
  The check gives the same answer from the session cache and from the row, which serves while the change log is not fresh (Q-AUTH-700).
- A session is created under the principal row lock only for an `active` principal (`session.ErrPrincipalNotActive`): a login that
  waited for a disable creates none, so no session comes back to life when the user is enabled again (Q-AUTH-172,
  `TestR_AUTH_016_ASessionIsNotCreatedForADisabledUser`).
- One Argon2id verification per attempt, for unknown usernames too, at least `m=65536,t=3,p=4`, in one of
  `max_concurrent_verifications` slots of the replica; no slot within 1 s gives 503 `server_busy`.
- A replica records its file at start and on every change ([breakglass_ledger.go](../../internal/auth/oidc/breakglass_ledger.go)). The
  record of a password no replica had recorded ends every local administrator session in one transaction, before
  the replica switches to the file, so a pod of a rollout that starts with the new Secret ends them as a running replica does. A replica
  whose file holds an older password than the newest recorded answers 503 `break_glass_rotating` (its settings status says
  `superseded`), and a session carries its password's
  generation, checked under the principal row lock at the sign-in and refused on every replica once it is not the newest (Q-AUTH-14,
  Q-AUTH-610, `TestR_AUTH_014_ARotationNoRunningReplicaNotices`). A rotated file that holds no usable password refuses every local
  login instead of keeping the old one.
- A replica with the account disabled ends the remaining local administrator sessions at start and every local administrator session presented
  to it.
- Every login decision is recorded: `auth.login.succeeded` and `auth.login.failed`, `auth.breakglass.login` and
  `auth.breakglass.locked`, `auth.logout` and `auth.session.ended` go to the audit recorder of the replica
  ([events_login.go](../../internal/audit/events_login.go)). No event of the local administrator is recorded as a success: a
  sign-in with it, a lock and an unlock have the outcome `warning`, which the audit log marks and its outcome filter finds, and a
  refused sign-in `failure` ([R-AUTH-041](../spec/identity-and-authentication.md#r-auth-041--authentication-audit-events)); the `quader admin` commands write their events (actor `admin-cli`,
  pod and OS user) through an audit writer of their own, in the transaction of the change.
- Every sign-in fires `QuaderLocalAdministratorSignedIn` (warning, R-HA-045): a replica with the account enabled creates the series of
  `quader_auth_attempts_total{method="breakglass",outcome="success"}` at 0 at its start, so the first sign-in after a start is an increase.
- The password alone without a declared key and the IdP's authentication strength are gaps of the spec, linked at the end of this page.

## Sessions and the local administrator lock through the API

[sessions_api.go](../../internal/api/v1/sessions_api.go), [test/integration/login/api_test.go](../../test/integration/login/api_test.go).

- A user lists and ends its own sessions (`/users/me/sessions`) through a session or a personal token that inherits the owner's rights; a
  token whose scope does not (`inherit: false`) answers `403` from the shared authorization step (`x-quader-owner-rights`, Q-API-214), and
  so do a service account and a CI token. The list names the addresses and user agents of the other logins, which no scope names.
  A session of another user, an unknown ID and an own session that was withdrawn already answer `404`, so session IDs are not probed.
  An own session that had ended by time, by the session limit or by a re-authentication answers `204` once, because the end withdraws
  it (Q-AUTHZ-262), and `404` after that.
  `current` marks the session that made the request.
- An administrator reads the sessions of a user with `identities:read` and ends them with `identities:write`
  (`auth.session.ended`, reason `revoked`). The list shows the source address and user agent of each session: personal data that the
  capability exposes (Q-AUTH-43).
- `POST /api/v1/users/{breakGlassName}/unlock` needs the role `admin`, not a capability a token scope can name, clears the lockout in the
  row every attempt reads (no replica caches it) and writes `auth.breakglass.unlocked` with the outcome `warning`. A call for another username
  answers `404`. The user record shows `lockedUntil`; `GET /api/v1/users?status=locked` finds the account.

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-16](../spec/identity-and-authentication.md#h-16--idp-side-deactivation-without-scim): a deactivation at the identity provider does not reach Quader without SCIM, or for a user SCIM does not provision; open sessions run until their timeout.
- [H-17](../spec/identity-and-authentication.md#h-17--without-a-declared-security-key-the-local-administrator-signs-in-with-the-password-alone): without a declared security key the local administrator signs in with the password alone. Since R-AUTH-048 the gap is narrowed to installations that declare no key.
- [H-18](../spec/identity-and-authentication.md#h-18--authentication-strength-at-the-idp-is-not-checked): the authentication strength at the IdP is not checked, and any
  site can start a sign-in or a re-authentication that the IdP answers silently in the user's own browser.

### H-91 · Provisioning and the session commit in two transactions

Stage: the callback, after the ID token is valid (R-AUTH-006 step 10, [flow.go](../../internal/auth/oidc/flow.go), `callback`).
Subject: the user's claims and `oidc:<provider>` memberships. Live in this build.

The provisioner applies the claims and the group memberships in its own transaction; the session is created in a second one
(Q-AUTH-32). A replica that dies, or a session insert that fails, between the two commits leaves the memberships of that login in
force without a session. The memberships are those the IdP vouched for at that moment, so the effect equals a login the user
abandoned after the callback; no user is half-created. What makes it real: an administrator who relies on "group changes reach
Quader only with a completed login" (R-AUTH-008) to time a membership change.

### H-93 · An enabled local administrator without a password file starts silently

Stage: the start of an `api` replica ([breakglass.go](../../internal/auth/oidc/breakglass.go), `newBreakGlass`). Subject: the
recovery path. Live whenever `auth.break_glass.enabled` is true and `password_file` is empty. `enabled: true` is the binary's default; the
chart renders `enabled: false` without `secrets.breakGlass.existingSecret` and sets `password_file` with it
([_helpers.tpl](../../deploy/helm/quader/templates/_helpers.tpl)), so a chart installation does not meet this gap, and a configuration file
written by hand does.

R-AUTH-014 asks the replica to refuse to start without a readable password file; it starts instead, logs a warning, and refuses
every local login with 403 `local_login_disabled` (Q-AUTH-33). A configured file that cannot be read, a weak plaintext and a
weak hash still stop the replica. What makes it real: an operator who believes the local administrator works because the
binary's default says enabled and finds out during the outage that needs it. The replica still starts; what changed is that the settings
status names the cause for an administrator who looks (`status.breakGlass.passwordStatus` is `not_configured`, `unusable` after a
rotated file that holds no usable password, or `superseded` on a replica that still holds a replaced one, Q-AUTH-179), and the member carries no part of the password.

### H-328 · Well-formed random session cookies each cost an indexed query and are not counted as failed credentials

Stage: the session lookup of the authentication stage (`bySession`, [stage.go](../../internal/auth/stage.go)) and of the redirect of `/ui/`
([ui_locale.go](../../internal/app/ui_locale.go)); [store.go](../../internal/auth/session/store.go) `Store.lookup`, `WellFormed` in
[cookie.go](../../internal/auth/session/cookie.go). Subject: the database. Live on every client listener, from any address.

A cookie of the right length and alphabet passes `WellFormed`, so it is looked up: a cache miss reads `ui_session` by the hash of the secret (one
indexed query), and a lookup that finds no live session is not cached (`errGone`). The session path of the stage does not count the failure
toward the credential-failure throttle of R-AUTH-038, which counts rejected tokens only. A flood of random cookies from one or many addresses
therefore costs one indexed query each. The listener's request limits do not bound it: since the shared lookup runs in its own goroutine under its own 10 s bound (Q-AUTH-181), a lookup can keep running up to 10 s after the request that started it gave up, so the number of queries in flight is bounded by the database pool, which the lookups queue for, and not by the requests that are still waiting. Since the redirect of `/ui/` (Q-API-184)
looks the cookie up too, and that path is open to every request, it is a second way in. The query is cheap and the pool is bounded, so this is
load and not exposure: no cookie can be guessed (256 bits), and a refused cookie answers the same `401 session_expired` whatever it was. What makes
it real is a deployment without an edge rate limit in front of the client listener.

### H-210 · Anyone who reaches the local login can keep the local administrator locked

Stage: `POST /auth/local/login` ([login.go](../../internal/api/login/login.go), [breakglass.go](../../internal/auth/oidc/breakglass.go)). Subject: the recovery path. Live
whenever the local administrator is enabled. The lockout counts every failure, from any address and with any username, because it
guards the one password in the system (R-AUTH-038; `login` in [breakglass.go](../../internal/auth/oidc/breakglass.go) counts the attempt
before it compares name and password), so the attacker needs no account name; five failed attempts lock the account for `lockout.duration`, and during the lock the right
password gets `429` as well. Someone who sends five guesses every 15 minutes keeps the account locked for as long as they like;
five requests per lock stay far below the `starts_per_address` budget of one address. Locks expire on their own, and an administrator or
`quader admin break-glass unlock` clears one, but an operator who needs the local administrator because no administrator can sign
in has only the command. Exempting `auth.rate_limit.exempt_cidrs` from the lock would let guesses from those networks through
unbounded, so the lock stays as specified. What makes it real: a local login reachable from networks other than the operators'.
Keep the local administrator disabled outside recovery, or restrict `/auth/local/` at the edge. With a security key declared the gap is
dormant: an attempt without a valid assertion is refused before it is counted (`checkKey` runs before `reserveAttempt`), so only the
holder of a declared key can add failures; it is live while no key is declared.

### H-3593 · A tab left open and seen keeps its session until the absolute deadline

Stage: the session's touch in `Validate` ([store.go](../../internal/auth/session/store.go), at most every 60 s). Subject: a UI session
whose tab stays open and in view. The shell reads the banner and the maintenance mode every 30 s while the tab is seen
([banner-store.ts](../../web/src/app/core/banner-store.ts), R-UI-033), and a live view reads its data again (R-UI-213); each read
touches the session, so `idle_timeout` (default 1 h) never ends it, and only `absolute_timeout` (default 12 h, the local administrator's
1 h) does. A hidden or closed tab reads nothing and its session ends idle as specified; the warning before the end
reads only while the tab is seen (Q-UI-2104). The polls are the owner's rule that no view needs a reload. What makes it real: an
unlocked, unattended screen with Quader in view, which the screen lock of the workstation closes.

### H-2521 · A sign-in through an older replica during the rollout that removes a provider keeps its synchronized groups

Stage: `endRemovedLoginProviders` in [migrate_declared.go](../../internal/app/migrate_declared.go) runs in `quader migrate`, the chart's
`pre-install,pre-upgrade` hook ([migrate.yaml](../../deploy/helm/quader/templates/migrate.yaml)), before the replicas roll. Subject: the
older replicas of that rollout, which still list the provider. Who can use it: a user of the removed provider who signs in while an older
replica still serves; that replica syncs the user's `oidc:<provider>` group memberships again after the migration deleted them. The
session itself ends at the rollout (a newer replica refuses a session of an unlisted provider, `unlisted` in
[store.go](../../internal/auth/session/store.go)), but the memberships stay until the next `quader migrate`, and the user's personal
tokens keep those groups' rights. Live only in the minutes of a rollout that removes a provider, and only for a user the provider still
signs in; nothing of it reaches an installation that disables the provider at the provider first. A repair has to make the replicas'
sync refuse a provider the stored configuration no longer lists, or run the removal again once the last older replica is gone.

### H-2587 · A security key signs in only at the hosts under the relying party ID

Stage: the security-key step of `POST /auth/local/login` (`keyVerifier.verify` in [securitykey.go](../../internal/auth/oidc/securitykey.go),
which compares the `rpIdHash` with `RPID(server.base_url)` and the client data's origin with the request's resolved base URL) and the
browser's ceremony of `POST /auth/local/challenge`. Subject: the local administrator's sign-in through a base URL on another domain than
`server.base_url`: an entry of `server.additional_base_urls` or the base URL of a further endpoint that serves the `ui` surface. Live
where the UI is reached through such an origin and a key is declared; dormant with one base URL, with every base URL at or below the host
of `server.base_url`, and while no key is declared.

A WebAuthn credential belongs to one relying party ID, and Quader derives it from `server.base_url` alone. A browser lets a page use that
ID only at the host itself or a host below it, so at `https://artifacts.example.org` beside `https://quader.example.com` the browser
refuses the ceremony. With a key declared the password alone is refused too, so the local administrator cannot sign in through that origin
at all; the recovery path is the address of `server.base_url`. What makes it real: an outage in which only the other domain's address is
reachable (its own ingress, DNS or certificate) and the local administrator is needed. A repair has to decide whether a key may name
further relying party IDs (one credential per ID, registered at each) or whether the sign-in stays at the main address by design.

### H-2588 · A cloned security key is not detected

Stage: `keyVerifier.verify` in [securitykey.go](../../internal/auth/oidc/securitykey.go), which does not read the signature counter of
the authenticator data (Q-AUTH-618); no table stores one. Subject: a declared key whose private key was copied. Who can use it: someone
who holds the copy and knows the password, from an address that reaches `/auth/local/`.

- **A synced passkey** (in a password manager or a platform account) reports the counter 0 on every assertion, and its copies on the
  account's devices are by design. A counter would show nothing here; the exposure is the sync account. Dormant as far as this gap goes.
- **A hardware security key** counts its signatures. A clone reports counters the original's later sign-ins repeat or overtake, which
  WebAuthn lets a relying party treat as a sign of cloning; Quader keeps no counter, so it goes unnoticed. Live wherever a hardware key
  is declared, and real only after the private key was extracted from the key, which most keys keep in a secure element.

What makes it real: a key that was out of its owners' hands (lost and found, shipped, kept where others reach it) together with a known
password. Every sign-in fires `QuaderLocalAdministratorSignedIn`, and `auth.breakglass.login` names the key (`details.securityKey`), so a
sign-in nobody expected shows; take such a key out of `auth.break_glass.security_keys` and register a new one. A repair has to store the
counter per key in PostgreSQL, on every replica's sign-in, and decide what a counter that does not grow does (refuse or alert) without
refusing a passkey whose counter stays 0.

### H-2680 · A key registered at another host than the relying party ID is found only at its first sign-in

Stage: the public registration page `/ui/login/security-key` ([security-key-register.ts](../../web/src/app/features/login/security-key-register.ts)),
which registers a key for the host it is opened at (Q-UI-1750 of [api-and-ui.md](../spec/api-and-ui.md)), and the entry it writes into
`auth.break_glass.security_keys`. Subject: the local administrator who opens the page at an address whose host is neither the host of
`server.base_url` nor below it (an additional base URL on another domain, H-2587). Live wherever such an address reaches the UI; dormant
with one base URL.

The page has no public answer that names the relying party ID, so it cannot refuse the wrong host; it names the host it registers for,
and its help says to open it at the address of `server.base_url`. A key registered elsewhere is declared, rolled out and then refused at
the sign-in with the browser's `NotAllowedError` ("no declared key answered"), and the password alone no longer signs in while it is the
only key. What makes it real: a first key registered at the wrong address, with no second key and no IdP administrator, in an emergency.
Settings › Authentication warns a signed-in administrator who opens it at such a host; the recovery is a new key registered at the right
host, or the commands of R-AUTH-015. A repair would name the relying party ID in a public answer, which tells every visitor of an
additional address the internal host.

### H-2881 · At a private issuer whoever the provider gives the name claims the pending account

Stage: `pendingClaimable` in [pending.go](../../internal/auth/principal/pending.go). Subject: a user an administrator or SCIM
(`link_by: username`) created ahead with a pending link of a provider whose `public_issuer` is false, with the role bindings, groups and
project memberships it was given before its first sign-in. Who can use it: whoever the provider issues a token with the matching
username claim first, whatever its subject and address; the login then writes its own address as every login does. Live where users are
pre-provisioned at a private issuer; dormant where every pre-provisioned user has a subject or the provider assigns names itself. What
makes it real: a provider marked private whose users choose or change their names (Q-AUTH-669 says to mark it public), a recycled name at
the provider, or a provider administrator who renames an account. Q-AUTH-667 keeps the name here on purpose: Entra ID and other private
providers send no `email_verified`, so a verified-address rule would stop their pending links. An administrator who knows the subject
closes it for one user by giving it at the creation or by a patch of the pending user (Q-AUTH-671).

Whoever holds `identities:write` decides in the same way who the first login of such a user is, also of one who is already an Owner of a
project: the guard of Q-AUTHZ-550 begins with the first linked identity
([permissions.md](permissions.md)). Live wherever a security administrator or a token with `identities:write` alone exists and people get
their rights before their first sign-in. `user.updated` names the identity that was added. What closes it for one user: the subject given
at the creation.

### H-5050 · A decision about one artifact or finding asks for no recent sign-in

Stage: the shared authorization step, which asks only where the operation declares it
([Q-API-1402](../spec/api-and-ui.md#q-api-1402--a-decision-about-one-artifact-asks-for-no-recent-sign-in)). Subject: a finding's triage
status, which can lift a download block, and a release past the malware or the signature gate. Who can use it: whoever has an open session
of a holder of `vulnerabilities:triage`. Live wherever a gate or a vulnerability block is on. What makes it real: an unattended screen, and
an artifact the gates refuse and someone wants delivered. Each decision names its reason, is audited and can be taken back; the gate's own
switch asks.
