# Login and sessions

Status: implemented in M1 (WP1.1) for the browser login through OpenID Connect, the server-side UI session, CSRF, logout and
the break-glass account, in [internal/auth/oidc](../../internal/auth/oidc) (the flow), [internal/api/login](../../internal/api/login)
(the routes under `/auth/`: cookies, redirects, the error page, the origin check) and [internal/auth/session](../../internal/auth/session).
The authentication stage that reads the session cookie on every request belongs to the identity area and calls
[`session.Validator`](../../internal/auth/session/session.go); the provisioner that creates users and synchronizes groups is the
identity area's too ([`principal.Provisioner`](../../internal/auth/principal/principal.go)). Requirements: R-AUTH-003 to R-AUTH-015,
R-AUTH-041 to R-AUTH-043 in [identity-and-authentication.md](../spec/identity-and-authentication.md).

This page says whom the login trusts with what, where each login secret lives, which checks a request passes, and how an end, a
lock or a rotation reaches every replica.

## Parties and what each is trusted with

```text
  browser ──(1) /auth/oidc/{p}/start──► Quader api replica ──flow row──► PostgreSQL
     │                                        │                            ▲
     │◄──302 to the IdP (state, nonce, PKCE)──┘                            │
     ├──(2) sign-in at the IdP──► IdP                                      │
     │◄──302 code, state, iss────┘                                         │
     └──(3) /auth/oidc/{p}/callback──► any api replica ──DELETE flow──────►│
                                          │──token, JWKS, userinfo──► IdP (outbound client, 10 s each)
                                          │──provisioner (identity) + session row──────────────────────►│
     ◄──__Host-qdr_session, __Host-qdr_csrf──┘
  Valkey: change messages only; never read for a session, a flow or a lock
```

| Party | Trusted with | Not trusted with |
|---|---|---|
| The IdP | the identity (`iss`, `sub`), the mapped claims, through group rules possibly administrator rights | the redirect target (Quader derives every URL from `server.base_url`), the algorithm (`allowed_signing_algs`, never `none` or `HS*`) |
| The browser | holding the three `__Host-` cookies | the `Host` header, `return_to` (only `/ui/…` paths), the origin of an unsafe request (checked) |
| PostgreSQL | every login state: flows, sessions, lockout, rotation hold, the order of the break-glass passwords | — |
| Valkey | nothing of the login: it carries the change messages of the area `auth` as early evictions | sessions, flows, locks; a lost or forged message neither hides nor delays an end |
| A sibling subdomain | nothing | planting or shadowing a cookie: the `__Host-` prefix refuses `Domain` and a path other than `/` (Q-AUTH-2) |

## Where the login secrets live

| Secret | Where it lives | Where it never is |
|---|---|---|
| Session secret (`__Host-qdr_session`, 32 random bytes) | the browser; PostgreSQL holds its SHA-256 (`ui_session.secret_sha256`) | logs, events, Valkey, the change log (a change names the hash of an ended secret, [changes.go](../../internal/auth/session/changes.go)) |
| CSRF token (`__Host-qdr_csrf`, readable by the UI) | the browser; its SHA-256 in `ui_session.csrf_sha256` | as above |
| Browser binding (`__Host-qdr_oidc_binding`, 10 min) | the browser; its SHA-256 in `oidc_login_flow` | as above |
| `state` and `nonce` | the authorization request and the ID token; their SHA-256 in `oidc_login_flow` | the request log: the query of the callback (code, `state`, `session_state`) is redacted whole, as is `id_token_hint` (Q-OPS-91, [redact.go](../../internal/observability/redact.go)) |
| PKCE `code_verifier` | `oidc_login_flow.code_verifier` in clear for at most 10 minutes; the row is deleted by the callback that uses it (`DELETE … RETURNING`) or by `session-cleanup` | backups: the table is `transient` |
| The provider's ID token | `ui_session.id_token`, the `id_token_hint` of RP-initiated logout (R-AUTH-013) | every API answer; backups (`transient`) |
| The provider's access and refresh token | the callback's memory until userinfo has answered | anywhere afterwards (INV-8) |
| OIDC client secret | a mounted file, read again when its modification time or size changes ([provider.go](../../internal/auth/oidc/provider.go), `secretSource`), or one environment variable | PostgreSQL, the configuration file |
| Break-glass password | a mounted file on `api` replicas; the replica keeps the Argon2id salt and key and the SHA-256 of the file, never the plaintext ([argon.go](../../internal/auth/oidc/argon.go)); PostgreSQL keeps the file's HMAC-SHA-256 under a random key the key ring seals (`break_glass_password`, Q-AUTH-610), which without the ring gives no offline guess | the password or an unkeyed hash of it in PostgreSQL, `packages` and `worker` pods, logs and events (an event records whether the presented username was the account's, never the value, so a password typed into the username field stays out; `TestR_AUTH_014_TheBreakGlassEventDoesNotKeepThePresentedUsername`) |

