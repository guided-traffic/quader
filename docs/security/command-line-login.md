# Command-line login

Built ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-034, R-AUTH-035, R-AUTH-036 with Terraform's
login; the approval pages are R-UI-004's). This page answers who takes part in a command-line login, what binds the token it mints to the person who started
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
| authorization code (Terraform's login) | the approving browser, which hands it to the client's loopback | its SHA-256 only, in place of the poll secret, from the approval on | the token, once, with the verifier of the S256 challenge and the redirect of the start; a wrong try spends it |
| PKCE verifier (Terraform's login) | the client alone | never: Quader stores the challenge | proves at the exchange that the client which started the login is the one that exchanges |
| public ID (npm's `loginUrl`, the ID `verify` issues) | the terminal and the browser | its SHA-256 only | the record and the decision, for a signed-in user |
| user code (device grant) | the terminal, typed by the user | plain, while the login is pending | the public ID of the pending login, for a signed-in user, five wrong codes per user and `auth.cli_login.ttl` |
| the minted PAT | the terminal | as every PAT (R-AUTH-022) | the approver's rights, or what the approver narrowed it to |

The table `cli_login` is transient: a restore ends every login in progress, and session-cleanup deletes expired rows
([session/cleanup.go](../../internal/auth/session/cleanup.go)). The code is [internal/auth/clilogin](../../internal/auth/clilogin), the npm
routes [handlers_login.go](../../internal/formats/npm/handlers_login.go), the poll [api/login/cli.go](../../internal/api/login/cli.go) and the
device grant and approval [cli_login_api.go](../../internal/api/v1/cli_login_api.go).

## Terraform's login and its loopback

```mermaid
sequenceDiagram
  participant C as terraform / tofu login
  participant B as Browser of the user
  participant Q as Quader
  C->>Q: GET /.well-known/terraform.json (a refused token counts, then as none)
  Q-->>C: login.v1 (anonymous: login.v1 alone)
  Note over C: listens on 127.0.0.1, a port of 10000-10010
  C->>B: opens authz with redirect http://localhost:port/login, state, S256 challenge
  B->>Q: GET /api/v1/auth/code/authorize (cookie and header not read)
  Note over Q: checks; row terraform keeps challenge, redirect, state
  Q-->>B: 302 server.base_url/ui/cli-login/{publicId}
  B->>Q: POST approve (session, CSRF, recent sign-in)
  Note over Q: code's SHA-256 replaces the poll secret
  Q-->>B: 200 redirectUrl
  B->>C: GET http://localhost:port/login?code&state
  C->>Q: POST /api/v1/auth/code/token (code, verifier, client_id, redirect_uri)
  Note over Q: under the row's lock: challenge, redirect, consume and mint
  Q-->>C: qdr_pat_… once
```

- **The code never leaves the browser's machine.** The authorization request is refused unless its redirect is `http` on `localhost`,
  `127.0.0.1` or `[::1]`, a port of the announced range and the path `/login`; a refused request is shown in the browser and never
  redirected, and a denial sends nothing to the loopback. So the consent phishing of H-15 does not reach a Terraform login from afar: the
  person approving receives the code on their own machine, not the one who started the login.
- **The loopback is plain `http` on the machine.** Whatever listens on the port when the browser arrives receives the code. PKCE makes a
  code useless to a listener that did not start the login; a listener that started one itself and has its page approved by another user
  of the same machine gets that user's token
  ([H-3654](../spec/identity-and-authentication.md#h-3654--a-terraform-logins-code-reaches-whatever-listens-on-the-loopback-of-the-approving-browsers-machine)).
- **A wrong exchange spends the code.** An exchange of a known code with a wrong verifier or redirect ends the login in the same
  transaction and writes `cli_login.poll_refused` with the reason `code_verifier`; a second exchange of a spent code gets `invalid_grant`.
- **The token is scoped to Terraform reads.** It reads every Terraform repository its owner reads and writes nothing; it is not bound to
  the host the page names
  ([H-3655](../spec/identity-and-authentication.md#h-3655--a-terraform-logins-token-reads-every-terraform-repository-of-the-person-not-only-the-hosts)).
- **The endpoint decides whether it offers the login.** Only one that names a page of the web interface, takes an unbound personal token and
  serves the API announces `login.v1`; a Bastion's forward never does. npm's login and the device grant follow the same rule without the
  API ([Q-AUTH-3980](../spec/identity-and-authentication.md#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential)),
  so no endpoint starts a login whose token it would refuse.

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
- **An approval ends with the approver's credentials.** Revoking all tokens of the approver, ending one or more of the approver's sessions
  or disabling the approver ends every login the approver approved and no tool collected, in the same transaction
  ([Q-AUTH-701](../spec/identity-and-authentication.md#q-auth-701--withdrawing-a-persons-credentials-ends-the-command-line-logins-the-person-approved)); the
  terminal is told that its login expired. A sign-out does not.

## What an anonymous caller can do

- Start a login on an endpoint that offers it, also with `auth.anonymous: false`: npm's start, the device authorization and Terraform's
  authorization request need no credential, take one start of
  `auth.flow_starts` per address (an IPv6 `/64` as one) and write one row each.
- Try a password at npm's legacy login: the route is reachable without a credential and accepts only a valid PAT or SAT that the endpoint
  also takes in a header (its type, its binding), which comes back unchanged, so it creates no credential. A refused password counts
  against `auth.credential_failures` of the address.
- Revoke a token whose value it holds, at npm's logout as at the revocation by value, out of the same budget `auth.token_revocations`.
  The answer is 200 for every value.
- Poll: a poll secret, a device code or an authorization code is 256 random bits; a wrong one answers 404 or `invalid_grant` after one
  indexed read.

npm's start, poll, legacy login and logout read no `Authorization` header
([Q-AUTH-8170](../spec/identity-and-authentication.md#q-auth-8170--on-a-route-of-npms-login-the-authorization-header-is-no-credential)):
each acts on the secret it carries itself, so no request names two callers.

Terraform's login begins where a valid token decides the answer, so the header is read there
([Q-AUTH-13850](../spec/identity-and-authentication.md#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)):

| Request | A valid token | A refused token | An ended session |
|---|---|---|---|
| `GET`, `HEAD` of the discovery document at a host's root, where the endpoint offers the login | decides the document | counted by the metric and, when a lookup rejected it, by the failed-credential throttle and the audit log, then the answer of a request without a credential | not read |
| the same document below a repository's path, on an endpoint that offers no login, or forwarded by a Bastion | decides the document | `401` | as for every route |
| the browser's `GET /api/v1/auth/code/authorize` | not read | not read | not read |

A refused token opens nothing by it: the answer is the one whoever sends no token gets. The throttle's `429` and the storage's `503` stay.

## What a login says of the repository in its address

A login route decides the repository for its caller like every route
([Q-ARCH-14990](../spec/architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)):

| Login | Credential | A repository it may not see, or a missing name |
|---|---|---|
| npm's web login, the start | none | `200`, as for every name; nothing is looked up |
| its approval | the approver's session | the page says that the address names no npm repository the approver can see; approving is `422` ([Q-AUTH-8180](../spec/identity-and-authentication.md#q-auth-8180--the-approval-of-npms-web-login-checks-the-address-the-start-does-not)) |
| npm's legacy login | the token in the password | `404`, the same for both; `401` for every name while the password is no usable token |
| Conan's `authenticate` | the token in the password | `404`, the same for both; `401` for every name without a credential |
| npm's logout | the token in the path | `200`, as for every name |

"May not see" is the decision of a read, the exposure of the endpoint included. A token that may see the repository without a right on it
logs in. Kit check 37 holds every format's login route to one answer for a caller without a credential.

**A Bastion starts no login**, whatever the main installation's `auth.anonymous` is ([bastion.md](../spec/bastion.md) R-BAS-003,
[Q-BAS-5950](../spec/bastion.md#q-bas-5950--a-bastion-passes-no-start-of-a-login-on)). It refuses npm's start, legacy login and logout as
writes before it reads a byte (R-BAS-095), serves neither the device grant nor an approval page, and the discovery document it passes on
announces no login. Of the table above only Conan's `authenticate` reaches the main installation through it: a read, whose token is
decided there.

## Where the secrets travel

The poll secret is in npm's `doneUrl` path, which every proxy between npm and Quader logs; Quader's own request log shows the path as
`/auth/cli/[REDACTED]` ([observability/redact.go](../../internal/observability/redact.go)), and the logout path's token is redacted as
every `qdr_` value. The device code travels in a POST body. A Terraform login's code travels in the approval's answer and in the query
of the loopback redirect, which stays on the machine; the exchange sends it in a POST body. No audit event carries a poll secret, a code,
a public ID or a token value.

## What this does not cover

- [H-15](../spec/identity-and-authentication.md#h-15--consent-phishing-of-command-line-browser-login): someone who starts a login and
  sends its page to a victim receives the victim's token if the victim approves.
- [H-20](../spec/identity-and-authentication.md#h-20--command-line-login-secrets-in-urls-outside-quader): the poll secret in proxy logs
  outside Quader, stopped by the address binding only for a reader outside the starting network.
- [H-2721](../spec/identity-and-authentication.md#h-2721--distributed-starts-fill-cli_login-without-a-cap): starts from many addresses fill
  `cli_login` without a cap across addresses.
- [H-3888](../spec/api-and-ui.md#h-3888--an-approval-over-the-other-address-family-is-named-not-warned-of): a login started over IPv4
  and approved over IPv6, or the reverse, gets a note that names both families, not the warning: no address tells a dual-stack
  machine from another one.
- [H-3654](../spec/identity-and-authentication.md#h-3654--a-terraform-logins-code-reaches-whatever-listens-on-the-loopback-of-the-approving-browsers-machine):
  a Terraform login's code reaches whatever listens on the loopback port of the approving browser's machine.
- [H-3655](../spec/identity-and-authentication.md#h-3655--a-terraform-logins-token-reads-every-terraform-repository-of-the-person-not-only-the-hosts):
  a Terraform login's token reads every Terraform repository of the person, on every host, and the client stores it in plain text.
- [H-4981](#h-4981--an-approval-given-while-the-approvers-credentials-are-withdrawn-still-mints-its-token): an approval given in the moment
  the approver's credentials are withdrawn still mints its token.

### H-4981 · An approval given while the approver's credentials are withdrawn still mints its token

Stage: the approval of a command-line login (R-AUTH-034, R-AUTH-036). Subject: a person whose sessions end or whose tokens are all revoked
while someone who holds one of the sessions approves a login. Live on every installation.

The withdrawal ends the approvals that are committed when it runs. One that commits after it stays: from a request that was under way, or
from one a replica still accepted with the ended session within `auth.revocation_bound` (2 s by default). The login then mints one token of
the person at its next poll, as a token created directly in that moment also stays; a disabled person gets none unless enabled again
within `auth.cli_login.ttl`. What makes it real: a stolen session that approves a login in the very seconds its owner ends it. The token is
in the person's list and `cli_login.approved` in the audit log; revoking all tokens once more ends both.
