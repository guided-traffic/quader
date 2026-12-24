# Connected accounts at CI providers

Built ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-047; [ci-federation.md](../spec/ci-federation.md)
R-CI-037; the browse of R-CI-038, built by package P5). This page answers who can use a user's access at a CI provider, which Quader holds
so the user can pick pipelines there, and what binds it to that user.

## What the access is for, and what it is not

A user connects an account at GitHub, GitLab, Bitbucket or Forgejo to browse tenants, repositories and branches in the mapping
editor. The pick becomes a mapping's condition; the mapping's authority is the user's right in Quader (`ci:write`, or Owner of a
project), and a pipeline proves itself later with its own ID token. So the access grants nothing in Quader, and Quader needs it only
while the picking dialog is open. Its damage, if it leaks, is at the provider: the user's own read view there.

## The seal: three parts, held by three parties

```
 values file (admin)             browser of the user                       api replica
 provider connection:            session cookie s (only here;              connect: code -> access token; refresh token never decoded
 client ID, client secret file   PostgreSQL keeps its SHA-256)             K = HKDF(s, salt = key ring part per key ID,
 (api pods only)                                                                    info = purpose | session | principal | provider | account)
                                                                           row = seal(token, K, AAD = table, column, session, account
                                                                                      + the binding)   (backup class transient)
 browse request with cookie s ───────────────────────────────────────────► open with this request's s -> provider call
```

| Part | Held by | Without it |
|---|---|---|
| the sealed row (`user_ci_account_token`) | PostgreSQL, deleted with the session (trigger `ui_session_end_ci_access`) or the account | nothing to open |
| the key ring's part of the salt (`quader ci-account v1`) | the `api` pods | a stolen browser profile plus a dump of the row is not enough |
| the session cookie's value | the user's browser only | the database and the key ring together are not enough |

Only the access token is stored, never a refresh token: the token answer is decoded into a struct without a field for it. A pasted
token (Forgejo, or a provider without an app registration) is checked once at the provider and sealed the same way. Any end of the
session (logout, idle, absolute, a re-authentication, an eviction, a revocation, a disabled user) deletes the access in the statement
that ends it; session-cleanup deletes an access whose time ran out. Logout and the user's disconnect also revoke it at the provider
where the provider has an API (GitHub, GitLab). The sealed column is registered as session-bound (`secrets.RegisterSessionBound`): the
key ring's own `Open` refuses it, and the start-up check, the key-ring status, the re-encryption job and the backup never count it, so
a row under a key the ring lost is an access that no longer opens, not a replica that cannot start.

## Who can start a connect