## Checks a login passes

- **Start** ([flow.go](../../internal/auth/oidc/flow.go), `StartFlow`; the route is `HandleStart` in [login.go](../../internal/api/login/login.go)): a known provider whose discovery succeeded; the
  pending-flow count under `max_pending_flows`; for `purpose=reauth` a live session; `state`, `nonce` and verifier from
  `crypto/rand`; `return_to` reduced to a `/ui/` path ([service.go](../../internal/auth/oidc/service.go), `SafeReturnTo`).
- **Rate limits** ([service.go](../../internal/auth/oidc/service.go), `allow` and `pendingFull`): `GET /auth/oidc/{providerId}/start`
  and `POST /auth/local/login` take one count of the limiter `auth.flow_starts` per client address
  (`auth.rate_limit.starts_per_address` per minute) and answer 429 with `Retry-After` above it. The limiter is the cluster
  limiter set's, counted in Valkey and falling back to per-replica shares while Valkey is away
  (`wireLimits`, [wire_api.go](../../internal/app/wire_api.go)); a refused request still counts, so an address that keeps
  sending stays refused. `GET /auth/oidc/{providerId}/callback` takes one count of `auth.flow_callbacks`, the same rate in a
  bucket of its own, before its flow row is deleted: made-up `state` values cost an address at most that many `DELETE`s a minute, and an admitted start
  is never refused at its callback by its own count. `auth.rate_limit.max_pending_flows` unexpired flow rows answer 503 `too_many_pending_logins`; the count
  is read from PostgreSQL at most every 5 s per replica.
- **Callback**, in the order of R-AUTH-006: the flow row is deleted and returned in one statement that commits before any
  outbound call, so a callback is single-use on every replica and holds no transaction while the IdP answers; the flow's
  provider is the path's (mix-up defense); the binding cookie's SHA-256 is the flow's (login CSRF); `iss` per RFC 9207; then the
  code exchange with the verifier.
- **ID token** ([internal/auth/jws](../../internal/auth/jws), shared with the CI exchange since Q-CI-19;
  [jws.go](../../internal/auth/oidc/jws.go), [idtoken.go](../../internal/auth/oidc/idtoken.go)): compact JWS only, each part strict
  base64url, a header that is a UTF-8 JSON object with unique member names and a `kid` of at most 256 characters;
  `RS*`, `PS*`, `ES256`, `ES384` within `allowed_signing_algs`; the key by `kid` from the provider's JWK Set, of the algorithm's
  type and curve, RSA at least 2048 bits, `use` absent or `sig`, `key_ops` absent or holding `verify`, its own `alg` absent or
  the token's; a JWK that carries private key material is never used; `crit` refused; no key or URL from the token header; then `iss`, `aud` and `azp`, `exp`/`nbf` with
  `clock_skew`, `iat` within `max_id_token_age`, the nonce compared by hash in constant time, `sub` present (Q-AUTH-31).
- **Claims and gates** ([claims.go](../../internal/auth/oidc/claims.go)): the username in NFC, lower case, with the prefix,
  against the pattern and the reserved names (the break-glass username among them); `require_verified_email`;
  `login_requires_groups`; the group rules, whose results outside the group-name rule are dropped. All of this runs before the
  provisioner sees the login, so a gated identity creates no user (Q-AUTH-36). Without `require_verified_email` an account may
  claim any address: no decision reads it, and the administrators' user list and user page mark an address the provider did not
  verify **Not verified**, so a lookup by address cannot pass such an account off as the owner (R-UI-024). An address an
  administrator changes loses the flag.
