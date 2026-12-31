# Tokens and credentials

Perspective: how a caller proves who it is on the client listener, how a token is made, stored, checked and ended, and what
a replica remembers about it. The code is [internal/auth](../../internal/auth) (the stage),
[internal/auth/token](../../internal/auth/token) and [internal/auth/principal](../../internal/auth/principal); the developer
view is [identity.md](../developer/identity.md). Sessions, the OIDC login and the local administrator belong to the login
area and are not described here.

## Credential sources and precedence

The stage ([stage.go](../../internal/auth/stage.go)) evaluates exactly one credential, in this order, and a present but
invalid one is a 401 that never falls through to a lower source or to anonymous:

| Order | Source | Rule |
|---|---|---|
| 1 | `X-NuGet-ApiKey: <token>` or `<any>:<token>` | Only on a route that declares the API key (`Route.APIKey`: NuGet's push, delete, relist and symbol push) and only while `auth.clients.nuget_api_key_header` is on. The value, or its part after the last `:`, must pass the syntax step to be a credential; any other value (the placeholder `az`) is ignored and order 2 applies. A token there decides over `Authorization`, even of another principal. |
| 2 | `Authorization: Bearer <token>` or `Basic base64(<any>:<token>)`; on a declaring route also `Token <token>` or `<token>` alone | The value must be a Quader token (prefix, length 57, base62, CRC-32). A JWT, an identity-provider token or a password, the local administrator's password included, is refused at the syntax step without a database query. The Basic username is recorded and ignored. `auth.clients.basic.enabled: false` refuses Basic, here and at every Bastion, which its handshake tells ([Q-BAS-115890](../spec/bastion.md#q-bas-115890--a-bastion-is-told-whether-a-token-is-accepted-as-a-password-and-refuses-one-by-its-form)). Below `/v2/` a `Bearer` value with the prefix `qdr_rgt_` is a registry token, verified as [oci-registry.md](oci-registry.md#verification) describes; the token service `/v2/_token` presents its credential to the stage itself. On a route that declares `Route.HubTokenSpelling` (every route of the Hugging Face format) a value `hf_qdr<type><rest>` is mapped back to the token it spells before the syntax step ([Token format and storage](#token-format-and-storage)); everywhere else it fails that step. On a route that declares `Route.AuthScheme`, `Token <token>` (Ansible Galaxy, method `galaxy_token`) or the token without a scheme (Cargo, and RubyGems' push, yank, signin and owners, method `bare_token`) is a token with the same checks, the syntax step first; on every other route either form is `unsupported_scheme` without a lookup and without a count of the throttle, so it opens nothing a route did not agree to read. |
| 3 | Download grant `qdr_exp=…&qdr_tid=…&qdr_sig=v1.…` in the query | Only without `Authorization`, and only on a route that declares it (`Route.DownloadGrant`: the files a Terraform client fetches without its token, and the Xet xorbs a Hugging Face reconstruction names); anywhere else `401 invalid_grant`. Checked as [Download grants](#download-grants) describes; the method is `grant`. |
| 4 | Session cookie `__Host-qdr_session` | Only where the endpoint's surface holds `ui` and the path allows it (`/api/v1/` all methods, `/files/` GET HEAD PUT DELETE, `/api/<format>/` and the documentation site `/docs/` GET HEAD), and never on a route that declares the API key, whatever its method; CSRF is the session validator's. A replica without a session validator ignores the cookie. |
| 5 | none | Anonymous if the endpoint admits requests without a credential (`auth.anonymous`, R-EP-010), and never an unsafe method on `/api/v1/` unless the route is always open or declared public. On a closed endpoint 401, but for the sign-in of the endpoint with `ui` ([login-and-sessions.md](login-and-sessions.md#what-answers-without-a-credential-on-a-closed-installation)). What the anonymous subject then reads is decided by the visibility levels ([visibility.md](visibility.md)), not by the stage. |

Built ([certificate.go](../../internal/auth/certificate.go)): on a further endpoint with `auth.client_certificates: true`, the client
certificate its listener verified is a source between orders 4 and 5, the certificate subject, which reads only `upstream/clamav` by a fixed
rule; on every other endpoint a
client certificate is no credential ([clamav-definitions.md](clamav-definitions.md#what-a-client-certificate-admits),
[formats/clamav.md](../spec/formats/clamav.md) R-CLAMAV-010).

npm's login start, its poll, its legacy login and its logout read none of these sources: each carries its credential in the body or the
path ([command-line-login.md](command-line-login.md#what-an-anonymous-caller-can-do)).

The path rules read two forms of the path (`rulePaths` in [stage.go](../../internal/auth/stage.go)). The rules that limit a
request - the hard limit on an unsafe anonymous request to `/api/v1/`, the cookie's path rule of order 4 and the challenge -
read the unescaped path, the one `ServeMux` routes by: it unescapes each segment, so `POST /api/v%31/projects` reaches the
management API and is refused like `POST /api/v1/projects`. The rules that open a route - the always-open routes, the npm login
start and the exchange routes - read the escaped path as received, so `POST /api/v1/tokens/revok%65` is not open, and a `%` in
a named segment of a repository address is no address, as the dispatcher reads it.

The stage runs before the dispatcher, so it learns whether a request reaches an API-key route from the dispatcher's own match
(`EndpointRules.APIKeyRoute`, wired to `Dispatcher.APIKeyRoute` in [wire_identity.go](../../internal/app/wire_identity.go),
Q-AUTH-186): the endpoint's surface, the prefix, the key shape, the clean path and the format's `Match`. The header is therefore
not a credential on a download, a document, the management API, `/files/`, or an endpoint without the package surface. A token
in the header passes the endpoint's token rules, the throttle and the last-use record exactly like a Bearer token; the
principal's method is `api_key` in the audit event and `nuget_apikey` in the request log and `quader_auth_attempts_total`. The
cookie rule makes a cross-site `POST` relist from a signed-in browser unauthenticated (Q-AUTH-187). A page cannot send
`X-NuGet-ApiKey` across sites either: the header needs a CORS preflight, and Quader answers preflights only under `/api/v1/` and
never allows that header ([cors.go](../../internal/api/v1/cors.go)); a page would also need the token itself.

The GitLab job-token extension point is not evaluated; no token is read from a query parameter, and only a link from a path. Below
`/api/vsx/`, where ovsx puts its token as `?token=` when it cannot read the registry's version, such a request is refused with `401`
before any credential is read, on an endpoint with anonymous requests
([Q-VSX-112](../spec/formats/vsx.md#q-vsx-112--a-token-in-the-query-of-a-vs-code-extension-request-is-refused)). An exchange
route (`POST` of the CI exchange and the two npm exchanges) receives the ID token in `Authorization` and the stage does not
read it.

A token type the endpoint does not accept, and a token bound to other endpoints or an unbound one on an endpoint that
accepts only bound tokens, is `invalid_token`. The response never says whether a token was unknown, revoked or expired
(`invalid_token`); a disabled owner is `principal_disabled`; the distinction between revoked and expired is in the audit event
`token.rejected`.

## Token format and storage

- 32 random bytes from `crypto/rand`, base62 in 43 digits, a CRC-32 checksum in 6 digits, 57 characters
  ([format.go](../../internal/auth/token/format.go)). The checksum filters look-alikes offline; it is no security mechanism.
- A `pat`, `sat` or `cit` has a second spelling, the Hugging Face Hub's `hf_qdr<type><rest>` ([hub.go](../../internal/auth/token/hub.go),
  ADR-368), because llama.cpp sends a token only in that form. It is the same secret: nothing of it is stored, `FromHubSpelling` maps it
  back only with the token's length and checksum, and the stage does so only on a route that declares it, from the dispatcher's own match
  (a Bastion only on `/api/huggingface/`). The log scrubber redacts it as it redacts `qdr_…`
  ([redact.go](../../internal/observability/redact.go)); a secret scanner needs its pattern beside the token's
  (`\bhf_qdr(?:pat|sat|cit)[0-9A-Za-z]{49}\b`, R-AUTH-022), and a Hub-style scanner reports it as a Hub token.
- The database stores the SHA-256 of the full string in `api_token.secret_sha256` (unique, 32 bytes) and a public `hint` of the
  prefix and 4 random characters. The value is returned once, by the call that creates or rotates the token.
  [test/integration/identity/tokens_test.go](../../test/integration/identity/tokens_test.go) scans every table in text form
  and finds no token value or token material, and checks that no audit event carries one.
- A token carries a scope (a ceiling on the owner's rights, evaluated by authorization), an expiry (a SAT only may be
  non-expiring, by an administrator, only while `auth.tokens.sat.allow_non_expiring`) and no group list. A token created
  with a token must not outlive or outrank it and is revoked with it (`derived_from`).
- Every SAT is a secret of a technical token (R-AUTH-045, [technical.go](../../internal/auth/token/technical.go)): the row
  `technical_token` holds the account, a name unique in the account and a stable ID; `api_token.technical_token_id` names it, a
  `CHECK` holds that a SAT and only a SAT names one, and a trigger holds that the token and the secret belong to the same account.
  A rotation and **Issue new secret** keep the ID, so the stage's `Credential.TechnicalTokenID` names the same token across
  secrets ([principal.go](../../internal/httpserver/caller/principal.go)). An account holds at most
  `auth.tokens.max_technical_tokens_per_account` technical tokens and at most `auth.tokens.max_active_per_principal.sat` of them
  with a live secret; a second live secret of one token comes only from a rotation's overlap (`409 technical_token_active`).
  Deleting a technical token revokes its secrets and deletes the row; the cleanup task deletes a token once the retention has
  deleted the rows of all its secrets, and only one that has no secret at the moment it is locked
  (`IdentityLockEndedTechnicalTokens`, `IdentityDeleteEndedTechnicalTokens`).
- The local administrator and the built-in principals hold no token; a service account has no session.

## Validation, caches and revocation

1. Syntax without database access; a refusal here counts nothing in the throttle.
2. The replica's cache `auth_tokens` while the freshness gate is open. A cached entry is a live token with its owner's
   status; its expiry is checked on every hit.
3. The replica's memory of rejections `auth_token_rejections`: the hash and type of a token a lookup found unknown, revoked or expired, for
   one minute, at most 4,096 of them. A hit is a 401 without a query; only a download grant's
   token has been read by its ID before. The memory only refuses: an entry without a rejection is no answer. It is asked while the gate is
   closed too. An owner that is disabled and a lookup without an answer are not kept
   ([Q-AUTH-36551](../spec/identity-and-authentication.md#q-auth-36551--a-rejected-token-is-remembered-for-a-minute-read-once-and-counted-once)).
4. For a credential that is in neither: the throttle (below), then one indexed query joined with the owner. Requests with the same token
   that arrive together share it.

A value made outside Quader can be sent before it is stored: an Ollama key, a declared Bastion or SCIM token. The transaction that stores
it notifies the change area `auth`. Its remembered rejection ends when a replica applies the change: within the bound below on a replica
that follows the change log, with its minute at the latest on one whose poll is stale.

Every revocation, rotation, disable, delete, membership change and settings change records itself in the change area `auth`
in its own transaction. The poll of the change log applies it on every replica; Valkey only evicts earlier. The poll is the
guarantee: a lost, delayed or forged Valkey message cannot hide or delay a revocation, and a forged message cannot cause an
acceptance, because no result is ever read from Valkey. A replica whose last completed poll started more than
`auth.revocation_bound` (2 s, validated at start against `cluster.epoch_poll_interval`) ago closes the gate: every lookup
goes to PostgreSQL and no acceptance is cached (a remembered rejection still answers), and a lookup PostgreSQL does not answer is a 503.
The integration tests measure the
bound on two replicas with Valkey running (about 15 ms) and with Valkey stopped (under 2 s).

The payload of a change names a token by ID and by the SHA-256 of its secret; it can confirm a guess of a secret that
already is a full 256-bit value, which nobody can make, and cannot authenticate anyone.

A revocation also reaches the work a credential left behind: the job that finishes a large delete stores the ID of the token or
the session that queued it, never the secret, and reads that row by ID before each batch. A revoked token, a withdrawn session and an
owner that is no longer active stop the job; a session is withdrawn by a sign-out, the end of the user's other sessions, an
administrator's end, a disable or a change of the local administrator's password, also when it had already ended by its deadlines, by the
session limit or by a re-authentication, whose successor carries it on (Q-AUTHZ-260, Q-AUTHZ-261, Q-AUTHZ-262,
[file-transfer.md](file-transfer.md#a-delete-and-its-job)). An expiry, a timeout, an eviction and a re-authentication alone do not, and
a row that is gone stops the job with a reason of its own (H-659 there).

## Last use of a token

Every successful authentication by a token, from the cache or from PostgreSQL, notes the token ID, the time and the client address
in a per-replica map ([lastused.go](../../internal/auth/token/lastused.go)); nothing on the request path reads it, so it cannot
change an answer. The map holds no token value or hash. A component flushes it every 60 s and at shutdown with one statement that
changes a token's row only when it has no last use or the new one is `auth.tokens.last_used_granularity` (5 m by default) newer, so
the write load follows the number of tokens, not of requests. The use is noted by the authentication stage once the whole authentication has
succeeded, so a bound token that is refused on the wrong endpoint, or whose owner's groups cannot be read, leaves no trace in the column
(Q-AUTH-180). The time is capped at the database's clock, so a replica with a fast clock cannot freeze the column; the shutdown waits for the
batch the loop is writing before the final flush. The client address is the one the trusted-proxy rule of the chain
resolved (a forwarded header from a peer outside `server.trusted_proxies` is not believed), with an IPv6 zone removed because the
`inet` column cannot hold it. A failed flush is dropped and counted in `quader_auth_lastused_flush_failures_total`; a replica killed
without a drain loses the uses of its last minute, so the time and address are approximate evidence of a use, which is what
[H-19](../spec/identity-and-authentication.md#h-19--tokens-are-bearer-credentials) asks of it, and not an audit record: the audit trail
holds the rejections and the content events, not every successful use. The filter `lastUsedBefore` and the token screens read
the columns.

**Personal data.** `last_used_addr` is the client address of the latest recorded use of a token and is tied to the token's owner, so it is
personal data about that principal. It is read by the owner (their own tokens; through a token whose scope does not inherit, only that
token's line, Q-AUTH-199) and by the holders of `tokens:read` (`admin`, `security-admin`,
`auditor`; [tokens_api.go](../../internal/api/v1/tokens_api.go)), in the token lists and on a token, and by nobody else; it is not part of an
audit event. It is kept as long as the token row: the next recorded use overwrites it (at most once per `auth.tokens.last_used_granularity`),
and the row is deleted by the `token-cleanup` task `auth.tokens.retention_after_end` after the token expired or was revoked
([identity.sql](../../internal/meta/postgres/queries/identity.sql), `IdentityDeleteExpiredTokens`). A service-account token without an expiry that is
never revoked therefore keeps its last address indefinitely; revoke it, or delete the service account, to remove it. Deleting the owner deletes
the row (`ON DELETE CASCADE`); of a deleted Bastion registration's tokens the ID, the hash and the hint stay in `bastion_deleted_token` for the
same retention, without an address.

## Throttle, markers and rate limits

The failed-credential throttle counts the well-formed credentials a lookup rejected, a token once per replica and minute, per client address
(`auth.rate_limit.failures_per_address`
per minute, the address after the trusted-proxy rule, an IPv6 address as its `/64`), cluster-wide: the
counter is the limiter `auth.credential_failures` of the cluster limiter set, registered by `wireLimits` ([wire_api.go](../../internal/app/wire_api.go)) and counted in
Valkey. It is consulted only for a credential that is neither in the replica's
cache nor among its remembered rejections. A repeat of a rejected token is read and counted again when a change of the area `auth` was applied
during its lookup or when the memory turned over (4,096 other rejected tokens within the minute on that replica). A credential refused
without a lookup (form, checksum, MAC, signature, own expiry, a kind the endpoint does not take) reaches no stored token; a MAC is checked
against the server's key ring alone. It counts nothing there, only in `quader_auth_attempts_total`
([Q-AUTH-36550](../spec/identity-and-authentication.md#q-auth-36550--a-credential-refused-without-a-lookup-is-no-failed-credential)).
In throttled mode a credential validated from PostgreSQL on any replica within `auth.rate_limit.recent_token_window`
carries a Valkey marker (`tokseen:v1:<hash of the secret hash>`, constant value, mandatory expiry) and is still validated;
anything else gets 429 with `Retry-After`. A marker only lets the lookup run: validation still reads PostgreSQL or the
replica's cache, so a forged or stale marker authenticates nobody. Without Valkey only the replica's own cache exempts a
credential, and the limiter falls back to per-replica shares (the burst divided by the live replicas of the role).
Addresses in `auth.rate_limit.exempt_cidrs`, judged on the full address, are never throttled.

## Principals, groups and the login seam

Names are validated by the application and by `CHECK` constraints and triggers of migration 00007 (the built-in principal
`anonymous` cannot be changed or deleted and no grant, role, membership or owner record can name it; the principal `authenticated` is gone with migration 00075; a membership, token or binding naming a principal of the wrong
kind is refused). The provisioner trusts the login flow for the identity (`iss`, `sub`), the mapped username and the
group names. It never matches an existing linked user by username or e-mail (a taken username is `username_taken`), but a pending link,
which an administrator created for a user before its first sign-in, is completed by the first login of its provider whose mapped
username is the user's name: at a private issuer by the name alone
([H-2881](login-and-sessions.md#h-2881--at-a-private-issuer-whoever-the-provider-gives-the-name-claims-the-pending-account)), at a public
one only with a verified address equal to the stored one, the case of the domain's ASCII letters aside (Q-AUTH-667, Q-AUTH-900); it is completed once by a conditional update, and two first logins
on two replicas end with one user. A user disabled for any reason but dormancy is
refused; deleting a user ends sessions and deletes tokens and memberships, and a later login of the same identity is a new
principal. Group membership is resolved when a request is authenticated, not when a token was issued.

Group synchronization finds a group by name and skips a group with `user_group.sync_detached`: it neither fills it nor creates a
second group of that name (`IdentityGroupsByName`, `createOIDCGroup`). Only the replay of a rename after a restore sets the flag
(Q-AUTH-206), so the provider's group of an old name cannot refill a renamed group's grants; the API clears it and refuses to set it.
A pending identity link removed by an administrator is journaled and removed again by a restore, so the provider's account of that
username cannot claim the user through it (Q-AUTH-205). The runtime token lifetime maxima are journaled and a restore keeps the
shorter value (Q-AUTH-207); [backup-and-restore.md](backup-and-restore.md) holds the replay rules.

## The management API over tokens

The operations are in [tokens_api.go](../../internal/api/v1/tokens_api.go) and [users_api.go](../../internal/api/v1/users_api.go);
the declarations are in `api/openapi.yaml` (Q-AUTH-43).

- **A token value leaves the server once.** `POST /api/v1/tokens`, `POST …/service-accounts/{name}/technical-tokens` and
  `POST …/technical-tokens/{tokenName}/secrets` at the instance, a project and a repository, and the two rotations
  answer `201` with `Cache-Control: no-store`. The outcome of such a create carries `Outcome.SecretID`, so the idempotency row stores the
  status and the token ID but no body, and a retry with the same key answers `409 token_already_issued`. No read operation returns the value
  or its hash. [api_flows_test.go](../../test/integration/identity/api_flows_test.go) scans every table and the audit trail for the value
  of a token created through the API.
- **No impersonation.** A PAT is created for the caller (an `owner` naming anyone else is `403 forbidden`, administrators included), and
  another user's PAT is never rotated, only revoked. A service-account token is created by an administrator, or by a token of that account
  under the derivation rule; the answer for anyone else is the same `403` whether the account exists or not. Nor does `identities:write`
  reach a person's account by a second login: on an account in use that needs `roles:write` ([permissions.md](permissions.md), Q-AUTHZ-550).
- **A session that mints a credential or widens rights proves a recent sign-in.** Creating a PAT or SAT, rotating through a session,
  changing the authentication settings, and every write that hands a principal more declare `x-quader-recent-auth: true`: a role
  binding, a group's members or a user's groups (a group may carry a role or a project membership), a change of a user (pending links,
  `external`) or of a group (rename, return to synchronization), enabling a user or a service account, a repository service account's
  actions, a project's create and members. The shared authorization step answers `401 reauthentication_required` when `authenticated_at`
  is older than `auth.sessions.recent_auth_window`, after the permission was decided (R-AUTH-011, R-API-007, Q-API-40), so a stolen or
  unattended session older than the window cannot add itself to an administrators' group. A token caller is not asked: its limits are
  the derivation rule's. Every write guarded by `identities:write`, `roles:write`, `policies:write`, `projects:write` or `ci:write` is
  classified as widening or not by `TestR_API_007_EveryWriteThatWidensAPrincipalsRightsAsksForARecentSignIn`, so a new one cannot
  skip the question.
- **A narrowed token does not act on its owner's account.** A scope is a ceiling on the owner's rights (R-AUTH-024) and names no right
  over the owner's profile. The operations on the caller's own account declare `x-quader-owner-rights: required` (`getOwnAvatar`,
  `setAvatar`, `updateAvatar`, `removeAvatar`, `getOwnAvatarSource`, `updatePreferences`, `listOwnSessions`, `endOwnSession`, `endOwnSessions`, `revokeOwnTokens`); the shared authorization
  step answers `403 forbidden` for a token whose scope has `inherit: false` (also with `admin: true`) before the handler runs, and a session
  and a token with `inherit: true` pass (Q-API-214, [authorize.go](../../internal/api/v1/authorize.go)). A test walks the document, so an
  unsafe `authenticated: true` operation that declares neither this nor a reason in the exempt list fails it
  ([owner_rights_test.go](../../internal/api/v1/owner_rights_test.go)), and so does an authenticated read that is neither flagged nor
  classified. The reads of the own profile (`getCurrentUser`, `getPreferences`, `getWhoami`, `getAuthzMe`) are open to every token on
  purpose. The rule takes away no capability a scope names: a token with `admin: true` of an administrator, or a scope that names
  `identities:read`, `identities:write` or `tokens:revoke` with an owner whose roles grant it, still lists and ends the owner's sessions,
  removes the owner's avatar and revokes all the owner's tokens through `/api/v1/users/{its own username}/…`, as it does for every user:
  by the capability, not by an escalation.
- **A narrowed token sees and acts on only its own line of tokens.** The token list, `GET /api/v1/tokens/{id}`,
  `DELETE /api/v1/tokens/{id}` and `POST /api/v1/tokens/{id}/rotate` admit the owner of a token. When the caller presents a token whose
  scope does not inherit the owner's rights, the owner path reaches only that token and its line, the tokens whose `derived_from`
  chain leads to it or to one of its rotation predecessors: what it, and the token it replaced, created (`inLine` in `visible` of
  [tokens_api.go](../../internal/api/v1/tokens_api.go), the query `IdentityTokenDescendsFrom`, and the `line_root` filter of the list).
  A token of the line rotated through an inheriting token leaves it (the successor is derived from the rotating token); rotated
  through a session it stays (there is no presenting token, so the successor keeps the predecessor's `derived_from`). When an
  inheriting token rotates a token of the line and the successor goes to another holder, the predecessor's children are reachable
  by both, through the line and through the successor's predecessor: they keep their scope, so this widens who holds them, not what
  they can do. A chain the retention task cut ends there. Any other token of the owner, a sibling, the parent or an
  inheriting token, is not listed and answers `404` on the read, the revocation and the rotation, like a token that does not exist, for
  a PAT and for a SAT alike (R-AUTH-028 to R-AUTH-030, Q-AUTH-199): the description, scope and last-use address of the owner's other
  credentials stay hidden. A narrowed token whose scope holds `tokens:read` sees, and one whose scope holds `tokens:revoke` revokes, as
  any holder of the capability does, so the answers differ by capability: with `tokens:revoke` and without `tokens:read`, another token
  of the owner answers `404` on `GET` and `204` on `DELETE`; with `tokens:read` and without `tokens:revoke`, `200` on `GET`, `404` on
  `DELETE` and `403 forbidden` on a rotation outside the line; with neither, `404` on all three. A session and an inheriting token reach every token of the owner. So a leaked token made
  for one repository without these capabilities can end itself and what it or its rotation predecessors minted, never read or end
  the owner's other credentials.
  One signal remains in the time, not in the answer: the ID of a token of the owner outside the line costs one lineage query
  (`DescendsFrom`) before its `404`, an unknown ID only the row lookup; both answer the same `404`.
- **A narrowed token does not stop its owner's jobs.** A job records the principal that started it, not the credential.
  `POST /api/v1/system/jobs/{id}/cancel` admits the starter through a session or an inheriting token; a token whose scope does not
  inherit cancels only as a holder of `settings:write`, which the decision point decides with its scope (`mayCancel` in
  [jobs_api.go](../../internal/api/v1/jobs_api.go), R-API-015, Q-API-215). Reading the job stays open to it, so a pipeline polls the
  run it started.
- **Two administrators do not overwrite each other.** A user, a group, a service account and the authentication settings carry a
  revision, the `ETag`; their `PATCH` requires `If-Match` (`428` without it, `412` with the current tag for a stale one), compared
  under the row lock of the principal or in the conditional update of the settings row (Q-AUTH-50). A restore raises the revision
  columns, so a tag taken before it never matches different content (R-BAK-022).
- **A token shows where it is bound.** A token bound to endpoints that the configuration no longer holds lists the names under
  `unknownEndpoints`; it is valid on none of them (R-EP-011, Q-EP-24).
- **Hidden existence.** A token the caller may neither see nor revoke answers `404`, so token IDs cannot be enumerated; a list shows the
  caller's own tokens (through a token whose scope does not inherit, only its line) unless it holds `tokens:read`.
- **Revocation by value is open.** `POST /api/v1/tokens/revoke` takes no credential (Q-AUTH-6). It answers `202` for a live token, a dead one and
  an unknown well-formed value alike; only an administrator learns the owner (`200`). Each call counts in the limiter `auth.token_revocations`
  of the client address (an IPv6 address as its `/64`, Q-AUTH-90), cluster-wide, at the rate of `starts_per_address` but apart from the
  sign-in's `auth.flow_starts`, so a flood of revocations from a shared address never blocks its sign-ins.
- **A token never escapes the token it came from.** A derived token carries `derived_from`, and a rotation keeps it in the successor
  (or derives the successor from the presenting token), capped at the expiry of every token on the chain, so revoking a parent ends every
  successor of its children ([rotate.go](../../internal/auth/token/rotate.go), Q-AUTH-89). A derived token may rotate itself only if its
  parent may. A rotation counts against the owner's active-token limit, applies `pat.allowed_groups` to a PAT, and gives a token at most one
  successor (`TestR_AUTH_030_RotationLimits`, `TestR_AUTH_030_ConcurrentRotationsLeaveOneSuccessor`).
- **Lineage changes are serialised.** A create or rotation locks the tokens it hangs on with their `derived_from` chains and refuses when one
  of them is no longer live (401 `invalid_token` for the presenting token, also while a replica's cache still accepts it); a revocation locks
  the token's tree in one statement and runs the cascade in the next, which sees every child that committed while it waited
  ([service.go](../../internal/auth/token/service.go) `lineageCheck`, [revoke.go](../../internal/auth/token/revoke.go) `revokeTree`;
  `TestR_AUTH_029_ARevocationAndADerivationAtTheSameTime`, `TestR_AUTH_027_ARevokedTokenStillCachedMintsNothing`). Revoking all tokens of a
  principal locks the principal row a create locks, and first ends the command-line logins the person approved and no tool collected
  ([command-line-login.md](command-line-login.md#what-binds-the-token-to-the-person-who-started-the-login)).

## Tokens in the browser: the client setup page

The page **Set up client** of a repository, [client-setup.ts](../../web/src/app/features/setup/client-setup.ts) (R-UI-016, R-UI-122, Q-UI-74),
creates a token in place and turns the placeholder `{{token}}` of a setup answer into a pasted token, which is the one place where the UI handles a
token value it did not just receive from the creating call.

- **The server never fills a token.** The setup answer carries `{{token}}`, `${<ui.client_setup.token_env_var>}` or no authentication line, by the request's
  `credentials` (R-API-030). The templates have no field a token could come from (`formats.SetupData`), a `package`, `version` or `scope` in the
  shape of a token or with the text `{{token}}`, which a client would fill with the token, is refused with `422` instead of being echoed, and every snippet is checked for `qdr_(pat|sat|cit)_` and the Hub spelling `hf_qdr(pat|sat|cit)` before it is sent
  ([packages_api.go](../../internal/api/v1/packages_api.go); `TestR_API_030_ClientSetupNeverHoldsAToken`, 144 answers over every client, mode and
  caller). The addresses are built on the configured base URL, never on the `Host` of the request: without a base URL the operation answers `503`. The commands and files hold it unquoted, which is sound because its host is a DNS name or an IP address (R-OPS-005, Q-OPS-600). The browser replaces the placeholder in the component (`fillToken`, a literal replacement; `fillSnippet` does the same for the snippet's `marks`, which name the placeholder's place and are substrings of the checked content) and nowhere else.
- **A value of the request is data in the command a reader pastes** (R-API-030). The API writes a `package` or a `version` as one quoted word,
  or, inside a string or a file, only when it is plain (letters, digits and a few signs that end no string and begin no expansion); any other
  is `422`. A `scope` holds letters, digits and `. _ ~ + -`, and no value holds an invisible direction mark, so a command reads as it runs.
  Every shell install command of every format is run with a hostile package and version
  (`TestR_API_030_AHostileValueIsOneArgumentOfEveryInstallCommand`).
- **One owner, no copy.** A created or pasted value is a private signal of the page component. It is in no service, no URL and no
  `localStorage`, `sessionStorage` or IndexedDB (`client-setup.spec.ts` scans both storage areas); another repository or another client,
  and leaving the route, set it to `null`, and a creation whose answer arrives after such a change is revoked.
- **A created token goes into the variable, not into a file** (Q-UI-483). The page shows it once with the command
  `read -rs QUADER_TOKEN && export QUADER_TOKEN`, which reads it without echo and keeps it out of the shell's history, and the snippets
  keep the reference. A token is written into the snippets only when the reader pastes one under **More options**.
- **A pasted value is never sent.** It is checked in the browser for prefix, length, alphabet and the CRC-32 of the token format
  ([token-shape.ts](../../web/src/app/features/setup/token-shape.ts), the test vector of R-AUTH-022); a value that fails the check does not
  reach the snippets and no request is made for it. The check is no security measure: it catches a mistyped paste.
- **A created token is scoped and short-lived.** The page asks for a personal token with `read` on the chosen repository, optionally
  `read` and `deploy` on the setup answer's `publishTarget`, and the lifetime `ui.client_setup.token_ttl` (the answer's `tokenTtlSeconds`),
  through the ordinary token operation: the recent-authentication rule above applies, and the value is shown once.
  For a virtual repository the scope names only that repository, by its key; it reads the members' content through it by the rule of
  [permissions.md](permissions.md#a-token-scope-on-a-virtual-repository) (Q-AUTHZ-163, Q-AUTHZ-164), bounded by the owner's rights. The members are not
  written into the scope, so a reader without `repositories:read-config` can create a working token and no copied list goes stale. What that
  reach means for later membership changes, for cache fills and for the member keys a token learns is [H-326](permissions.md#h-326--a-token-scoped-to-a-virtual-repository-by-its-key-reaches-the-members-the-repository-has-when-it-is-used).
- **A file with a token leaves through a Blob URL** that is revoked right after the click.
- **The install command panel (R-UI-009) asks for `credentials=none`**, so a command copied from a package page cannot contain a token.
- **A guide never holds a token** (R-UI-049, R-API-053, R-API-070, Q-API-176). Its snippets are rendered by the setup's code with `credentials=env`, or
  `none` for an anonymous reader, so they hold the variable's reference or no authentication line; the reference in a section's text is
  rewritten the same way, every answer is checked for both spellings of a token before it is sent (`TestR_API_053_NoGuideHoldsAToken`), and
  kit check 8 refuses a format whose guide spells a credential in a code block. The guide tells readers never to commit a file that holds a
  token; that a downloaded file with a token can still be committed is [H-319](../spec/api-and-ui.md#h-319--a-configuration-file-that-holds-a-token-can-be-committed).
- **README HTML is bound, not trusted.** The README component ([package-readme.ts](../../web/src/app/views/packages/package-readme.ts),
  Q-UI-71) binds server HTML with `[innerHTML]` under Angular's sanitizer and the document's Trusted Types policy, removes a link target that
  is not a fragment, `http`, `https` or `mailto`, removes an image source that is not `https` or a path of this origin, and puts
  `rel="nofollow noopener noreferrer"` on every link that leaves Quader (`package-readme.spec.ts` carries the vectors). The server-side sanitizer
  of R-UI-008 is the first layer ([render.go](../../internal/packages/readme/render.go): goldmark, bluemonday with the allowlist, a pass for links, images,
  checkboxes and heading anchors; `TestR_UI_008_XSSCorpusRendersNothingExecutable`); this page describes the browser's part.
  One exception, for the binary's own text only: the manual (R-API-054) is rendered with `RenderLinked`, which turns its relative `.md`
  links into `help/<section>/<page>`, and the help page binds it with `pageLinks="help/"`, under which the component keeps a link that is a
  plain relative path of letters, digits, `/`, `_` and `-` with an optional fragment, and opens it with the router. READMEs and guides are
  bound without `pageLinks`, so their relative links are still removed (`TestR_API_054_LinkedRenderingResolvesRelativeLinks`); a model card
  resolves only its relative images, to stored files ([untrusted-markup.md](untrusted-markup.md)).

## Tokens of project and repository service accounts

An Owner of a project issues, sees and revokes the technical tokens of the service accounts of its project, addressed
`sa:<projectKey>/<name>`, and of its repositories, addressed `sa:<projectKey>/<repositoryKey>/<name>` (the principal name is stored
qualified, so two projects, two repositories and the instance may each hold a `partner`; [R-AUTHZ-026](../spec/authorization.md#r-authz-026--projects-for-delegated-administration),
[Q-AUTHZ-177](../spec/authorization.md#q-authz-177--what-a-project-administrator-may-do-with-service-accounts-and-their-tokens),
[R-AUTH-046](../spec/identity-and-authentication.md)).
The credential it uses is a session or a token with `admin: true`; the secret it issues is bounded by the token service itself, so the API,
the command and a test have the same rule (Q-AUTH-190):

| Property | Rule | Where |
|---|---|---|
| lifetime | never non-expiring (`Admin` stays false), at most the SAT maximum | `resolveLifetime` |
| scope | no `system` item and `admin: false`, else 422 `invalid_scope`; repository grants, `inherit` and an `endpoints` binding are allowed | `checkDelegated` in `prepareCreate` |
| repositories of the scope | only the account's project (a repository's account: its repository), named literally; a class, another project or a glob in the project part is 422 `invalid_scope`, for every issuer | `checkAccountScope` in `prepareCreate` |
| rotation by itself | never: `selfRotatable: true` is 422 at `/selfRotatable`, because each self-rotation gives the successor the original lifetime and the partner would renew the token for good (Q-AUTH-192) | `checkDelegated` |
| renewal | an Owner does not rotate; it revokes and issues a new secret with a scope and a lifetime it chooses, so it never holds a copy of a secret an administrator issued (Q-AUTH-419) | `technicalIssuer` in [technical_tokens_api.go](../../internal/api/v1/technical_tokens_api.go) |
| owner | an account of a project the caller owns, or of an active repository of it; a project the caller is no member of answers 404, a member who is no Owner 403, and an account of another project or an instance-wide one the plain 403 whether it exists or not; under a repository's route the name is the account's within that repository, so an account of another repository is not found (404), and a repository that is not active (being deleted) answers 404 | the project and repository routes; `principal.GetProjectServiceAccount`, `principal.GetRepositoryServiceAccount` |
| visibility | `GET /tokens`, `GET /tokens/{id}`, `DELETE /tokens/{id}`, the technical-token routes and `DELETE /projects/{projectKey}/service-accounts/{name}/tokens` reach the tokens of the project's and its repositories' accounts and no others; a token elsewhere answers 404; a rotation is not delegated | the token handlers; `Manager.ServiceAccountByRef` for the owner filter |
| audit | `token.created` and `token.revoked` carry `project` and the `technicalToken` of the secret; `technicaltoken.*` carry `project`, the account's `level` and, for a repository's account, `repository` | `insertTx`, `recordRevoked`, `technicalEvent` in [technical.go](../../internal/auth/token/technical.go) |

**Owner filter of the token list (verified, no leak).** `GET /tokens?owner=sa:<name>` or `sa:<projectKey>/<name>` by a caller without `tokens:read` is answered with the
caller's own tokens, never the named account's, unless the caller owns the account's project (`listOwner`). An account that does not exist
answers the same since 2026-12-23 ([Q-AUTH-699](../spec/identity-and-authentication.md#q-auth-699--the-owner-filter-answers-a-missing-account-as-a-foreign-one),
`TestR_AUTH_028_TheOwnerFilterTellsNoMissingAccountFromAForeignOne`); before, its empty list told it from a foreign one. A user whose list for an
account it does not administer shows its own personal tokens is the documented behaviour (R-AUTH-028, Q-AUTH-190), not a leak: it was
reported once because a test expected an empty list. Who sees which tokens: a holder of `tokens:read` (`admin`, `security-admin`) every token, filtered by
`owner`; an Owner of a project its own tokens and those of the accounts of that project; any other user its own tokens only; and a
caller through a token whose scope does not inherit only that token's line among its own tokens (Q-AUTH-199). The
pinning test is `TestR_AUTHZ_026_OwnerServiceAccountsAndTokens` (the list for another account is the caller's own, the administrator's
list is the account's alone, and another account's token answers 404 to the project Owner).

**Who learns an owner's administrator role.** A token answer carries `ownerIsAdmin` and a service account answer `isAdmin` only for a
caller who holds `identities:read`, whose user list shows the role anyway, and `ownerIsAdmin` also on the caller's own tokens; a
holder of `tokens:read` alone, or an Owner of a project reading its accounts, gets neither field
([Q-AUTH-428](../spec/identity-and-authentication.md#q-auth-428--the-administrator-role-of-a-token-owner-or-a-service-account-is-shown-only-to-a-holder-of-identitiesread-and-to-the-owner-itself);
`seesAdminRole` and `ownerRoles` in [tokens_api.go](../../internal/api/v1/tokens_api.go)). An authorization state that cannot answer
leaves the field out. Pinned by `TestR_AUTH_028_TheOwnersRoleIsShownOnlyWithIdentitiesRead`.

A project service account has no group, no role and only its project's policies, so what its token can reach is what the project's policies grant it
([Q-AUTHZ-175](../spec/authorization.md#q-authz-175--a-project-service-account-is-granted-by-its-projects-policies-only)).
A repository's service account has no group, no role and no policy: its rights are the actions stored with it on its own
repository (R-AUTHZ-039), so its token reaches that repository and nothing else, whatever the token's scope names; the scope
narrows those actions as it narrows every grant. [permissions.md](permissions.md#account-grants) holds the source. An account's token
reads as internal while the user who issued it is internal, and as external while that user is external or after it was deleted while
external ([Q-AUTHZ-430](../spec/authorization.md#q-authz-430--a-credential-reads-as-external-while-the-user-who-issued-it-is),
[visibility.md](visibility.md#what-a-leaked-credential-reads)); an external user issues none, an external Owner or administrator
included (`403 external_cannot_issue`,
[Q-AUTHZ-428](../spec/authorization.md#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)).

## CI tokens

A CI token (`qdr_cit_`) has the format, the hashing, the validation and the cache of every token; what differs is where it comes from and
what it carries ([R-CI-017](../spec/ci-federation.md#r-ci-017--ci-token-identity-presentation-and-revocation)):

| Property | Rule | Where |
|---|---|---|
| issuance | only `IssueCITx`, in the exchange's transaction: the row with `created_via` `ci-exchange`, the owner a mapping principal (kind `ci_mapping`, active, read `FOR SHARE`), the expiry the database clock plus the computed lifetime (at least 1 s, at most `auth.tokens.cit.max_ttl`), `token.created` with `ciIssuer`, `ciMappings` and the claim snapshot | [cit.go](../../internal/auth/token/cit.go) |
| lists | in no user's token list, because no user owns it, and with no per-principal limit; `GET /api/v1/tokens?type=cit` shows them to holders of `tokens:read`, the issuance records to the same holders | `IssueCITx`; [ci_issuances_api.go](../../internal/api/v1/ci_issuances_api.go) |
| the bundle | `ci_context` holds the frozen grants; the validator decodes it with `claims.DecodeFrozen` into the cache entry, and a missing, unknown-version or inconsistent bundle fails the request as a storage fault ([Q-CI-17](../spec/ci-federation.md#q-ci-17--how-a-ci-token-reaches-the-authorization-evaluator-at-use-time)) | `decodeCIContext` |
| presentation | `Authorization: Bearer`, HTTP Basic with any user name, `X-NuGet-ApiKey` on a push, as every token | the authentication stage |
| management API | refused with `403 ci_token_restricted` except `GET` and `DELETE /api/v1/tokens/current` and the repository-content operations; it cannot create a token (`derivation` refuses a CI parent too) | `ciGate`, `checkDerivation` |
| revocation | five causes, each in its transaction with the change of the area `auth`, so within `auth.revocation_bound` on every replica; `ci.token.revoked` with the cause for each, `token.revoked` as well for one by ID and for the token itself | [ci-federation.md](ci-federation.md#revocation) |

What a CI token may do with its grants, and how it owns package names, is [ci-federation.md](ci-federation.md#what-a-ci-token-can-do).
A CI system's own job token (`CI_JOB_TOKEN`, `GITHUB_TOKEN`, `System.AccessToken`) is never accepted in exchange for one: it has no
audience, so any service a job hands it to could replay it ([Q-CI-71](../spec/ci-federation.md#q-ci-71--a-pipeline-signs-in-with-its-jobs-oidc-id-token-only)).

## Links to a stored file

A link (`qdr_lnk_`) has the format of every token, a row of its own (`file_link`, by its SHA-256, sealed so its publisher is shown it again)
and one place it is read: the path of `/files/-/<link>/<name>`, where the stage reads nothing else. In a header it is an unknown token,
refused like a Bastion token before the cache and the table are asked. What it opens, its one refusal and its gaps are on
[file-links.md](file-links.md).

## Download grants

A download grant ([R-EP-021](../spec/endpoints.md#r-ep-021--download-grant-a-tokens-short-lived-url-for-a-client-that-sends-no-credential))
is a short-lived query on a URL a format hands out for a client that sends its token to the API and none to the files the API names. It
carries the token's ID and a MAC, never the token's secret, and no authority of its own: at use the request is the token's.

```mermaid
sequenceDiagram
    participant C as terraform init
    participant Q as Quader
    C->>Q: GET …/download (Bearer token)
    Q->>Q: Host.DownloadGrants().URL: MAC(host, path, qdr_exp, qdr_tid), MAC(the same, hash of the token)
    Q-->>C: archive URL ?qdr_exp&qdr_tid&qdr_sig
    C->>Q: GET archive URL (no credential)
    Q->>Q: first MAC and qdr_exp (no lookup)
    Q->>Q: the token's row by its ID: second MAC, then the token as presented
    Q-->>C: 200, or 401 invalid_grant
```

| Property | Rule | Where |
|---|---|---|
| key | HKDF-SHA-256 of the stored-secret key `<key ID>` with the info `quader download-grant v1`; the active key signs, every key of the ring verifies, so a rotation keeps outstanding grants | [downloadgrant](../../internal/auth/downloadgrant/grant.go) |
| bound to | the host name of the response base URL (lower case, no port), the escaped path, `qdr_exp`, `qdr_tid`; the query's other parameters are not covered. A second MAC covers the same and the SHA-256 of the token's secret, which its row holds, so whoever has a key of the ring and no copy of the database mints no grant ([Q-EP-11780](../spec/endpoints.md#q-ep-11780--a-grant-carries-two-macs-one-checked-without-a-lookup-one-over-the-tokens-stored-hash)) | `Signer.Verify`, `Grant.Binds` |
| lifetime | `server.download_grant_ttl` (300 s, at most an hour), or the route's own `DownloadGrantTTL` (at most 24 hours, [R-EP-023](../spec/endpoints.md#r-ep-023--a-grant-for-a-registry-tokens-request-with-a-routes-own-life)); never past the credential's expiry | `Signer.Mint` |
| minted for | a PAT, a SAT or a CI token presented through `Authorization` or the API-key header; a registry token's request only on a route that declares `RegistryTokenGrant`, for its own path and naming the token or Ollama key the registry token narrows (R-EP-023), a Hugging Face Xet token's on its reconstruction alone; never for a session, a certificate, a registry token elsewhere (whose ceiling it would drop) or a request a grant authenticated (so a grant cannot renew itself) | [formathost/grants.go](../../internal/formathost/grants.go) |
| at use | the first MAC and the expiry, without a query; then one read of the token's hash by its ID, the second MAC, and the presented token's path: the cache, the revocation bound, the throttle, the owner's status and groups now, the endpoint's token types and bindings | [grant.go](../../internal/auth/grant.go), `token.Service.CheckID` |
| refusals | every one `401 invalid_grant`, never anonymous; a refusal of the grant itself counts against the address; an expired grant on a route that takes the Xet token answers `403 invalid_grant` and counts nothing, so hf_xet asks for a new reconstruction ([huggingface.md](huggingface.md#xet-downloads)) | `byGrant` |
| logs | `qdr_sig` redacted by a fixed pattern, whatever `log.request.redact_query_params` holds; `qdr_tid` and `qdr_exp` stay | [redact.go](../../internal/observability/redact.go) |

## Tokens a command-line login mints

npm's web login and the device grant mint a PAT of the user who approved the login in a browser, at the client's poll, in the
transaction that consumes the approval (R-AUTH-034, R-AUTH-036): `created_via` `npm-web-login` or `device-login`, no description,
`auth.cli_login.token_ttl` (30 days) or the approver's shorter lifetime, capped by the personal token maximum at the offer and again at the
mint, the approver's own rights unless the approver narrows them, and no refresh token. Every rule of a PAT applies (the limit of active
tokens, `auth.tokens.pat.allowed_groups`, revocation, the last use); the approval checks them before it is recorded, so a login whose token
cannot be created is refused on the page. npm's legacy login mints nothing: it hands back the token typed as the password, and npm logout
revokes the token in its path, for whoever knows its value, with the reason `npm-logout`. Who takes part, the address binding and the user code are on
[command-line-login.md](command-line-login.md).

## Bastion tokens

A Bastion token (`qdr_bst_`) has the format, the hashing and the cache of every token and belongs to a Bastion registration, a principal that
holds no grant ([R-BAS-004](../spec/bastion.md#r-bas-004--bastion-registrations-and-the-bastion-token-on-the-main-installation),
[R-BAS-005](../spec/bastion.md#r-bas-005--what-the-bastion-token-can-do)). The whole page of the Bastion is [bastion.md](bastion.md); what
differs from the tokens above:

| Property | Rule | Where |
|---|---|---|
| presentation | refused on every route but the Bastion interface, as `Authorization: Bearer`, as the Basic password and as `X-NuGet-ApiKey`: `401 invalid_token` of an unknown token, counted against the client address, before the cache and the token table are asked (`TestR_BAS_005_ABastionTokenIsNoCredentialOnAnyOtherRoute` shows that no database call happens) | `Service.Check` ([validate.go](../../internal/auth/token/validate.go)) |
| `auth.token_types` | `bst` stops start-up and names the key: no list of accepted types can widen the rule | [endpoints.go](../../internal/config/endpoints.go) |
| issuance | an administrator holding `endpoints:write`, through `POST /api/v1/bastions/{name}/tokens` or `quader admin bastion token create`; always expires (`ttlSeconds` from 60 up to `auth.tokens.bst.max_ttl`, else `422 invalid_ttl`); at most `auth.tokens.max_active_per_principal.bst` unrevoked tokens per registration, counted under the lock of the registration's principal row; the value only in the answer | [bastion.go](../../internal/auth/token/bastion.go) |
| declaration | `quader migrate` stores the hash of the value a Secret holds for `bastions.declared` (R-BAS-127): no expiry, `created_via: configuration`, outside the limit; revoked (reason `rotated`) when the Secret holds another value, and valid again when the Secret brings it back (Q-BAS-468); not revoked on the API, by ID (`409 managed_by_config`) or by value (`202`, an administrator `409`), and no token is issued on the API beside it (Q-BAS-517): the values file rules it; only the migration Job mounts the Secret ([bastion.md](bastion.md#a-registration-the-configuration-declares), [H-2366](bastion.md#h-2366--a-declared-bastion-token-does-not-expire)) | [declared.go](../../internal/bastionmain/declared.go) |
| scope | none: what the token may do is fixed by its type; its scope column holds the default document and is never evaluated | `AuthenticateBastion` |
| management API | the token API neither lists nor reads nor revokes it (`404`); `/bastions/{name}/tokens` does, and `tokens:revoke` alone suffices to revoke one | [identity.sql](../../internal/meta/postgres/queries/identity.sql), [bastion_registrations_api.go](../../internal/api/v1/bastion_registrations_api.go) |
| validation on the interface | the replica's `auth_tokens` cache while the change log is fresh, then, unless the sending address is in throttled mode (asked after the cache, R-AUTH-038), `BastionTokenBySecret`; a rejected token counts against the address that sent it; a revoked or expired token logs `token.rejected` once an hour with the request's source, also after its registration was deleted (`bastion_deleted_token`, [Q-BAS-15533](../spec/bastion.md#q-bas-15533--the-tokens-of-a-deleted-registration-stay-known-as-revoked-in-a-table-of-their-own)); the last use records the Bastion's own address; a deleted registration and a revocation are in force within `auth.revocation_bound`; a disabled registration's token stays valid, its Bastion stopped by its configuration (R-BAS-133) | `AuthenticateBastion`; the last use is one value per token and does not show that every replica uses it ([R-BAS-006](../spec/bastion.md#r-bas-006--renewing-the-bastion-token-by-hand-with-an-overlap)) |
| events | `token.created` and `token.revoked` with `resource_type` `bastion` (the token as the resource, the registration and the token ID in the data), no value and no hash; `token.revoked` is journaled (R-HA-054) | [events_identity.go](../../internal/audit/events_identity.go) |

## Ollama keys

Ollama sends no token: its server signs the registry's token request with its own ed25519 key. A user registers the server's public key,
a row of `api_token` of the type `olk` with a personal token's rules
([R-AUTH-049](../spec/identity-and-authentication.md#r-auth-049--an-ollama-key-an-ollama-servers-public-key-as-a-users-credential),
[R-AUTH-050](../spec/identity-and-authentication.md#r-auth-050--ollamas-signed-token-request)). What differs from the tokens above:

| Property | Rule | Where |
|---|---|---|
| stored | the SHA-256 of the key's SSH wire blob as `secret_sha256`, the OpenSSH fingerprint as `hint`, the pasted line as `public_key`; no secret exists, the private half never reaches Quader | [ollamakey.go](../../internal/auth/ollamakey/ollamakey.go), `releaseKey` of [service.go](../../internal/auth/token/service.go) |
| presentation | read on `GET /v2/_token` alone, from `Authorization: <key blob>:<signature>` without a scheme; on every other route the value has no scheme the stage reads (`401 invalid_token`) | `PresentedFrom`, `Stage.byOllamaKey` of [stage.go](../../internal/auth/stage.go) |
| at use | a configured address (`server.base_url` or the endpoint's hosts), else `401`, uncounted (Q-AUTH-811); then the value, `ts` within 300 s and the signature over the URL the client built, without a query, counted against the address when they fail; then the key by its hash through the token cache, the endpoint's types (`olk`) and bindings, the owner now | `ollamakey.VerifyRequest`, `CheckSecretHash` |
| registration | a user with a recent sign-in or a PAT under the derivation rule; an active key of any user answers `409` naming nobody; an ended row of the same key is deleted in the registering transaction | [ollama_keys_api.go](../../internal/api/v1/ollama_keys_api.go) |
| issued for it | a registry token bound to the key (`tt` `olk`), checked by the key's hash on every request below `/v2/` | `bindable` of [registrytoken](../../internal/auth/registrytoken/token.go) |

A captured signed request yields a registry token for five minutes
([H-3117](../spec/identity-and-authentication.md#h-3117--a-signed-token-request-can-be-replayed-for-five-minutes)).

## The SCIM connector's token

The identity provider's SCIM requests carry a service-account token (`qdr_sat_`) of the SCIM connector, the service account `scim` that
holds no role and joins no group ([R-AUTH-039](../spec/identity-and-authentication.md#r-auth-039--scim-20-provisioning)); the whole page
is [scim-provisioning.md](scim-provisioning.md). What differs from the tokens above:

| Property | Rule | Where |
|---|---|---|
| presentation | admitted on `/api/v1/scim/v2/` alone as a bearer token of the connector; every other credential there answers `401`, another principal's token `403`; on every other route it is the token of an account with nothing | [service.go](../../internal/scim/service.go) |
| declaration | `quader migrate` stores the hash of the value `auth.scim.token_file` holds (`scim.token.existingSecret`): no expiry, `created_via: configuration`, the connector's one live token (issued ones are revoked with reason `rotated`); a new value replaces it, a removed declaration revokes it, a value that was revoked or expired stops the run; revoke, rotate and issue beside it answer `409 managed_by_config`; a revocation by value revokes it | [token/scim.go](../../internal/auth/token/scim.go), [migrate_scim.go](../../internal/app/migrate_scim.go) |
| issuance | the settings page's `POST /api/v1/settings/auth/scim/token` (`settings:write`, recent sign-in) with the lifetime of the service-account maximum; a second issue revokes the first; `quader admin scim token generate` prints a value for the Secret without a database | [scim_api.go](../../internal/api/v1/scim_api.go), [admin_scim.go](../../cmd/quader/admin_scim.go) |

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-19](../spec/identity-and-authentication.md#h-19--tokens-are-bearer-credentials): tokens are bearer credentials.
- [H-16](../spec/identity-and-authentication.md#h-16--idp-side-deactivation-without-scim): a deactivation at the identity provider does not reach Quader's tokens and sessions without SCIM, or for a user SCIM does not provision.
- [H-44](../spec/api-and-ui.md#h-44--credentials-displayed-in-the-browser-are-outside-quaders-control): credentials displayed in the browser are outside Quader's control.
- [H-319](../spec/api-and-ui.md#h-319--a-configuration-file-that-holds-a-token-can-be-committed): a configuration file that holds a token can be committed.
- [H-321](../spec/api-and-ui.md#h-321--an-anonymous-reader-learns-the-token-variables-name-from-the-guide-of-a-format): an anonymous reader learns the token variable's name from the guide of a format.
- [H-2961](terraform.md#h-2961--a-download-grant-works-for-whoever-holds-its-url-until-it-expires): a download grant works for whoever holds its URL until it expires.

### H-82 · Rejected credentials of one address are counted together

Component: the stage and the throttle. Subject: users behind a shared address (NAT gateway, build farm) or in one IPv6 `/64`
(a cloud subnet), which counts as one address. Dormant until many rejected credentials are counted from that address (what counts:
[R-AUTH-038](../spec/identity-and-authentication.md#r-auth-038--brute-force-protection-and-rate-limiting)). One stale token
that many jobs send counts once per replica and minute, apart from the two cases named under the throttle above, and a malformed one
counts nothing. The markers exempt only credentials validated within `recent_token_window`, so
colleagues whose tokens are not cached on the replica they reach and were not validated in that window get 429 until the count falls.
What makes it real: more than `failures_per_address` counted rejections per minute from one address, together with other users on it.

### H-85 · Group names from the login flow are applied as given

Component: `principal.PGProvisioner`, subject: group memberships of an OIDC user. Live for every provider. The provisioner
takes `LoginClaims.Groups` as the Quader group names that the provider's mapping rules produced and creates a missing group
with origin `oidc` when `CreateGroups` is set; it cannot tell a mapped name from a name the claim controls. A group that
carries an administrator role binding therefore gives that role to whoever the identity provider puts into the mapped
group, as the trust in the group-sync rules on [permissions.md](permissions.md#role-bindings-from-the-configuration) and the
security notes of the specification describe. What makes it real: a provider whose users can create or name groups themselves, with a rule
that maps such names onto a bound group.

### H-297 · A token on the setup page is readable by anything that runs in the page until the page is left

A created token is shown in the page (once, with a copy button) and a pasted one sits in a password field; both are in the document
until the user leaves the route or changes the repository or the client. The protection is the document's policy (no script without the response's
nonce, Trusted Types, [internal/webui/csp.go](../../internal/webui/csp.go)) and the component-local handling above. A browser extension,
a script that the policy lets through, and a shoulder surfer are outside it. Creating the token with the narrow scope and the short
lifetime of the page limits what such a reader gets.

### H-400 · A project Owner issues tokens up to the installation's limits

Component: `createProjectServiceAccountTechnicalToken`, `createRepositoryServiceAccountTechnicalToken` and their `…Secret` forms for an account of a
project or of one of its repositories. Subject: the token limits and the lifetime of the tokens of one project. Live for every
project that has an Owner. A secret issued by a project Owner is bounded by the installation's `auth.tokens.sat` maximum lifetime,
by `max_active_per_principal.sat` technical tokens with a live secret and by `max_technical_tokens_per_account` technical tokens per
account, as every service account's is. A project holds at most 1,000 service accounts, its repositories' included
([Q-AUTH-2030](../spec/identity-and-authentication.md#q-auth-2030--a-project-holds-at-most-1000-service-accounts)), so its technical tokens
are bounded by 1,000 times the limit per account; there is no smaller limit per project, no approval and no notice to an administrator of Quader
beyond the `technicaltoken.created` and `token.created` events (which carry `project`). A project Owner can therefore keep an
account's credentials alive for the full maximum by issuing a new secret when the old one ends, and can create a repository's
account and its tokens without an administrator, as long as it is an Owner. What makes it real: a project whose Owner is not trusted
to renew credentials. Taking the Owner role away, or disabling or deleting the Owner, stops further issue and ends nothing issued: a secret
the Owner issued, and saw once, stays valid until its expiry with the account's full rights, because it belongs to the account, not to its
issuer (`RemoveMember` in [members.go](../../internal/project/members.go) removes the membership only). The lever is to revoke the
account's secrets or to delete or disable the account, which an Owner or an administrator of Quader does.
