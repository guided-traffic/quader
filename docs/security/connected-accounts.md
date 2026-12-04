# Connected accounts at CI providers

Status: specified, not built ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-047, package P4;
[ci-federation.md](../spec/ci-federation.md) R-CI-037, R-CI-038). This page answers who can use a user's access at a CI provider,
which Quader holds so the user can pick pipelines there, and what binds it to that user.

## What the access is for, and what it is not

A user connects an account at GitHub, GitLab, Bitbucket or Forgejo to browse tenants, repositories and branches in the mapping
editor. The pick becomes a mapping's condition; the mapping's authority is the user's right in Quader (`ci:write`, or Owner of a
project), and a pipeline proves itself later with its own ID token. So the access grants nothing in Quader, and Quader needs it only
while the picking dialog is open. Its damage, if it leaks, is at the provider: the user's own read view there.

## The seal: three parts, held by three parties

```
 values file (admin)             browser of the user                       api replica
 provider connection:            session cookie s (only here;              connect: code -> access token; refresh token dropped
 client ID, client secret file   PostgreSQL keeps its SHA-256)             K = HKDF(s, salt = key ring part per key ID,
                                                                                    info = session | principal | provider | account)
                                                                           row = seal(token, K, AAD = table, column, session,
                                                                                      account, principal)   (backup class transient)
 browse request with cookie s ───────────────────────────────────────────► open with this request's s -> provider call
```

| Part | Held by | Without it |
|---|---|---|
| the sealed row | PostgreSQL, deleted with the session or the account | nothing to open |
| the key ring's part of the salt | the `api` pods | a stolen browser profile plus a dump of the row is not enough |
| the session cookie's value | the user's browser only | the database and the key ring together are not enough |

Only the access token is stored, never a refresh token; a pasted token (Forgejo, or a provider without an app registration) is checked
once at the provider and sealed the same way. Logout, the session's expiry and a re-authentication end the access; logout and a
disconnect also revoke it at the provider where the provider has an API.

## Who can use or read the access

| Who | Can use or read it | Why |
|---|---|---|
| another Quader user | no | the routes are the user's own (`/me`), and the seal needs that user's cookie |
| an administrator of Quader | no | no read path and no impersonation; sees the account's metadata and can disconnect it |
| a reader of the database, a stolen backup | no | the table is `transient`; the cookie's value is nowhere at rest |
| an operator with the database and the key ring | no | the cookie's value is nowhere at rest |
| a personal access token, a service-account or CI token, a job of the same user | no | no cookie in the request |
| whoever holds the session cookie | yes, for the session | it is the session |
| a script in Quader's origin | can browse through the API with the session, never reads the token | the token never reaches the browser; a pasted token is in the page while it is typed (H-297) |
| code running inside an `api` replica | yes, for the sessions it serves while it runs | H-2571 |
| an administrator of the identity provider | not the existing access; can sign in as the user and connect anew, which needs the user's provider login | where the provider's login is the same identity provider, that administrator holds both identities already |

## What this does not cover

- [H-297](tokens-and-credentials.md#h-297--a-token-on-the-setup-page-is-readable-by-anything-that-runs-in-the-page-until-the-page-is-left):
  a pasted token is readable by anything that runs in the page until the page is left; the paste field of R-AUTH-047 inherits it.

### H-2571 · Code running inside an `api` replica sees the provider access of the sessions it serves

Component: the session seal of R-AUTH-047. Subject: every session that sends a browse request to a replica while code an attacker
controls runs in it (a remote code execution, a malicious release, `kubectl exec`, an operator who changes the Deployment). Such code
sees the cookie, the key ring and the token in flight, so it can open the access of those sessions and call the provider with it.
Dormant: R-AUTH-047 is not built (package P4); live once users connect accounts. What makes it real: control of a running `api`
replica during a user's session. What bounds it: only sessions active during the compromise, read-only scopes fixed per provider, an
access token's life of hours, and the audit event of each use. Calls from the browser straight to the provider would avoid it, at the
cost of a CSP opening per provider and CORS that not every provider offers.
