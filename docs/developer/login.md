# Login and sessions

The browser login through OpenID Connect, the server-side UI session, CSRF, logout and the local administrator (work package
WP1.1). Requirements: R-AUTH-003 to R-AUTH-015 and R-AUTH-041 to R-AUTH-043 in
[identity-and-authentication.md](../spec/identity-and-authentication.md); decisions Q-AUTH-30 to Q-AUTH-40 on the same page (the API operations: Q-AUTH-41 to Q-AUTH-48).
The security view is [security/login-and-sessions.md](../security/login-and-sessions.md).

What to have in mind first:

- **No step needs the replica before it.** A login is three requests (start, IdP, callback) that may reach three replicas; the
  flow lives sealed in a cookie of the browser that any replica opens with the key ring (Q-AUTH-611), the session in `ui_session`, the lockout in `auth_lockout`, the order of the local administrator
  passwords in `break_glass_password`, a security-key challenge sealed in a cookie too and, once answered, claimed in
  `break_glass_challenge_used` (R-AUTH-048). A replica keeps nothing a
  later request needs, apart from caches and the provider documents it fetched itself (R-AUTH-042). Nothing of the login is ever
  read from or written to Valkey.
- **Three packages.** [internal/auth/session](../../internal/auth/session) creates, validates and ends sessions and implements
  `session.Validator`, which the identity area's authentication stage calls for every request with the cookie.
  [internal/auth/oidc](../../internal/auth/oidc) holds the providers, the flow of the browser login and the local administrator.
  Both are domain packages: they import no driver (every query parameter is a plain Go type, [login.sql](../../internal/meta/postgres/queries/login.sql))
  and no edge package, and `oidc.Service` takes plain inputs and returns plain outputs and errors (Q-AUTH-175).
  [internal/api/login](../../internal/api/login) is the edge: the seven routes under `/auth/` (the connects of R-AUTH-047 among them) parse the request, check the origin,
  call the domain, and write cookies, redirects, problems and the error page. It may not import `internal/api/v1` (architecture test).
- **Ages, not clocks.** The session read returns ages against the database's `now()` (seconds since `last_seen_at`, seconds left
  to `absolute_expires_at`), and the replica turns them into deadlines on its own monotonic clock. No replica compares its wall
  clock with the database's or with another replica's.

## Files