- **The user of the login** (`resolveUser` in [provisioner.go](../../internal/auth/principal/provisioner.go)): the user linked to
  (`iss`, `sub`); else a pending link of the provider, which an administrator created before the user's first sign-in, by the user's
  name alone ([H-2516](#h-2516--a-pending-account-is-claimed-by-its-username-alone)); else `username_taken` for a name that is
  taken, a new user under `jit`, and no user without it.
- **Re-authentication**: the ID token's (`iss`, `sub`) must be linked to the session's user before anything is provisioned, and
  the provisioner's principal must be that user again (R-AUTH-011).

## Sessions and their end

- **Creation** ([store.go](../../internal/auth/session/store.go), `Create`): one transaction that locks the principal row, ends
  the session the browser presented (fixation) or the one a re-authentication replaces, ends the oldest over `max_per_user`, and
  inserts the new row. Concurrent logins of one user on several replicas cannot exceed the limit.
- **Validation** (`Validate`): a malformed cookie is refused without a query. The replica answers from its `auth_sessions` cache
  only while its last change-log poll started less than `auth.revocation_bound` ago; otherwise it reads PostgreSQL, sharing one
  query per credential, and a database that does not answer gives 503, never an acceptance (Q-AUTH-10). The idle and absolute
  deadlines are decided from the row: a replica whose own view has passed a deadline reads the row again and ends the session
  only if the row says so (Q-AUTH-13).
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
  `401 session_expired`, never as a request without a credential. Only `GET`/`HEAD /api/v1/auth/whoami`, which the UI asks at
  load, also clears both cookies with the sign-out's lines and `Cache-Control: no-store`, for every cookie the validator refuses
  alike (malformed, unknown, ended, of a disabled user), so the answer tells nothing about which sessions exist. A live session's
  cookie is never cleared, a 503 clears nothing, and an endpoint or a replica that does not read the cookie does not clear it.
  The UI then shows the sign-in screen with the notice that the session has ended (R-UI-004). What clearing on one route still
  leaves open is H-1004.
- **Withdrawals and successors** ([end.go](../../internal/auth/session/end.go), [standing.go](../../internal/auth/session/standing.go),
  Q-AUTHZ-262): a sign-out, the end of one or of the other own sessions, an administrator's end, a disable, the end of every session
  and a change or rotation of the break-glass password mark every session they reach `withdrawn_at`, ended ones included, in a
  second statement of their transaction that reads anew, under the principal's row lock for one principal's sessions; a
  re-authentication and a sign-in of the same principal in the same browser name their successor on the session they replace, and a
  planted session of another principal that a sign-in ends is withdrawn. No request reads either: the delete job of R-STOR-018 does,
  so that a session that ended quietly (by a deadline, the session limit or a re-authentication) and then was withdrawn stops the job
  it queued. The end of the other own sessions keeps only the current session and withdraws the sessions it replaced too, so a stolen
  copy of the browser's earlier session loses its delete jobs (the user's own jobs queued before the sign-in stop with it). The end of
  every break-glass session takes the break-glass principal's row lock first. `auth.session.ended` names the sessions a withdrawal
  ended and, apart (`withdrawn_ids`), those it withdrew after they had ended.

## CSRF

[csrf.go](../../internal/auth/session/csrf.go): an unsafe request authenticated by the cookie needs the `X-CSRF-Token` header
whose SHA-256 is the session's (constant-time compare) and an `Origin` equal to the base URL's origin, or no `Origin` and
`Sec-Fetch-Site: same-origin`; `null` and both headers absent are refused. The local login applies the origin rule alone.
`POST /auth/logout` passes both; `GET /auth/logout` is not routed and answers 405. The error page and the redirects send
`Cache-Control: no-store`; the error page also `frame-ancestors 'none'`. The local login's origin check is made at the edge
([login.go](../../internal/api/login/login.go), `HandleLocalLogin`), before anything else; the flow-start limit and the usable-account check
(`AdmitLocalLogin`, Q-AUTH-176) come before the body is read, so a request over the limit or to a disabled login never reaches the JSON
decoder. The tests `TestR_AUTH_014_LocalLoginEdge` pin the order.

## The break-glass account

[breakglass.go](../../internal/auth/oidc/breakglass.go):

- Every attempt reads the `auth_lockout` row; a lock answers 429 even for the right password, a rotation hold 503. An attempt is
  counted in one `INSERT … ON CONFLICT DO UPDATE` **before** its password is verified (`reserveAttempt`), so attempts on several
  replicas at the same moment are all counted and at most `lockout.threshold` are verified before a lock stands; the next one answers
  429 unverified. The failure that brings the count to the threshold sets the lock (`LockOnLockoutFailure`, one winner, one event),
  a success resets the count after the row was read once more, an attempt that was never verified is taken back, and a Valkey flush
  cannot reset the count (Q-AUTH-171).
- A session is created under the principal row lock only for an `active` principal (`session.ErrPrincipalNotActive`): a login that
  waited for a disable creates none, so no session comes back to life when the user is enabled again (Q-AUTH-172,
  `TestR_AUTH_016_ASessionIsNotCreatedForADisabledUser`).
- One Argon2id verification per attempt, for unknown usernames too, at least `m=65536,t=3,p=4`, in one of
  `max_concurrent_verifications` slots of the replica; no slot within 1 s gives 503 `server_busy`.
- A replica records its file at start and on every change ([breakglass_ledger.go](../../internal/auth/oidc/breakglass_ledger.go)). The
  record of a password no replica had recorded ends every break-glass session and opens the rotation hold in one transaction, before
  the replica switches to the file, so a pod of a rollout that starts with the new Secret ends them as a running replica does. A replica
  whose file holds an older password than the newest recorded answers 503 `break_glass_rotating`, and a session carries its password's
  generation, checked under the principal row lock at the sign-in and refused on every replica once it is not the newest (Q-AUTH-14,
  Q-AUTH-610, `TestR_AUTH_014_ARotationNoRunningReplicaNotices`). A rotated file that holds no usable password refuses every local
  login instead of keeping the old one.
- A replica with the account disabled ends the remaining break-glass sessions at start and every break-glass session presented
  to it.
- Every login decision is recorded: `auth.login.succeeded` and `auth.login.failed`, `auth.breakglass.login` and
  `auth.breakglass.locked`, `auth.logout` and `auth.session.ended` go to the audit recorder of the replica
  ([events_login.go](../../internal/audit/events_login.go)). No event of the break-glass account is recorded as a success: a
  sign-in with it, a lock and an unlock have the outcome `warning`, which the audit log marks and its outcome filter finds, and a
  refused sign-in `failure` ([R-AUTH-041](../spec/identity-and-authentication.md#r-auth-041--authentication-audit-events)); the `quader admin` commands write their events (actor `admin-cli`,
  pod and OS user) through an audit writer of their own, in the transaction of the change.
- The single factor and the IdP's authentication strength are gaps of the spec, linked at the end of this page.

## Sessions and the break-glass lock through the API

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

- [H-16](../spec/identity-and-authentication.md#h-16--idp-side-deactivation-without-scim): a deactivation at the identity provider does not reach Quader without SCIM; open sessions run until their timeout.
- [H-17](../spec/identity-and-authentication.md#h-17--break-glass-account-is-single-factor): the break-glass account is single-factor.
- [H-18](../spec/identity-and-authentication.md#h-18--authentication-strength-at-the-idp-is-not-checked): the authentication strength at the IdP is not checked.

### H-91 · Provisioning and the session commit in two transactions

Stage: the callback, after the ID token is valid (R-AUTH-006 step 10, [flow.go](../../internal/auth/oidc/flow.go), `callback`).
Subject: the user's claims and `oidc:<provider>` memberships. Live in this build.

The provisioner applies the claims and the group memberships in its own transaction; the session is created in a second one
(Q-AUTH-32). A replica that dies, or a session insert that fails, between the two commits leaves the memberships of that login in
force without a session. The memberships are those the IdP vouched for at that moment, so the effect equals a login the user
abandoned after the callback; no user is half-created. What makes it real: an administrator who relies on "group changes reach
Quader only with a completed login" (R-AUTH-008) to time a membership change.

### H-93 · An enabled break-glass account without a password file starts silently

Stage: the start of an `api` replica ([breakglass.go](../../internal/auth/oidc/breakglass.go), `newBreakGlass`). Subject: the
recovery path. Live whenever `auth.break_glass.enabled` is true (the default) and `password_file` is empty.

R-AUTH-014 asks the replica to refuse to start without a readable password file; it starts instead, logs a warning, and refuses
every local login with 403 `local_login_disabled` (Q-AUTH-33). A configured file that cannot be read, a weak plaintext and a
weak hash still stop the replica. What makes it real: an operator who believes the break-glass account works because the
default says enabled and finds out during the outage that needs it. The replica still starts; what changed is that the settings
status names the cause for an administrator who looks (`status.breakGlass.passwordStatus` is `not_configured`, or `unusable` after a
rotated file that holds no usable password, Q-AUTH-179), and the member carries no part of the password.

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

### H-210 · Anyone who reaches the local login can keep the break-glass account locked

Stage: `POST /auth/local/login` ([login.go](../../internal/api/login/login.go), [breakglass.go](../../internal/auth/oidc/breakglass.go)). Subject: the recovery path. Live
whenever the break-glass account is enabled. The lockout counts every failure, from any address and with any username, because it
guards the one password in the system (R-AUTH-038; `login` in [breakglass.go](../../internal/auth/oidc/breakglass.go) counts the attempt
before it compares name and password), so the attacker needs no account name; five failed attempts lock the account for `lockout.duration`, and during the lock the right
password gets `429` as well. Someone who sends five guesses every 15 minutes keeps the account locked for as long as they like;
five requests per lock stay far below the `starts_per_address` budget of one address. Locks expire on their own, and an administrator or
`quader admin break-glass unlock` clears one, but an operator who needs the break-glass account because no administrator can sign
in has only the command. Exempting `auth.rate_limit.exempt_cidrs` from the lock would let guesses from those networks through
unbounded, so the lock stays as specified. What makes it real: a local login reachable from networks other than the operators'.
Keep the break-glass account disabled outside recovery, or restrict `/auth/local/` at the edge.

### H-211 · Many distinct addresses can still fill the pending-flow cap

Stage: `/auth/oidc/*/start` ([flow.go](../../internal/auth/oidc/flow.go), `pendingFull`); the command-line logins that would share the cap
(R-AUTH-034, R-AUTH-036, P1) are not built. Subject:
browser sign-in for everyone. Live in the MVP. `auth.flow_starts` counts per address and an IPv6 address per `/64`
(Q-AUTH-90), and the cap of `max_pending_flows` (100,000 by default) is one number for the cluster. With the defaults one
address or network creates at most 300 pending flows in their 10-minute life, so about 340 addresses or `/64` networks fill the
cap, and every replica answers `503 too_many_pending_logins` until the flows expire. Sessions that exist keep working, and the
break-glass login does not count. What makes it real: an attacker with a few hundred addresses, such as a botnet or a cloud
account that hands out many `/64` networks. A per-address share of the cap (Q-AUTH-90, option c) would bound it further.

### H-1004 · A `whoami` in flight with an ended session's cookie clears the sign-in of another tab

Stage: the `401 session_expired` of `GET /api/v1/auth/whoami` (`endedSessionAnswer` in [stage.go](../../internal/auth/stage.go),
Q-AUTH-410). Subject: the session cookie of a browser with several tabs of Quader. Live in this build.

The answer clears `__Host-qdr_session` and `__Host-qdr_csrf` with `Max-Age=0`, and a `Set-Cookie` cannot say "only if the cookie
still holds the value I was sent". If tab A loads a page while its browser still holds an ended session's cookie, and tab B
completes a sign-in whose answer sets the new cookie before A's `whoami` answer arrives, that answer clears B's new cookie: B's
next request answers `session_expired`, and its user signs in once more. The window is the round trip of one request, sent only
when a page of the UI loads (`authGuard`); every other route leaves the cookies alone, which is why Q-AUTH-177 rejected clearing on
every `session_expired`. The outcome is one more sign-in, never a session of another user and never access. What makes it real: a
browser that kept an ended session's cookie in which the user opens Quader in two tabs at once and signs in in one of them while
the other is still loading.

### H-2516 · A pending account is claimed by its username alone

Stage: `resolveUser` in [provisioner.go](../../internal/auth/principal/provisioner.go) and the statement `IdentityClaimPendingLink` of
[identity.sql](../../internal/meta/postgres/queries/identity.sql), which matches the provider and the user's name and nothing else.
Subject: a user an administrator created ahead with an identity of a provider and no subject, with the role bindings, groups and project
memberships it was given before its first sign-in. Who can use it: whoever signs in first at that provider with the matching username
claim (`preferred_username` by default), whatever its subject and e-mail address; the login then replaces the stored address with its own.
Not live in a default installation (no provider is configured); live where an administrator pre-provisions users at a provider whose users
choose or change their usernames, or at a public issuer with `jit: false`, which the start-up check admits without `login_requires_groups`
([login.go](../../internal/config/login.go) refuses only `jit: true` without it). Low where only the provider's administrators assign
usernames. A repair has to decide what a pending link is bound to besides the name (the subject when the administrator knows it, a verified
address the administrator entered), and whether a public issuer may run with pending links as its only gate.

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
