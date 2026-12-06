# Command-line login

Built ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-034, R-AUTH-035, R-AUTH-036; the approval pages
are R-UI-004's). This page answers who takes part in a command-line login, what binds the token it mints to the person who started
it, what an anonymous caller can do with its routes, and where its secrets travel.

## The parties and what each holds

```
 terminal (npm, a tool)                    Quader (any api / packages replica)                    browser of the user
 start ─── POST …/-/v1/login ───────────►  row cli_login: hashes of public ID and poll secret
           POST /api/v1/auth/device/authorize   requested address, user agent, pending
 ◄── loginUrl (public ID), doneUrl (poll secret) | device_code (poll secret), user_code
                                            ◄──── GET /api/v1/auth/cli-logins/{publicId} ──── UI session, CSRF
                                            ◄──── POST …/approve  (recent sign-in) ─────────── decision bound to the user
 poll ──── GET /auth/cli/{pollSecret} ────►  under the row's lock: binding, consume + mint
           POST /api/v1/auth/device/token
 ◄── qdr_pat_… once
```

| Secret | Who holds it | Stored | What it opens |
|---|---|---|---|
| poll secret (npm's `doneUrl`, the device code) | the terminal | its SHA-256 only | the token of an approved login, once; npm's poll only from the starting network |
| public ID (npm's `loginUrl`, the ID `verify` issues) | the terminal and the browser | its SHA-256 only | the record and the decision, for a signed-in user |
| user code (device grant) | the terminal, typed by the user | plain, while the login is pending | the public ID of the pending login, for a signed-in user, five wrong codes per user and `auth.cli_login.ttl` |
| the minted PAT | the terminal | as every PAT (R-AUTH-022) | the approver's rights, or what the approver narrowed it to |

The table `cli_login` is transient: a restore ends every login in progress, and session-cleanup deletes expired rows
([session/cleanup.go](../../internal/auth/session/cleanup.go)). The code is [internal/auth/clilogin](../../internal/auth/clilogin), the npm
routes [handlers_login.go](../../internal/formats/npm/handlers_login.go), the poll [api/login/cli.go](../../internal/api/login/cli.go) and the
device grant and approval [cli_login_api.go](../../internal/api/v1/cli_login_api.go).

## What binds the token to the person who started the login

- **The approval is a person's, in a browser.** The record, the verification and both decisions take a UI session only: a token gets
  `403 session_required`, so no token mints a token outside the derivation rule. The decisions need CSRF and a recent sign-in, are final
  and are bound to the deciding user, who owns the token. The local administrator holds no tokens and gets `403 break_glass_restricted`.
- **npm's poll is bound to the network that started the login.** A poll from outside the starting address's `/24` or `/56` (mode
  `network`), outside the address itself (`exact`) or outside a listed range gets 404 whatever the row's state and consumes nothing; the
  refusal is recorded on the row under its lock, shown on the approval page, written as `cli_login.poll_refused` once per new address and
  counted in `quader_auth_cli_poll_refused_total`. The settings status warns when the binding is off and when `server.trusted_proxies` is
  empty, because then every poll carries the edge proxy's address.
- **The device grant binds the browser by the typed user code.** A wrong code counts against `auth.device_code_failures` of the user,
  cluster-wide in Valkey (per-replica shares while it is down); the sixth within the window answers 429 for that user, the right code too.
  The code of a verification issues a new public ID, so the browser that typed the code last holds the login.
- **One approval mints one token.** Every poll reads the row from PostgreSQL; the approved row is consumed with a conditional update in
  the transaction that inserts the token, so two polls of one approval on two replicas mint one.

## What an anonymous caller can do

- Start a login: npm's start and the device authorization need no credential, take one start of `auth.flow_starts` per address (an IPv6
  `/64` as one) and write one row each.
- Try a password at npm's legacy login: the route is reachable without a credential and accepts only a valid PAT or SAT, which comes
  back unchanged, so it creates no credential. A refused password counts against `auth.credential_failures` of the address.
- Poll: a poll secret or a device code is 256 random bits; a wrong one answers 404 or `invalid_grant` after one indexed read.

None of these routes reaches a Bastion: it refuses every `POST`, `PUT` and `DELETE` of npm's login as a write before it reads a byte
(R-BAS-095), so a Bastion takes no password and starts no login.

## Where the secrets travel

The poll secret is in npm's `doneUrl` path, which every proxy between npm and Quader logs; Quader's own request log shows the path as
`/auth/cli/[REDACTED]` ([observability/redact.go](../../internal/observability/redact.go)), and the logout path's token is redacted as
every `qdr_` value. The device code travels in a POST body. No audit event carries a poll secret, a public ID or a token value.

## What this does not cover

- [H-15](../spec/identity-and-authentication.md#h-15--consent-phishing-of-command-line-browser-login): someone who starts a login and
  sends its page to a victim receives the victim's token if the victim approves.
- [H-20](../spec/identity-and-authentication.md#h-20--command-line-login-secrets-in-urls-outside-quader): the poll secret in proxy logs
  outside Quader, stopped by the address binding only for a reader outside the starting network.
- [H-2720](../spec/identity-and-authentication.md#h-2720--the-command-line-login-tells-an-unauthenticated-caller-whether-a-repository-key-exists):
  the start and the legacy login tell an unauthenticated caller whether a repository key names an npm repository.
- [H-2721](../spec/identity-and-authentication.md#h-2721--distributed-starts-fill-cli_login-without-a-cap): starts from many addresses fill
  `cli_login` without a cap across addresses.
- [H-2760](../spec/api-and-ui.md#h-2760--the-approval-pages-warning-of-another-address-compares-exact-addresses): the approval page warns
  of another address by an exact comparison, so a dual-stack or pooled network gets a warning for its own login.