| File | Responsibility |
|---|---|
| [session/session.go](../../internal/auth/session/session.go) | The contract: `Info`, `Validator`, `ErrInvalid`, `ErrCSRF`, the auth methods |
| [session/store.go](../../internal/auth/session/store.go) | `Store`: `Create` (principal row lock and its `status` check, `ErrOtherMethod` for a method that is not the principal's, which `entryFrom` refuses at every read too (Q-AUTH-697), fixation, re-authentication, `max_per_user`), `Check` with the `Request` it is for (a background request writes nothing, Q-AUTH-20121; the address's failed-credential throttle and the markers, `admitted`, Q-AUTH-20122), `Validate` (`Check` of a person's request without a throttle), the lookup (cache and freshness gate, shared lookups that fill under `context.WithoutCancel` with a 10 s timeout so one request's cancellation is not handed to the requests that joined, and hand each request a copy of the entry with its `entryRow` whole (Q-AUTH-700), deadlines from the row, the conditional touch) |
| [session/end.go](../../internal/auth/session/end.go) | `Logout`, `EndForPrincipal` (on a caller's transaction), `EndPrincipalSessions`, `EndBreakGlass(Tx)`, `EndAll`, `EndRemovedProviders` (on the migration's transaction, R-AUTH-009), `List`, the `auth.session.ended` event |
| [session/csrf.go](../../internal/auth/session/csrf.go) | `CheckCSRF`, `SameOrigin`, `NormalizeOrigin`, the `auth.csrf_failed` bound per session and minute |
| [session/cookie.go](../../internal/auth/session/cookie.go), [ids.go](../../internal/auth/session/ids.go) | The three `__Host-` cookies and their attributes; `NewSecret`, `WellFormed`, `Hash`; `NewID` (UUIDv7) |
| [oidc/flowcookie.go](../../internal/auth/oidc/flowcookie.go) | The flow cookie (R-AUTH-005, Q-AUTH-611): `FlowCookieName` (after the state), the path of the provider's callback, `seal` and `open` under the key derived for `quader oidc flow v1` with the state's SHA-256 as additional data, the binary content, `MaxReturnTo` |
| [session/changes.go](../../internal/auth/session/changes.go) | The cache `auth_sessions` and its `OnChange`; the payloads this package writes into the change area `auth` |
| [session/cleanup.go](../../internal/auth/session/cleanup.go) | The maintenance task `session-cleanup` (R-AUTH-043), registered in `jobs.Default` |
| [session/standing.go](../../internal/auth/session/standing.go) | `Standing`: whether a session still stands for a job it queued (Q-AUTHZ-261, Q-AUTHZ-262), from its chain of successors read in one statement (`SessionStandingChain`, up to `MaxSuccessors` links) and decided by `standingOf`: a `withdrawn_at` mark, a link of another principal, a withdrawing end and an unknown reason are `ErrWithdrawn`; a session with a successor stands as its successor does; ended by its deadlines or the session limit it stands; a missing row, also of a successor, is `ErrPurged` |
| [session/end.go](../../internal/auth/session/end.go), [store.go](../../internal/auth/session/store.go) (withdrawals) | Every withdrawal ends the live sessions in its scope with `withdrawn_at` and then marks the ended ones in a second statement of the same transaction (`WithdrawEnded…`, which reads anew under READ COMMITTED); `EndForPrincipal`, `EndOne` and `EndExcept` take `LockPrincipal` first, `EndBreakGlassTx` `LockBreakGlassPrincipal`; `EndExcept` keeps only the kept session and withdraws the sessions it replaced; `EndAll` and the post-restore step run `WithdrawEndedSessions` in batches; the event `auth.session.ended` names the ended sessions (`session_ids`) and the withdrawn ones apart (`withdrawn_ids`, `endedEvent`); `EndSessionsByID` takes `withdrawn` (a sign-out sets it, an eviction does not); `endOwnSession` ends the replaced session with `EndSessionReplaced`, and the fixation rule's `EndSessionBySecret` names the new session as the successor and withdraws a session of another principal |
| [session/errors.go](../../internal/auth/session/errors.go), [metrics.go](../../internal/auth/session/metrics.go) | `Problem` (401 `session_expired`, 403 `csrf_failed`), `ReauthenticationRequired`; the session metrics |
| [oidc/service.go](../../internal/auth/oidc/service.go) | `Service` (a component: `Start` runs the discovery loops and the password watcher), `CheckBaseURL`, `LoginOptions`, `SafeReturnTo`, `LoggedOutPath`, `allow` and `allowCallback` (the flow-start and callback limits) |
| [oidc/provider.go](../../internal/auth/oidc/provider.go) | `Provider`: discovery and its checks, refresh with backoff, the JWK Set and the throttled refetch for an unknown `kid`, the client secret file |
| [oidc/flow.go](../../internal/auth/oidc/flow.go) | `StartFlow`, `Callback` with the steps of R-AUTH-006 and `*LoginFailure` for a login that ended without a session, the code exchange, userinfo, the re-authentication check, the login events |
| [oidc/jws.go](../../internal/auth/oidc/jws.go), [idtoken.go](../../internal/auth/oidc/idtoken.go) | The login's view of the shared JWS verifier ([internal/auth/jws](../../internal/auth/jws), Q-AUTH-31, Q-CI-19: `parseJWS`, `algorithm`, `verify`, `parseJWKS`, `selectKey` delegate to it) and the ID-token claim checks; the reason codes |
| [oidc/claims.go](../../internal/auth/oidc/claims.go) | Claim paths, the username rule, the group claim and its missing reasons, the group rules, the gates |
| [oidc/logout.go](../../internal/auth/oidc/logout.go) | `Logout` (the redirect and `auth.logout`) and the RP-initiated logout URL |
| [oidc/breakglass.go](../../internal/auth/oidc/breakglass.go), [argon.go](../../internal/auth/oidc/argon.go), [breakglass_ledger.go](../../internal/auth/oidc/breakglass_ledger.go) | The local administrator user row, `AdmitLocalLogin` and `LocalLogin`, the lockout, the verification slots, the password status of the settings (`superseded` on a replica with a replaced password); Argon2id and the PHC string; the ledger of keyed password fingerprints, whose newest generation a replica's file must hold (Q-AUTH-610). Its three events are never recorded as a success: a sign-in, a lock and an unlock have the outcome `warning`, a refused sign-in `failure` (R-AUTH-041, Q-AUTH-423). With security keys declared: `loadKeys` (the verifier, the sealer, and the end of the sessions of keys no longer declared at start), `LocalChallenge`, `checkKey`, `refuseKey` and `advanceCounter` (the signature counter, Q-AUTH-20124) (R-AUTH-048) |
| [oidc/securitykey.go](../../internal/auth/oidc/securitykey.go) | The second factor of the local administrator (R-AUTH-048, Q-AUTH-618): `RPID` (the host of `server.base_url`), `keyVerifier.verify` (the declared credential, `webauthn.get`, the challenge, the origin and `crossOrigin`, the `rpIdHash`, the UP flag, the ES256, EdDSA or RS256 signature over the authenticator data and the client data's SHA-256; no CBOR, no attestation; it returns the key's name, credential ID and signature counter), the challenge cookie `__Secure-qdr_local_challenge` sealed with AES-256-GCM under the key derived for `quader break-glass challenge v1`, and the names of the checks the audit event reports |
| [oidc/securitykeytest](../../internal/auth/oidc/securitykeytest) | A software authenticator for tests only: a key pair of an admitted algorithm, its entry of `auth.break_glass.security_keys`, and assertions as a browser builds them, with switches that break one check at a time |
| [api/login/login.go](../../internal/api/login/login.go) | `Handler` and `New`, the route patterns, `Register`, the handlers (`HandleLocalChallenge` and the challenge cookie of `HandleLocalLogin`, R-AUTH-048, among them): provider ID, `state`, `code`, `error`, the cookies and the form of the local login in; cookies, redirects and problems out; the origin check of the local login (R-AUTH-012); `Options` for the client address, the event source and the origin (defaults from the endpoint's chain) |
| [api/login/page.go](../../internal/api/login/page.go) | The error page of a failed login and the status of each failure (400, 500, 502, 503) |
| [config/login.go](../../internal/config/login.go) | The keys `auth.oidc`, `auth.login_page`, `auth.sessions`, `auth.break_glass`, their defaults and rules |
| [audit/events_login.go](../../internal/audit/events_login.go) | The `auth.*` event types |
| [app/wire_login.go](../../internal/app/wire_login.go) | The wiring at step 8 in two steps (`wireSessions` before the identity area, `wireLogin` after it) and `registerLogin`, which builds the `login.Handler` and puts its routes on an endpoint's router in `startClient` (login markers of [app.go](../../internal/app/app.go)) |
| [app/removed_providers.go](../../internal/app/removed_providers.go) | The `worker`'s one repeat of `endRemovedLoginProviders` after its start, once no live replica lists a provider this one does not (R-AUTH-009, Q-AUTH-20123) |
| [cmd/quader/admin_login.go](../../cmd/quader/admin_login.go) | `quader admin break-glass status\|unlock\|end-sessions`, `quader admin sessions end`; the command environment (database, change log, audit writer, session store) |
| [cmd/quader/admin_identity.go](../../cmd/quader/admin_identity.go) | `quader admin service-account create`, `token create\|revoke`, `user disable` (R-AUTH-015): the identity area's manager and token service over the command's own connection; `--admin` binds the role through `authz.Service.BindAdmin` |

## The flows, one fact each

| Flow | What happens | Where |
|---|---|---|
| Start | `state`, `nonce`, verifier from `crypto/rand`; the binding cookie reused when present; the flow sealed into its own cookie, nothing written; 302 | `login.Handler.HandleStart`, `Service.StartFlow` |
| Callback step 1 | the flow cookie the `state` names, opened and its expiry checked; the edge removes it once the login ends either way | `flowSealer.open`, `login.HandleCallback` |
| Steps 2 to 5 | provider of the flow, binding hash, `iss`, the IdP's `error` | `checkResponse` |
| Steps 6 to 8 | code exchange, ID token, userinfo; each call 10 s through the outbound client; a failed call leaves an `idpAnswer` (endpoint, status, error code or failure) for the event | `exchange`, `validateIDToken`, `userinfo`, [answer.go](../../internal/auth/oidc/answer.go) |
| Step 10 | mapping and gates, then `Provisioner.SignIn` (its transaction), then `Store.Create` (another, Q-AUTH-32) | `callback`; the edge sets the cookies and redirects, a `*LoginFailure` becomes the error page |
| Validation | cache while the poll is fresh, otherwise a shared query; deadlines from the row; touch every 60 s | `Store.Validate` |
| Logout | CSRF checks, the end and its change in one transaction, cookies cleared, `redirectTo` | `login.Handler.HandleLogout`, `Store.Logout`, `Service.Logout` |
| Local login | origin (edge), flow-start limit and usable account (`AdmitLocalLogin`, Q-AUTH-176), the body (edge), lockout row, reserve the attempt (`ReserveLockoutAttempt`), slot, Argon2id, then a lock on the threshold failure (`LockOnLockoutFailure`) or, after a second read of the lock, reset and session (Q-AUTH-171) | `login.Handler.HandleLocalLogin`, `Service.LocalLogin` |
| Local login with a security key | `POST /auth/local/challenge` passes the origin check and `AdmitLocalLogin`, writes no row, answers the challenge, `rpId`, `timeoutMs` and the credential IDs and sets the sealed cookie; the sign-in's edge removes the cookie whatever the outcome; after the disabled and rotation checks `checkKey` opens the cookie, verifies the assertion and claims the challenge's SHA-256 in `break_glass_challenge_used` (`ClaimBreakGlassChallenge`), then `advanceCounter` compares the key's signature counter with `break_glass_key_counter`, all before the attempt is reserved; the session stores the key's name in `ui_session.break_glass_key` | `login.Handler.HandleLocalChallenge`, `Service.LocalChallenge`, `BreakGlass.checkKey` |
| A key taken out | a replica refuses a local administrator session of a key it does not declare, and one opened with the password alone while it declares any, without ending it; at start it ends them (`EndBreakGlassOfUndeclaredKeys`, reason `revoked`, withdrawn) | `Store.keyUndeclared`, `BreakGlass.loadKeys` |
| Rotation | at start and when the watcher sees the file change, the replica records the file; a password no replica had recorded ends the local administrator sessions and opens the hold in that transaction, then the replica switches; a sign-in needs the newest generation, and its session stores it | `newBreakGlass`, `BreakGlass.CheckRotation`, `pgLedger.record`, `Store.Create` |

## Seams to the other areas

| Seam | Direction | What the other side provides or calls |
|---|---|---|
| `principal.Provisioner.SignIn(ctx, LoginClaims)` | login calls identity | `identityArea.provisioner` ([areas.go](../../internal/app/areas.go)) is the identity area's `PGProvisioner`, which `wireLogin` hands to the OIDC service. It creates or updates the user, links (`Issuer`, `Subject`), syncs `Groups` (already mapped Quader group names) as `GroupSync`, `ClaimState`, `KeepOnMissing` and `CreateGroups` say, and writes `user.*` events in its own transaction; a missing claim is recorded when the identity's state of the claim changes, not at every login (Q-AUTH-400), and so are the results of the group rules that are no group name, which the login hands over as `SkippedGroups` and no longer logs (`user.groups.result_skipped`, Q-AUTH-422). With `on_missing_claim: deny` the login refuses before it calls the provisioner and records `auth.login.failed` (`groups_claim_missing`) at every attempt. A refusal is `principal.ErrUsernameTaken`, `ErrNotProvisioned`, `ErrUserDisabled` or `ErrUsernameInvalid`; `refusalReason` in [oidc/flow.go](../../internal/auth/oidc/flow.go) maps it to the failure reason. The fields are those of Q-AUTH-21 ([principal.go](../../internal/auth/principal/principal.go)). |
| `session.Validator` | identity's stage calls login | `Validate(ctx, cookie)` then `CheckCSRF(r, info)`; map errors with `session.Problem`. `sessionsArea.store` holds the `*session.Store`; `wireSessions` builds it after `wireIdentity` and before `wireAuth` hands it to the stage. A role without the sessions area (`packages`, `worker`) has none, and `wireAuth` keeps the nil store a nil interface. |
| `Store.EndForPrincipal(ctx, tx, id, reason)` | the caller's transaction | Ends a user's sessions and, first, the command-line logins the user approved and nobody collected (`CLILoginWithdraw`, Q-AUTH-701); `EndPrincipalSessions` wraps it. A disable runs the same statements itself (`disableUserTx`, R-AUTH-016). |
| Change area `auth` | identity registers it | The payload is `principal.Change` (Q-AUTH-22): `{"t":"session","s":[{"i":<session id>,"h":<hex SHA-256 of the secret>}]}` per ended session, or without the list for more than eight. The session cache evicts the named hashes, ignores `token`, `membership`, `group` and `settings`, and flushes on every other payload, since it holds the principal's status. The identity caches ignore `session`. |
| `oidc.Limiter` | login takes it from the cluster limiter set | `auth.flow_starts` in the take form (R-AUTH-038, `starts_per_address` per minute), registered in `wireLimits` ([wire_api.go](../../internal/app/wire_api.go)) as `limitsArea.flowStarts` and adapted by `takeLimiter`; it guards the start route and the local login. `Options.CallbackLimiter` is `auth.flow_callbacks` (`limitsArea.flowCallbacks`, same rate), taken by `Callback` before the flow cookie is opened, so the callback never spends its start's count. `Service.allow` and `allowCallback` pass `auth.AddressBucket` of the client address, an IPv6 address as its `/64` (Q-AUTH-90). |
| `audit.Recorder` | audit provides | `auditArea.rec` of the composition root ([audit.md](audit.md#the-source-of-an-event); `quader admin` commands build an `audit.Writer` of their own on their connection). |
| `principal.Metrics` | identity provides | One instance per replica (`identityArea.metrics`, built by `wireIdentity`) owns `quader_auth_attempts_total`, `quader_auth_ratelimited_total` and `quader_auth_cache_bypassed_total`; the session store and the login count into it. |
| `auth.revocation_bound`, `auth.tokens.cache_ttl`, `auth.break_glass.username` | identity's keys | The session store reads the first two; the local administrator username is the reserved name of the provisioner and the manager. |

## Management API

The operations that belong to the login are in [sessions_api.go](../../internal/api/v1/sessions_api.go) and
[users_api.go](../../internal/api/v1/users_api.go) (`UnlockBreakGlass`); the document holds them between the `login` markers. The other
operations of [identity.md](identity.md#management-api) apply to the signed-in user too.

| operationId | Method and path | `x-quader-permission` |
|---|---|---|
| `getLoginOptions` | `GET /api/v1/auth/login-options` | public, the session cookie ignored (Q-AUTH-177); `oidc.Service.LoginOptions` plus `publicContent` from the grant index (`App.publicContent`) |
| `getWhoami` | `GET /api/v1/auth/whoami` | authenticated; the principal, its groups and the credential (a token's scope and expiry come from its row, a session shows `type: session` and as `expiresAt` its end without another request, `session.Info.ExpiresAt`, Q-AUTH-686). The one route whose `401 session_expired` also clears both cookies, with `forgetEnded=true` only, written by the stage (`endedSessionAnswer` in [stage.go](../../internal/auth/stage.go), Q-AUTH-410) and not by the handler, which never sees a refused cookie |
| `listOwnSessions` | `GET /api/v1/users/me/sessions` | authenticated (a user or the local administrator), `x-quader-owner-rights` (a session or an inheriting token); `current` is the session of the request |
| `endOwnSession` | `DELETE /api/v1/users/me/sessions/{id}` | authenticated, `x-quader-owner-rights`; `404` for a session of another user |
| `endOwnSessions` | `DELETE /api/v1/users/me/sessions?keepCurrent=` | authenticated, `x-quader-owner-rights` |
| `listUserSessions` | `GET /api/v1/users/{username}/sessions` | `identities:read` |
| `endUserSessions` | `DELETE /api/v1/users/{username}/sessions` | `identities:write` (`Store.EndPrincipalSessions`) |
| `unlockBreakGlass` | `POST /api/v1/users/{username}/unlock` | role `admin` (`oidc.Unlock`, shared with `quader admin break-glass unlock`) |
| `getPreferences`, `updatePreferences` | `GET`, `PATCH /api/v1/users/me/preferences` | authenticated (a user), the `PATCH` with `x-quader-owner-rights` (a session or an inheriting token); `ETag` is `user_preferences.revision`, a user without a row has revision 1 |

`session.Store` gained `EndOne` and `EndExcept` (queries `EndSessionOfPrincipal` and `EndSessionsOfPrincipalExcept` in
[login.sql](../../internal/meta/postgres/queries/login.sql)); each ends in one transaction with the change message of the area `auth`
and `auth.session.ended`. `v1.SessionService` and `v1.LoginService` are the narrow interfaces the handlers hold.

## Configuration

The keys and their defaults are the YAML blocks of R-AUTH-004, R-AUTH-007, R-AUTH-008, R-AUTH-010, R-AUTH-014 and R-AUTH-038,
with one change: `auth.oidc.providers` is a map keyed by the provider ID, and `order` sorts the login buttons (Q-AUTH-30).

```yaml
server:
  base_url: https://quader.example.com            # example; required with a provider (R-AUTH-003)
auth:
  oidc:
    providers:
      corp:                                      # example: the provider ID, part of the redirect URI
        order: 0                                 # default
        display_name: Corporate SSO              # example
        issuer: https://login.example.com/realms/acme   # example
        client_id: quader                         # example
        client_secret_file: /var/run/secrets/quader/oidc-corp/client-secret  # example; or client_secret_env
        client_auth_method: client_secret_basic  # default
  sessions:
    idle_timeout: 1h                             # default
  break_glass:
    enabled: true                                # example; default false, true needs password_file
    password_file: /var/run/secrets/quader/break-glass/password  # example
    security_keys:                               # default: [] (the password alone signs in)
      - name: safe-a                             # example; ^[a-z0-9]+(-[a-z0-9]+)*$, at most 64 characters, unique
        credential_id: Xk3vQ2bN8sWm1pLr7tYc0A    # example; base64url, at most 1023 bytes, unique
        public_key: MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…  # example; base64 of the SubjectPublicKeyInfo: P-256, Ed25519 or RSA of 2048 to 8192 bits
```

`server.base_url` is checked against the providers where the login is built (`oidc.CheckBaseURL`): the rule spans two sections,
so `quader admin config validate` does not report it. Declared security keys (at most 16) need `server.base_url` as well: its host is the
relying party ID, and the configuration check refuses keys without it (`validateAuthIdentity` in [auth_identity.go](../../internal/config/auth_identity.go)).

## Tests

| Tier | Where | What |
|---|---|---|
| Unit | `internal/auth/oidc`, `internal/auth/jws`, `internal/api/login`, `internal/auth/session`, `internal/config/login_test.go`, `internal/app/wire_login_test.go` | JWS and key confusion, the ID-token table, claim mapping and group rules, `return_to`, Argon2id and the plaintext rule, slots, the domain calls (`StartFlow`, `Callback`, `Logout`, `AdmitLocalLogin`); the edge without a database (unknown provider, the origin and admission order of the local login, the error page and its status); cookies, CSRF, change payloads; configuration rules; the route table |
| Integration | [test/integration/login](../../test/integration/login) | A fake OpenID Provider over TLS ([fakeidp_test.go](../../test/integration/login/fakeidp_test.go)) with switches for every failure of R-AUTH-006, and two or three in-process replicas (each mounts the real `login.Handler` over its `oidc.Service`, with the test's own client-address, source and origin functions) behind a dispatcher that sends every request to the next one, without Valkey; a fake provisioner writes the principal rows (the real one is covered by [test/integration/identity](../../test/integration/identity)); the local administrator and identity-command tests ([admin_test.go](../../test/integration/login/admin_test.go)) run `quader admin` as a binary; [securitykey_test.go](../../test/integration/login/securitykey_test.go) signs in with keys of [securitykeytest](../../internal/auth/oidc/securitykeytest) on two replicas, each challenge drawn on one and answered on the other |
| Integration, HTTP | [api_test.go](../../test/integration/login/api_test.go), [api_env_test.go](../../test/integration/login/api_env_test.go) | with `env.realAPI` the replicas mount the real management API (the production chain, the real stage with the session validator, the real decision point; [test/integration/idapi](../../test/integration/idapi)) instead of the two stand-in routes: the login journey over HTTP on alternating replicas with no Valkey (login options, sign in, `whoami`, a write with and without the CSRF header, the session list and its ends, recent authentication, logout, an ended session's cookie that only `whoami` clears) and the local administrator unlock through the API; every answer is validated against the document |
| Integration, E1.5 | [e1_5_test.go](../../test/integration/login/e1_5_test.go) | every event type that exit criterion E1.5 names through the real routes on the `realAPI` harness with the fake provider and a real audit writer behind the spy (`spy.next`): a login, a failed login (wrong nonce), a token creation (twice) and revocation, a policy change and a denied deploy (`PUT /files/…` with a token; the files handler gets a blob store that is never reached); each is found through `GET /api/v1/audit/events?action=…` and in the log stream, and the denied deploy names the repository, the action and the caller. The extra services come in through `env.extend` (`idapi.Components.Options` and `Routes`) |

Run the integration area with the stack's environment, as [build-and-test.md](build-and-test.md) describes:
`go test -count=1 -tags integration ./test/integration/login/...`.

## How to add a provider option

1. Add the field to `config.AuthOIDCProvider` with its yaml name, its default in `Defaulted` and its rule in `validate`.
2. Read it in `internal/auth/oidc` from `Provider.cfg`, which is always defaulted.
3. Add a unit test of the rule and, when it changes the login, a switch of the fake provider and an integration test.
4. Update the YAML block of the owning requirement and the configuration example above.