`GET /auth/connect/{provider}/start` changes state for the session cookie, which a link from anywhere carries (`SameSite=Lax`). So it
applies the origin rule of the CSRF check ([login-and-sessions.md](login-and-sessions.md#csrf)) before it reads the session
([Q-AUTH-702](../spec/identity-and-authentication.md#q-auth-702--a-connect-starts-only-from-a-page-of-quaders-own-origin)):

| The request comes from | `Sec-Fetch-Site` | Result |
|---|---|---|
| a page of Quader | `same-origin` | the flow cookie and the redirect to the provider |
| a mail, a document, the address bar | `none` | `connect=failed`, no flow cookie |
| another site, or another host of the same site | `cross-site`, `same-site` | the same |
| a client that sends neither `Origin` nor `Sec-Fetch-Site` | — | the same |

`TestR_AUTH_047_AConnectStartsOnlyFromQuadersOwnPages` (unit) holds each row. What is left is H-4983.

## Who can use or read the access

| Who | Can use or read it | Why | What proves it |
|---|---|---|---|
| another Quader user | no | the routes are the user's own (`/users/me`), and the seal needs that user's cookie | `TestR_AUTH_047_TheAccessIsSealedToTheSession`: bob's session opens nothing, bob's disconnect of alice's account is 404 |
| another session of the same user | no | the key and the row are the session's | the same test: a second session's `Open` is `ErrNoAccess`, its list says "connects when you browse" |
| an administrator of Quader | no | no read path and no impersonation; sees the account's metadata and can disconnect it | `TestR_AUTH_047_DisconnectPasteAndRemoval`: the admin list holds no token; the admin disconnect calls no provider |
| a reader of the database, a stolen backup | no | the table is `transient`; the cookie's value is nowhere at rest | the first test: no access or refresh token in clear in any row |
| an operator with the database and the key ring | no | the cookie's value is nowhere at rest | the first test opens the row with the ring and the stored SHA-256 (raw and hex) and fails; `TestR_AUTH_047_SessionSealedAccess` (unit) also with the ring's own `Open` |
| a personal access token, a service-account or CI token, a job of the same user | no | no cookie in the request; the routes answer 403 `session_required` | the first test (PAT, service account's token over HTTP); `TestR_AUTH_047_OnlyAUISessionReachesAConnectedAccount` (unit, the CI token) |
| whoever holds the session cookie | yes, for the session | it is the session | — |
| the picker's browse calls (R-CI-038) | read only, one page per request, with this session's access | each call opens the access with the request's cookie and records `ci_account.used`; a key or a cursor from the browser is a page value or a repository's name, never a URL the server follows (Q-CI-85) | `TestR_CI_038_BrowsingNeedsThisSignInsAccess` (another session and a personal access token reach no list) and `TestR_CI_038_ACursorIsAPageValueNeverAURL` (unit) |
| a script in Quader's origin | can browse through the API with the session, never reads the token | the token never reaches the browser; a pasted token is in the page while it is typed (H-297) | — |
| code running inside an `api` replica | yes, for the sessions it serves while it runs | H-2571 | — |
| an administrator of the identity provider | not the existing access; can sign in as the user and connect anew, which needs the user's provider login | where the provider's login is the same identity provider, that administrator holds both identities already | — |

The session's end: `TestR_AUTH_047_TheAccessEndsWithTheSession` shows the absolute deadline deleting the access, session-cleanup
deleting an expired one, a logout whose revocation fails still answering 200, and the start-up check passing over a row sealed under a
key the ring does not hold. The provider double (`test/cistub`) checks PKCE and the client's authentication, so a connect that passes
proves Quader sent both.

## What this does not cover

- [H-297](tokens-and-credentials.md#h-297--a-token-on-the-setup-page-is-readable-by-anything-that-runs-in-the-page-until-the-page-is-left):
  a pasted token is readable by anything that runs in the page until the page is left; the paste field of R-AUTH-047 inherits it.

### H-2571 · Code running inside an `api` replica sees the provider access of the sessions it serves

Component: the session seal of R-AUTH-047. Subject: every session that sends a connect, a disconnect, a logout or (with R-CI-038) a
browse request to a replica while code an attacker controls runs in it (a remote code execution, a malicious release, `kubectl exec`,
an operator who changes the Deployment). Such code sees the cookie, the key ring and the token in flight, so it can open the access of
those sessions and call the provider with it. Live once users connect accounts at a provider connection of the values. What makes it
real: control of a running `api` replica during a user's session. What bounds it: only sessions active during the compromise,
read-only scopes fixed per provider, an access token's life of hours (bounded by the session's absolute end), and the audit events of
each connect and use. Calls from the browser straight to the provider would avoid it, at the cost of a CSP opening per provider and
CORS that not every provider offers.

### H-4983 · A link in a text a publisher wrote starts a connect from Quader's own page

Component: the connect start of R-AUTH-047 and the README renderer ([untrusted-markup.md](untrusted-markup.md)). Subject: a signed-in
user who clicks a link in a README, a changelog or another rendered text whose target is the start's full address on this Quader.
Live on an installation with a provider connection that has an app. The renderer keeps absolute `https` links, those to Quader's own
origin included, and the browser marks the click `same-origin`, `rel="noreferrer"` or not. What makes it real: such a text, the click,
and a provider that grants an app it granted before without asking. The effect is the user's own provider account connected to their
own session, visible on Connected accounts and in the audit trail; whoever wrote the text gets nothing. A renderer that drops links to
Quader's own `/auth/` would close it.
