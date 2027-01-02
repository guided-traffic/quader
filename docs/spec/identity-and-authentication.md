# Identity and authentication

Status: built. The command-line login (R-AUTH-034, R-AUTH-035, R-AUTH-036) has its approval pages in R-UI-004.

This page specifies how Quader establishes who is calling. It covers the browser login of humans
through OpenID Connect, the server-side UI session, the local administrator, and the
principals Quader knows: users with their `external` flag, groups, service accounts and the anonymous user. It also
covers
the credentials Quader issues itself (personal, service-account and CI tokens per INV-8) and
how every package client and API caller presents them.

The neighbouring pages own the rest:

- What an authenticated principal may do is in [authorization.md](authorization.md).
- How a GitLab job exchanges its ID token for a `qdr_cit_` token is in
  [ci-federation.md](ci-federation.md).
- Where audit events are stored and queried is in
  [operations-and-observability.md](operations-and-observability.md).
- The npm and NuGet endpoints that carry the credentials are in [formats/npm.md](formats/npm.md)
  and [formats/nuget.md](formats/nuget.md).
- Management API conventions (errors, paging, OpenAPI) and the UI screens are in
  [api-and-ui.md](api-and-ui.md).

Covers: this page draws on these catalog pages:

- [identity-and-access.md](../features/identity-and-access.md): users, groups, the anonymous
  user and the security settings.
- [authentication-providers.md](../features/authentication-providers.md): the login model, OpenID
  Connect single sign-on, SCIM, anonymous access, the session, the profile and command-line login.
- [access-tokens.md](../features/access-tokens.md): the token model, scopes, lifetime, operations
  and presentation.
- The matching operations of [api-admin-operations.md](../features/api-admin-operations.md).
- The client-credential entries of [formats/npm.md](../features/formats/npm.md) and
  [formats/nuget.md](../features/formats/nuget.md).
- The identity part of the audit entries in
  [operations-and-monitoring.md](../features/operations-and-monitoring.md).

## Overview

| Credential | Held by | Obtained through | Presented as | Lifetime (proposed) |
|---|---|---|---|---|
| UI session | user, local administrator | OIDC login (R-AUTH-006), local form (R-AUTH-014) | `__Host-qdr_session` cookie | idle 1 h, absolute 12 h |
| `qdr_pat_…` | user | UI or API (R-AUTH-027), npm web login (R-AUTH-034), device login (R-AUTH-036) | Bearer, Basic password, NuGet API key | default 90 days, maximum 365 days |
| `qdr_sat_…` | service account | administrator API or `quader admin` (R-AUTH-015, R-AUTH-027) | same | default 90 days, maximum 365 days |
| `qdr_cit_…` | CI identity mapping | CI exchange ([ci-federation.md](ci-federation.md)) | same | at most 6 h |

```text
 browser ──/auth/oidc/{p}/start──► IdP ──code──► /auth/oidc/{p}/callback ──► ui_session ──► __Host-qdr_session cookie
                                                     │ JIT user, group sync
 browser (session) ──POST /api/v1/tokens──────────────────────────────────► api_token (PAT, hash only)
 npm login ──/-/v1/login──► approval page (session) ──► poll doneUrl ──────► api_token (PAT)
 GitLab job ──POST /api/v1/auth/oidc/token──────────────────────────────────► api_token (CIT)   [ci-federation.md]
 any client ──Bearer | Basic(any:token) | X-NuGet-ApiKey──► R-AUTH-001 pipeline ──► principal + scope ──► authorization.md
```

Conventions on this page:

- Durations in YAML use Go duration syntax (`720h`).
- API error bodies follow [api-and-ui.md](api-and-ui.md). The error `code` values named here are
  part of the contract.
- Paths are relative to the external base URL (R-AUTH-003). `https://quader.test` is the
  example host in acceptance criteria.

**Replicas.** The Kubernetes Service hands every request to a random `web` replica (INV-12), and a
node drain removes replicas at any time. Every flow on this page therefore works when its
consecutive requests reach different replicas. Its state lives in PostgreSQL, and Valkey never
decides who a caller is: it carries change messages and the cluster-wide counters and throttle
exemption markers of R-AUTH-038. Its loss costs nothing but per-replica limits and a narrower
throttle exemption (INV-3, INV-18). R-AUTH-042 maps every piece of state, and R-AUTH-043 assigns
the background work to the `worker` role.

## Request authentication

### R-AUTH-001 · Credential sources and precedence
Priority: **MVP** · Covers: AUTHN-001, TOK-001, TOK-033, TOK-034

Every HTTP request on the client listener passes one authentication stage before routing to a
handler. The stage yields exactly one of three results:

- an authenticated principal (kind, ID, name) together with the credential that proved it (type,
  token ID or session ID, scope);
- the anonymous principal (R-AUTH-037);
- a rejection.

The certificate subject of item 4 below is an authenticated result without a principal row (kind `certificate`, its subject, issuer
and serial in place of an ID; [formats/clamav.md](formats/clamav.md) R-CLAMAV-010).

Handlers and [authorization.md](authorization.md) receive only this result. They never parse
credentials themselves.

The stage MUST select the credential in this order and MUST evaluate only the first one present:

1. **NuGet API key.** This applies only on the NuGet push, delete and relist endpoints that
   [formats/nuget.md](formats/nuget.md) marks as API-key endpoints. Selection follows R-AUTH-033.
   An endpoint is one by the declaration of its route (`Route.APIKey`,
   [architecture.md](architecture.md) R-ARCH-008, Q-ARCH-266); the stage, which runs before the
   dispatcher, learns it from the dispatcher's own match of the request (Q-AUTH-186).
2. **`Authorization` header.** Either `Bearer <token>` ([RFC 6750](https://www.rfc-editor.org/rfc/rfc6750)
   §2.1) or `Basic base64(<any username>:<token>)`
   ([RFC 7617](https://www.rfc-editor.org/rfc/rfc7617)). The Basic username is recorded for
   diagnostics and is otherwise ignored (INV-8). On the routes below `/v2/` a `Bearer` value with the
   prefix `qdr_rgt_` is a registry token of the OCI token service ([formats/oci.md](formats/oci.md)
   R-OCI-005): the stage verifies its MAC, its expiry and its endpoint without any lookup, and then the
   Quader token it was issued for exactly as if that token were presented, with the endpoint's rules
   (R-AUTH-023, R-EP-010). On a route that declares `Route.XetToken` (the Hugging Face CAS routes,
   [formats/huggingface.md](formats/huggingface.md) R-HF-029) such a `Bearer` value is accepted only as a
   registry token of the kind Xet, verified the same way; below `/v2/` a Xet token is refused. Everywhere
   else, and as a Basic password, `qdr_rgt_` is no Quader token and is rejected without a lookup. A route may declare one more form (`Route.AuthScheme`, [architecture.md](architecture.md) R-ARCH-008,
   [ADR-693](../decisions.md#adr-693--a-route-names-the-authorization-scheme-it-reads-and-the-format-contract-rises-to-27)), read
   there with the checks of a `Bearer` token and learned from the dispatcher's own match, as for the API key; everywhere else that
   form is no Quader token and is rejected without a lookup:

   | Form | Declared by | Method |
   |---|---|---|
   | `Token <token>` | every route of Ansible Galaxy ([formats/ansible.md](formats/ansible.md) R-ANS-006, Q-ANS-4) | `galaxy_token` |
   | `<token>` without a scheme, the whole value | every route of Cargo ([formats/cargo.md](formats/cargo.md) R-CARGO-009); RubyGems' push, yank, signin and owners ([formats/rubygems.md](formats/rubygems.md) R-GEMS-008) | `bare_token`, whichever format ([ADR-740](../decisions.md#adr-740--the-bare-tokens-method-is-bare_token-and-the-bastion-reads-it-on-the-paths-of-every-format-that-declares-it)) |

   A value without a scheme passes the syntax step before any lookup, as every token does ([Q-AUTH-693](#q-auth-693--a-value-without-a-scheme-is-the-token-only-where-the-route-declares-it-and-its-syntax-comes-first)). On a route that declares the Hub spelling (`Route.HubTokenSpelling`, every
   route of the Hugging Face format, [formats/huggingface.md](formats/huggingface.md) R-HF-009) a `Bearer`
   token or Basic password `hf_qdr<type><rest>` is the Quader token it spells (R-AUTH-022, ADR-368), learned
   from the dispatcher's own match; everywhere else it is no Quader token and is rejected without a lookup.
   Without the header, a query that carries a parameter of a download grant (`qdr_exp`, `qdr_tid`, `qdr_sig`) makes the grant the
   credential, before the session cookie: on a route that declares it (`Route.DownloadGrant`, learned from the dispatcher's own match)
   the stage verifies it and checks the token it names as a presented token, with the method `grant`
   ([endpoints.md](endpoints.md) R-EP-021); on every other route it is rejected with 401 `invalid_grant`
   ([Q-AUTH-680](#q-auth-680--a-download-grant-ranks-between-authorization-and-the-session-cookie)).
3. **Session cookie** `__Host-qdr_session` (Q-AUTH-2). It is accepted on `/api/v1/…` for every
   method, with the CSRF rules of R-AUTH-012. On `/files/…` it is accepted for `GET` and `HEAD`, and for `PUT` and
   `DELETE` under the same CSRF rules, because the UI's deploy dialog and item actions use them
   ([api-and-ui.md](api-and-ui.md) R-API-006, R-UI-012). On `/api/<format>/…` it is accepted for
   `GET` and `HEAD` only, and never on an API-key endpoint, whatever its method (Q-AUTH-187). On the documentation site
   `/docs/…` it is accepted for `GET` and `HEAD`, so a signed-in reader passes its gate, and an ended session's refusal is the site's
   page "Your session has ended" ([api-and-ui.md](api-and-ui.md) R-API-054).
   Everywhere else it is ignored, below `/v2/` for every method included (registry clients hold no
   session, [formats/oci.md](formats/oci.md) R-OCI-004), and so is it on
   `GET /api/v1/auth/login-options`, which the sign-in screen reads (Q-AUTH-177).
4. **Client certificate.** Only on an endpoint with `auth.client_certificates: true`, whose listener verified the connection's
   certificate against its `tls.client_ca_file` ([endpoints.md](endpoints.md) R-EP-010): the certificate subject, which has no
   principal row and is decided by a fixed rule ([authorization.md](authorization.md) R-AUTHZ-002,
   [formats/clamav.md](formats/clamav.md) R-CLAMAV-010). On every other endpoint a client certificate is no credential.
5. **No credential.** The request becomes anonymous if R-AUTH-037 allows it; otherwise it is
   unauthenticated.

**The link route** (`GET` and `HEAD` of `/files/-/<link>/<name>`, [storage.md](storage.md) R-STOR-113) has one source of its own: the
link in its path, a token of the type `lnk`. The sources above are not read there, valid or not, and a link that opens nothing is no 401:
it is the link subject without a file, which the route answers with its one refusal. Its failures count on the address like any credential's
(R-AUTH-038).

**npm's login** likewise carries its credential itself, so the sources above are not read at its start, its poll, its legacy login and its
logout (R-AUTH-034, R-AUTH-035): each is decided as a request without a credential, whatever token line the client keeps for the registry
([Q-AUTH-8170](#q-auth-8170--on-a-route-of-npms-login-the-authorization-header-is-no-credential)).

**Terraform's login** begins at two addresses a client or its browser reaches with an old credential
([Q-AUTH-13850](#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)). At the discovery document of the host's
root a valid token decides, and one the stage refuses is counted as refused and leaves the request without a credential, where the endpoint
offers the login. The browser's `GET /api/v1/auth/code/authorize` reads no credential at all (`x-quader-credentials: ignored`,
[api-and-ui.md](api-and-ui.md) R-API-087).

Normative rules:

- If the selected credential is invalid (malformed, unknown, expired, revoked, or belonging to a
  disabled principal), the request MUST be rejected with 401 (R-AUTH-002). It MUST NOT fall
  through to a lower-ranked source or to anonymous. The one exception is the discovery document above.
- **The one request that takes a refused session cookie away.** When the session cookie is the selected credential and names no
  live session, the 401 `session_expired` of `GET` and `HEAD` `/api/v1/auth/whoami?forgetEnded=true`, which the UI sends only once
  the person has chosen to go on without a session (R-UI-004), also clears `__Host-qdr_session` and `__Host-qdr_csrf` with the two
  `Set-Cookie` lines of the sign-out (R-AUTH-013) and carries `Cache-Control: no-store`. Every other request, the `whoami` of a
  page's load included, answers `session_expired` and sets no cookie, so no answer the browser did not ask for can remove the
  cookie a sign-in in another tab has just set. The request stays a rejection on every route, that one included; the next
  request of the browser carries no cookie and is decided as one without a credential (item 4). On an endpoint that does not
  accept the session cookie, on a replica without sessions and where a token is the selected credential, the cookie is not read
  and nothing is cleared ([Q-AUTH-410](#q-auth-410--whoami-takes-the-cookie-of-an-ended-session-away-every-other-route-leaves-it) to
  [Q-AUTH-414](#q-auth-414--every-replica-answers-the-same-the-endpoint-rule-decides-first)). Besides that request, the sign-out
  clears an ended session's cookie, the next sign-in replaces it, and the browser drops it when its browsing session ends (the
  cookie has no `Max-Age`, R-AUTH-010); until then it opens nothing, since every reader of the cookie validates it first.
- `Bearer` and Basic credentials MUST be Quader tokens (R-AUTH-022), or, as `Bearer` below `/v2/`, registry
  tokens (item 2). Any other value MUST be rejected without a database lookup; so MUST a registry token
  whose MAC, expiry or endpoint does not verify. This covers identity-provider access tokens and ID tokens,
  JWTs in general, CI systems' native job tokens ([ci-federation.md](ci-federation.md) R-CI-022 is withdrawn),
  and passwords, including the local administrator's password.
- **Endpoint rules.** After selecting the credential, the stage applies the rules of the endpoint
  the request arrived on ([endpoints.md](endpoints.md) R-EP-010): the session cookie is evaluated
  only on an endpoint whose surface holds `ui` (the default endpoint) and is ignored elsewhere; a
  token type the endpoint does not accept is rejected with 401 `invalid_token` without a database
  lookup; a token bound to other endpoints, or an unbound token where the endpoint accepts only
  bound ones, is rejected with 401 `invalid_token`; and an endpoint with `auth.anonymous: false`
  makes no request anonymous but, where its surface holds `ui`, those of the sign-in (R-AUTH-037). With the default endpoint's defaults, every rule of this requirement
  stays as written.
- Tokens in query parameters (`?access_token=`) MUST NOT be accepted
  ([RFC 6750](https://www.rfc-editor.org/rfc/rfc6750) §2.3 discourages them; they leak into logs). A download grant is no token: it
  carries a MAC and the token's ID, never its secret, lives minutes, and is read only where a route declares it (R-EP-021).
  Below the prefix of a format that names the parameter its clients have carried a credential in (`Descriptor.QueryCredential`:
  ovsx's `token`, [formats/vsx.md](formats/vsx.md) Q-VSX-112), a request whose query names it is refused with 401
  `credentials_required` and the challenge before any credential is read, its header included, on an endpoint that admits anonymous
  requests. A Bastion's forward and a request to an endpoint without anonymous requests are decided by their header: there the client
  could not learn that the header suffices (H-4685).
- **Exchange endpoints.** These routes take a GitLab ID token as request input:
  - the CI exchange `POST /api/v1/auth/oidc/token` (INV-10);
  - from P1, the npm trusted-publishing exchange, both at the host root,
    `POST /-/npm/v1/oidc/token/exchange/package/{name}`, and below every npm registry URL,
    `POST /api/npm/{projectKey}/{repoKey}/-/npm/v1/oidc/token/exchange/package/{name}`
    ([formats/npm.md](formats/npm.md) R-NPM-022, Q-NPM-1);
  - ovsx's trusted-publishing exchange below every VS Code extension repository,
    `POST /api/vsx/{projectKey}/{repoKey}/api/-/trusted-publishing/token`, whose JSON body carries the ID token as `token`
    ([formats/vsx.md](formats/vsx.md) R-VSX-027, Q-VSX-105).

  - from P1, the token service of the OCI registry, `GET` and `POST /v2/_token`
    ([formats/oci.md](formats/oci.md) R-OCI-004, Q-OCI-51): its input is a Quader token, which the
    token service presents to this stage itself from the `Authorization` header or from the password
    of the OAuth 2.0 form, so the stage applies every rule of this requirement to it.

  That ID token is not a credential for this stage, and the endpoints themselves are
  unauthenticated. The npm routes receive it as `Authorization: Bearer <ID token>`, the header npm,
  pnpm and Yarn send there (R-NPM-022). On `POST` to
  these exact routes the stage MUST NOT evaluate the `Authorization` header: the request reaches
  the handler as unauthenticated, and the rule above that rejects every non-token `Bearer` value
  with 401 does not apply. The handler validates the ID token exactly as the CI exchange does
  ([ci-federation.md](ci-federation.md) R-CI-004). The header is still redacted in logs (below).
- A storage outage during validation MUST answer 503, not 401, so clients do not discard or
  re-prompt for working credentials.
- Valkey being unavailable or emptied MUST NOT turn a rejection into an acceptance, and MUST NOT
  delay a revocation. It removes the fast path of change messages, turns the limits of R-AUTH-038
  into per-replica shares, and narrows the throttle exemption to the replica's own cache, nothing
  else (R-AUTH-023, R-AUTH-038, R-AUTH-042).
- The request log and every other log MUST redact the following before writing: the
  `Authorization` header, the `X-NuGet-ApiKey` header, the `__Host-qdr_session`,
  `__Host-qdr_csrf`, `__Host-qdr_oidc_binding` and `__Secure-qdr_oidc_flow_*` cookies, every substring matching a token
  pattern of R-AUTH-022, in either spelling, in paths and query strings, the value of a download grant's `qdr_sig` (R-EP-021), and the path segment after `/auth/cli/`. npm logout carries the token in the path
  (R-AUTH-035), and the npm web-login poll URL carries the poll secret there (R-AUTH-034).

Acceptance criteria:

- Run `curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $PAT" https://quader.test/api/v1/auth/whoami`.
  It prints `200`. With a `__Host-qdr_session` cookie of another user added to the same request,
  `whoami` still names the token owner.
- Use a valid ID token issued by the configured IdP for Quader's client as `Bearer`. The
  request gets 401 with `error="invalid_token"`, and no token-table query is executed (asserted
  in an integration test through a query counter).
- Send an expired PAT on a repository that anonymous may read. The request gets 401, not the
  anonymous response.
- A GitLab ID token whose mapping grants `deploy` on `@acme/ui`, sent as
  `Bearer` to `POST /-/npm/v1/oidc/token/exchange/package/@acme%2Fui` and to
  `POST /api/npm/web/npm-all/-/npm/v1/oidc/token/exchange/package/@acme%2Fui`, gets 201 with a
  `qdr_cit_` token on both routes. The same ID token as `Bearer` on `GET /api/npm/web/npm-all/@acme%2Fui`
  gets 401 `invalid_token` without a token-table query.
- Grep the request log after the whole acceptance suite has run. It contains no `qdr_pat_`,
  `qdr_sat_` or `qdr_cit_` substring followed by more than 4 characters.
- With the cookie of an ended session,
  `curl -si -H "Cookie: __Host-qdr_session=$ENDED" 'https://quader.test/api/v1/auth/whoami?forgetEnded=true'` answers 401
  `session_expired` with `Cache-Control: no-store` and the two lines
  `Set-Cookie: __Host-qdr_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax` and
  `Set-Cookie: __Host-qdr_csrf=; Path=/; Max-Age=0; Secure; SameSite=Strict`; a malformed cookie gets the same answer. The same
  cookie on `GET /api/v1/auth/whoami` without the parameter and on `GET /api/v1/formats` answers 401 `session_expired` without a
  `Set-Cookie` line, and without the cookie the same request answers 200 where something is `public`. Unit tests:
  `TestR_AUTH_002_WhoamiClearsAnEndedSessionsCookieOnlyWhenAsked` in
  [stage_whoami_test.go](../../internal/auth/stage_whoami_test.go).

### R-AUTH-002 · Authentication failures and challenges
Priority: **MVP** · Covers: TOK-033, TOK-034, PKG-NPM-007, PKG-NUGET-016

- An unauthenticated request for a protected resource MUST get 401, as MUST a request with a
  rejected credential, but at the discovery document where Terraform's login begins
  ([Q-AUTH-13850](#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)).
  403 and 404 are decisions of [authorization.md](authorization.md) for
  authenticated principals only. Package clients send configured credentials only after a 401.
- The 401 challenge MUST follow the endpoint family:

| Endpoint family | `WWW-Authenticate` |
|---|---|
| `/api/v1/…` | `Bearer realm="quader"`, plus `error="invalid_token"` when a token was presented and rejected ([RFC 6750](https://www.rfc-editor.org/rfc/rfc6750) §3) |
| `/api/<format>/…`, `/files/…` | `Basic realm="quader"`. Format pages may add challenges. The npm endpoints MUST NOT include the token `otp` (PKG-NPM-012 is not implemented). |
| `/v2/…` (P1, [formats/oci.md](formats/oci.md) R-OCI-004) | `Bearer realm="<base>/v2/_token",service="<host>"`, plus `scope="repository:<name>:<actions>"` on a repository route and `error="invalid_token"` for a rejected credential; the token service `/v2/_token` itself answers `Basic realm="quader"` |
| Every other route, and every request that carries Fetch Metadata headers (`Sec-Fetch-Mode` or `Sec-Fetch-Dest`) | `Bearer realm="quader"`: a browser answers a Basic challenge with its native login dialog instead of Quader's sign-in screen, and package clients send no Fetch Metadata (Q-AUTH-173) |

- The error body carries one `code`:

| Code | Meaning |
|---|---|
| `credentials_required` | No credential, and anonymous access is off or insufficient |
| `invalid_token` | Malformed, unknown, expired or revoked token; the response does not say which |
| `session_expired` | The session cookie names no live session: malformed, unknown, ended, or of a disabled user; the response does not say which. On `whoami?forgetEnded=true` the answer also clears the cookie (R-AUTH-001, Q-AUTH-410) |
| `principal_disabled` | The token is valid but its owner is disabled |
| `reauthentication_required` | See R-AUTH-011 |

  Expired and revoked tokens are distinguished only in the audit event (R-AUTH-041), not in
  the response.

Acceptance criteria:

- `curl -si https://quader.test/api/nuget/web/nuget-all/v3/index.json` with anonymous access off
  returns 401 with `WWW-Authenticate: Basic realm="quader"`. `dotnet restore` against that
  source with credentials in `nuget.config` then succeeds, which proves the client answers the
  challenge.
- No response on an npm endpoint contains `otp` in `WWW-Authenticate` (contract test over all
  npm routes).
- A browser request without a credential to `/files/…` or to `/favicon.ico` gets 401 with
  `WWW-Authenticate: Bearer realm="quader"`, never Basic, so no browser shows a login dialog.

## OpenID Connect login

### R-AUTH-003 · External base URL and redirect URIs
Priority: **MVP** · Covers: AUTHN-002, OPS-051

- OIDC login MUST NOT start unless the external base URL (`server.base_url`, owned by
  [architecture.md](architecture.md)) is configured. If a provider is configured without a base
  URL, startup MUST fail with a configuration error.
- The base URL MUST be `https`. The one exception is a loopback host, used in tests.
- Every URL that Quader registers at or sends to an IdP MUST be derived from the base URL and
  never from the request's `Host` or `X-Forwarded-*` headers:

| URL | Value |
|---|---|
| Redirect URI | `<baseURL>/auth/oidc/<providerId>/callback` |
| Post-logout redirect URI | `<baseURL>/ui/logged-out` |

- Each provider has its own redirect URI. This is the mix-up defense of
  [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.4.2.2.

Configuration:

```yaml
server:
  base_url: https://quader.example.com  # example
```

Acceptance criteria:

- With provider `corp`, `curl -si https://quader.test/auth/oidc/corp/start -H 'Host: evil.test'`
  answers 302. The `redirect_uri` in the Location header is
  `https://quader.test/auth/oidc/corp/callback`.

### R-AUTH-004 · Provider configuration and discovery
Priority: **MVP** · Covers: AUTHN-007, AUTHN-008

- Login providers are configured only in the YAML file (INV-15), never in PostgreSQL (decided
  in Q-AUTH-1). This covers the whole provider entry: connection, client secret reference,
  claim mapping and gates (R-AUTH-007) and group rules (R-AUTH-008). No API or
  configuration-as-code document creates or changes a provider; a change takes effect with a
  rollout of the replicas.
  Any number of providers is allowed. `auth.oidc.providers` is a map keyed by the provider ID
  (Q-AUTH-30). Each needs:
  - `id`, the map key: matches `^[a-z0-9][a-z0-9-]{0,31}$` and is part of the redirect URI;
  - `display_name`;
  - `issuer`: `https`, or loopback in tests; at most 2,048 bytes;
  - `client_id`;
  - the client authentication.
- The client secret MUST be read from a file (`client_secret_file`) or an environment variable,
  never written inline (INV-15). Quader MUST re-read the file when its modification time
  changes, so that rotating the Kubernetes Secret needs no restart.
- Client authentication at the token endpoint supports `client_secret_basic` (the default),
  `client_secret_post`, and `none`. `none` is for a public client that relies on PKCE alone.
  `private_key_jwt` is deferred.
- Discovery follows [OpenID Connect Discovery 1.0](https://openid.net/specs/openid-connect-discovery-1_0.html)
  §4:
  - Each replica that serves the client listener (`web`, and `all` in the local profile) fetches
    `<issuer>/.well-known/openid-configuration`. A `worker` replica serves no login and loads no
    provider (R-AUTH-042). The `issuer` in the document MUST be identical to the configured issuer
    (§4.3), or the provider is unusable.
  - The document is refreshed every `discovery_refresh`.
  - JWKS are fetched from `jwks_uri` and cached. An ID token with an unknown `kid` triggers at
    most one JWKS refetch per provider and replica per 60 s. Each replica keeps its own copy, so
    right after a provider starts signing with an unpublished key, one replica may reject a login
    that another accepts, for at most that throttle ([architecture.md](architecture.md)
    R-ARCH-032); the user retries the login.
  - Every call to a provider (discovery, JWKS, token endpoint, userinfo) goes through the outbound
    client of [architecture.md](architecture.md) R-ARCH-022 with a 10 s timeout. A JWKS refetch
    for an unknown `kid` runs inside the callback that needs it (R-AUTH-006 step 7) and is bounded
    by the same timeout.
- If the discovery document advertises `code_challenge_methods_supported` without `S256`,
  configuration MUST be rejected. A provider that omits the field is accepted.
- A provider whose discovery fails MUST NOT block startup or readiness. Its login button is
  shown disabled with the error, discovery is retried with backoff (at most 5 min), and package
  traffic and local administrator login keep working.
- `extra_auth_params` may add authorization request parameters, for example `kc_idp_hint` or
  `domain_hint`. It MUST NOT override `response_type`, `client_id`, `redirect_uri`, `scope`,
  `state`, `nonce`, `code_challenge` or `code_challenge_method`; such keys are rejected at
  startup.
- `GET /api/v1/settings/auth` (R-AUTH-040) lists each provider read-only: `id`, `displayName`,
  `issuer`, the discovery status, and the last error with its time. The client secret is never
  listed.

Configuration:

```yaml
auth:
  oidc:
    providers:
      corp:                                        # example: the provider ID (Q-AUTH-30)
        order: 0                                   # default (proposed); sorts the login buttons, then the ID
        display_name: Corporate SSO                # example
        issuer: https://login.example.com/realms/acme  # example
        client_id: quader                         # example
        client_secret_file: /var/run/secrets/quader/oidc-corp/client-secret  # example
        client_auth_method: client_secret_basic    # default (proposed)
        scopes: [openid, profile, email]           # default (proposed); add the scope that releases groups, e.g. "groups"
        extra_auth_params: {}                      # default (proposed)
        allowed_signing_algs: [RS256, PS256, ES256]  # default (proposed); supported: RS256, RS384, RS512, PS256, PS384, PS512, ES256, ES384 (Q-AUTH-31)
        trusted_audiences: []                      # default (proposed)
        clock_skew: 60s                            # default (proposed)
        max_id_token_age: 10m                      # default (proposed)
        use_user_info: true                        # default (proposed)
        discovery_refresh: 24h                     # default (proposed)
        rp_initiated_logout: true                  # default (proposed)
```

The claim, provisioning and group keys of the same provider entry are in R-AUTH-007 and
R-AUTH-008.

Acceptance criteria:

- Start a replica whose provider issuer is unreachable. `/readyz` turns ready, the login-options
  response shows the provider as unavailable, and `npm install` with a PAT succeeds.
- Configure an issuer whose discovery document returns a different `issuer`. The provider is
  marked unusable, and a log record names the mismatch.
- Rewrite the secret file. The next token request uses the new secret without a restart, as
  observed at a test IdP.

### R-AUTH-005 · Authorization request with PKCE, state and nonce
Priority: **MVP** · Covers: AUTHN-009, AUTHN-011

`GET /auth/oidc/{providerId}/start?return_to=<path>` starts a login. No credential is needed. The
endpoint is rate-limited per R-AUTH-038.

**Generation.** Quader MUST generate the following with `crypto/rand`:

- `state`: 32 bytes, base64url;
- `nonce`: 32 bytes, base64url;
- the PKCE `code_verifier`: 32 bytes, base64url, 43 characters
  ([RFC 7636](https://www.rfc-editor.org/rfc/rfc7636) §4.1);
- `code_challenge`: `BASE64URL(SHA256(code_verifier))`, sent with `code_challenge_method=S256`
  (§4.2).

PKCE is always on and `plain` is never used ([RFC 9700](https://www.rfc-editor.org/rfc/rfc9700)
§2.1.1, §4.8).

**Authorization request.** It follows
[OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html) §3.1.2.1 with:

- `response_type=code`, `client_id`, `redirect_uri` (R-AUTH-003), `scope`;
- `state`, `nonce`, `code_challenge`, `code_challenge_method`;
- the configured `extra_auth_params`.

**Browser binding.** The flow is bound to the browser by the cookie `__Host-qdr_oidc_binding`,
whose value is 32 random bytes:

- attributes `Secure; HttpOnly; SameSite=Lax; Path=/; Max-Age=600`, without `Domain`. The
  `__Host-` prefix (Q-AUTH-2) requires `Path=/`; it stops a sibling subdomain from planting an
  attacker's binding value, which would otherwise reopen login CSRF;
- an existing valid value is reused, so parallel logins in several tabs do not overwrite each
  other.

This is the CSRF defense of [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.7.

**Flow state (Q-AUTH-611).** No row is written. The state of the flow travels sealed in a cookie the browser holds, one per
flow, so parallel logins in several tabs keep their own:

| Part | Rule |
|---|---|
| Name | `__Secure-qdr_oidc_flow_` and 16 characters of the base64url SHA-256 of `state` |
| Attributes | `Secure; HttpOnly; SameSite=Lax; Path=/auth/oidc/{providerId}/callback; Max-Age=600`, without `Domain`. `Lax` lets the provider's top-level redirect carry it; the path keeps every other request from carrying it |
| Value | `<key id>:<base64url of nonce, AES-256-GCM ciphertext and tag>`, under the key the key ring derives for the HKDF info `quader oidc flow v1` ([architecture.md](architecture.md) R-ARCH-021), with the SHA-256 of `state` as additional data |
| Sealed content | the provider, the SHA-256 of the binding, the PKCE verifier, the SHA-256 of the nonce, the purpose, the session of `purpose=reauth`, `return_to`, and the expiry 10 minutes after the start, which the callback checks |

```mermaid
sequenceDiagram
    participant B as Browser
    participant Q as Quader (any replica)
    participant P as Provider
    B->>Q: GET /auth/oidc/corp/start
    Q-->>B: 302 to P, binding cookie, sealed flow cookie
    B->>P: authorization request (state, nonce, code_challenge)
    P-->>B: 302 to /auth/oidc/corp/callback (state, code)
    B->>Q: callback with binding and flow cookie
    Q->>P: token request with the verifier from the cookie
    Q-->>B: 302 to return_to, session cookies, flow cookie removed
```

Every replica holds the key ring, so the callback may land on any replica and the load balancer needs no session affinity
(AUTHN-011, INV-18); nothing is kept in a replica's memory or in Valkey. A rotation of the ring ends no flow: every key of the
ring opens, the active one seals. The flow cookie cannot carry `__Host-`, which requires `Path=/`; a sibling subdomain that
plants one gains nothing, because the cookie is sealed and names the binding of the browser that started the flow.

**`return_to`.** It MUST be a relative path of at most 1,024 bytes that starts with `/ui/`, contains no `//`, no `\`, no
scheme and, before its query, no segment `.` or `..` in any spelling, the fragment included
([Q-AUTH-812](#q-auth-812--a-return-address-with-a-dot-segment-becomes-ui)). Any other value is replaced by `/ui/`. This is the open-redirect defense,
[RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.11. The bound keeps a flow cookie under 2 KiB, so several flows in
parallel tabs fit the request header limits of common proxies.

API:

| Method and path | Response |
|---|---|
| `GET /auth/oidc/{providerId}/start?return_to=/ui/…[&purpose=reauth]` | 302 to the authorization endpoint; 404 for an unknown provider; 503 `provider_unavailable` if discovery has not succeeded. `purpose=reauth` needs a live session and seals its ID into the flow cookie (R-AUTH-011). |

Acceptance criteria:

- The Location of `/auth/oidc/corp/start` meets all of the following:
  - it carries `code_challenge_method=S256`, a 43-character `code_challenge`, and `state` and
    `nonce` of 43 characters each;
  - the response sets `__Host-qdr_oidc_binding` with `Secure`, `HttpOnly`, `SameSite=Lax`,
    `Path=/` and no `Domain`;
  - the response sets the flow cookie named after the `state`, with `Secure`, `HttpOnly`, `SameSite=Lax`,
    `Path=/auth/oidc/corp/callback`, `Max-Age=600` and no `Domain`.
- In the e2e profile `scatter` ([architecture.md](architecture.md) R-ARCH-032: three `web`
  replicas, every request to another replica), 50 consecutive logins against the test IdP all
  succeed. With `server.replica_header: always`
  ([operations-and-observability.md](operations-and-observability.md)), the `X-Quader-Replica`
  headers show that start and callback of each login were served by different replicas.
- `return_to=https://evil.test/` and `return_to=//evil.test` both end the login at `/ui/`, and so does one with a dot segment, plain,
  percent-encoded or in the fragment; one whose query holds `a/../b` or whose segment holds `%2F` is kept
  (`TestR_AUTH_005_SafeReturnTo`, unit).
- A `return_to` of 1,024 bytes is kept and one of 1,025 bytes becomes `/ui/`; the flow cookie of the longest one, with the
  longest provider ID and key ID, takes under 2 KiB (`TestR_AUTH_005_TheFlowCookieOfTheLongestReturnPathStaysUnder2KiB`, unit).
- Two logins started in one browser complete in the other order, each with its own verifier, nonce and return path, also
  across a rotation of the key ring (`TestR_AUTH_005_TwoFlowsInOneBrowserBothComplete`, unit).

### R-AUTH-006 · Callback handling and ID-token validation
Priority: **MVP** · Covers: AUTHN-009

`GET /auth/oidc/{providerId}/callback` MUST perform these steps in order. Any failure ends the
login with an error page (HTTP 400, or 502 for IdP errors) and the audit event
`auth.login.failed` with a reason code. No session is created.

**Validating the response (steps 1–5):**

1. Open the flow cookie the `state` parameter names (R-AUTH-005). A missing, malformed or tampered cookie, one sealed for
   another `state` or under a key the ring no longer holds, and one past its sealed expiry give `flow_expired`. Nothing is
   read from PostgreSQL before step 10, so no transaction is open while the provider answers
   ([architecture.md](architecture.md) R-ARCH-019). A login that ends, either way, removes the cookie, so a reload of the
   callback finds no flow; the provider redeems a code once ([RFC 6749](https://www.rfc-editor.org/rfc/rfc6749) §4.1.2), so a
   second callback with a copied cookie fails at step 6.
2. The flow's provider MUST equal the path's provider. Otherwise `provider_mismatch`. In a browser the cookie's path keeps
   another provider's flow from this callback, which then finds none (`flow_expired`).
3. The SHA-256 of the `__Host-qdr_oidc_binding` cookie MUST equal the binding sealed in the flow. Otherwise
   `browser_mismatch`.
4. If the response carries `iss`, it MUST equal the issuer. If discovery advertises
   `authorization_response_iss_parameter_supported: true`, `iss` is mandatory
   ([RFC 9207](https://www.rfc-editor.org/rfc/rfc9207)). Otherwise `issuer_mismatch`.
5. If the response carries `error`, the login fails with `idp_error`. The event carries the error code and, as `idp_error`, the
   IdP's `error_description`, which is also shown, HTML-escaped and truncated to 200 characters.

**Exchanging the code (step 6):**

6. Redeem the code at the token endpoint over TLS with these parameters, using a 10 s timeout:
   - `grant_type=authorization_code`, `code`, `redirect_uri`;
   - `code_verifier` ([RFC 7636](https://www.rfc-editor.org/rfc/rfc7636) §4.5);
   - the configured client authentication.

   The request follows no redirect: its body carries the code, the verifier and, with `client_secret_post`, the client secret, which
   a `307` or `308` would send again to the host it names. A redirect fails the login with `token_exchange_failed`
   (`outbound.WithCredentialInBody`).

**What a failed request to the provider says** ([Q-AUTH-88200](#q-auth-88200--a-failed-request-to-the-provider-says-what-was-answered-to-the-administrator-and-whose-the-fault-is-to-the-person)).
`auth.login.failed` with `token_exchange_failed` (step 6) or `userinfo_failed` (step 8) carries:

| Member | Value |
|---|---|
| `idp_endpoint` | The endpoint asked: `token` or `userinfo` (`authorization` for the error of step 5) |
| `idp_status` | The HTTP status, where it answered |
| `idp_error_code` | The error code of the answer's body, or of its Bearer challenge, where it is one by [RFC 6749](https://www.rfc-editor.org/rfc/rfc6749) §5.2 and at most 64 characters long |
| `idp_failure` | Why there was no answer to use: a reason of a connection test ([api-and-ui.md](api-and-ui.md) R-UI-288), such as `timeout`, `connection_refused` or `certificate_unknown_authority`; `no_id_token`, `not_json`, `answer_unreadable`; or, when nothing was sent, `client_secret_unreadable`, `endpoint_invalid` |

No other byte of a token or userinfo answer (its `error_description` included) and nothing of the request is in the event. The error of
step 5 comes with the callback's query, which the visitor's browser sends: its code is recorded by the same form and length, its
`error_description` as `idp_error`, and neither decides anything. The error page says in the visitor's language whether the provider
refused Quader, gave no usable answer or was not asked, and shows the request ID, the event's trace ID; it names no status, no error code
and nothing of the configuration.

**Validating the ID token (step 7).** This follows
[OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html) §3.1.3.7:

| Check | Rule | Reason code |
|---|---|---|
| Form | JWS compact serialization; encrypted ID tokens are not supported | `id_token_invalid` |
| `alg` | In `allowed_signing_algs`; `none` and `HS*` are always refused | `id_token_invalid` |
| Signature | Verified with the JWKS key named by `kid` | `id_token_invalid` |
| Payload | One JSON object in UTF-8 that names each member once, at any depth ([Q-AUTH-810](#q-auth-810--a-claim-set-names-each-member-once)) | `id_token_invalid` |
| `iss` | Exactly the configured issuer | `id_token_invalid` |
| `aud` | Contains `client_id`; every other value must be in `trusted_audiences` | `id_token_invalid` |
| `azp` | If present, or if `aud` has more than one value, MUST equal `client_id` | `id_token_invalid` |
| `exp`, `nbf` | `exp > now − clockSkew`; `nbf ≤ now + clockSkew` if present | `id_token_expired` |
| `iat` | `now − maxIDTokenAge ≤ iat ≤ now + clockSkew` | `id_token_invalid` |
| `nonce` | The SHA-256 equals the flow's `nonce_sha256` ([RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.5.3.2) | `nonce_mismatch` |
| `sub` | Non-empty, at most 255 characters | `id_token_invalid` |

**Completing the login (steps 8–10):**

8. If `use_user_info` is set and discovery lists a `userinfo_endpoint`, call it with the access
   token, using a 10 s timeout:
   - The response is read as the ID token's payload is; one that names a member twice gives `userinfo_failed`.
   - The response's `sub` MUST equal the ID token's `sub`
     ([OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html) §5.3.2).
     Otherwise `userinfo_mismatch`.
   - Only JSON responses are supported.
   - For each mapped claim, the ID-token value wins and userinfo fills the gaps.
9. The IdP's access token and refresh token MUST be discarded after step 8. They are never
   stored and never accepted as credentials (INV-8).
10. Continue with R-AUTH-007 (user resolution) and R-AUTH-008 (group sync) in the provisioner's
    transaction, then with R-AUTH-010 (session) in a second one (Q-AUTH-32). Both start after
    step 8, and each first locks the user's `principal` row (`SELECT … FOR UPDATE`), so concurrent
    logins of one user whose callbacks reach different replicas apply their claims and memberships,
    and their session limit, one after the other. A first login has no row to lock yet; R-AUTH-007
    resolves its race. Then redirect with 302 to the flow's `return_to`.

At most three outbound calls (the token endpoint in step 6, a JWKS refetch for an unknown `kid` in
step 7, userinfo in step 8), each bounded by the 10 s timeout of R-AUTH-004, bound the callback to
about 30 s plus two short transactions. That fits the `server.shutdown_timeout` of a `web` replica
with the chart's defaults (110 s, [ha-and-helm.md](ha-and-helm.md) R-HA-011), so a replica that is
drained finishes it ([architecture.md](architecture.md) R-ARCH-024). A replica killed, or cut at a
shorter deadline, between step 1 and step 10 leaves no session and no half-created user; the user
starts the login again.

Acceptance criteria:

- Replaying a callback URL that already succeeded gives 400 `flow_expired`.
- With the test IdP's token endpoint delayed by 5 s, `pg_stat_activity` shows no Quader connection
  in state `idle in transaction` during the callback.
- A callback opened in a second browser gives 400 `flow_expired`: it holds no flow cookie. One that holds the first browser's
  flow cookie, as a sibling subdomain could plant it, but not its binding cookie gives 400 `browser_mismatch`.
- A flow cookie presented with another browser's binding gives `browser_mismatch`; an expired or tampered one, one of another
  `state`, one under a key the ring no longer holds and none at all give `flow_expired`; another provider's flow cookie
  presented at this callback gives `provider_mismatch`
  (`TestR_AUTH_006_ACallbackRefusesAFlowCookieThatIsNotThisBrowsersLiveFlow`, unit).
- A token endpoint that answers `307` to another host fails the login with `token_exchange_failed`, and that host receives nothing
  (`TestR_AUTH_006_TheTokenRequestFollowsNoRedirect`, unit).
- A token endpoint that answers `401` with `invalid_client` leaves an event with that status and code; an `error` with other characters or
  longer than a code leaves the status alone; a `200` without an ID token says `no_id_token`
  (`TestR_AUTH_006_TheEventSaysWhatTheProviderAnswered`, `TestR_AUTH_006_ATimeLimitAndTheProvidersRedirectAreToldApart`,
  `TestR_AUTH_006_AFailedRequestToTheProviderSaysWhoseTheFaultIs`, unit).
- The test IdP is switched to issue tokens:
  - with a wrong `nonce`, the login gives `nonce_mismatch`;
  - signed with an unpublished key, it gives `id_token_invalid`;
  - with `alg: none`, it gives `id_token_invalid`;
  - with an extra untrusted audience, it gives `id_token_invalid`.
- Each failure above writes one `auth.login.failed` audit event that carries the reason.
- A mix-up test uses two providers. Feeding provider A's callback in a browser a `state` created for provider B gives
  `flow_expired`: the flow cookie's path is B's callback.

### R-AUTH-007 · Claim mapping and just-in-time provisioning
Priority: **MVP** · Covers: AUTHN-005, AUTHN-006, IAM-001

**Identity key.** The key of an external identity is the pair (`iss`, `sub`), the only stable
identifier in [OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html)
§5.7. Usernames and email addresses MUST NOT be used to find the user of a returning identity.
Two provider entries with the same issuer resolve to the same user.

**Claim mapping.** Mapping is per provider:

| Quader attribute | Default claim | Rule |
|---|---|---|
| Username | `preferred_username` | The value goes through Unicode NFC; a value that then holds a character outside ASCII is refused, so no other letter becomes an ASCII one (`ſam` is no `sam`, `İsmail` no `ismail`); then it is folded to lower case (the one fold of [ha-and-helm.md](ha-and-helm.md) Q-HA-511) and `username_prefix` is prepended. The result must match `^[a-z0-9][a-z0-9._@+-]{0,127}$` and must not be reserved (`anonymous`, `authenticated`, `system`, `me`, the local administrator username; see below). Otherwise the login fails with `username_invalid`. |
| Email | `email` | Stored together with `email_verified`, which vouches for the claim `email` only: an address of another claim is stored as unverified ([Q-AUTH-703](#q-auth-703--email_verified-vouches-only-for-the-claim-email)). It grants nothing and never links a returning identity; at a public issuer a verified one claims a pending link (below). The administrators' user search finds it and marks an unverified one (R-UI-024). An address an administrator changes loses the flag. |
| Display name | `name` | Free text, at most 256 characters. |
| Groups | `groups` | See R-AUTH-008. |

Claim names may be dotted paths into nested JSON objects, for example `realm_access.roles`.

**Reserved usernames.** `anonymous`, `authenticated`, `system`, `me` and the configured
local administrator username (`auth.break_glass.username`, R-AUTH-014) are reserved. `anonymous` names the
subject of a request without a credential (R-AUTH-037) and `authenticated` the declaration of an
operation open to every caller with a credential ([api-and-ui.md](api-and-ui.md) R-API-008); a user of
either name could be mistaken for them wherever principals are shown by name, for example in the audit
trail. `me` is reserved because
`/api/v1/users/me` is a literal route at the position of `{username}`, so a user of that name
would be unreachable by name ([api-and-ui.md](api-and-ui.md) R-API-004, Q-API-7). The rule holds
for every source of a username:

- an OIDC login, including a rename through `sync_username`, fails with `username_invalid`;
- `POST /api/v1/users` answers 422 `reserved_name` (R-AUTH-016);
- SCIM (R-AUTH-039) answers 400 with `scimType: invalidValue`
  ([RFC 7644](https://www.rfc-editor.org/rfc/rfc7644) §3.12).

The OpenAPI document lists them as `x-quader-reserved-names` of the username schema. A
local administrator username of `anonymous`, `authenticated`, `system` or `me` makes startup fail.

**First login of an identity.** No (`iss`, `sub`) link exists yet. Exactly one of these applies:

1. **Pending link.** An administrator or SCIM pre-provisioned a user with a pending link for
   this provider and the mapped username (R-AUTH-016, R-AUTH-039), and the login may claim it
   ([Q-AUTH-667](#q-auth-667--at-a-public-login-issuer-a-pending-link-needs-more-than-the-name)). The link is completed by
   setting `subject`. Each pending link is used once.
2. **Username taken.** Another user already holds the mapped username. The login fails with `username_taken`; when that user's
   pending link of this provider is one the login may not claim, it fails with `pending_link_unverified`, whose error page tells the
   person to verify the address at the provider or ask an administrator to link the account
   ([Q-AUTH-671](#q-auth-671--a-pending-link-the-sign-in-may-not-claim-has-a-reason-of-its-own-and-a-patch-links-it-by-the-subject)).
   Accounts are never linked automatically by username or email address alone, which prevents account takeover through a
   second IdP or a recycled address.
3. **Just-in-time creation.** `jit` is true. A user with origin `jit` is created and linked, and
   auto-join groups are applied (R-AUTH-019).
4. **Not provisioned.** None of the above holds. The login fails with `not_provisioned`.

Concurrent first logins of one identity, for example from two browser tabs whose callbacks reach
different replicas, race on `UNIQUE (issuer, subject)` and on the username. The losing transaction
fails with a unique violation and is retried once from the start of R-AUTH-006 step 10. The retry
finds the identity linked and continues as a returning login, or fails with `username_taken` if a
different identity holds the name. A pending link is completed with a conditional update
(`… SET subject = $1 WHERE id = $2 AND subject IS NULL`), so two concurrent logins cannot both use
it.

**Who claims a pending link** ([Q-AUTH-667](#q-auth-667--at-a-public-login-issuer-a-pending-link-needs-more-than-the-name)):

| Provider | The login claims the pending link of the mapped username |
|---|---|
| Private issuer (`public_issuer: false`) | by the name: the provider's administrators assign it |
| Public issuer | only with a verified address (`email_verified: true`, read from the claim `email`) equal to the user's stored one: the domain without regard to the case of its ASCII letters, every other character and the local part exactly ([RFC 5321](https://www.rfc-editor.org/rfc/rfc5321) §2.4) |
| Either, the administrator gave the subject | no pending link: the create or a patch of the user linked the identity at once (R-AUTH-016), and the login is a returning one |

A login at a public issuer that may not claim the link changes nothing of the user, its stored address included.

**Every login.** On each login Quader:

- updates email, `email_verified` and display name from the claims; the display name loses its bidirectional controls
  ([architecture.md](architecture.md) R-ARCH-005) and is cut to 256 characters;
- renames the user to a changed mapped username if `sync_username` is true and the new name is
  free; otherwise it keeps the old name and emits `user.rename_conflict`. A user that `authz.role_bindings` binds
  ([authorization.md](authorization.md) R-AUTHZ-010) keeps the name the values file declares, and the event carries the reason
  `declared`: the rename would free the name for another identity that the next `quader migrate` resolves it to;
- records `last_login_at`, `last_interactive_auth_at` and the mapped claim values
  (`last_claims`), with the state of the group claim of R-AUTH-008. Raw tokens are never stored.

**Gates.** Gates run before the session is created and fail with the reason shown:

| Gate | Fails with |
|---|---|
| User disabled | `user_disabled`. Exception: a user disabled only for dormancy is re-enabled by a successful login (R-AUTH-021). |
| The identity resolves to the local administrator | `local_administrator` (R-AUTH-014) |
| `require_verified_email` is set and `email_verified` is not `true` | `email_unverified` |
| `login_requires_groups` is non-empty and none of its values is in the raw group claim | `not_in_allowed_group` |

Startup MUST refuse `require_verified_email: true` together with another `claims.email` than `email`, naming both keys: every login
would fail ([Q-AUTH-703](#q-auth-703--email_verified-vouches-only-for-the-claim-email)).

**Providers with open registration.** A provider entry sets `public_issuer: true` wherever users choose or change their own
usernames: open sign-up, a public SaaS instance, and a connector of a public service behind a private issuer, such as a broker
that forwards GitHub logins ([Q-AUTH-669](#q-auth-669--public_issuer-is-true-wherever-users-choose-their-own-names)). The
setting is about who controls the username claim, not about who runs the issuer. Quader treats the issuers
`https://gitlab.com` and `https://accounts.google.com` as public whatever the setting says. A public issuer's pending links need
more than the name (above). For a public issuer, startup MUST refuse:

- `jit: true` together with an empty `login_requires_groups`. Every account of the issuer would
  otherwise become a Quader user with the auto-join groups (R-AUTH-019).
- a `login_requires_groups` value or a group rule (R-AUTH-008) that is neither an exact `match` nor
  a `match_regex` whose literal prefix starts with a namespace ending in `/` (a namespace the
  organization owns, such as `acme/` in `acme/quader-(.+)`, Q-AUTH-38). `login_requires_groups`
  values are compared exactly, so they always pass. On such issuers users create and name groups themselves, so a rule such as
  `quader-team-(.+)` is satisfied by a group anyone can register;
- `auth.scim.link_by: username` while `auth.scim.login_provider` is this provider (R-AUTH-039,
  [Q-AUTH-668](#q-auth-668--scim-links-by-name-only-behind-a-private-login-provider)).

Transient users do not exist. Every OIDC login persists the user, so every human principal can
hold tokens and open the profile (AUTHN-006, R-AUTH-017).

Data model (the user tables are in R-AUTH-016):

```sql
CREATE TABLE user_identity (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id      uuid        NOT NULL REFERENCES app_user (principal_id) ON DELETE CASCADE,
  provider_id  text        NOT NULL,
  issuer       text        NOT NULL,
  subject      text,                          -- NULL = pending link (pre-provisioned, R-AUTH-016)
  linked_at    timestamptz,
  last_claims  jsonb,                         -- mapped values of the last login only
  UNIQUE (issuer, subject),
  UNIQUE (user_id, provider_id)
);
```

Configuration (same provider entry as R-AUTH-004):

```yaml
        claims:
          username: preferred_username   # default (proposed)
          email: email                   # default (proposed); an address of another claim is never verified
          display_name: name             # default (proposed)
          groups: groups                 # default (proposed)
        username_prefix: ""              # default (proposed)
        sync_username: true              # default (proposed)
        jit: true                        # default (proposed)
        require_verified_email: false    # default (proposed); true only with claims.email: email
        login_requires_groups: []        # default (proposed): any authenticated identity of this issuer
        public_issuer: false             # default (proposed); true wherever users choose their names; forced for known public issuers
```

Acceptance criteria:

- The first login of `alice` creates a user with origin `jit` and writes one `user.created`
  event with `source=jit`. A second login creates nothing new.
- A second provider with a different issuer returns `preferred_username=alice`. Its login fails
  with `username_taken`, and the existing `alice` is unchanged.
- The IdP renames `alice` to `alice.smith`. The next login renames the user, and the user's
  PATs keep working, because policies and tokens reference the principal ID.
- With `jit: false`, an unknown identity gets `not_provisioned`. A user pre-created with a
  pending link for `corp` logs in once and is linked.
- At a provider with `public_issuer: true`, `carla` is pre-created with the address `carla@corp.example` and a pending link. A
  login with the username claim `carla`, another subject and an unverified address fails with `pending_link_unverified` and
  leaves the stored address; a login with `email_verified: true` and `carla@CORP.example` claims the link. A user created with the
  subject of its identity, or a pending user patched with it, signs in by that subject at once; a subject linked to another user is
  refused with `409 identity_already_linked` and leaves the pending link.
- With `claims.email: contact`, a login with `email_verified: true` stores the address of `contact` as unverified; with
  `require_verified_email: true` beside it, startup fails and the message names both keys.
- A provider with issuer `https://gitlab.com`, `jit: true` and no `login_requires_groups` makes
  startup fail with a message naming the provider. With `login_requires_groups: [acme]` and the
  group rule `match_regex: "acme/quader-(.+)"` it starts; with the rule
  `match_regex: "quader-(.+)"` it fails again.

### R-AUTH-008 · Group synchronization from claims
Priority: **MVP** · Covers: IAM-013, IAM-014, IAM-016

**Reading the claim.** On every login, and on every re-authentication (R-AUTH-011), Quader
reads the configured group claim:

- The claim must be a JSON string or an array of strings. Only the first 1000 values are used.
- The claim counts as missing in any of these cases:
  - it is absent from both the ID token and userinfo;
  - it has another type;
  - it is replaced by an overage marker. An example is the distributed-claims indicator
    `_claim_names.groups`; distributed claims are not resolved.

**Mapping rules.** Rules turn claim values into Quader group names:

- `match` compares a value exactly and case-sensitively.
- `match_regex` is RE2 (Go `regexp`), implicitly anchored to the whole value. `group` may use
  `$1` or `${name}` expansions from it.
- The target set is the union of the results of all rules.
- A result that violates the group-name rule of R-AUTH-018 is skipped with a warning event: it gives no membership and
  creates no group, and `user.groups.result_skipped` records it (**Skipped results and their event**, below).

**Missing target groups.** If a target group does not exist:

- with `create_groups: false`, it is skipped;
- otherwise it is created with origin `oidc`. The insert uses `ON CONFLICT DO NOTHING` and then
  reads the group, so two logins on different replicas that create the same group at the same
  moment both end up with the one group.

**Detached groups.** A group with `syncDetached` (R-AUTH-018) is no target: a value that maps to its name fills nothing and
creates no group, and the user's `oidc:<providerId>` membership in it, if one is left, is removed like any membership outside
the target set.

**Writing the memberships.** In one transaction, Quader sets the user's memberships whose
source is `oidc:<providerId>` to exactly the target set. Memberships with source `manual`,
`auto` or `scim` are never touched. If anything changed, the same transaction records the change
in the change area `auth` ([architecture.md](architecture.md) R-ARCH-018, R-AUTH-023), so every
replica applies the new memberships within `auth.revocation_bound`, and writes a
`user.groups.synced` event with the added and removed groups.

**Missing claim.** The behavior follows `on_missing_claim` (default `clear`, decided in
Q-AUTH-4). It applies to all three cases above alike, including the overage marker:

| Value | Behavior |
|---|---|
| `clear` (default) | Remove all `oidc:<providerId>` memberships and continue. Fails closed: an IdP misconfiguration removes rights, it never adds or keeps them. |
| `keep` | Leave the memberships unchanged. |
| `deny` | Fail the login with `groups_claim_missing`. |

**The state of the claim and its events** (owner, 2026-11-18, [Q-AUTH-400](#q-auth-400--a-missing-group-claim-is-recorded-when-it-changes-not-at-every-sign-in)).
With `clear` and `keep`, Quader stores the state of the claim with the identity, in its
`last_claims` (R-AUTH-007): `groupClaimMissing: {"provider", "reason", "since", "onMissingClaim"}` while the claim is missing,
no such member while it is usable. `since` is the time of the sign-in at which the current state began; `onMissingClaim` is
`clear` or `keep`, the policy the latest sign-in applied. The state is per identity: a user with two linked providers has one
state for each. The audit log records the changes of that state, not every sign-in
([Q-AUTH-403](#q-auth-403--the-state-of-the-claim-is-compared-and-written-under-the-lock-of-the-identitys-row)):

| Stored state before the sign-in | Claim at this sign-in | Event | `since` afterwards |
|---|---|---|---|
| none (first sign-in of the identity), or usable | missing with reason *r* | `user.groups.claim_missing`, outcome `warning`, `details.reason` *r* | this sign-in |
| missing with reason *r* | missing with reason *r* | none | unchanged |
| missing with reason *r* | missing with another reason *s* | `user.groups.claim_missing`, outcome `warning`, `details.reason` *s*, `details.previousReason` *r* | this sign-in |
| missing with reason *r* | usable | `user.groups.claim_returned`, outcome `success`, `details.reason` *r* and `details.missingSince` ([Q-AUTH-401](#q-auth-401--the-return-of-the-claim-is-an-event-of-its-own)) | no state |
| none, or usable | usable | none | no state |

Both events name the provider and `details.onMissingClaim`; the reason is `absent`, `wrong_type` or `overage`. The state, the
events and the change of the memberships are written in the sign-in's one transaction, under a lock of the identity's row, so
two sign-ins of one identity at the same moment record one change, not two. A provider with `group_sync.enabled: false`
stores no state and records neither event; a stored state is dropped by its next sign-in, so an identity whose provider
switches the sync on again starts as at its first sign-in. A stored member without a reason or a `since` is no state.

The metric `quader_auth_group_claim_missing_total{name,reason}` (`name` is the provider ID, Q-AUTH-39) still counts every
sign-in with a missing claim under `clear` and `keep`, whatever the log records: an alert on its rate sees the same signal as
before. A sign-in refused by `deny` never reaches the state: it is the failed sign-in `auth.login.failed` with the reason
`groups_claim_missing`, recorded at every attempt, and the metric does not count it (the login counts it in
`quader_auth_attempts_total{method="oidc",outcome="failure",reason="groups_claim_missing"}`).

**Skipped results and their event**
([Q-AUTH-422](#q-auth-422--a-skipped-result-of-a-group-rule-is-an-event-of-its-own-recorded-when-the-identitys-set-of-them-changes)).
A rule whose result is no group name (`quader-(.+)` with `group: "$1"` on the value `quader-Team A`) is a mistake in the
provider's rules or a value nobody expected, and the user silently lacks a group they were meant to get. Quader stores the
skipped results of a sign-in with the identity, beside the state of the claim: `groupsSkipped: {"names", "count"}` in its
`last_claims` while the last sign-in skipped any, no such member otherwise. `names` are the results sorted, each once, each
cut to 128 characters, at most 20 of them; `count` is how many different ones there were. The NUL character and bytes that are no
UTF-8 are stored as U+FFFD. The audit log records the set when it changes, not at every sign-in:

| Stored set before the sign-in | Skipped at this sign-in | Event |
|---|---|---|
| none, or another set | a set that is not empty | `user.groups.result_skipped`, outcome `warning`, reason `invalid_group_name`, `details.provider`, `details.skipped` (the names) and `details.count` |
| the same set | the same set | none |
| any | none | none; the stored set is dropped |

There is no event for the end: when the rule is corrected, the sign-in that gives the membership records it as
`user.groups.synced`. The set and the event are written in the sign-in's one transaction under the same lock of the identity's
row as the state of the claim, so two sign-ins of one identity at the same moment record one change. A sign-in whose claim is
missing applies no rule and so skips nothing; a provider with `group_sync.enabled: false` stores no set and records nothing.
No log line is written per sign-in: the event has its copy in the log like every audit event.

The user's profile (R-AUTH-017), `GET /api/v1/users/me` and the user's page in the admin area show the stored state as
`groupClaimMissing: {"provider", "reason", "since", "onMissingClaim"}` until a sign-in through that provider delivers the
claim; with two identities whose claim is missing, the one whose state began last. This makes a broken group mapper or an overage visible
to administrators and to the affected users themselves, who can still log in with their direct grants. An
administrator who loses rights this way sees why on the profile and recovers through the
local administrator (R-AUTH-014) or by fixing the IdP mapper.

**Administrator rights.** A group becomes an administrator group by a role binding in
[authorization.md](authorization.md); there is no administrator flag on the group record. If a
synchronized group carries that binding, the IdP decides who is administrator. See the security
notes.

**Effect on tokens.** Group changes at the IdP reach Quader only at the user's next login, or
through SCIM (R-AUTH-039). Tokens evaluate group memberships at use time, so a PAT gains or
loses group rights with that next sync. See H-16. A provider removed from the configuration can sync no more, so `quader migrate`
deletes its `oidc:<providerId>` memberships (R-AUTH-009).

Configuration:

```yaml
        group_sync:
          enabled: true                          # default (proposed)
          on_missing_claim: clear                # default (proposed): clear | keep | deny (Q-AUTH-4)
          create_groups: false                   # default (proposed)
          rules:
            - match: quader-platform-admins     # example
              group: platform-admins             # example
            - match_regex: "quader-team-(.+)"   # example
              group: "team-$1"                   # example
```

Acceptance criteria:

- The test IdP sends `groups: ["quader-team-web", "unrelated"]`. After login the user is a
  member of `team-web` with source `oidc:corp`, and `unrelated` is ignored.
- At the next login the IdP sends `groups: []`. The `oidc:corp` membership is removed, and a
  manual membership in `team-web` added by an administrator survives.
- The IdP omits the claim. With the default, all `oidc:corp` memberships are removed, the
  login succeeds, one `user.groups.claim_missing` event with outcome `warning` and `reason=absent` is written, and
  `GET /api/v1/users/me` returns `groupClaimMissing` with `reason: "absent"` and `since` the time of that login. A second login
  without the claim writes no event and keeps `since`; the metric counts both logins. The next login
  that carries the claim clears the field and writes one `user.groups.claim_returned`; a login without the claim after that
  writes `user.groups.claim_missing` again. With `deny`, every login fails with `groups_claim_missing` and records
  `auth.login.failed`.
- The IdP sends `_claim_names: {"groups": "src1"}` instead of the claim. With the default, the
  login succeeds without `oidc:corp` memberships, and the event carries `reason=overage`; a later login whose claim is absent
  records the change with `reason=absent` and `previousReason=overage`.
- With `keep`, the memberships stay, and the events and the state are the same as with `clear`, with `onMissingClaim: keep`.
- With `group_sync.enabled: false`, a login without the claim stores no state and writes neither event.
- A user linked to two providers whose claim is missing at one of them has the state of that identity only; a login through
  the other provider neither records nor clears it.
- With the rule `match_regex: "quader-(.+)"`, `group: "$1"`, the IdP sends `groups: ["quader-team-web", "quader-Team A"]`.
  The user becomes a member of `team-web`, no group `Team A` exists, and one `user.groups.result_skipped` event with outcome
  `warning` and `skipped: ["Team A"]` is written. A second login with the same claim writes no event, also on another replica.
  A login that skips `Team B` instead writes the event again; a login that skips nothing writes none and drops the stored set.

### R-AUTH-009 · Multiple providers and the login page
Priority: **MVP** · Covers: AUTHN-007, AUTHN-037

`GET /api/v1/auth/login-options` is unauthenticated. The UI login page (screen in
[api-and-ui.md](api-and-ui.md)) renders only from this response:

```json
{
  "providers": [
    {"id": "corp", "displayName": "Corporate SSO", "startUrl": "/auth/oidc/corp/start", "available": true}
  ],
  "localLogin": false,
  "publicContent": true,
  "autoRedirect": "corp"
}
```

- `publicContent` is true when a request without a credential can read something: the default endpoint admits such
  requests and the artifacts of at least one repository are `public` ([authorization.md](authorization.md) R-AUTHZ-033,
  R-AUTH-037). The UI then runs without a session and offers "Continue without signing in" ([api-and-ui.md](api-and-ui.md)
  R-UI-004); it is read from the replica's grant index and follows a change of a level within the bound of R-AUTHZ-028.

- Providers are listed in configuration order: by their `order` key, then by ID (Q-AUTH-30). The response never contains issuers, client IDs
  or error details. Those are for administrators (R-AUTH-040).
- `auto_redirect` names the single provider to which the login page redirects immediately. It is
  set only when exactly one provider is configured and `auth.login_page.auto_redirect` is true.
- `localLogin` is true only when the local administrator is enabled and
  `auth.break_glass.show_on_login_page` is true. Independently of that, the local form at
  `/ui/login?auto_sign_in=false` is reachable whenever the local administrator is enabled
  (R-AUTH-014); the parameter also waives `auto_redirect` for that visit (Q-UI-125).

**A provider removed from `auth.oidc.providers`** ends what it created, as a disabled local administrator ends its sessions
(R-AUTH-014) and a CI issuer removed from `ci.issuers` revokes its tokens ([ci-federation.md](ci-federation.md) R-CI-001, R-CI-017):

| What | When | Recorded |
|---|---|---|
| Its sessions are refused | at once, by every replica that does not list the provider | — |
| Its sessions end and are withdrawn (Q-AUTHZ-262) | `quader migrate` with that configuration, and once more after the start of each `worker` replica ([Q-AUTH-20123](#q-auth-20123--a-worker-repeats-the-end-of-a-removed-provider-once-no-replica-lists-it-any-more)) | `auth.session.ended`, reason `revoked`, `provider`, actor `system:configuration` |
| The memberships its group synchronization wrote (`oidc:<provider>`, R-AUTH-008) are deleted | the same transaction | one `user.groups.synced` per member, with the journal entry of a synchronization's removal |

Linked identities and pending links stay, so a provider added back links its users again; their groups follow at the next login.
A replica only refuses and never ends: during a rolling update that adds a provider, a replica of the older configuration must not
end the newer one's sessions. The migration runs once per configuration, before the replicas roll; what an older replica writes for a
removed provider until it is gone (a sign-in's session and group memberships) is ended by the `worker`'s repeat, which waits until no
live replica lists a provider the worker does not (`replica.login_providers`).

Configuration:

```yaml
auth:
  login_page:
    auto_redirect: true  # default (proposed)
```

Acceptance criteria:

- With two providers, the login page shows two buttons in configuration order.
- After a provider is removed, its session cookie answers `401 session_expired` on a replica without it, and after `quader migrate`
  its sessions have ended and its synchronized memberships are gone; manual memberships and those of listed providers stay
  (`TestR_AUTH_009_ARemovedProviderEndsItsSessionsAndSynchronizedMemberships`).
- With one provider and the default setting, opening `/ui/login` lands at the IdP without a
  click.

## Sessions

### R-AUTH-010 · Server-side UI sessions
Priority: **MVP** · Covers: AUTHN-038, AUTHN-011

**Creation.** A session is created only after a successful OIDC callback (R-AUTH-006) or a
local administrator login (R-AUTH-014):

- A session cookie presented at that moment is ended and replaced, which prevents session
  fixation.
- The session secret is 32 random bytes, base64url (43 characters).
- PostgreSQL stores only its SHA-256.

**Cookie.** The cookie is set as:

```text
Set-Cookie: __Host-qdr_session=<secret>; Secure; HttpOnly; SameSite=Lax; Path=/
```

- It has no `Domain`, `Max-Age` or `Expires` attribute, so it lives for the browser session and
  is host-only.
- `SameSite=Lax` rather than `Strict` is deliberate. The first navigation after the cross-site
  IdP redirect must carry the cookie.
- The `__Host-` prefix (decided in Q-AUTH-2) makes the browser refuse any cookie of this name
  that lacks `Secure` or `Path=/` or carries a `Domain` attribute (cookie name prefixes in
  [draft-ietf-httpbis-rfc6265bis](https://datatracker.ietf.org/doc/draft-ietf-httpbis-rfc6265bis/)).
  A sibling subdomain or a plain-HTTP response therefore cannot plant or shadow it. The three
  cookies of `Path=/` carry the prefix: `__Host-qdr_session`, `__Host-qdr_csrf` (R-AUTH-012) and
  `__Host-qdr_oidc_binding` (R-AUTH-005). This amends the cookie name in INV-8. The flow cookie of R-AUTH-005 is
  path-scoped to the callback and carries `__Secure-`.

**Validation.** Lookup follows the token path of R-AUTH-023: the replica's in-process session
cache, invalidated through the change area `auth`, with the same revocation bound and the same
freshness gate. No session is read from or written to Valkey (Q-AUTH-9). The principal must still
be active, and the session's method must be its principal's: `break_glass` for the local administrator, a login provider for
everybody else ([Q-AUTH-697](#q-auth-697--a-sessions-method-and-its-principal-agree-or-the-session-is-none)).

**Deadlines are decided from the row (Q-AUTH-13).** Every replica ends a session at the same
moment, whichever replica the request reaches:
- `absolute_expires_at` never changes, so a cached entry decides it.
- The idle deadline is `last_seen_at + idle_timeout` as stored in PostgreSQL. A cached entry whose
  idle deadline has passed is not trusted: the replica reads the row again. Only if the row's
  deadline has passed too does the session end, with reason `idle`
  (`UPDATE … SET ended_at = now(), end_reason = 'idle' WHERE id = $1 AND ended_at IS NULL`), and
  the request gets 401 `session_expired`. A replica that has not seen the session for an hour
  therefore never ends it while the user works through other replicas.

**Activity.** A person's request with a valid session counts as activity; what the UI reads by itself does not
([Q-AUTH-20121](#q-auth-20121--a-background-mark-of-the-ui-keeps-its-own-reads-from-counting-as-activity)). The UI marks a `GET` or
`HEAD` with `Quader-Background: true` when nobody has used the page for 60 s; the authentication stage then resolves the session and
changes nothing: no touch, and no end of a session whose deadline has passed (the answer is the same 401). On any other method the
header is ignored. The touch is this statement:
`UPDATE ui_session SET last_seen_at = now() WHERE id = $1 AND ended_at IS NULL AND last_seen_at < now() - interval '60 seconds'`.
- The condition keeps the row at one change per minute whatever the number of replicas.
- The statement returns the row's `last_seen_at` whether or not it changed it (a data-modifying
  CTE). The replica keeps the newest `last_seen_at` it has read for the session, from that result
  or from a cache fill, and sends the touch only for a request that arrives 60 s or more after that
  value.
- The kept value never exceeds the row's, so a replica never skips a touch that the row needs. The
  value only saves statements, never decides that a session has ended, and no later request
  depends on it. The time of the replica's own last touch is not used for this decision: after a
  touch that changed nothing, the row may be up to 60 s older than that time.
- A failed write is counted in `quader_auth_session_touch_failures_total` and never fails the
  request; the kept value stays as it was, so the next request sends the touch again.

After any person's request at time *L* whose touch did not fail, the row's `last_seen_at` is at least
*L* − 60 s. A session therefore
ends between `idle_timeout` − 60 s and `idle_timeout` after its last such request, on every replica
alike. A tab's own reads count for up to 60 s after the person's last act, so an open tab adds at most that minute.

**Concurrency.** A user may hold up to `max_per_user` concurrent sessions. Creating one more ends
the oldest with reason `evicted`. The creating transaction locks the user's `principal` row
(`SELECT … FOR UPDATE`) before it counts: an OIDC login takes the lock at the start of R-AUTH-006
step 10, the local administrator login before it creates the session. Concurrent logins of one user on
different replicas therefore cannot exceed the limit.

**Housekeeping.** The `session-cleanup` task (R-AUTH-043) deletes ended and expired rows 30 days
after their end. A session that expired without a request has no `ended_at`; its end is the
earlier of its idle and absolute deadlines.

Data model:

```sql
CREATE TABLE ui_session (
  id                  uuid        PRIMARY KEY,           -- UUIDv7; shown in session lists
  secret_sha256       bytea       NOT NULL UNIQUE,
  csrf_sha256         bytea       NOT NULL,              -- R-AUTH-012
  principal_id        uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
  auth_method         text        NOT NULL CHECK (auth_method IN ('oidc', 'break_glass')),
  provider_id         text,
  idp_sid             text,                              -- 'sid' claim if present
  id_token            text,                              -- for id_token_hint (R-AUTH-013); never returned by any API
  authenticated_at    timestamptz NOT NULL,              -- last interactive authentication (R-AUTH-011)
  created_at          timestamptz NOT NULL DEFAULT now(),
  last_seen_at        timestamptz NOT NULL DEFAULT now(),
  idle_timeout        interval    NOT NULL,
  absolute_expires_at timestamptz NOT NULL,
  created_addr        inet,
  user_agent          text,
  ended_at            timestamptz,
  end_reason          text CHECK (end_reason IN ('logout', 'idle', 'absolute', 'evicted', 'revoked',
                                                 'principal_disabled', 'reauth_rotated', 'password_changed')),
  withdrawn_at        timestamptz,                       -- set by every withdrawal, ended sessions included (Q-AUTHZ-262)
  successor_id        uuid                               -- the session a re-authentication replaced this one by
);
CREATE INDEX ui_session_principal ON ui_session (principal_id) WHERE ended_at IS NULL;
```

The table has the backup export class `transient` ([backup-and-restore.md](backup-and-restore.md)
R-BAK-004): it holds raw ID tokens, and a restore ends every session.

A sign-out, the end of one or of the other own sessions, an administrator's end of a user's sessions, a disable, the end of every
session and a change or rotation of the local administrator's password withdraw the sessions they reach: the live ones end, and every one of
them, a session that had already ended by time, by the session limit or by a re-authentication included, is marked `withdrawn_at`,
in a second statement of the same transaction, under the principal's row lock where the withdrawal is of one principal's sessions.
The end of the other own sessions keeps only the current session and withdraws the sessions it replaced as well, so a user's own
delete jobs queued before a sign-in or a re-authentication in the same browser stop with it. A re-authentication, and a sign-in of the
same principal in the same browser, name their successor (`successor_id`) on the session they replace; the session of another
principal that a sign-in ends is withdrawn. `auth.session.ended` names the withdrawn sessions apart (`withdrawn_ids`). The end of one
own session that had already ended by time, by the session limit or by a re-authentication answers `204` once, because it withdraws
the session, and `404` after that. Nothing that authenticates a request reads the two columns; the delete job of
[storage.md](storage.md) R-STOR-018 does, to stop when the session that queued it was withdrawn ([authorization.md](authorization.md)
Q-AUTHZ-261, Q-AUTHZ-262).

The end of one or of the other own sessions, an administrator's end of a user's sessions, a disable and the end of every session also end
the command-line logins the person approved and no tool collected, whichever session approved them; a sign-out does not
([Q-AUTH-701](#q-auth-701--withdrawing-a-persons-credentials-ends-the-command-line-logins-the-person-approved)).

API:

| Method and path | Purpose | Permission | Status codes |
|---|---|---|---|
| `GET /api/v1/users/me/sessions` | List own active sessions: `id`, `createdAt`, `lastSeenAt`, `createdAddr`, `userAgent`, `authMethod`, `providerId`, `current` | session, or token of the user that inherits the owner's rights (R-AUTH-024) | 200, 403 |
| `DELETE /api/v1/users/me/sessions/{id}` | End one own session | same | 204, 403, 404 |
| `DELETE /api/v1/users/me/sessions?keepCurrent=true` | End all own sessions, optionally except the current one | same | 204, 403 |
| `GET /api/v1/users/{username}/sessions` | List a user's sessions | administrator | 200, 404 |
| `DELETE /api/v1/users/{username}/sessions` | End all of a user's sessions | administrator | 204, 404 |

Configuration:

```yaml
auth:
  sessions:
    idle_timeout: 1h         # default (proposed); upper bound 24h
    absolute_timeout: 12h    # default (proposed); upper bound 168h
    max_per_user: 20         # default (proposed)
    recent_auth_window: 1h   # default (proposed); R-AUTH-011
```

Acceptance criteria:

- After login the browser holds `__Host-qdr_session` with `Secure`, `HttpOnly`, `SameSite=Lax`,
  `Path=/` and no `Domain`. The database holds only its SHA-256.
- A response from a sibling host that sets `qdr_session` or `__Host-qdr_session` with
  `Domain=<parent domain>` leaves the browser's cookie for Quader unchanged (browser test).
- Ending a session through the API makes the next request with that cookie fail with 401
  `session_expired` within the revocation bound of R-AUTH-023. This holds on every replica, also
  with Valkey stopped.
- After the end of one session, of the other sessions or of a user's sessions, the poll of an approved command-line login of that user
  mints no token (R-AUTH-034).
- A 21st login of the same user ends the oldest session. 30 concurrent logins of one user, spread
  over three `web` replicas, leave exactly `max_per_user` active sessions.
- In the `scatter` profile with `idle_timeout: 5m`, a session used every 30 s for 20 minutes, each
  request on another replica, stays valid. After 6 minutes without a request, every replica
  answers 401 `session_expired`, and the row's `end_reason` is `idle`.

### R-AUTH-011 · Session timeouts and recent authentication
Priority: **MVP** · Covers: AUTHN-038

**Timeouts.** A session ends at whichever comes first: `last_seen_at + idle_timeout` or
`absolute_expires_at`, both as stored in the session row (R-AUTH-010), so every replica ends it
at the same time. Local administrator sessions use their own shorter values (R-AUTH-014). Startup
MUST reject configured timeouts above the upper bounds of R-AUTH-010.

**Recent authentication.** Some actions mint long-lived credentials or widen what a principal may do:

- creating a PAT or SAT through a session;
- approving a command-line login (R-AUTH-034, R-AUTH-036);
- changing authentication settings (R-AUTH-040);
- a write that hands a principal a role, a group, an identity link, an enabled account or a project
  ([api-and-ui.md](api-and-ui.md) R-API-007 lists every operation).

These actions MUST require `now − authenticated_at ≤ recentAuthWindow`. Otherwise the API
answers 401 `reauthentication_required`.

**Re-authentication round trip.** The UI then navigates to
`/auth/oidc/{providerId}/start?purpose=reauth&return_to=…`:

- The flow carries the current session's ID.
- On callback, the ID token's (`iss`, `sub`) MUST match the session's user. Otherwise the result
  is `reauth_user_mismatch`, and the original session is unchanged.
- On success a new session replaces the old one (end reason `reauth_rotated`), with a fresh
  `authenticated_at`.
- The old session's access to connected accounts at CI providers ends with it; the new session connects again when the user
  browses (R-AUTH-047, Q-AUTH-614).

The round trip sends no `prompt` parameter, so an IdP with a live session answers silently. It
still re-confirms at the IdP that the account is active, so a stolen session cannot mint tokens
after the user was deactivated there. Forcing a fresh credential entry (`max_age=0`) is
deferred together with the authentication-strength check (H-18). The start is a plain navigation, so any site the user opens can begin it
(H-18).

Acceptance criteria:

- Set the session clock past `idle_timeout` without requests. The next request gets
  `session_expired`. Requests every 5 minutes keep the session alive until `absolute_timeout`,
  then it ends.
- Set `authenticated_at` to 2 h ago. `POST /api/v1/tokens` with the session gets 401
  `reauthentication_required`. After the silent round trip the same call succeeds, and the old
  session cookie is invalid.

### R-AUTH-012 · CSRF protection for cookie-authenticated requests
Priority: **MVP** · Covers: quader-only

**The CSRF token.** Each session has a CSRF token: 32 random bytes, base64url. It is delivered in
a second cookie:

```text
Set-Cookie: __Host-qdr_csrf=<token>; Secure; SameSite=Strict; Path=/
```

The cookie is not `HttpOnly`. The Angular `HttpClient` XSRF support reads it, configured with
`withXsrfConfiguration({cookieName: '__Host-qdr_csrf', headerName: 'X-CSRF-Token'})`
([Angular security guide](https://angular.dev/best-practices/security)).

**Checks on unsafe requests.** A `POST`, `PUT`, `PATCH` or `DELETE` request that is
authenticated by the session cookie, on `/api/v1/…`, `/files/…` or `/auth/logout`, MUST pass both
checks:

1. The `X-CSRF-Token` header's SHA-256 equals `csrf_sha256` of the session, compared in constant
   time.
2. Its origin is the base URL's origin. This is satisfied in either case:
   - the `Origin` header equals the base URL's origin;
   - `Origin` is absent and `Sec-Fetch-Site` is `same-origin`
     ([Fetch Metadata](https://www.w3.org/TR/fetch-metadata/)).

   If both headers are absent, the request is rejected.

Failures answer 403 `csrf_failed` and are audited.

**Exempt requests.** Requests that carry an `Authorization` header are exempt, and their cookies
are ignored (R-AUTH-001). Package-protocol endpoints (`/api/<format>/…`) never accept the cookie
for unsafe methods, so they have no CSRF exposure.

**Related rules:**

- No endpoint answers with `Access-Control-Allow-Credentials: true`. Cross-origin use of the
  session is impossible by construction. The rest of CORS is owned by
  [api-and-ui.md](api-and-ui.md).
- The browser binding of R-AUTH-005 defeats login CSRF.
- The command-line approval pages (R-AUTH-034, R-AUTH-036) and the login page MUST send
  `Content-Security-Policy: frame-ancestors 'none'`. This is the clickjacking defense,
  [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.16.

Acceptance criteria:

- An HTML form on another origin posting to `/api/v1/tokens` with the victim's cookie gets 403
  `csrf_failed`. A `fetch` from the UI with the header succeeds.
- `curl -X DELETE -b "__Host-qdr_session=$S" https://quader.test/api/v1/users/me/sessions`
  without the header gets 403.
- `curl -X PUT -b "__Host-qdr_session=$S" -T x.bin https://quader.test/files/web/generic-local/x.bin`
  without the header gets 403 `csrf_failed`. A `PUT` on `/api/npm/web/npm-local/…` carrying only the
  cookie gets 401.
- No route of the real route table that the session cookie authenticates answers a method outside the check's four other than
  `GET`, `HEAD` and `OPTIONS` (`TestListeners` of `internal/app` over `auth.SessionMethodGaps`), so the stage's wider list of unsafe
  methods leaves no request unchecked.

### R-AUTH-013 · Logout and RP-initiated logout
Priority: **MVP** · Covers: AUTHN-038

**Logout.** `POST /auth/logout` (cookie plus CSRF) does the following:

- ends the session (reason `logout`) and records the end in the change area `auth` in the same
  transaction (R-AUTH-023);
- writes `auth.logout` with the session's user, or the local administrator, as its actor;
- clears `__Host-qdr_session` and `__Host-qdr_csrf` with `Max-Age=0`, `Secure` and `Path=/`
  and without `Domain`. The browser ignores a `__Host-` Set-Cookie that lacks these attributes,
  so a bare `Max-Age=0` would leave the cookie in place;
- answers 200 with `{"redirectTo": "<url>"}`. The UI navigates there.

**Where `redirectTo` points:**

- If the provider has an `end_session_endpoint` and `rp_initiated_logout` is true, it is that
  endpoint with these parameters, per
  [OpenID Connect RP-Initiated Logout 1.0](https://openid.net/specs/openid-connect-rpinitiated-1_0.html):
  - `id_token_hint` (the stored ID token);
  - `client_id`;
  - `post_logout_redirect_uri=<baseURL>/ui/logged-out`.
- Otherwise it is `/ui/logged-out`.

The IdP client registration must list the post-logout URI.

**Other rules:**

- Logout is idempotent. With an already ended session it still answers 200 and
  `/ui/logged-out`.
- The 401 `session_expired` of `GET` and `HEAD` `/api/v1/auth/whoami?forgetEnded=true` writes the same two clearing lines, so a
  browser whose session ended without a sign-out drops the cookie when the person goes on without a session (R-AUTH-001,
  Q-AUTH-410). No other answer clears a cookie.
- `GET /auth/logout` answers 405, so that image tags and links cannot log users out.
- Logout ends only the browser session. PATs are independent credentials and stay valid. Ending
  every session is `DELETE /api/v1/users/me/sessions`; revoking every token is R-AUTH-029.
- IdP-initiated logout (back-channel or front-channel) is deferred. The `idp_sid` column keeps
  the door open for it.

Acceptance criteria:

- Logout against a Keycloak test IdP ends the IdP session too. A new `/auth/oidc/corp/start`
  asks for credentials again.
- After logout, the old cookie gets 401 on every replica within the revocation bound of
  R-AUTH-023.

## Local administrator

### R-AUTH-014 · Local administrator
Priority: **MVP** · Covers: IAM-002, IAM-010, AUTHN-003, IAM-036, IAM-069

**The account.** The local administrator is an administrator who does not sign in through OIDC. There is exactly one such local
account (INV-7). It is a user row with
`is_break_glass = true` and origin `system`, named `auth.break_glass.username`. Its display name is the product's name for it,
"Local administrator", written again by every replica that starts; a screen shows that name in its own language and no note
of an identity provider (`shared/access/local-administrator.ts`). It always holds
system administration: [authorization.md](authorization.md) MUST treat it as administrator
without a role binding, so that recovery cannot depend on the state it recovers.

**Password source.** The password is never stored in PostgreSQL. It comes from
`auth.break_glass.password_file`, a mounted Kubernetes Secret, in one of two forms:

- an Argon2id hash in PHC string format (preferred; the plaintext then never enters the
  cluster);
- a plaintext password, which each replica hashes in memory at startup.

Only replicas that serve the login read the file: `api`, and the development roles `web` and `all`
(Q-ARCH-295). A `packages` or `worker` replica serves no login, neither needs nor reads the file, and does not get the Secret
mounted (R-AUTH-042). The rules below that make a replica refuse to start apply to `api` replicas.

**Hashing.** Verification uses Argon2id ([RFC 9106](https://www.rfc-editor.org/rfc/rfc9106)) with
at least `m=65536` (KiB), `t=3` and `p=4`, which is the second recommended option of §4.

Each verification holds the memory its parameters name, at least 64 MiB. A replica therefore runs
at most `max_concurrent_verifications` of them at a time. An attempt that cannot start one within 1 s answers 503 `server_busy` with
`Retry-After: 1`, like the in-flight limit of [architecture.md](architecture.md) R-ARCH-005, and
is counted in `quader_auth_ratelimited_total{limit="break_glass_verifications"}`. Without this
bound, concurrent attempts from many addresses, each within its per-address limit (R-AUTH-038),
could exhaust an `api` replica's memory, and random distribution would carry them to every replica.

**Password strength.** A plaintext password MUST have at least 20 characters. Otherwise the replica
refuses to start (IAM-069). The length rule subsumes a list of the 10,000 most common passwords,
whose longest entry has 18 characters, so no such list is embedded (Q-AUTH-34). The strength of a
supplied hash cannot be checked; the replica logs a warning.

**Password rotation (Q-AUTH-14).** The file is re-read when its modification time changes. The
kubelet of each node delivers a rotated Secret to its pods on its own schedule, within its sync
period plus the cache propagation delay
([Secrets](https://kubernetes.io/docs/concepts/configuration/secret/); `syncFrequency` defaults to
1 min in the
[kubelet configuration](https://kubernetes.io/docs/reference/config-api/kubelet-config.v1beta1/)),
so replicas switch to the new password at different moments, within the Secret propagation time
of [ha-and-helm.md](ha-and-helm.md) R-HA-030 (2 minutes). A changed password ends all local administrator
sessions (reason `password_changed`). The change is coordinated in PostgreSQL, so it does not
depend on any replica staying alive (Q-AUTH-14,
[Q-AUTH-610](#q-auth-610--a-local-administrator-session-carries-the-generation-of-its-password)):
- **The ledger.** An `api` replica records its file at start and whenever the content changes, in
  `break_glass_password`: the HMAC-SHA-256 of the content under a random key that the key ring seals
  (R-ARCH-021), never the password or an unkeyed hash of it. A content no replica had recorded gets the next
  generation; the highest generation is the newest password. The order is the order of the
  records' commits, so no replica's clock decides it.
- **A new password.** The transaction that records it ends every local administrator session and records the
  ends in the change area `auth` (R-AUTH-023), whether a running replica noticed the change or a replica
  of a rollout started with the new file. The replica that recorded it signs in with it at once.
- **A replaced password.** A replica whose file holds an older generation than the newest answers 503
  `break_glass_rotating` with `Retry-After: check_interval` until its file changes, and its settings
  status says `superseded` (R-AUTH-040). A password once replaced never becomes the newest again: a
  rotation back to it needs a new password.
- **The sessions.** A local administrator session stores the generation it was opened with. The sign-in
  checks it against the newest under the local administrator principal's row lock, which the record takes
  too, and every replica refuses a session of an older generation with 401 `session_expired`.

| Replica's file | Local login | Sessions of the old password |
|---|---|---|
| New, and no replica had recorded it | Records it; the new password at once | Ended by the record |
| New, recorded by another replica | The new password | Already ended |
| Old (replaced) | 503 `break_glass_rotating`, `Retry-After: check_interval`; status `superseded` | Already ended |

**Disabled account.** If `enabled` is false, the local login is refused with 403
`local_login_disabled`, and a replica rejects every local administrator session presented to it with 401
`session_expired` and ends it. The rule is checked on every request, so a session that a replica
still running with `enabled: true` opened during the rollout of the change is ended on its next
request to an updated replica. Startup also ends any remaining local administrator sessions.

The account is off unless the configuration turns it on
([Q-AUTH-20120](#q-auth-20120--the-local-administrator-is-off-unless-the-configuration-turns-it-on-and-on-needs-a-password-file)):

| `enabled` | `password_file` | The replica |
|---|---|---|
| `false` (default) | not set | starts without a local administrator; with no login provider either it logs a warning that nobody can sign in to the UI |
| `false` | set | the same, and logs that the file is not used |
| `true` | not set | refuses the configuration (`quader admin config validate` too) |
| `true` | set, not readable or not acceptable | an `api` replica refuses to start |

**Login.** The local login is `POST /auth/local/login` with `{"username": "...", "password":
"..."}`, and with a security key declared also `"securityKey": {…}`, the assertion of R-AUTH-048:

- The request must pass the origin check of R-AUTH-012.
- With a security key declared, the key is checked before the password; a refused key is answered as a wrong password and is
  neither counted toward the lockout nor given a verification slot (R-AUTH-048). Without one the password alone signs in
  ([Q-AUTH-616](#q-auth-616--without-a-declared-security-key-the-password-alone-signs-in)).
- The answer is 204 with the session cookies, or 401 `invalid_credentials`. On a replica that holds
  a replaced password it is 503 `break_glass_rotating`, and while the replica's verification slots
  are taken 503 `server_busy` (above).
- Argon2 verification always runs, also for unknown usernames, so response time does not reveal
  the account name.
- Lockout follows R-AUTH-038.

**Restrictions.** The local administrator's password is accepted only by this endpoint, never as a Basic
password (R-AUTH-001). This is how Quader maps the catalog's switch for disabling Basic
authentication with internal passwords (IAM-036): password Basic authentication does not exist.

The local administrator:

- cannot own tokens;
- cannot create tokens for anyone, including service accounts;
- cannot approve command-line logins;
- cannot be changed, enabled, disabled or deleted, and joins or leaves no group, through the API, whoever asks (409
  `break_glass_immutable`);
- holds no login identity, linked or pending, and no login provider signs it in. Each place the way crosses refuses alone:

| Place | What it refuses |
|---|---|
| The user and group operations ([Q-AUTH-695](#q-auth-695--no-caller-changes-the-local-administrator-through-the-user-operations)) | every change of the account, 409; the role-holder guard counts it as an administrator too ([authorization.md](authorization.md) R-AUTHZ-011) |
| The database (Q-AUTH-695) | a row of `user_identity` that names it, SQLSTATE `AI013` |
| The sign-in ([Q-AUTH-696](#q-auth-696--a-login-that-resolves-to-the-local-administrator-fails-with-a-reason-of-its-own)) | an identity that resolves to it all the same, with the reason `local_administrator` and before any write |
| The session (Q-AUTH-697) | a session of the account with another method than its own, when it is written and at every read |
| The CI exchange ([Q-AUTH-698](#q-auth-698--the-local-administrator-bounds-no-ci-job)) | the account as a job's triggering user |

Bootstrapping automation uses `quader admin` instead (R-AUTH-015).

**Visibility.** Every local administrator login (success or failure) writes an `auth.breakglass.login` event. None of the events of
the local administrator is recorded as a `success`: a sign-in has the outcome `warning`, which is how the audit log says that an
administrator should look, and a refused one `failure` (R-AUTH-041,
[Q-AUTH-423](#q-auth-423--the-local-administrator-events-are-warnings-the-audit-model-has-no-severity)). The UI shows a permanent banner
during a local administrator session; it names the security key the session was opened with, or says that it was opened with the
password alone (R-AUTH-048, `credential.securityKey` of `GET /api/v1/auth/whoami`). Every sign-in fires the alert
`QuaderLocalAdministratorSignedIn` ([ha-and-helm.md](ha-and-helm.md) R-HA-045).

Configuration:

```yaml
auth:
  break_glass:
    enabled: false                                  # default; true needs password_file; turn it off again once an OIDC administrator exists
    username: admin                                 # default (proposed)
    password_file: /var/run/secrets/quader/break-glass/password  # example
    show_on_login_page: false                       # default (proposed)
    idle_timeout: 15m                               # default (proposed)
    absolute_timeout: 1h                            # default (proposed)
    max_concurrent_verifications: 2                 # default (proposed); Argon2id verifications per replica at a time
    security_keys: []                               # default; the second factor of R-AUTH-048, none: the password alone signs in
```

Acceptance criteria:

- `curl -u admin:$BREAKGLASS https://quader.test/api/v1/auth/whoami` gets 401. The local form
  with the same password succeeds.
- Start a replica with a 12-character plaintext password. It exits with a non-zero status and
  names the strength rule.
- `POST /api/v1/tokens` from a local administrator session gets 403 `break_glass_restricted`.
- Rotate the Secret while three `api` replicas run and two local administrator sessions are open. The first
  replica that notices the new file ends both sessions (401 `session_expired` on every replica) and
  signs in with the new password at once. A replica that has not noticed it yet answers 503
  `break_glass_rotating` with `Retry-After: check_interval` to either password, and its settings
  status says `superseded`, until it has. Afterwards the new password succeeds and the old one gets
  401 on every replica. The same holds when the replica that noticed the change first is deleted
  with `--grace-period=0 --force` right after it noticed.
- A local administrator session is open, and the Secret changes together with a rollout that replaces every
  `api` pod before one looks at its file. The first pod that starts with the new file ends the
  session; a pod that still mounts the old file answers 503 `break_glass_rotating` to the local
  login, with either password.
- A local administrator session is open, and `enabled: false` is rolled out. After the rollout, the
  session's next request gets 401 `session_expired` on every replica.
- 20 concurrent local-login attempts against one replica run at most 2 Argon2id verifications at
  a time; attempts that wait longer than 1 s get 503 `server_busy`, and the pod is not killed for
  memory.
- A `worker` pod rendered by the chart has no local administrator Secret mounted and starts with
  `auth.break_glass.enabled: true`.
- A configuration that names neither key has no local administrator; `enabled: true` without `password_file` is refused with both
  keys named.
- With a security key declared, the password alone gets 401 `security_key_required` (R-AUTH-048).
- `PATCH /api/v1/users/admin` with an identity, by a token of `identities:write` alone or by an administrator, gets 409
  `break_glass_immutable`. With the row planted in `user_identity` past the database's guard, a login of that subject fails with
  `local_administrator`, writes nothing and opens no session
  (`TestR_AUTH_014_NoLoginProviderReachesTheLocalAdministrator`).

### R-AUTH-015 · Bootstrap and recovery commands
Priority: **MVP** · Covers: TOK-041, IAM-010

The `quader admin` subcommands (INV-2) give an operator who can run commands in a replica pod
(`kubectl exec deploy/quader-api`, `deploy/quader-worker`; [ha-and-helm.md](ha-and-helm.md) R-HA-030) the bootstrap and
recovery operations. Whoever can do so is administrator over the API without the local administrator and without its security
keys: `service-account create --admin` and `token create` need no sign-in (H-17). They use that pod's configuration and open their own short-lived database
connection; someone with that access already holds the database credentials. They load neither
the OIDC providers nor the local administrator's password, so they also run in `worker` pods, which have
neither Secret (R-AUTH-042). They need no Valkey:
a revocation, a disable or a session end commits through the change log
([architecture.md](architecture.md) R-ARCH-018) and is in force on every replica within
`auth.revocation_bound` (R-AUTH-023), whichever pod ran the command. A role binding written by
`--admin` commits through the change area `authz` and is in force within the bound of
[authorization.md](authorization.md) R-AUTHZ-028.

| Command | Effect |
|---|---|
| `quader admin service-account create <name> [--description …] [--admin]` | Creates a service account. `--admin` binds the system role `admin` ([authorization.md](authorization.md) R-AUTHZ-010) in the transaction that creates the account, and that transaction calls `cluster.Notify("authz", …)` exactly as the role-binding API does (R-AUTHZ-022, R-AUTHZ-028), so every replica rebuilds its grant index. The command is one of the writes of R-AUTHZ-028's completeness test. |
| `quader admin token create --service-account <name\|project/name\|project/repository/name> [--name admin-cli] [--ttl 15m] [--scope-file scope.json]` | Creates a secret of the account's technical token `--name` (R-AUTH-045) and prints it once to stdout: a new technical token, or a new secret of the one of that name while it has no live secret (`409 technical_token_active` otherwise, [Q-AUTH-418](#q-auth-418--the-command-issues-a-secret-of-a-named-technical-token-and-the-migration-deletes-the-stored-sats)). A bare name is an instance-wide account, `<project>/<name>` (also `sa:<project>/<name>`) the account of a project (R-AUTHZ-026), `<project>/<repository>/<name>` the account of a repository (R-AUTH-046). The TTL defaults to 15 min; the maximum is the SAT maximum (R-AUTH-026). |
| `quader admin token revoke --id <uuid>` or `--value-stdin` | Revokes a token (R-AUTH-029). |
| `quader admin break-glass status` or `unlock` or `end-sessions` | Shows the lockout state, when a replica first mounted the newest password (`passwordFirstSeenAt`, R-AUTH-014), the sessions, the relying party ID and the declared security keys (`rpId`, `securityKeys`, R-AUTH-048), clears a lockout, or ends every local administrator session (reason `revoked`). |
| `quader admin user disable <username> [--keep-tokens]` | Disables a user (R-AUTH-016). |
| `quader admin sessions end --user <username>` or `--all` | Ends sessions, and the approved command-line logins nobody collected (Q-AUTH-701). |

This replaces the catalog's file-drop bootstrap token (TOK-041). There is no request file and no
token file on disk. The token reaches only the operator's terminal or the Kubernetes Job that
ran the command; how such a Job feeds a Secret is up to [ha-and-helm.md](ha-and-helm.md).

Every command writes an audit event with actor `admin-cli`, the pod name and the OS user. Token
values are never logged.

**After a restore.** `ui_session` (R-AUTH-010) and `cli_login` (R-AUTH-034) have the backup export class `transient`: no
backup ever contains them ([backup-and-restore.md](backup-and-restore.md) R-BAK-004), and a restore leaves them empty
(R-BAK-022). A restore therefore ends every UI session, local administrator sessions included, and every npm web or device login in
progress. A browser login in progress lives in its flow cookie and completes; a re-authentication in progress fails, as its
session is gone. Every user signs in again; a session cookie issued
before the restore names no row and gets 401 (R-AUTH-001). Tokens and principals are `data` and
come back as they were at the snapshot, and the access removals made after it are re-applied from
the revocation journal (R-AUTH-041, R-BAK-024).

Acceptance criteria:

- On a fresh installation, the following lets `$T` create a repository through
  `POST /api/v1/projects/web/repositories`:

  ```shell
  kubectl exec deploy/quader-api -- quader admin service-account create bootstrap --admin
  T=$(kubectl exec deploy/quader-api -- quader admin token create --service-account bootstrap)
  ```

  After 15 minutes `$T` gets 401.
- `quader admin break-glass unlock` clears an active lockout immediately, on all replicas, because
  every login attempt reads the lockout row (R-AUTH-038).
- `kubectl exec deploy/quader-worker -- quader admin token revoke --id <id>`, run with Valkey
  stopped, makes the token fail on every `api` replica within `auth.revocation_bound`.
- `quader admin service-account create ops --admin` advances the `authz` epoch in `cluster_epoch`
  in the transaction that inserts the `authz_role_binding` row. Run with Valkey stopped, a token of
  `ops` then creates a repository through every `api` replica within the bound of
  [authorization.md](authorization.md) R-AUTHZ-028.
- A user signed in when a backup was taken, and still signed in when that backup is restored with
  `quader backup restore`, gets 401 with the same session cookie on every `api` replica afterwards.
  `ui_session` and `cli_login` are empty, and the user's PAT created before the
  snapshot still authenticates.

### R-AUTH-048 · Second factor of the local administrator
Priority: **MVP** · Covers: IAM-039

**The factor.** The local administrator's second factor is a security key or passkey (WebAuthn, [Web Authentication Level
3](https://www.w3.org/TR/webauthn-3/)). Its public key is declared in the configuration, `auth.break_glass.security_keys`, beside the
account: public material, no Secret, nothing in PostgreSQL, read-only in the API and the UI, and the values file rules it
([Q-AUTH-615](#q-auth-615--the-second-factor-is-a-security-key-declared-by-its-public-key-in-the-values)). Several keys may be
declared; any one of them signs in. With at least one key declared, the local sign-in needs the password **and** an assertion of a
declared key. With none declared, the password alone signs in, and the settings status and the session's banner say so
([Q-AUTH-616](#q-auth-616--without-a-declared-security-key-the-password-alone-signs-in)).

```yaml
auth:
  break_glass:
    security_keys:                                  # default []: the password alone signs in
      - name: safe-a                                # example; ^[a-z0-9]+(-[a-z0-9]+)*$, at most 64 characters, unique
        credential_id: Xk3vQ2bN8sWm1pLr7tYc0A       # example; base64url of the credential ID, unique
        public_key: MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…  # example; base64 of the SubjectPublicKeyInfo
```

- At most 16 keys. The public key is a P-256 key (ES256), an Ed25519 key (EdDSA) or an RSA key of 2048 to 8192 bits (RS256); the
  key's type decides the algorithm, so there is no `alg` field. The registration page asks for ES256 and EdDSA first; RS256 is admitted
  for an authenticator that offers nothing else ([Q-AUTH-750](#q-auth-750--an-rsa-security-key-stays-admitted-as-a-stated-exception)). Every violation stops the replica and names its key in the one-pass
  report ([operations-and-observability.md](operations-and-observability.md) R-OPS-028).
- **Relying party ID.** The RP ID is the host of `server.base_url`, without the port, derived and not a setting
  ([Q-AUTH-619](#q-auth-619--the-relying-party-id-is-the-host-of-the-base-url-the-registration-page-is-public-and-a-removed-key-ends-its-sessions)).
  A declared key needs `server.base_url`, or the replica does not start. A key signs in at that host and the hosts below it only
  (H-2587 of [login-and-sessions.md](../security/login-and-sessions.md#h-2587--a-security-key-signs-in-only-at-the-hosts-under-the-relying-party-id)).
- **Registration.** The public page `/ui/login/security-key` (no sign-in) runs `navigator.credentials.create()` with
  `attestation: "none"` for the host it is opened at, which it names: open it at the RP ID's host
  ([api-and-ui.md](api-and-ui.md) Q-UI-1750). It turns the credential's ID and `getPublicKey()` into the entry above, to paste into the
  values, and writes nothing to the server. A further key is a further entry: the page registers one key after another into one
  snippet, proposes the next name and keeps the keys of the visit out of the next registration
  ([api-and-ui.md](api-and-ui.md) Q-UI-1751). A new key is in force after the rollout of the changed values. `getPublicKey()` is in
  every browser the UI supports (Chromium 85, Firefox 119, Safari 16; R-UI-001 supports the last two major versions), so no
  attestation object is parsed; a browser that answers it with null for a key's type is told so and registers nothing.

**Sign-in.**

1. `GET /api/v1/auth/login-options` says `localLoginSecurityKey: true` while the account is usable and a key is declared.
2. `POST /auth/local/challenge` passes the origin check of R-AUTH-012, the flow-start limit `auth.flow_starts` (R-AUTH-038) and the
   usable-account check of the local login (403 `local_login_disabled`), and answers 200 `{challenge, rpId, timeoutMs: 120000, keys}`
   (`keys`: the declared credential IDs, base64url) with the cookie `__Secure-qdr_local_challenge` (`Secure`, `HttpOnly`,
   `SameSite=Strict`, `Path=/auth/local/`, 2 minutes). The cookie holds the 32-byte challenge and its expiry sealed with
   AES-256-GCM under a key the key ring derives (R-ARCH-021), as the flow cookie of
   [Q-AUTH-611](#q-auth-611--a-browser-sign-ins-flow-state-lives-in-a-sealed-cookie-bound-to-the-browser): the challenge writes no
   row, and any replica opens it ([Q-AUTH-618](#q-auth-618--the-challenge-travels-sealed-in-a-cookie-and-an-accepted-challenge-is-claimed-in-postgresql)).
   With no key declared it answers 409 `security_key_not_declared`.
3. The browser runs `navigator.credentials.get()` with the challenge, the RP ID and the declared credentials.
4. `POST /auth/local/login` carries `securityKey: {credentialId, clientDataJSON, authenticatorData, signature}` (base64url) beside
   the password. In order: the lockout row (429 while locked); without `securityKey`, 401 `security_key_required`; the challenge
   cookie (missing, forged or expired: refused); the assertion: a declared credential, client data of type `webauthn.get` with the
   cookie's challenge and the origin of the base URL the request resolved, not cross-origin, authenticator data whose RP ID hash is
   the SHA-256 of the RP ID with the user-present flag set, and a signature of the key over the authenticator data and the SHA-256 of
   the client data; then the challenge is claimed in `break_glass_challenge_used` in one statement, so an assertion is accepted
   once on whichever replica (a second claim is refused). Only then is the attempt reserved and the password verified (R-AUTH-014).
   The answer removes the challenge cookie.
5. A refused key answers 401 `invalid_credentials`, the same answer as a wrong password, so the answer tells a guesser nothing
   about the password; the audit event names the factor. A refused key is **not** counted toward the lockout and takes **no**
   Argon2id verification slot ([Q-AUTH-617](#q-auth-617--a-refused-key-costs-no-lockout-count-and-no-verification-and-is-answered-as-a-wrong-password)).
   User verification (a PIN) is not required; the password is the knowledge factor.
6. The key's signature counter is compared with the highest one stored for it (`break_glass_key_counter`, one row per credential ID)
   and stored when it is higher. A counter that did not grow, unless both are 0, is not refused: the audit event carries
   `signatureCounter: not_grown`, `quader_auth_security_key_counter_stalled_total` counts it and `QuaderSecurityKeyCounterStalled`
   fires ([Q-AUTH-20124](#q-auth-20124--a-signature-counter-that-does-not-grow-is-reported-not-refused)). A passkey that keeps no
   counter reports 0 each time and never shows this.

**Sessions.** A local administrator session stores the name of the key it was opened with (`ui_session.break_glass_key`), or none
for a session opened with the password alone. A replica refuses with 401 `session_expired` a session whose key it does not declare,
and one opened with the password alone while it declares a key; it does not end such a session on a request, so the older replicas
of a rollout that declares a key cannot end the sessions the newer ones opened. At start a replica ends them (reason `revoked`) and
withdraws them (Q-AUTHZ-262). Taking a lost key out of the values therefore ends what it opened at the first replica of the
rollout. A password rotation (R-AUTH-014) ends every local administrator session, whatever its key.

**What is seen.** `GET /api/v1/settings/auth` shows `status.breakGlass.rpId` and `securityKeys` (`name`, `credentialId`,
`algorithm`), read-only, and `quader admin break-glass status` the same (R-AUTH-015); Settings › Authentication lists them, or warns
that the password alone signs in ([api-and-ui.md](api-and-ui.md) R-UI-031). `GET /api/v1/auth/whoami` names the session's
key in `credential.securityKey`. `auth.breakglass.login` names the key of a sign-in (`securityKey`) and, for a refusal, the factor
(`factor`: `password` or `security_key`) with the check that refused a key (`check`) (R-AUTH-041). Every sign-in fires
`QuaderLocalAdministratorSignedIn`, and a key whose signature counter did not grow `QuaderSecurityKeyCounterStalled`
([ha-and-helm.md](ha-and-helm.md) R-HA-045).

**Recovery.** A lost key is taken out of the values and a new one registered and declared; a rollout ends the lost key's sessions.
With every key lost and the identity provider down, the registration page needs no sign-in: register a new key, declare it, roll
out, sign in. Whoever can run commands in an `api` or `worker` pod has R-AUTH-015's commands besides, which need neither the
password nor a key (H-17).

Acceptance criteria:

- With two keys declared on three `api` replicas, a challenge drawn on one replica and answered on another signs in with either
  key; `whoami` names the key on every replica.
- With a key declared, the password alone gets 401 `security_key_required`; an accepted assertion sent again, to any replica, gets
  401 `invalid_credentials`.
- Ten assertions of a wrong key with the right password get 401 `invalid_credentials` each and leave the lockout count at 0; one
  wrong password with the right key counts once and gets the same answer as the wrong key.
- An assertion for another RP ID, another origin, another challenge, of type `webauthn.create`, without user presence or signed by
  another key is refused.
- A replica started with the key taken out of the values refuses the key's session and ends it; the session of another declared
  key lives on.
- A replica judges a session alike from its cache and from the shared read of R-AUTH-023, which serves while the change log is not
  fresh: a declared key's session is admitted and `whoami` names the key; one of a key no longer declared is refused, also when no
  key is declared any more
  ([Q-AUTH-700](#q-auth-700--a-shared-session-read-copies-the-rows-part-of-the-entry-whole)).
- Without a declared key the local sign-in works with the password alone, the challenge answers 409
  `security_key_not_declared`, and `status.breakGlass.securityKeys` is empty.
- A key that signs in with the counter of its last sign-in is let in, and the event of that sign-in carries
  `signatureCounter: not_grown`; one that always reports 0 signs in twice without it.

## Principals

### R-AUTH-016 · User accounts
Priority: **MVP** · Covers: IAM-001, IAM-003, IAM-004, IAM-009, ADMAPI-004, ADMAPI-005, ADMAPI-006, ADMAPI-007, ADMAPI-008, ADMAPI-009

**Principal table.** All principal kinds share one table, so
[authorization.md](authorization.md) can bind policies to `principal.id` uniformly. The kind
`anonymous` has exactly one built-in row (R-AUTH-037), the actor of a request without a credential, which no policy entry,
role binding, membership or owner record may name ([authorization.md](authorization.md) Q-AUTHZ-279). The
`ci_mapping` subtype is owned by [ci-federation.md](ci-federation.md):

- Its principal `name` is `<CI issuer name>/<mapping name>` for a mapping of the system tier, for
  example `gitlab-com/acme-release-publish` (Q-CI-10), and `<CI issuer name>/<projectKey>/<mapping name>`
  for a mapping of a project's tier, for example `gitlab-com/web/release-publish`
  ([Q-AUTHZ-214](authorization.md#q-authz-214--a-projects-ci-mappings-are-named-within-the-project-like-its-policies-and-service-accounts)). Mapping names are unique only per CI issuer and tier, but issuer and
  mapping names match `^[a-z0-9][a-z0-9._-]{1,63}$` and project keys `^[a-z][a-z0-9-]{1,31}$`, so no part
  contains a `/`, which makes the composite unique under `UNIQUE (kind, name)` and splittable back into
  its parts: two parts name a system mapping, three a project's.
- It is never renamed, because its parts are immutable.
- The row is created and deleted together with the mapping, in the same transaction
  ([ci-federation.md](ci-federation.md) R-CI-009).

**User record:**

- Users have no password; only the local administrator has one, and it lives outside the
  database.
- Status is `active` or `disabled`. The local administrator lockout of R-AUTH-038 appears separately as
  `lockedUntil`. A session is created only for an active principal, checked under the principal row
  lock: a login that waited for a disable creates none, so no session is valid again on the
  re-enable (Q-AUTH-172).
- `isAdmin` and `adminVia` are read-only. They are derived from the role bindings of
  [authorization.md](authorization.md).
- Users are addressed by username in paths. The record also returns the stable `id`.
- `avatarUrl` is the path of the user's uploaded avatar, `/api/v1/avatars/<sha256>`, or `null` for a user without one (R-API-055,
  Q-API-210). It is read-only and changes the revision of the record when the avatar changes.
- `external` is the user's own flag; `isExternal` and `externalVia` are derived: the user is external through its flag (`direct`)
  or a group that marks its members external (`group:<name>`, R-AUTH-044), and reads only what it is a member of, what a grant
  names and what is `public`, never what is `internal` ([authorization.md](authorization.md) R-AUTHZ-030).

**The catalog's per-user options (IAM-003) map to Quader as follows.** Quader has none of the
three switches; the table fixes the behavior that replaces each:

| Catalog option | Quader |
|---|---|
| UI access disabled | No per-user switch. Every human user has UI access. API-only automation uses a service account (R-AUTH-020), which has no login, session or UI access. |
| Internal password disabled | Not applicable: no user has an internal password, so there is nothing to fall back to. |
| Profile updatable | No per-user switch. Users cannot edit their profile data in Quader: email and display name come from the IdP and are overwritten at every login (R-AUTH-007). An administrator can correct them through `PATCH /api/v1/users/{username}` until the next login; a display name with a bidirectional control (R-ARCH-005) answers 422. |
| Password change (the catalog's open point under "profile updatable") | Not applicable: users have no password to change. The only password, the local administrator's password, changes only by rotating its Kubernetes Secret (R-AUTH-014). No API changes it. |

**Disable.** `POST /api/v1/users/{username}/disable` does the following:

- ends all sessions, and the command-line logins the user approved and no tool collected (Q-AUTH-701);
- makes every token of the user fail with 401 `principal_disabled`;
- with `revokeTokens: true` (the default), also revokes the tokens with reason
  `principal_disabled`.

Enabling a user does not resurrect revoked tokens or an ended command-line login. Dormancy (R-AUTH-021) disables without
revoking.

**Delete:**

- It ends sessions and deletes the user's tokens, identity links and memberships. Policy bindings
  are removed by cascade ([authorization.md](authorization.md)).
- An audit event records the counts.
- A later login of the same identity creates a new principal with a new ID, so deleted rights
  never come back by name.

Data model:

```sql
CREATE TABLE principal (
  id          uuid        PRIMARY KEY,                     -- UUIDv7
  kind        text        NOT NULL CHECK (kind IN ('user', 'group', 'service_account', 'anonymous', 'ci_mapping', 'bastion')),
  name        text        NOT NULL,                        -- ci_mapping: '<CI issuer name>/<mapping name>'
  status      text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  created_by  uuid        REFERENCES principal (id) ON DELETE SET NULL,
  UNIQUE (kind, name)
);

CREATE TABLE app_user (
  principal_id              uuid PRIMARY KEY REFERENCES principal (id) ON DELETE CASCADE,
  email                     text,
  email_verified            boolean     NOT NULL DEFAULT false,
  display_name              text,
  origin                    text        NOT NULL CHECK (origin IN ('jit', 'admin', 'scim', 'system')),
  is_break_glass            boolean     NOT NULL DEFAULT false,
  scim_external_id          text UNIQUE,
  last_login_at             timestamptz,
  last_interactive_auth_at  timestamptz,
  disabled_reason           text CHECK (disabled_reason IN ('admin', 'dormant', 'scim')),
  disabled_at               timestamptz,
  dormancy_warned_at        timestamptz,                 -- R-AUTH-021 (P1): last user.dormancy_warning
  external                  boolean     NOT NULL DEFAULT false,  -- R-AUTH-044, migration 00074
  display_fold              text COLLATE "C",            -- the display name folded in Go (Q-HA-511), migration 00349
  list_key                  text COLLATE "C" NOT NULL DEFAULT ''  -- the place in the list of users, set by triggers (api-and-ui.md Q-UI-2610)
);
CREATE UNIQUE INDEX app_user_list ON app_user (list_key);
CREATE UNIQUE INDEX app_user_one_break_glass ON app_user (is_break_glass) WHERE is_break_glass;
```

The migration adds the integrity rules of Q-AUTH-16 to this sketch: a `CHECK` on `principal.name` by kind
(the name rules of R-AUTH-007, R-AUTH-018 and R-AUTH-020, the reserved user names, `<issuer>/<mapping>`
for `ci_mapping`), a unique index on the built-in kind, the built-in row with the fixed
identifier `00000000-0000-0000-0000-000000000001` (`anonymous`), and triggers that refuse a change of that
row and a subtype, membership, token or session row that points at a principal of the wrong kind. Migration
`00075_principal_builtins.sql` removes the kind `authenticated` with its row
`00000000-0000-0000-0000-000000000002` and the entries that named it, and adds the guard that refuses a policy entry, a project
policy entry, a role binding, a project membership and an owner record naming `anonymous` (SQLSTATE `AI009`,
[authorization.md](authorization.md) Q-AUTHZ-279).

API (administrator unless stated; read operations also accept the system scope
`identities:read`, R-AUTH-025):

| Method and path | Request | Response | Status codes |
|---|---|---|---|
| `GET /api/v1/users?q=&status=&origin=&group=&admin=&external=&sort=&limit=&cursor=` | — | Page of users (paging per [api-and-ui.md](api-and-ui.md)) by the name shown, `name` or `-name` ([Q-UI-2610](api-and-ui.md#q-ui-2610--the-users-are-in-the-order-of-the-names-the-list-shows)); `q` matches the username, the display name and the email | 200 |
| `GET /api/v1/users/{username}` | — | User record (below) | 200, 404 |
| `GET /api/v1/users/me` | — | Own record; any authenticated user | 200, 401 |
| `POST /api/v1/users` | `{"username", "email", "displayName", "external", "identities": [{"provider": "corp", "subject": null}]}`; `external` is `false` when absent (R-AUTH-044) | User with origin `admin`; a `subject` links the identity at once, `null` or none is a pending link (R-AUTH-007) | 201, 400, 409 `already_exists`, 409 `identity_already_linked` (the subject is another user's), 422 `reserved_name` (reserved username, R-AUTH-007), 422 `subject_or_email_required` (a pending link at a public issuer for a user without `email`, Q-AUTH-667) |
| `PATCH /api/v1/users/{username}` | Any of `displayName`, `email` (the IdP overwrites both at the next login), `identities` (replace the pending links; an entry with a `subject` links that identity at once and so completes the pending link, Q-AUTH-671), `external` (R-AUTH-044); recent authentication (R-API-007) | User | 200, 400, 403 (another login for a user who already signs in, without `roles:write`, [Q-AUTHZ-550](authorization.md#q-authz-550--another-login-on-an-account-in-use-needs-roleswrite)), 404, 409 (local administrator), 409 `identity_already_linked` (the subject is another user's, or the user's identity at the provider is linked to another subject), 412, 422 `subject_or_email_required` (the patch leaves a pending link at a public issuer on a user without `email`), 428 |
| `POST /api/v1/users/{username}/disable` | `{"reason": "…", "revokeTokens": true}` | — | 204, 404, 409 (local administrator) |
| `POST /api/v1/users/{username}/enable` | — (recent authentication, R-API-007) | — | 204, 401, 404, 409 (local administrator) |
| `DELETE /api/v1/users/{username}` | — | — | 204, 404, 409 (local administrator) |
| `PATCH /api/v1/users/{username}/groups` | `{"add": ["team-web"], "remove": ["old"]}`, which affects `manual` memberships only; recent authentication (R-API-007) | `{"groups": [{"name", "source"}]}` | 200, 404 (unknown user or group; nothing applied), 409 (local administrator) |

```json
{
  "id": "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10",
  "username": "alice",
  "email": "alice@example.com",
  "emailVerified": true,
  "displayName": "Alice Example",
  "origin": "jit",
  "status": "active",
  "isAdmin": false,
  "adminVia": [],
  "external": false,
  "isExternal": false,
  "externalVia": [],
  "identities": [{"provider": "corp", "linked": true}],
  "groups": [{"name": "team-web", "source": "oidc:corp"}],
  "lastLoginAt": "2026-10-28T09:12:00Z",
  "createdAt": "2026-09-01T08:00:00Z"
}
```

- `identities` in a `PATCH` replaces the user's pending links: a pending link whose provider the list leaves out is removed, a
  linked identity is never removed. The removed providers are part of the journal entry of `user.updated` (R-AUTH-041), so a
  restore to a point before the removal does not let the provider's account of that name take the user over through the link
  again ([Q-AUTH-205](#q-auth-205--userupdated-carries-the-pending-identity-links-it-removed-and-the-replay-removes-them)).
  The identities a patch adds stand in the event's `identitiesAdded`, with the subject when one was given.

Acceptance criteria:

- Disabling `alice` with the defaults:
  - `npm whoami` with her PAT gets 401;
  - her open UI session gets 401 within the revocation bound of R-AUTH-023, on every replica;
  - re-enabling her does not make the old PAT valid again.
- Deleting `alice` and logging in again creates a user with a different `id`. Policies bound to
  the old principal do not apply.
- `POST /api/v1/users` with an existing username gets 409. With the username `me` it gets 422
  `reserved_name`, and an OIDC login whose mapped username is `me` fails with `username_invalid`.

### R-AUTH-044 · Who is external: the user's own flag or a group that marks its members external
Priority: **MVP** · Covers: quader-only

A user is external if its own flag `external` is set or it is a member of at least one group that marks its members external;
otherwise it is internal (owner, 2026-11-29: "Es gibt eine oder mehrere Gruppen die Personen als externe markieren, ist eine Person
in einer dieser Gruppen, ist sie externer. Ist sie nicht in einer dieser Gruppen, ist sie interner. Genau so soll es gebaut sein!",
and a minute after: "Schalter pro Person ebenfalls in Ordnung."). An external user reads only what it is a member of, what a grant
names and what is `public`; the level `internal` never admits it ([authorization.md](authorization.md) R-AUTHZ-030,
[Q-AUTH-230](#q-auth-230--a-user-is-external-through-its-own-flag-or-a-group-that-marks-its-members-external)).

```mermaid
flowchart LR
  F["own flag external"] -->|set| E[external]
  G["member of a group with<br/>membersExternal"] -->|at least one| E
  F -->|not set| N{"in a marked group?"}
  N -->|no| I[internal]
  N -->|yes| E
```

| Input | Written by | Recent authentication | Audit event (journaled) |
|---|---|---|---|
| The user's `external` | `PATCH /api/v1/users/{username}`, `POST /api/v1/users` (`identities:write`) | yes, for every `PATCH` (R-API-007) | `user.external_changed` |
| The group's `membersExternal` | `PATCH /api/v1/groups/{name}` (`identities:write`), on a group of any origin (`admin`, `oidc`, `scim`) | yes, for every `PATCH` (R-API-007) | `group.external_changed`; the members are not each logged |
| Membership of a marked group | every membership source (manual, auto-join, group synchronization, SCIM) | as the membership | the membership's event, with `membersExternal: true` or `externalAdded: true` |
| The deletion of a marked group | `DELETE /api/v1/groups/{name}` (`identities:write`) | yes (R-API-007) | `group.deleted` with `membersExternal: true` |

- **A role holder's status needs `roles:write`.** Each act of the table that changes the status of a user who holds a system role, and
  the delete of a marked group with one in it, answers `403` without `roles:write`
  ([Q-AUTHZ-1180](authorization.md#q-authz-1180--a-role-holder-becomes-external-or-internal-through-a-group-only-by-roleswrite)); SCIM
  and the group synchronization of a sign-in are not asked.
- **Nothing else sets it.** A new user's flag is `false` unless an administrator names it in `POST /api/v1/users`, which records
  `user.external_changed` beside `user.created`; no identity-provider claim, no SCIM attribute and no installation default writes it. The local administrator is never external: its
  flag answers 409 and no group makes it so. A project Owner can neither set the flag nor turn a group's switch.
- **Only users.** Service accounts, CI mappings and Bastion registrations carry no status of their own (owner, 2026-11-20): a service
  account in a marked group stays internal, as its technical token and a private CI's token are while their issuer is; a public CI's
  token and a Bastion registration are not internal, the registration since it reads nothing on its own credential ([authorization.md](authorization.md) R-AUTHZ-030, Q-AUTHZ-268, Q-AUTHZ-320).
- **The user and its tokens.** The status acts on every credential of the user: its sessions and each personal access token.
- **What it issued.** The status also acts on every credential the user issued
  ([Q-AUTHZ-430](authorization.md#q-authz-430--a-credential-reads-as-external-while-the-user-who-issued-it-is)): a technical token
  records the user who issued its secret, a CI mapping the user who last created or replaced it, and a rotation or a derivation keeps
  the issuer of the token it came from ([Q-AUTHZ-431](authorization.md#q-authz-431--the-issuer-of-a-credential-is-the-user-at-the-root-of-its-chain)).
  While that user is external the technical token reads as external and a CI token reads `internal` through no contribution of that
  mapping; cleared, both read as before. A user deleted while external leaves its credentials external for good; one deleted while
  internal leaves them as they were. Enabling a disabled service account changes no issuer: its tokens read as their issuers do.
- **What it does not issue.** An external user issues no technical token, no new secret of one and no CI mapping, and rotates no
  service account's token (`403 external_cannot_issue`, [Q-AUTHZ-428](authorization.md#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)). What it issued before reads as external from the mark on (the bullet above).
- **Where it is resolved.** The principal cache of R-AUTH-023 derives the status from the flag and the groups it reads into the same
  entry; the authentication stage hands it to authorization in the subject, and a job reads it again before each step
  ([authorization.md](authorization.md) Q-AUTHZ-260). A change of the flag, of a membership or of a group's switch records itself in
  the change area `auth` and takes effect on every replica within `auth.revocation_bound`, with or without Valkey.
- **What the screens say.** The user record carries `external` (the own flag), `isExternal` and `externalVia` (`direct`,
  `group:<name>`, as `adminVia`); the group record carries `membersExternal`. `GET /api/v1/users?external=` filters by the status.
- **Journal.** Setting the flag and turning a switch on narrow, so a restore to a point before either sets it again; clearing
  either is not replayed (R-AUTH-041). A membership that was added is not replayed, since it grants what the group grants; a person it
  had made external gets their own flag instead ([Q-AUTH-27980](#q-auth-27980--a-restore-marks-who-a-group-had-made-external-and-brings-no-membership-back)), which stays when they leave the group,
  until an administrator clears it. An account that did not exist at the restore point and was marked itself comes back external and
  disabled ([Q-AUTH-72710](#q-auth-72710--a-disabled-or-external-account-younger-than-the-backup-is-created-disabled-by-the-replay)).
- **What it does not change.** Project memberships, grants, roles, tokens and sessions stay; a credential the user issued is not
  revoked. The status never refuses a login.

Acceptance criteria:

- `PATCH /api/v1/groups/partners` with `{"membersExternal": true}` and a session older than the window of R-AUTH-011 answers 401
  `reauthentication_required`; with a recent one 200, and `GET /api/v1/users?external=true` lists every member of `partners`.
- `erin`, own flag off, signs in and the identity provider's group claim puts her in `partners`: an `npm view` with her personal
  access token through a repository whose artifacts are `internal` gets `E404`, and through one whose artifacts are `public`
  succeeds. Turning the switch off makes her internal on every replica within `auth.revocation_bound`.
- `bob`, in `partners` and `vendors`, both marked: turning one off leaves him external; turning both off makes him internal.
- `dave` with his own flag set and in no group is external (`externalVia: ["direct"]`); added to `partners` his reasons are
  `["direct", "group:partners"]`.
- A security administrator's token without `admin: true` and without the system item `identities:write` gets 403 on either
  `PATCH`; a project Owner gets 403.

Built in [external.go](../../internal/auth/principal/external.go) (the rule), the store's `fillEntry` in
[store.go](../../internal/auth/principal/store.go), `UpdateGroup` in [groups.go](../../internal/auth/principal/groups.go),
migration `00166_groups_mark_external.sql`; tests `TestR_AUTH_044_*` in [external_test.go](../../internal/auth/principal/external_test.go)
and [external_test.go](../../test/integration/identity/external_test.go).


### R-AUTH-017 · Self-service profile
Priority: **MVP** · Covers: AUTHN-039, AUTHN-006, AUTHN-040

**The profile.** Every persisted OIDC user has a profile; the screen is in
[api-and-ui.md](api-and-ui.md). It shows:

- the identity from the IdP, read-only;
- groups with their source, and a notice when the last login carried no usable group claim
  (`groupClaimMissing`, R-AUTH-008);
- the effective administrator flag;
- active sessions, which the user can end (R-AUTH-010);
- personal tokens, which the user can create, list, rotate and revoke (R-AUTH-027 to
  R-AUTH-030).

The profile needs no extra unlock step, because the UI session already proves the login.
Creating tokens is guarded by recent authentication (R-AUTH-011).

**Who may hold personal tokens.** The catalog switch for externally created users (AUTHN-006)
becomes `auth.tokens.pat.allowed_groups`:

- empty: every user may hold PATs;
- non-empty: only members of the listed groups may create them.

Existing PATs of users who leave those groups keep working until they expire or are revoked.

**Other principals.** Service accounts and the built-in principal `anonymous` have no profile. The local administrator sees its profile without the tokens
section.

Configuration:

```yaml
auth:
  tokens:
    pat:
      allowed_groups: []  # default (proposed): everyone may create personal tokens
```

Acceptance criteria:

- With `allowedGroups: [developers]`, a user outside `developers` gets 403 `pat_not_allowed`
  from `POST /api/v1/tokens`. A member succeeds.

### R-AUTH-018 · Groups and memberships
Priority: **MVP** · Covers: IAM-013, IAM-014, IAM-016, IAM-018, ADMAPI-013, ADMAPI-014, ADMAPI-015, ADMAPI-016, ADMAPI-017, ADMAPI-018

**Group record:**

- Group names match `^[a-z0-9][a-z0-9._-]{0,127}$`.
- Groups have a description, an `autoJoin` flag (R-AUTH-019), a `membersExternal` switch that makes every member external
  (R-AUTH-044) and an origin: `admin`, `oidc` or `scim`.
- `syncDetached` (default `false`) is set only by a journal replay of a rename (R-AUTH-041,
  [Q-AUTH-206](#q-auth-206--a-group-renamed-after-the-restore-point-is-detached-from-group-synchronization-not-renamed)): group
  synchronization (R-AUTH-008) neither fills nor creates a group that carries it, and the replay removed its `oidc:*`
  memberships. An administrator clears it with `PATCH /api/v1/groups/{name}` and `{"syncDetached": false}`; the API refuses
  `true` with 422 `validation_failed` and the field error `invalid_value` at `/syncDetached`, and a rename leaves it as it is.
- Groups are flat; nesting is not supported.

**Members.** Members are users and service accounts of no project; a project's service account is
no group member (R-AUTH-020). Member lists write service accounts as `sa:<name>`. The built-in principal `anonymous` (R-AUTH-037) cannot be a
member.

**Memberships carry a source:**

| Source | Written by |
|---|---|
| `manual` | Administrators |
| `auto` | Auto-join (R-AUTH-019) |
| `oidc:<providerId>` | Group sync (R-AUTH-008) |
| `scim` | SCIM (R-AUTH-039) |

A principal is a member if any source says so. The management API changes `manual`
memberships only. Removing a member removes only its `manual` membership; the response shows
the remaining sources, so the caller sees why the member is still in the group.

**Ownership and administrator rights:**

- Groups with origin `scim` are owned by the IdP. Renaming them, deleting them or changing their
  members through the API answers 409 `managed_by_scim`; their `membersExternal` is Quader's and changes as on any group.
- Administrator rights and other administration roles come from role bindings in
  [authorization.md](authorization.md) (IAM-016). The group record shows them read-only as
  `roles`.

**Effect of changes.** Every membership change records itself in the change area `auth` in its
own transaction. Tokens and sessions see the new membership on every replica within the
revocation bound of R-AUTH-023, with or without Valkey.

Data model:

```sql
CREATE TABLE user_group (
  principal_id      uuid PRIMARY KEY REFERENCES principal (id) ON DELETE CASCADE,
  description       text    NOT NULL DEFAULT '',
  auto_join         boolean NOT NULL DEFAULT false,
  origin            text    NOT NULL CHECK (origin IN ('admin', 'oidc', 'scim')),
  scim_external_id  text UNIQUE,
  sync_detached     boolean NOT NULL DEFAULT false,  -- set by a replayed rename (Q-AUTH-206)
  members_external  boolean NOT NULL DEFAULT false   -- R-AUTH-044, migration 00166
);

CREATE TABLE group_membership (
  group_id   uuid        NOT NULL REFERENCES user_group (principal_id) ON DELETE CASCADE,
  member_id  uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,  -- user or service_account
  source     text        NOT NULL,       -- 'manual' | 'auto' | 'scim' | 'oidc:<providerId>'
  added_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, member_id, source)
);
CREATE INDEX group_membership_member ON group_membership (member_id);
```

API (administrator; read operations also accept `identities:read`):

| Method and path | Request | Response | Status codes |
|---|---|---|---|
| `POST /api/v1/groups` | `{"name": "team-web", "description": "…", "autoJoin": false, "members": ["alice", "sa:ci-bot"]}` | Group | 201, 400, 422, 404 (unknown member; nothing created), 409 |
| `GET /api/v1/groups?q=&origin=&sort=&limit=&cursor=` | — | Page of groups with member counts, by `name` or `-name` | 200 |
| `GET /api/v1/groups/{name}` | — | Group, including `roles` (read-only) | 200, 404 |
| `PATCH /api/v1/groups/{name}` | Any of `description`, `autoJoin`, `name` (rename), `membersExternal` (R-AUTH-044); recent authentication (R-API-007), `syncDetached` (only `false`) | Group | 200, 400, 401, 404, 409, 412, 422, 428 |
| `DELETE /api/v1/groups/{name}` | —; recent authentication (R-API-007) | — | 204, 401, 404, 409 (`managed_by_scim`) |
| `GET /api/v1/groups/{name}/members?source=&limit=&cursor=` | — | `{"items": [{"principal": "alice", "kind": "user", "sources": ["manual", "oidc:corp"]}]}`, by kind, then by the name shown | 200, 404 |
| `PATCH /api/v1/groups/{name}/members` | `{"add": ["bob"], "remove": ["sa:old-bot"]}`; recent authentication (R-API-007) | Resulting member page | 200, 404 (unknown member; nothing applied), 409 |

Acceptance criteria:

- Removing `alice` from `team-web` through the API while she is also a member through
  `oidc:corp` answers 200. Her remaining source is `oidc:corp`, and she still gets the group's
  rights.
- A service account added as `sa:ci-bot` to `team-web` gets the group's repository grants with
  its SAT.
- `PATCH /api/v1/groups/team-web/members` with `{"add": ["authenticated"]}` answers 404 and
  changes nothing: the name is a reserved username (R-AUTH-007), so it resolves to no user, and
  the built-in principal is never a member.

### R-AUTH-019 · Auto-join groups
Priority: **P1** · Covers: IAM-015

- A group with `autoJoin: true` receives an `auto` membership for every user created afterwards:
  JIT, administrator and SCIM users alike. It is not applied retroactively, and never to
  service accounts, the local administrator or CI identities.
- Clearing the flag does not remove existing `auto` memberships. They can be removed per member
  like manual ones (`PATCH …/members` with `"source": "auto"`). Clearing it is journaled with
  `group.updated` (R-AUTH-041), so a restore to a point before it does not let the users created
  afterwards join again ([Q-AUTH-198](#q-auth-198--a-disable-or-deletion-journals-every-token-it-revokes-and-clearing-auto-join-is-journaled)).
- A group that carries any administration role binding ([authorization.md](authorization.md))
  MUST NOT be auto-join. Setting the flag on such a group, or binding such a role to an
  auto-join group, answers 409 `auto_join_admin_conflict`. Both pages enforce this.
- A group that is a member of a project MUST NOT be auto-join: every user is in an auto-join group, so the membership would make
  every user a member of the project ([authorization.md](authorization.md), R-AUTHZ-026). Setting the flag on such a group answers
  409 `auto_join_member_conflict` and names the projects; the member write refuses an auto-join group with 422 `principal_not_allowed`.
- CI tokens never pick up auto-join groups. Their principal is a CI mapping, not a user, so the
  catalog's widening of CI tokens through default groups (TOK-015) cannot occur.
- The visibility level `internal` ([authorization.md](authorization.md) R-AUTHZ-030, R-AUTHZ-033) draws a wider line than
  auto-join groups: it admits every authenticated caller - users, service accounts' technical tokens, CI tokens - except an
  external user (R-AUTH-044) and that user's tokens. It is how an installation gives `read` to every signed-in caller of the
  organization; an auto-join group still covers users only.

Acceptance criteria:

- With `autoJoin` set on `everyone`, the first login of a new user makes them a member with
  source `auto`. Users created earlier are not members.
- `PATCH /api/v1/groups/platform-admins` with `{"autoJoin": true}` on an administrator group
  answers 409.

### R-AUTH-020 · Service accounts
Priority: **MVP** · Covers: TOK-010, TOK-015, IAM-003

A service account is a non-human principal for automation (deploy jobs outside GitLab, IdP
provisioning, monitoring). It is Quader's answer to the catalog's group-scoped tokens for
subjects without a user account (TOK-010): permissions come from policies bound to the service
account or to its groups, never from placeholder users.

**Properties:**

- A service account belongs to the instance, to one project or to one repository (owner, 2026-11-19, W-26 decision 12): `project`,
  the project's key, fixed at creation, `null` for an account of no project, called instance-wide
  ([Q-AUTHZ-209](authorization.md#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones));
  `repository`, the repository's key within its project, for an account of a repository (R-AUTH-046), `null` otherwise. The
  record states `level`: `instance`, `project` or `repository`.
- Names match `^[a-z0-9][a-z0-9-]{1,62}$` and are unique among the service accounts of the same project, and among the
  instance-wide ones: `partner` may exist in project `web`, in project `mobile` and once instance-wide. A name carries no
  project prefix. A second account of the same name in the same place answers 409 `already_exists`.
- An instance-wide account is shown as `sa:<name>`, a project's account as `sa:<projectKey>/<name>` (`sa:web/partner`), in
  member lists, policy entries, token owners, audit events (which carry `project` as well) and `whoami`. Its principal row
  stores that qualified name; neither a project key nor a name contains `/`, so `UNIQUE (kind, name)` of R-AUTH-016 keeps
  both rules.
- A service account has no login, no session, no UI access and no IdP link.
- It is never a member of a project (422 `principal_not_allowed`): it reaches a project's repositories through policies
  ([Q-AUTHZ-215](authorization.md#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members)).
- It can be a group member (R-AUTH-018) and a policy principal, unless it is a project service account (below).
- It holds technical tokens (R-AUTH-045): named tokens, each a line of `qdr_sat_` secrets with a budget of its own
  ([usage-and-limits.md](usage-and-limits.md) R-LIM-038); at most `max_active_per_principal.sat` of them with a live secret and at
  most `max_technical_tokens_per_account` in all.
- The record states `isAdmin`: whether the account holds the administrator role now, by a binding on the account; always `false`
  for a project's account ([Q-AUTH-209](#q-auth-209--a-token-and-a-service-account-state-whether-the-owner-holds-the-administrator-role)).
  The field is present only for a caller who holds `identities:read`
  ([Q-AUTH-428](#q-auth-428--the-administrator-role-of-a-token-owner-or-a-service-account-is-shown-only-to-a-holder-of-identitiesread-and-to-the-owner-itself)).

**Instance-wide service accounts** are created, changed, disabled, enabled and deleted, and their technical tokens issued, only by
administrators of Quader (`identities:write`; tokens also by owners from P1; Q-AUTHZ-209).

**Repository service accounts** belong to one repository and hold their rights on it at the account: R-AUTH-046 and
[authorization.md](authorization.md) R-AUTHZ-039.

**Project service accounts (owner, [Q-AUTHZ-169](authorization.md#q-authz-169--a-technical-account-for-a-project-belongs-to-the-project)).**
A project's service account lives under the project's routes. It is created, changed, disabled, enabled and deleted by an
Owner of the project ([Q-AUTHZ-208](authorization.md#q-authz-208--four-project-roles-reader-developer-maintainer-owner))
and by `identities:write`, and its tokens are issued and revoked by them; a token an Owner issues has the bounds of
R-AUTH-027 ([Q-AUTHZ-177](authorization.md#q-authz-177--what-a-project-administrator-may-do-with-service-accounts-and-their-tokens),
[R-AUTHZ-026](authorization.md)). It is no group member (422 `project_account_not_groupable`), holds no system role
(422 `role_not_allowed`), and is granted only through policies of its project (422 `outside_project`
elsewhere). A project holds at most 1,000 service accounts, its own and its repositories' together: a create past that answers
409 `service_account_limit_reached` and writes nothing
([Q-AUTH-2030](#q-auth-2030--a-project-holds-at-most-1000-service-accounts)). A project with a service account is not empty. Disabling and deleting follow the rules above for every
service account.

**Owners (P1).** Owners are users who may create, rotate and revoke the account's tokens without
being administrators. They cannot change the account's grants.

**Disable and delete.** Disabling makes all its tokens fail with `principal_disabled`. Deleting
deletes its tokens.

Data model:

```sql
CREATE TABLE service_account (
  principal_id  uuid PRIMARY KEY REFERENCES principal (id) ON DELETE CASCADE,
  description   text NOT NULL DEFAULT ''
);
-- service_account.project_id uuid NULL REFERENCES project (id): R-AUTHZ-026; immutable; principal.name is
-- '<projectKey>/<name>' for a project's account and '<name>' for an instance-wide one

CREATE TABLE service_account_owner (            -- P1
  service_account_id uuid NOT NULL REFERENCES service_account (principal_id) ON DELETE CASCADE,
  user_id            uuid NOT NULL REFERENCES app_user (principal_id) ON DELETE CASCADE,
  PRIMARY KEY (service_account_id, user_id)
);
```

API. The routes under `/api/v1/service-accounts/{name}` address only instance-wide accounts and need an administrator
(`identities:read`, `identities:write`); the routes under `/api/v1/projects/{projectKey}/service-accounts` address the
accounts of that project and admit, besides those capabilities, an Owner of the project (R-AUTHZ-026). Token operations
also by owners from P1.

| Method and path | Request | Status codes |
|---|---|---|
| `POST /api/v1/service-accounts` | `{"name": "ci-bot", "description": "…", "owners": ["alice"]}`: an instance-wide account | 201, 400, 409, 422 |
| `GET /api/v1/service-accounts?q=&project=&sort=&limit=&cursor=` | — : every service account, instance-wide and of every project, each with its `project` (`null` for none), sorted by `name` (`sort=-name` backwards), accounts of one name by `project`, the instance-wide one first ([Q-UI-2604](api-and-ui.md#q-ui-2604--a-list-of-every-projects-policies-or-accounts-is-in-the-order-of-the-names-it-shows)); `project=<key>` keeps the accounts of that project | 200 |
| `GET /api/v1/service-accounts/{name}` | — | 200, 404 |
| `PATCH /api/v1/service-accounts/{name}` | `description`, `owners` | 200, 404, 412, 428 |
| `POST /api/v1/service-accounts/{name}/disable`, `…/enable` | — (the enable with recent authentication, R-API-007) | 204, 401, 404 |
| `DELETE /api/v1/service-accounts/{name}` | — | 204, 404 |
| `/api/v1/service-accounts/{name}/technical-tokens[/{tokenName}[/secrets]]` | See R-AUTH-045 | 200, 201, 204 |
| `POST /api/v1/projects/{projectKey}/service-accounts` | `{"name": "partner", "description": "…"}` | 201, 400, 404, 409, 422 |
| `GET /api/v1/projects/{projectKey}/service-accounts?q=&limit=&cursor=`, `GET /api/v1/projects/{projectKey}/service-accounts/{name}` | — | 200, 404 |
| `PATCH /api/v1/projects/{projectKey}/service-accounts/{name}` | `description`, `owners` | 200, 404, 412, 428 |
| `POST /api/v1/projects/{projectKey}/service-accounts/{name}/disable`, `…/enable` | — (the enable with recent authentication, R-API-007) | 204, 401, 404 |
| `DELETE /api/v1/projects/{projectKey}/service-accounts/{name}` | — | 204, 404 |
| `/api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens[/{tokenName}[/secrets]]` | See R-AUTH-045 | 200, 201, 204 |

A project the caller is no member of answers 404 on its routes, as a missing project does; a member that is not its Owner
gets 403.

Acceptance criteria:

- A SAT of `ci-bot`, whose only grant is deploy on `web/npm-local`, can `npm publish` to
  `https://quader.example.com/api/npm/web/npm-local/`. `npm whoami` prints `sa:ci-bot`.
- An Owner of `web` creates `partner` with `POST /api/v1/projects/web/service-accounts` (201), an Owner of `mobile`
  creates `partner` in `mobile` (201), and an administrator creates the instance-wide `partner` with
  `POST /api/v1/service-accounts` (201); a second `partner` in `web` answers 409 `already_exists`. `npm whoami` with a
  token of the first prints `sa:web/partner`; `GET /api/v1/service-accounts/partner` returns the instance-wide account,
  and `GET /api/v1/service-accounts?project=web` lists `partner` with `"project": "web"`. The Owner of `web` gets 403 on
  `POST /api/v1/service-accounts` and 404 on `POST /api/v1/projects/mobile/service-accounts`.
- No path creates a session for a service account. `POST /auth/local/login` with
  `{"username": "sa:ci-bot", "password": "<its SAT>"}` answers 401 `invalid_credentials`, and
  `GET /api/v1/users/me/sessions` with the SAT answers 403.

### R-AUTH-046 · Service accounts of a repository
Priority: **MVP** · Covers: BEYOND-030

The owner's decision 12 of 2026-11-19 (W-26): "Es gibt technische Token auf Instanz, Projekt und Repo-Ebene. Jeweils mit eigenem
Budget." Decision 13: an account for the rights, a token for the budget, and rights are given once, at the account. A repository
therefore has service accounts of its own.

- **Who administers one** ([Q-AUTH-417](#q-auth-417--a-repositorys-service-accounts-are-administered-by-the-projects-owners)): an
  Owner of the repository's project and a holder of `identities:write`, with the token rules an Owner has for a project's account
  (R-AUTH-027: never non-expiring, at most `sat.max_ttl`, `admin: false`, no `system` item, not self-rotatable). No repository-level
  right administers accounts.
- **Name**: `^[a-z0-9][a-z0-9-]{1,62}$`, unique among the accounts of the repository; referenced as
  `sa:<projectKey>/<repoKey>/<name>`, which is its stored principal name (neither key nor name contains `/`, so `UNIQUE (kind, name)`
  holds).
- **How many**: they count among the at most 1,000 service accounts of the project (R-AUTH-020): a create past that answers 409
  `service_account_limit_reached` ([Q-AUTH-2030](#q-auth-2030--a-project-holds-at-most-1000-service-accounts)).
- **Rights**: a set of the repository actions of [authorization.md](authorization.md) R-AUTHZ-006 (`read`, `annotate`, `deploy`,
  `overwrite`, `delete`, `manage`) on its own repository, stored at the account ([authorization.md](authorization.md) R-AUTHZ-039);
  at least one; `read` by default. It is no policy principal, no group member, no project member and holds no role (422
  `outside_repository`, `project_account_not_groupable`, `principal_not_allowed`, `role_not_allowed`).
- **Technical tokens** below it as for every account (R-AUTH-045).
- **Disable and delete** as R-AUTH-020.
- **When its repository is deleted**, its accounts are deleted with the repository's row (`ON DELETE CASCADE` of
  `service_account.repository_id`), and a trigger of the same migration deletes each account's principal row, which takes its tokens
  with it; its grants end with the repository's lifecycle as every grant on it does. The tokens of its accounts are revoked already in
  the transaction that marks a repository with content `deleting`, so they stop authenticating while the delete job runs.
- **When its repository moves** to another project (R-REPO-060), its accounts move with it: in the move's transaction each stored
  name becomes `<new projectKey>/<repoKey>/<name>` and `service_account.project_id` the new project; the account's ID, its rights, its
  technical tokens, their budgets and their rules at the repository stay; `serviceaccount.updated` records `moved`. Rules of the old
  project that name its tokens stay and apply in that project only.
- **A project** that holds a repository with accounts is not empty in the sense of R-AUTHZ-026 only through that repository.

Data model (migration of work package 1):

```sql
ALTER TABLE service_account ADD COLUMN repository_id bigint NULL REFERENCES repositories (id) ON DELETE CASCADE;
-- repository_id implies project_id = the repository's project; guarded by a trigger (SQLSTATE AI005)
CREATE TABLE service_account_repository_grant (
  service_account_id  uuid PRIMARY KEY REFERENCES service_account (principal_id) ON DELETE CASCADE,
  actions             text[] NOT NULL CHECK (cardinality(actions) >= 1
                        AND actions <@ ARRAY['read', 'annotate', 'deploy', 'overwrite', 'delete', 'manage'])
);
```

API (each operation declares `identities:read` or `identities:write`, `project: path.projectKey`, `projectRole: owner`):

| Method and path | Request | Status codes |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts?q=&limit=&cursor=` | — | 200, 404 |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts` | `{"name": "ci", "description": "release pipeline", "actions": ["read", "deploy"]}` | 201, 400, 404, 409, 422 |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}` | — | 200, 404 |
| `PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}` | `description`, `actions`; recent authentication (R-API-007) | 200, 401, 404, 412, 422, 428 |
| `POST …/{name}/disable`, `…/enable` | — (the enable with recent authentication, R-API-007) | 204, 401, 404 |
| `DELETE …/{name}` | — | 204, 404 |
| `…/{name}/technical-tokens[/{tokenName}[/secrets]]` | R-AUTH-045 | |

A repository account:

```json
{
  "name": "ci",
  "reference": "sa:web/npm-local/ci",
  "level": "repository",
  "project": "web",
  "repository": "npm-local",
  "description": "release pipeline",
  "actions": ["read", "deploy"],
  "status": "active",
  "isAdmin": false,
  "technicalTokens": 1,
  "createdAt": "2026-11-20T09:00:00Z",
  "version": 1
}
```

*(example)* `GET /api/v1/service-accounts?project=web` lists the repository accounts of `web` with `level: "repository"` beside the
project's.

Acceptance criteria:

- An Owner of `web` creates `ci` on `web/npm-local` with `read` and `deploy` (201, `sa:web/npm-local/ci`); a token of it publishes to
  `web/npm-local` and gets 404 from `web/npm-remote`; naming it in a policy answers 422 `outside_repository`.
- Moving `web/npm-local` to `mobile` renames the account `sa:mobile/npm-local/ci`; its token keeps working on the moved repository;
  its technical token's usage history is unchanged.
- Deleting `web/npm-local` deletes the account; a token of it answers 401 afterwards.

### R-AUTH-021 · Dormant-user deactivation
Priority: **P1** · Covers: quader-only

Without SCIM, deactivating a person at the IdP does not reach Quader; their PATs keep working.
Dormancy bounds that window:

- The daily task `user-dormancy` (R-AUTH-043), which runs once per slot on a `worker` replica,
  disables every active user with origin `jit` or `admin` whose `last_interactive_auth_at` (or
  `created_at` if they never logged in) is older than `dormancy_period`. The disable uses reason
  `dormant` and keeps the tokens.
- Users managed by SCIM and the local administrator are exempt. A dormant administrator is disabled like every other user,
  the last one too ([Q-AUTHZ-360](authorization.md#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)).
- While a user is disabled, their tokens fail with `principal_disabled`.
- A successful OIDC login re-enables a dormant user automatically, because the IdP has just
  vouched for the account. A user disabled by an administrator stays disabled.
- `user.dormancy_warning` is emitted `dormancy_warning` before the deadline, once per user and
  dormancy period. The task sets `dormancy_warned_at` with a conditional update (null, or older
  than the user's last interactive authentication) and writes the event in the same transaction
  only when the update changed the row, so a run that is resumed on another worker or repeated
  emits it once. Webhooks can carry it
  ([operations-and-observability.md](operations-and-observability.md)), and email is P2.
- `dormancy_period: 0` switches the job off. The default is on, with 90 days (decided in
  Q-AUTH-5). It matches the default PAT lifetime (R-AUTH-026): a user who renews tokens at the
  default cadence logs in through the UI anyway, because creating a token needs a session.
- The 401 for a dormant user's token carries `principal_disabled`, and its human-readable text
  says that one sign-in at `<web interface>/ui/` (its origin, [endpoints.md](endpoints.md) Q-EP-111) re-enables the account: the
  problem `detail` on `/api/v1/…`, and the `error` and `message` fields on npm endpoints, which npm prints
  (R-NPM-005 in [formats/npm.md](formats/npm.md)). NuGet clients report only the status code;
  their users learn the reason from the UI. A user disabled for any other reason gets the same code
  without that hint.

Configuration:

```yaml
auth:
  users:
    dormancy_period: 2160h   # default: 90 days; 0 disables (Q-AUTH-5)
    dormancy_warning: 336h   # default: 14 days; shorter than dormancy_period
```

Acceptance criteria:

- Set `last_interactive_auth_at` 91 days back and run the job. The user's PAT gets 401
  `principal_disabled`. One OIDC login later the same PAT works again.

Built in [dormancy.go](../../internal/auth/principal/dormancy.go) (`RunDormancy`, schedule `30 4 * * *`); the disable re-checks the
dormancy in its transaction, so a sign-in after the list keeps the user, and the last active administrator stays active (R-AUTHZ-022).
The warning goes only to users whose deadline lies ahead. Test: `TestR_AUTH_021_DormantUsersAreDisabledAndOneSignInEnablesThem`.

## Tokens

### R-AUTH-022 · Token types and format
Priority: **MVP** · Covers: TOK-002, TOK-004, TOK-006

**Token types** (INV-8):

| Type | Prefix | Owner principal | Issued by |
|---|---|---|---|
| Personal access token (PAT) | `qdr_pat_` | user | the user (UI, API, npm web login, device login) |
| Service-account token (SAT) | `qdr_sat_` | service account; each SAT is a secret of one technical token (R-AUTH-045), which the UI and the API name a technical token | administrators, Owners of the account's project, owners (P1), `quader admin` |
| CI token (CIT) | `qdr_cit_` | CI identity mapping | the CI exchange only ([ci-federation.md](ci-federation.md)) |
| Bastion token (BST) | `qdr_bst_` | Bastion registration (principal kind `bastion`) | holders of `endpoints:write`, `quader admin bastion token create`; accepted only by the Bastion interface ([bastion.md](bastion.md) R-BAS-004, R-BAS-005; phase 5b) |
| Link to a stored file (LNK) | `qdr_lnk_` | none: the link subject of one file | whoever may read the file and deploy to its path; read only from the path of `/files/-/<link>/<name>`, an unknown token in a header ([storage.md](storage.md) R-STOR-112, R-STOR-113); shown again from its sealed copy ([Q-STOR-535](storage.md#q-stor-535--a-link-is-stored-sealed-and-shown-again)), the one exception to "exactly once" below |

**Format.** The format is exact, so independent implementations and secret scanners agree:

```text
random   = 32 bytes from crypto/rand
body     = prefix + base62(random as unsigned big-endian integer, fixed width 43)
checksum = base62(CRC-32/IEEE(body as ASCII), fixed width 6)      // Go: crc32.ChecksumIEEE
token    = body + checksum                                         // always 57 characters
```

- The alphabet is `0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz`, most
  significant digit first, left-padded with `0`. 43 base62 digits hold 256 bits; 6 digits hold
  32 bits.
- The scanner pattern is `\bqdr_(?:pat|sat|cit|bst|lnk)_[0-9A-Za-z]{49}\b`; `bst` joins with the Bastion token (phase 5b),
  whose row widens the `type` check of `api_token` in the same change; `lnk` with the links to a stored file, kept in `file_link`.
- The test vector of a link, 32 zero bytes as `random`: `qdr_lnk_000000000000000000000000000000000000000000005aUGf`, CRC-32
  `04ec09b1`, SHA-256 `4a6d5eed980749a1ed6cc8df2079e6095f1d40b081bcd5b16387d3640516c0bf`.
- The checksum lets a scanner reject random look-alikes offline. It is not a security mechanism.
- **The Hub spelling** (owner, 2026-12-11, [ADR-368](../decisions.md#adr-368--a-quader-token-has-a-second-spelling-the-hugging-face-hubs-read-only-on-the-routes-that-declare-it)):
  a `pat`, `sat` or `cit` is also written `hf_qdr<type><rest>`, the token with `hf_` before it and its two underscores dropped, 58
  characters of letters and digits after `hf_`. It is the same credential, nothing of it is stored: the stage maps it back and validates
  the token it spells, so a wrong checksum or length is refused without a lookup and a token of the Hub (`hf_` and 34 characters) is never
  one. It exists because llama.cpp sends a token only in the Hub's form ([formats/huggingface.md](formats/huggingface.md) R-HF-009), and it
  is read only on the routes that declare it (R-AUTH-001 item 2). It is no token type: no prefix of the table above changes or joins.
  Its scanner pattern is `\bhf_qdr(?:pat|sat|cit)[0-9A-Za-z]{49}\b`; the test vector's spelling is
  `hf_qdrpat00000000000000000000000000000000000000000003INAaE`.

  | Spelling | Example | Read on |
  |---|---|---|
  | Quader's | `qdr_pat_<43 digits><6 checksum digits>`, 57 characters | every route |
  | The Hub's | `hf_qdrpat<43 digits><6 checksum digits>`, 58 characters | the routes of `Route.HubTokenSpelling` only |
- Test vector, with 32 zero bytes as `random`:
  - `qdr_pat_00000000000000000000000000000000000000000003INAaE`;
  - CRC-32 is `b3ffeff6`;
  - its SHA-256 is
    `82637bd67e995888ff39b1321d6c947df93e78ef76198102b341083b046ddb37`.
- The token secret appears exactly once, in the response that creates it (create, rotate, npm or
  device login completion, `quader admin token create`). No API, log, audit event or database
  column returns it later.
- Each token has a public `hint`, the prefix plus the first 4 characters of the random part (for
  example `qdr_pat_3kQ9`), so users can tell their tokens apart in lists. 24 of 256 bits are
  disclosed; the remaining entropy is ample.

**Reference tokens (TOK-004).** Every Quader token is what the catalog calls a reference token:
an opaque string that is resolved through the database on every uncached request (R-AUTH-023).
There is no second, self-contained form of a Quader token (TOK-003 is P2). The registry token of the OCI
token service (`qdr_rgt_`, P1, [formats/oci.md](formats/oci.md) R-OCI-005) is no token type of this
table: it is a short-lived, MAC-signed narrowing of the Quader token that requested it, named after that
token by the SHA-256 of its secret, never stored, verified through the cache of R-AUTH-023, and not
matched by the scanner pattern above. Consequences for the Quader tokens:

- The create request has no "also issue a reference token" option; the one token it returns is
  the reference.
- No payload limit applies. Scope and group memberships live in PostgreSQL, not in the string,
  so long or many group names never change the token.
- Every type is exactly 57 characters. This settles the catalog's open point between a
  64-character and a 128-character form: Quader uses neither.

**Attributes.** Every token carries the attributes of TOK-002, adapted:

- ID (UUIDv7), type, owner principal, description: what the token's creator wrote, the name the token lists show, without a
  bidirectional control ([architecture.md](architecture.md) R-ARCH-005, 422 `validation_failed`); a token the server makes for a purpose of its own
  has none, and the screen words it from `createdVia` (the token of an upload from the screen, `upload`; a Bastion's declared token,
  `configuration`; the token of the npm web login, `npm-web-login`, of the device login, `device-login`, and of Terraform's login,
  `terraform-login`, with its creation time),
  as the server stores no phrase it makes up
  ([api-and-ui.md](api-and-ui.md#q-ui-1653--the-server-stores-no-phrase-it-makes-up-the-screen-words-the-thing-from-a-fact-of-the-api) Q-UI-1653);
- scope (R-AUTH-024);
- creation time and creator, `createdVia`;
- expiry (R-AUTH-026);
- the revocation fields;
- `rotatedFrom`;
- `lastUsedAt` and `lastUsedAddr` (R-AUTH-031).

There is no issuer or audience attribute. Tokens are valid only on the installation whose
database holds them.

Acceptance criteria:

- A unit test reproduces the test vector above.
- One million generated tokens are all 57 characters long, unique, matched by the scanner
  pattern, and pass the checksum.
- Flipping any single character of a valid token fails the checksum, and the request is
  rejected without a database query.
- The Hub spelling of every `pat`, `sat` and `cit` is 58 characters, passes llama.cpp's form check and maps back to its token; a wrong
  checksum, a wrong length, a `bst`, a `lnk` and a token of the Hub are none (unit `TestR_AUTH_022_TheHubSpellingIsTheSameToken`,
  `TestR_AUTH_022_OnlyTheHubSpellingOfATokenIsOne`).

### R-AUTH-045 · Technical tokens
Priority: **MVP** · Covers: BEYOND-030

The owner's decisions 6, 12 and 13 of 2026-11-19 (W-26): a technical token's budget hangs on the single token ("Ich kann hier für
jedes System einen eigenen Token ausstellen und die Budgets damit pro System genau einstellen"); an account for the rights, a token
for the budget; each token has a name for its system; a rotated token keeps its budget and its consumption. "Technical token" is
the owner's word and the name in the UI and the API; the principal kind stays `service_account` and the secrets stay `qdr_sat_`
([Q-AUTH-415](#q-auth-415--a-technical-token-is-a-named-line-of-secrets-of-a-service-account-and-its-identity-is-the-budgets-subject)).

- **What it is.** A technical token is a named token of one service account (of the instance, a project or a repository, R-AUTH-020,
  R-AUTH-046) with an immutable ID: the subject of its budget ([usage-and-limits.md](usage-and-limits.md) R-LIM-001). Its secrets are
  `qdr_sat_` tokens of R-AUTH-022 to R-AUTH-031, each a row of `api_token` that names the technical token. It has one live secret,
  two during a rotation's overlap.
- **Name**: required, `^[a-z0-9][a-z0-9-]{0,62}$`, the system that uses it (`nightly-mirror`, `release`), unique among the account's
  technical tokens and immutable. A description of at most 1024 characters.
- **Rights** come from the account; a secret's scope narrows them as every scope does (R-AUTH-024, R-AUTHZ-013).
- **Create** issues the technical token with its first secret, under R-AUTH-027 (the creators, the derivation rule, the bounds of an
  Owner) and R-AUTH-026 (lifetimes).
- **Rotation** (R-AUTH-030) of a secret keeps the technical token: its ID, name, budget, rule and consumption.
- **A new secret** (`POST …/{tokenName}/secrets`) is issued for a technical token that has no live secret (every secret expired or
  revoked; 409 `technical_token_active` otherwise), by whoever may create one, with the request of a create without `name`
  ([Q-AUTH-416](#q-auth-416--an-ended-technical-token-gets-a-new-secret-and-keeps-its-name-its-budget-and-its-history)). It keeps the
  technical token as rotation does.
- **Revoke** a secret as today (`DELETE /api/v1/tokens/{id}`, R-AUTH-029); the technical token stays, listed as revoked, until it is
  deleted or gets a new secret.
- **Delete** (`DELETE …/{tokenName}`) revokes its live secrets (`token.revoked`, journaled) and deletes the technical token; its rules
  go with the limits task and its usage stays until its retention ([usage-and-limits.md](usage-and-limits.md) R-LIM-028).
- **Limits on the number**: an account holds at most `auth.tokens.max_active_per_principal.sat` (20) technical tokens with a live
  secret, the predecessor in a rotation's overlap not counted (409 `token_limit_reached`), and at most
  `auth.tokens.max_technical_tokens_per_account` (100) technical tokens in all (409 `technical_token_limit_reached`).
- **Retention**: when `token-cleanup` (R-AUTH-043) deletes the last secret row of a technical token that has no live secret, it
  deletes the technical token too. A technical token that gets a new secret while the task runs stays, with that secret
  ([Q-AUTH-45840](#q-auth-45840--the-cleanup-locks-a-technical-token-and-looks-at-its-secrets-again)).
- **What changes for the existing accounts**: the project and instance accounts keep their rights; their token operations become the
  technical-token operations below and `POST …/tokens` of a service account goes (`DELETE …/tokens`, which revokes every token of
  an account of the instance or a project, stays, R-AUTH-029). The migration deletes the stored SATs, which name no technical token;
  their accounts stay and get technical tokens anew (pre-alpha, [CLAUDE.md](../../CLAUDE.md),
  [Q-AUTH-418](#q-auth-418--the-command-issues-a-secret-of-a-named-technical-token-and-the-migration-deletes-the-stored-sats)).

Data model (migration of work package 1):

```sql
CREATE TABLE technical_token (
  id                  uuid PRIMARY KEY,                                  -- UUIDv7; the budget subject
  service_account_id  uuid NOT NULL REFERENCES service_account (principal_id) ON DELETE CASCADE,
  name                text NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
  description         text NOT NULL DEFAULT '' CHECK (length(description) <= 1024),
  created_at          timestamptz NOT NULL DEFAULT now(),
  created_by          uuid NULL REFERENCES principal (id) ON DELETE SET NULL,
  revision            bigint NOT NULL DEFAULT 1,                          -- the ETag of the record (R-API-012)
  UNIQUE (service_account_id, name)
);
ALTER TABLE api_token ADD COLUMN technical_token_id uuid NULL REFERENCES technical_token (id) ON DELETE CASCADE;
ALTER TABLE api_token ADD CONSTRAINT api_token_sat_technical CHECK ((type = 'sat') = (technical_token_id IS NOT NULL));
```

The token cache entry carries `technical_token_id`, and the authentication stage puts it into `caller.Credential.TechnicalTokenID`
(R-AUTH-023), so the subject is known without a query.

API, below each account's base path (`/api/v1/service-accounts/{name}`, `/api/v1/projects/{projectKey}/service-accounts/{name}`,
`/api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}`):

| Method and path | Request | Status codes | Permission |
|---|---|---|---|
| `GET …/technical-tokens` | — | 200, 404 | `identities:read`, or an Owner below a project |
| `POST …/technical-tokens` | `{"name": "nightly-mirror", "description": "…", "ttlSeconds": 2592000, "scope": {"inherit": true, "endpoints": []}, "selfRotatable": false}` | 201 with the secret, 400, 403, 404, 409, 422 | the creators of R-AUTH-027 |
| `GET …/technical-tokens/{tokenName}` | — | 200 with its `ETag`, 304, 404 | as the list |
| `PATCH …/technical-tokens/{tokenName}` | `description`, with `If-Match` | 200, 404, 412, 428 | `identities:write`, or an Owner below a project |
| `DELETE …/technical-tokens/{tokenName}` | — | 204, 404 | `tokens:revoke`, which every role that holds `identities:write` holds, or an Owner below a project ([Q-AUTH-420](#q-auth-420--the-delete-of-a-technical-token-is-declared-with-tokensrevoke)) |
| `POST …/technical-tokens/{tokenName}/secrets` | as the create, without `name` and `description` | 201 with the secret, 403, 404, 409 `technical_token_active` | as the create |

A technical token:

```json
{
  "id": "0193f2a5-11aa-7d3e-9b02-5c6d7e8f9a0b",
  "name": "nightly-mirror",
  "description": "the partner's nightly mirror job",
  "account": {"reference": "sa:web/partner", "level": "project", "project": "web", "repository": null},
  "state": "active",
  "secrets": [
    {"id": "0193f2a5-2b3c-7d4e-8f50-6a7b8c9d0e1f", "hint": "qdr_sat_7Hq2", "scope": {"inherit": true, "admin": false, "repositories": [], "system": []}, "createdAt": "2026-11-20T09:00:00Z", "expiresAt": "2026-12-20T09:00:00Z", "revokedAt": null, "lastUsedAt": "2026-11-21T02:00:11Z", "rotatedFrom": null}
  ],
  "limit": {"rule": "0193f2a6-0000-7000-8000-000000000001", "profile": "technical", "overrides": 1},
  "createdAt": "2026-11-20T09:00:00Z",
  "createdBy": "priya"
}
```

*(example)* `state` is `active` (a live secret), `expired` or `revoked` (none live, by the last secret's end); `secrets` are the live
secrets, newest first, or the last one of a token without a live secret; `limit` is the token's own rule at its account's place,
`null` when the default applies (the limits area fills it, R-LIM-038). The answer of a create and of a new secret adds `token` (the
secret, shown once) and its `secretId`. A token record of `GET /api/v1/tokens` of type `sat` carries `technicalToken: {"id", "name"}`.

Acceptance criteria:

- An administrator creates `nightly-mirror` for `sa:partner` (201 with the secret); a second `nightly-mirror` for the same account
  answers 409 `already_exists`; one for `sa:web/partner` is accepted.
- Rotating its secret with an overlap keeps `id` and `name`; both secrets authenticate as the same technical token.
- After the secret expired, `POST …/nightly-mirror/secrets` answers 201 and the token keeps its rule; while a secret is live it
  answers 409 `technical_token_active`.
- The 21st technical token with a live secret of one account answers 409 `token_limit_reached`.

### R-AUTH-023 · Token storage, validation and caching
Priority: **MVP** · Covers: TOK-004, TOK-032

**Storage.** PostgreSQL stores the SHA-256 of the full 57-character string (INV-8). With 256
bits of entropy, a salt or a slow hash adds nothing, and a single indexed lookup suffices.

**Validation steps.** These run in order:

1. Syntax: the prefix is known, the length is 57, the alphabet is base62, and the checksum
   matches. Failure gives 401 with no database access and counts nothing in the throttle of R-AUTH-038.
2. The replica's token cache (below), keyed by the hash. On a miss, or while the freshness gate
   below bypasses the cache, the replica's memory of rejected tokens (below) is asked: a token in it
   gives 401 with no query and no count (a download grant's token was read by its ID before that,
   R-EP-021). Then the failed-credential throttle of R-AUTH-038 is checked, then
   `SELECT … FROM api_token WHERE secret_sha256 = $1`, joined with the owner's status. A registry
   token (P1, [formats/oci.md](formats/oci.md) R-OCI-005) enters here, once its MAC verified, with the
   hash and the type it carries, so a revocation stops it within the bound below.
3. The token is rejected unless all of the following hold:
   - `revoked_at IS NULL`;
   - `expires_at IS NULL OR expires_at > now()`;
   - the owner principal has `status = 'active'`.

   The type in the prefix must equal the row's `type`.
4. A use of a revoked or expired token whose row still exists writes `token.rejected` with the
   reason, at most once per token per hour (R-AUTH-041). The hour is kept in the row, not in a
   replica: `UPDATE api_token SET rejection_logged_at = now() WHERE id = $1 AND
   (rejection_logged_at IS NULL OR rejection_logged_at < now() - interval '1 hour')`, and the event
   is written in the same transaction only when the update changed the row. The cluster as a whole
   therefore writes one event per token and hour, whatever the number of replicas. The statement
   runs only when the row read in step 2 shows `rejection_logged_at` null or older than one hour,
   so a client that keeps presenting a revoked token causes one write per hour, not one per
   request.

**Caches.** Each replica keeps five registered in-process caches
([architecture.md](architecture.md) R-ARCH-018):

| Cache | Key | Holds |
|---|---|---|
| `auth_tokens` | secret hash | the token row and its owner's status |
| `auth_sessions` | secret hash | the session row and its principal's status (R-AUTH-010) |
| `auth_principals` | principal ID | status and group memberships |
| `auth_settings` | — | the row of R-AUTH-040 |
| `auth_token_rejections` | secret hash and token type | that a lookup found the token unknown, revoked or expired |

- The first four hold positive results only. Their `SafetyTTL` is `cache_ttl`, which bounds staleness only if an
  invalidation were ever lost through a defect; the revocation bound below does not depend on it.
- The caches never move to Valkey, the token cache included: no entry is ever read from or written
  to Valkey, and Valkey holds no shared second level of them (Q-AUTH-9). Each replica fills its own
  caches from PostgreSQL. Valkey carries only the change messages of the area `auth` below.
- `auth_token_rejections` holds rejections only, each for one minute (the window of the failed-credential throttle), at most 4,096 of
  them, the least recently used leaving first ([Q-AUTH-36551](#q-auth-36551--a-rejected-token-is-remembered-for-a-minute-read-once-and-counted-once)). A disabled owner and a lookup
  PostgreSQL did not answer are not kept. An entry only refuses: nothing is ever accepted from it. It is asked while the freshness gate is
  closed as well, since a rejection that is a minute old gives nobody access.

**Invalidation.** Every change that ends, narrows or alters a credential, a principal or a setting
records itself in the change area `auth` ([architecture.md](architecture.md) R-ARCH-018) in its
own transaction. That covers revocation, rotation, a session's end, principal disable, enable or
delete, membership changes and settings changes. A write that makes a value valid that was made outside Quader (an Ollama key that is
registered, a Bastion or SCIM token the configuration declares) records itself too, which ends the value's remembered rejection on
each replica that applies the change.
- The payload names the token ID with the hash of the ended credential, the session ID or the
  principal ID; it never carries a live secret (R-ARCH-018 rules).
- After commit, the writing replica evicts at once, and Valkey carries the change to the other
  replicas as an early eviction. The change-log poll applies it on every replica whatever Valkey
  does. Only the poll advances the replica's applied epoch, so a lost, delayed or forged Valkey
  message can neither hide nor delay a revocation.
- A fill reads the applied epoch of `auth`, and of every other area that invalidates the cache,
  before its query, and caches the result only if the epochs are unchanged afterwards
  (R-ARCH-018). A fill that raced a revocation therefore serves its one request and is never
  cached.

**Freshness gate (Q-AUTH-10).** A replica answers from these caches only while its last completed
change-log poll started less than `auth.revocation_bound` ago
(`cluster.ChangesFreshWithin(auth.revocation_bound)`, measured on the replica's monotonic clock).
Otherwise every lookup goes to PostgreSQL as on a miss and no acceptance is cached; a remembered
rejection still answers. A lookup that
PostgreSQL does not answer within the request's retry budget
([ha-and-helm.md](ha-and-helm.md) R-HA-009) gives 503 (R-AUTH-001), never an answer from the cache.
`quader_auth_cache_bypassed_total{reason="changes_stale"}` counts these lookups.

The gate is deliberately stricter than the `invalidation` readiness check of R-ARCH-018, which
takes a replica out of the Service only once its poll is older than `cluster.epoch_max_staleness`
(at least the PostgreSQL readiness window of about 15 s, [ha-and-helm.md](ha-and-helm.md)
R-HA-008). The caches are bypassed from `auth.revocation_bound` on, so a replica that is still in
the Service never answers from a cache older than the bound (Q-AUTH-10).

Concurrent lookups of one token on one replica share one query, and so do those of a session or a principal while the gate bypasses
the caches, provided that query started less than `auth.revocation_bound` before the joining request
arrived; while the gate is closed no acceptance is cached, a rejection is remembered. The query then started after every change older
than the bound, so sharing keeps the revocation bound. While lookups finish within the bound, a
replica therefore has one lookup per credential in flight, and a gate that trips on every replica
during a slow PostgreSQL does not multiply the database's load by the request rate.

The shared query belongs to no request: it runs on its own under the retry budget of `database.retry`, every request of it, the
one that started it too, waits under its own context, and a request whose client goes away neither ends the query nor hands its
end to the others. A request that joined a query gets that query's answer, a `503` too, so it waits for one retry budget and not
for one per query it joined (Q-AUTH-208).

**Revocation latency.** A revoked token, an ended session or a disabled principal MUST be rejected
by every replica within `auth.revocation_bound` (2 s) after the change committed. The bound holds
whatever Valkey does: available, unavailable, failed over, emptied, partitioned from one replica
or carrying forged messages. It also holds for a replica cut off from PostgreSQL, which answers
503 instead. While Valkey works, a change typically applies within 100 ms
([architecture.md](architecture.md) R-ARCH-027, P-13). A poll reads every change committed before
it started ([READ COMMITTED](https://www.postgresql.org/docs/current/transaction-iso.html#XACT-READ-COMMITTED)),
which is why a poll younger than the bound proves it. Startup MUST fail, naming both keys, if
`auth.revocation_bound` is below 2 × `cluster.epoch_poll_interval` or above 10 s.

The bound also holds for the job that finishes a large delete for a request ([storage.md](storage.md) R-STOR-018):
before each batch it reads the token or the session that queued it by its ID from PostgreSQL, and the principal through
the principal cache under the freshness gate, so a batch that begins later than the bound after a revocation, a
withdrawing end of the session or a disable removes nothing ([storage.md](storage.md) Q-STOR-190,
[authorization.md](authorization.md) Q-AUTHZ-260, Q-AUTHZ-261).

It holds for a request whose body is still arriving, too: a write of `/files/`, of the screen's content route or of a format
authenticates its credential again after the body and before it is decided again and commits ([authorization.md](authorization.md)
R-AUTHZ-015), with the same reads as the job. A token revoked is 401 `invalid_token`, a session ended 401 `session_expired`, a
principal disabled or deleted 401 `principal_disabled`; a group left is decided on, and a refusal it causes is 403 naming it;
nothing is committed. A token that expired or a session that timed out
meanwhile does not refuse: no one withdrew it, and the request was accepted while it lived (Q-AUTH-612).

**Retention.** The `token-cleanup` task (R-AUTH-043) deletes token rows `retention_after_end`
after expiry or revocation. A deleted row means an unknown token. The audit trail keeps the
history. The tokens of a deleted Bastion registration are kept as long in `bastion_deleted_token`, so
step 4 holds for them ([bastion.md](bastion.md) Q-BAS-15533).

Data model:

```sql
CREATE TABLE api_token (
  id                 uuid        PRIMARY KEY,                       -- UUIDv7
  type               text        NOT NULL CHECK (type IN ('pat', 'sat', 'cit')),
  secret_sha256      bytea       NOT NULL UNIQUE CHECK (octet_length(secret_sha256) = 32),
  hint               text        NOT NULL,
  principal_id       uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
  description        text        NOT NULL CHECK (char_length(description) <= 1024
                                                 AND (char_length(description) >= 1
                                                      OR created_via IN ('upload', 'configuration', 'npm-web-login',
                                                                         'device-login', 'terraform-login'))),
  scope              jsonb       NOT NULL,                          -- R-AUTH-024
  self_rotatable     boolean     NOT NULL DEFAULT false,            -- R-AUTH-030
  created_at         timestamptz NOT NULL DEFAULT now(),
  created_by         uuid        REFERENCES principal (id) ON DELETE SET NULL,
  created_via        text        NOT NULL CHECK (created_via IN ('ui', 'api', 'npm-web-login', 'device-login', 'terraform-login',
                                                                'admin-cli', 'rotation', 'ci-exchange', 'configuration',
                                                                'upload')),
  expires_at         timestamptz,                                    -- NULL only for an allowed non-expiring SAT
  revoked_at         timestamptz,
  revoked_by         uuid        REFERENCES principal (id) ON DELETE SET NULL,
  revocation_reason  text CHECK (revocation_reason IN ('owner', 'admin', 'rotated', 'npm-logout', 'leaked',
                                                       'principal_disabled', 'scim', 'mapping_deleted',
                                                       'parent_revoked')),
  rotated_from       uuid,                                           -- no foreign key (Q-AUTH-15)
  derived_from       uuid,                                           -- R-AUTH-027 derivation rule; no foreign key (Q-AUTH-15)
  last_used_at       timestamptz,
  last_used_addr     inet,
  rejection_logged_at timestamptz,                                   -- step 4: token.rejected once per hour, cluster-wide
  expiry_notified_at timestamptz,
  ci_context         jsonb,                                          -- owned by ci-federation.md
  CHECK (type = 'sat' OR expires_at IS NOT NULL)
);
CREATE INDEX api_token_principal_active ON api_token (principal_id) WHERE revoked_at IS NULL;
CREATE INDEX api_token_expiry_active    ON api_token (expires_at)   WHERE revoked_at IS NULL;
```

Configuration:

```yaml
auth:
  revocation_bound: 2s            # default (proposed); at least 2 × cluster.epoch_poll_interval, at most 10s (Q-AUTH-10)
  tokens:
    cache_ttl: 15s                # default (proposed); upper bound 60s; SafetyTTL of the four auth caches
    retention_after_end: 2160h    # default (proposed): 90 days
```

Acceptance criteria:

- Revoke a token through replica A while replica B serves a request loop with it. B rejects the
  token within 2 s; with Valkey available, within 200 ms at p99 over 100 trials.
- B rejects the token within 2 s in each of these cases: Valkey stopped; B's Pub/Sub connection
  killed (`CLIENT KILL TYPE pubsub`); every message on the change channel dropped and forged
  messages injected (the fault-injection build of R-ARCH-018); a Sentinel failover during the
  revocation.
- B caches the token, then a NetworkPolicy denies B's egress to PostgreSQL, and the token is
  revoked through A. From 2 s after the policy applied, B answers requests with the token with 503
  and never with 200. After the policy is removed, B answers 401.
- `auth.revocation_bound: 1s` with `cluster.epoch_poll_interval: 1s` makes startup fail and names
  both keys.
- A database dump contains no token value. `SELECT count(*) FROM api_token WHERE
  encode(secret_sha256, 'hex') = '<sha256 of a live token>'` returns 1.
- The architecture test names a comparison of a value named like a secret (a token, a password, a MAC, a nonce, a CSRF value, a
  derived key, a browser binding) with `==`, `!=`, `bytes.Equal` or a like function instead of a constant-time one
  (`TestR_AUTH_023_EverySecretIsComparedInConstantTime`).

### R-AUTH-024 · Token scopes
Priority: **MVP** · Covers: TOK-005, TOK-007, TOK-008, TOK-009, TOK-012, ADMAPI-040

**Effective permission.** A token's scope narrows its owner's permissions. It never widens them.
Per INV-9:

```text
effective = owner's grants at use time (own + groups) ∩ token scope
```

Evaluation belongs to [authorization.md](authorization.md). This page defines the scope
structure, its validation and who may request what.

**Scope structure:**

```json
{
  "inherit": false,
  "admin": false,
  "repositories": [
    {
      "repositories": ["web/npm-local", "web/npm-team-*"],
      "packages": {"include": ["@acme/*"]},
      "actions": ["read", "deploy"]
    }
  ],
  "system": ["identities:read"],
  "builds": [
    {
      "builds": {"include": ["acme/**"], "exclude": []},
      "actions": ["read"]
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `inherit` | `true` means all repository grants of the owner and, from P1, all build grants, evaluated at use time. This is the catalog's user-permissions scope (TOK-008) and gives identity tokens (TOK-005). `repositories` and `builds` must then be empty. |
| `admin` | `true` lets the token exercise system administration if, and only if, the owner holds the administrator role at use time (TOK-009). An administrator's token without `admin: true` acts as a non-administrator, so administrator power is always an explicit choice. |
| `repositories` | Restricted grants with the same resource selector as a policy grant, written as in every instance context ([authorization.md](authorization.md) R-AUTHZ-004, [Q-AUTHZ-216](authorization.md#q-authz-216--repository-selectors-name-the-project-in-instance-contexts-and-a-bare-key-inside-a-project)): `<projectKey>/<repoKey>`, a pattern of project and key such as `web/npm-*` or `*/npm-remote`, or a class such as `@any-local:npm`; a bare key is 422 `invalid_scope`. A token of a project's service account names that project literally in every selector, and one of a repository's account that repository: a class, another project, a glob in the project part or another repository is 422 `invalid_scope`, whoever issues it, since the account's rights never reach outside (`checkAccountScope` of [service.go](../../internal/auth/token/service.go)); package-name and path include/exclude patterns (`packages`, `paths`; [authorization.md](authorization.md) R-AUTHZ-005), actions from `read`, `annotate`, `deploy`, `overwrite`, `delete`, `manage` (INV-9). Each element is `{"repositories": [...], "packages": {"include": [...], "exclude": [...]}, "paths": {"include": [...], "exclude": [...]}, "actions": [...]}`; `packages` and `paths` are optional. Pattern syntax and matching are defined by [authorization.md](authorization.md). |
| `system` | Items from the closed list of R-AUTH-025 (P1). |
| `endpoints` | The endpoints the token is valid on ([endpoints.md](endpoints.md) R-EP-011): at most 16 configured endpoint names; absent or empty means unbound. A binding, not a resource type: it grants nothing and only limits where the token is accepted (R-EP-010). An unknown name answers 422 `invalid_scope`. |
| `builds` | P1. Restricted build grants: each element is `{"builds": {"include": [...], "exclude": [...]}, "actions": [...]}`, with build-name globs (syntax of the `packages` dimension) and actions from `read`, `annotate`, `deploy`, `delete`, `manage` ([authorization.md](authorization.md) R-AUTHZ-027). `overwrite` does not apply to build records and answers 422 `invalid_scope`. `inherit: true` also admits build rights from P1; a restricted scope without a `builds` element admits no build action. |

**Resource types.** A scope can name only this closed list of resource types: `repositories`
(repository content, MVP), `system` (system capabilities, P1) and `builds` (build records, P1),
the resource types the grant model has ([authorization.md](authorization.md) R-AUTHZ-013,
Q-AUTHZ-10). `inherit` and `admin` are switches and `endpoints` is a binding, not resource types. There is no project resource
type (TOK-011, TOK-013, P2): a scope selects the repositories of a project with `<projectKey>/*`, and what the owner's
project roles grant reaches the token through the repository part like every other grant ([Q-AUTHZ-215](authorization.md#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members)).
The token reads a project it is a member of, and that project's members, only when an element of the repository part
names the project, or with `inherit`, `admin: true` or the system item `projects:read`, which here is effective through
the membership. There
is no per-repository configuration type either: repository configuration rights are system capabilities, which apply in
every project, or come from the Owner role of a project ([authorization.md](authorization.md) R-AUTHZ-026).

**Operations on the owner's own account.** A scope names repository, system and build rights; it names no right
over the owner's own profile. A token whose scope does not inherit (`inherit: false`, also with `admin: true` or a
`system` list) therefore cannot change the owner's avatar, preferences or sessions, list the sessions, or revoke
all the owner's tokens; the operations answer `403 forbidden`. A session and a token with `inherit: true` can. The
rule is the `x-quader-owner-rights` declaration of the OpenAPI document, enforced by the shared step before the
handler ([api-and-ui.md](api-and-ui.md) R-API-021, Q-API-214). Creating a token follows the derivation rule of
R-AUTH-027 instead. Listing, reading, revoking and rotating the owner's tokens follow the line of R-AUTH-028 to
R-AUTH-030: a token whose scope does not inherit sees and acts on, by ownership, only itself and the tokens derived
from it (Q-AUTH-199). The package owner changes and the cancellation of a job have rules of their own for such a token
([authorization.md](authorization.md) R-AUTHZ-019, Q-AUTHZ-240; [api-and-ui.md](api-and-ui.md) R-API-015, Q-API-215).

**Validation and defaults:**

- At most 50 grants (elements of `repositories` and `builds` together), and at most 16 KiB of
  serialized JSON. Unknown actions or fields answer 422 `invalid_scope`. This includes `include`
  or `exclude` at the top level of a `repositories` element: name and path patterns belong in
  `packages` and `paths` ([authorization.md](authorization.md) Q-AUTHZ-9).
- Scopes are immutable after creation. Rotation keeps the scope; changing it means a new token.
- The default for PATs and SATs is `{"inherit": true}`.
- A CIT uses the same structure. The identity mappings of [ci-federation.md](ci-federation.md)
  decide what its owner holds; the stored scope only narrows that, as for every token:
  - without `scope` in the exchange request, the stored scope is `{"inherit": true}`;
  - with `scope`, it is `{"inherit": false, "repositories": [...]}`, translated item by item from
    that OAuth scope string: each item `<action>:<selector>` becomes one grant
    `{"repositories": [<selector>], "actions": [<action>]}`, and an item without selector stands
    for `@any` ([ci-federation.md](ci-federation.md) R-CI-007, Q-CI-2). For example,
    `read:web/npm-all deploy:web/npm-internal` is stored as
    `{"inherit": false, "repositories": [{"repositories": ["web/npm-all"], "actions": ["read"]},
    {"repositories": ["web/npm-internal"], "actions": ["deploy"]}]}`.
  - The package-bound token of npm trusted publishing (P1, [formats/npm.md](formats/npm.md)
    R-NPM-022) is the one exception: its scope is a single grant whose `packages.include` pattern
    is the package name, with the actions `read` and `deploy`.

**Deliberate departure.** The catalog's resource scope (TOK-012) grants rights independently of
any policy. Quader does not allow that. A scope that names actions the owner does not hold
simply yields nothing for them, because a token can never be a back door around policies.

Acceptance criteria:

- `alice` may read and deploy `npm-local` of project `web`. Her token with scope
  `{"repositories": [{"repositories": ["web/npm-local"], "actions": ["read"]}]}` can install from
  `web/npm-local`, and `npm publish` with it gets 403. A scope naming the bare key `npm-local` answers
  422 `invalid_scope`.
- An administrator's PAT created with the default scope gets 403 on
  `POST /api/v1/projects/web/repositories`. One created with `{"inherit": true, "admin": true}` succeeds.
- `alice`'s group loses deploy on `web/npm-local`. Within the bound of
  [authorization.md](authorization.md) R-AUTHZ-028 her `inherit` token can no longer publish.
- Creating a token whose scope element carries `"include": ["@acme/*"]` at the top level answers
  422 `invalid_scope`. The same pattern as `"packages": {"include": ["@acme/*"]}` is accepted.
- (P1) `alice` may deploy build records named `acme/**`. Her token with scope
  `{"repositories": [{"repositories": ["web/npm-local"], "actions": ["read"]}]}` gets 403 on
  uploading build record `acme/web/frontend`; her `inherit` token succeeds.

### R-AUTH-025 · System scope items
Priority: **P1** · Covers: TOK-014, ADMAPI-041

`system` restricts a token to named administration capabilities, without the blanket
`admin: true`.

**Effectiveness.** An item is effective only if the owner holds a role that grants that
capability ([authorization.md](authorization.md): the administrator role, or a narrower role if
that page defines one). `admin: true` implies every item.

**Item list (v1):** the items are exactly the capability names of the system-capability table in
[authorization.md](authorization.md) R-AUTHZ-010 (for example `repositories:write-config`,
`ci:write`, `webhooks:read`); that table is authoritative, and a capability added there is a valid
scope item without an edit here. The table below explains the read-oriented items most often
used for monitoring and audit tokens:

| Item | Operations it unlocks |
|---|---|
| `identities:read` | List and read users, groups, service accounts; SCIM reads |
| `identities:write` | Create, update, disable and delete users, groups and service accounts; SCIM is the connector's own (R-AUTH-039) and needs no scope item |
| `tokens:read` | List and read all tokens (R-AUTH-028) |
| `tokens:revoke` | Revoke any token (R-AUTH-029) |
| `policies:read` | Read permission policies ([authorization.md](authorization.md)) |
| `settings:read` | `GET /api/v1/settings/auth` and other settings reads |
| `audit:read` | Read audit events ([operations-and-observability.md](operations-and-observability.md)) |
| `repositories:read-config` | Read repository configurations ([repositories-and-proxy.md](repositories-and-proxy.md)) |
| `content:metadata-read` | Read the metadata of every repository the repository part of the scope admits (package lists, versions, the format's documents, search, the package pages), never an artifact; held by `auditor` and `admin` ([authorization.md](authorization.md) R-AUTHZ-011, R-AUTHZ-013, Q-AUTHZ-172) |
| `vulnerabilities:triage` | From M4b: change the status of vulnerability findings; the token also needs `read` on the finding's repository, so a scope with this item alone reads and changes no finding ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-013, R-VULN-019) |
| `usage:read` | Read the usage overview, a subject's detail and its export ([usage-and-limits.md](usage-and-limits.md) R-LIM-034; [authorization.md](authorization.md) R-AUTHZ-040) |
| `limits:read` | Read profiles, rules, ceilings, the mode, project maxima and blocks ([usage-and-limits.md](usage-and-limits.md) R-LIM-031 to R-LIM-035) |

**Declaring items.** Every administration operation declares the item that admits it, in the
OpenAPI document as the member `permission` of its `x-quader-permission` (`{"permission": "identities:read"}`,
[api-and-ui.md](api-and-ui.md) R-API-002): the item is the capability the shared authorization step checks, for a role and a token
alike ([Q-AUTH-609](#q-auth-609--a-system-scope-item-is-declared-as-the-permission-of-x-quader-permission-not-in-an-extension-of-its-own)).
Operations that declare `{"role": "admin"}` instead need `admin: true`. Pages that add administrative operations extend this list
through review of this page.

Acceptance criteria:

- A SAT of an administrator service account with `{"system": ["identities:read"]}` can call
  `GET /api/v1/users`. `POST /api/v1/groups` with the same SAT gets 403.

### R-AUTH-026 · Token lifetime policy
Priority: **MVP** · Covers: TOK-017, TOK-018, TOK-019, IAM-038, ADMAPI-042

**Lifetime table:**

| Type | Default TTL | Maximum TTL | Non-expiring |
|---|---|---|---|
| PAT | 2160 h (90 days) | 8760 h (365 days) | never |
| SAT | 2160 h | 8760 h | only if `sat.allow_non_expiring` is true (default false), and only by an administrator |
| CIT | set by [ci-federation.md](ci-federation.md) | 6 h (hard ceiling) | never |

**Requests (TOK-017):**

- A request gives `ttlSeconds` or `expiresAt` (RFC 3339), or neither, which applies the default
  of its creation path (table below). Giving both answers 422 `invalid_ttl`.
- `ttlSeconds` is an integer. `0` requests a non-expiring token (next paragraph); zero is a valid
  value, not an invalid one. Every other value must be at least 60. A negative value, a value
  from 1 to 59 and an `expiresAt` less than 60 s in the future answer 422 `invalid_ttl`; a
  non-integer cannot be read (`400 malformed_request`, R-API-009).
- A lifetime above the maximum answers 422 `ttl_exceeds_maximum`. Quader does not silently
  clamp it.

**Non-expiring tokens (TOK-017).** Only a SAT can be non-expiring, and all three conditions must
hold:

- `sat.allow_non_expiring` is true. Otherwise `ttlSeconds: 0` answers 400
  `non_expiring_not_allowed`.
- The caller is an administrator: a session with recent authentication, a token with
  `admin: true`, or `quader admin token create --ttl 0`. Service-account owners (P1) get 403
  `non_expiring_restricted`.
- The request does not run under the derivation rule (R-AUTH-027). A token derived from a
  non-expiring SAT gets a finite lifetime, at most the SAT maximum.

PATs and CITs are never non-expiring; `ttlSeconds: 0` for them answers 400
`non_expiring_not_allowed`.

**Default per creation path (TOK-018).** The default applies to every caller, administrators
included. Every default is a finite duration; there is no "no default forced" setting.

| Creation path | Default lifetime |
|---|---|
| `POST /api/v1/tokens`, UI token dialog | `pat.default_ttl` (its runtime value, R-AUTH-040); the UI pre-fills it |
| The creation of a technical token or of a new secret of one (R-AUTH-045), at every level | `sat.default_ttl` (its runtime value) |
| Token-authenticated create under the derivation rule (R-AUTH-027) | The path's default, capped at the presenting token's expiry |
| npm web login (R-AUTH-034), device login (R-AUTH-036) | `cli_login.token_ttl`, capped by the PAT maximum; the approver may shorten it |
| `quader admin token create` (R-AUTH-015) | 15 min |
| Rotation (R-AUTH-030) | The original lifetime, capped by the current maximum |
| CI exchange | Set by [ci-federation.md](ci-federation.md), at most `cit.max_ttl` |

**Who the caps bind (TOK-019).** The maximum binds every creator: users, service-account owners
(P1), Owners of projects, administrators and `quader admin`. There is no separate cap for
non-administrators or Owners, and no variant that caps at the default. This departs from the catalog,
where administrators are uncapped, so that the security setting means what it says. The only
way past the maximum is the non-expiring SAT above, which is off by default and reserved to
administrators.

**YAML ceilings and runtime values.** The YAML values are ceilings. Administrators may lower the
default and the maximum at runtime (R-AUTH-040), but never raise them above the YAML values.
Lowering the maximum does not shorten existing tokens. `GET /api/v1/tokens?expiresAfter=` finds
them for revocation. A lowered runtime maximum is journaled, so a restore to a point before it keeps it lowered
([Q-AUTH-207](#q-auth-207--the-token-lifetime-maxima-are-journaled-and-the-replay-lowers-each-to-the-smaller-value)). Startup MUST fail if any `default_ttl` or `max_ttl` is zero or negative
(there is no "0 means unlimited"), if a `default_ttl` exceeds its `max_ttl`, or if
`cit.max_ttl` exceeds 6 h.

Configuration:

```yaml
auth:
  tokens:
    pat:
      default_ttl: 2160h      # default (proposed)
      max_ttl: 8760h          # default (proposed); ceiling for the runtime setting
    sat:
      default_ttl: 2160h      # default (proposed)
      max_ttl: 8760h          # default (proposed)
      allow_non_expiring: false  # default (proposed)
    cit:
      max_ttl: 6h             # default (proposed); hard ceiling, ci-federation.md sets the issued TTL
    max_active_per_principal:
      pat: 50                 # default (proposed)
      sat: 20                 # default (proposed); technical tokens with a live secret per service account (R-AUTH-045)
    max_technical_tokens_per_account: 100   # default (proposed); technical tokens of one account, ended ones included
```

Acceptance criteria:

- `POST /api/v1/tokens` without a lifetime returns `expiresAt` 90 days ahead.
- `{"ttlSeconds": 40000000}` gets 422 `ttl_exceeds_maximum`, also for an administrator.
- `POST /api/v1/tokens` with `{"ttlSeconds": 0}` gets 400 `non_expiring_not_allowed`;
  `{"ttlSeconds": -5}` and `{"ttlSeconds": 30}` get 422 `invalid_ttl`.
- With `sat.allow_non_expiring: true`, an administrator creates a SAT with `ttlSeconds: 0`; its
  `expiresAt` is null. A token derived from that SAT without a lifetime expires after the SAT
  default.
- An administrator's `POST /api/v1/tokens` without a lifetime gets the same 90-day expiry as any
  user's.
- After the runtime maximum is lowered to 30 days, a new PAT with 60 days is refused and
  existing 90-day PATs are unchanged.

### R-AUTH-027 · Token creation
Priority: **MVP** · Covers: TOK-025, TOK-006, AUTHN-040, ADMAPI-039, IAM-037

**Endpoints:**

| Method and path | Creates | Caller |
|---|---|---|
| `POST /api/v1/tokens` | A PAT for the caller | user with a session (recent authentication, R-AUTH-011), or a PAT under the derivation rule |
| `POST /api/v1/service-accounts/{name}/technical-tokens`, `…/{tokenName}/secrets` | A technical token of an account of no project, or a new secret of one (R-AUTH-045) | administrator (session with recent authentication, or token with `admin: true`); owners from P1; a SAT of that account under the derivation rule |
| `POST /api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens`, `…/{tokenName}/secrets` | A technical token of a project's account, or a new secret of one | administrator, as above; an Owner of the project through a UI session or a token with `admin: true` ([Q-AUTHZ-177](authorization.md#q-authz-177--what-a-project-administrator-may-do-with-service-accounts-and-their-tokens), [Q-AUTHZ-215](authorization.md#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members)); owners from P1; a SAT of that account under the derivation rule |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/technical-tokens`, `…/{tokenName}/secrets` | A technical token of a repository's account (R-AUTH-046), or a new secret of one | as for a project's account |

**Derivation rule** (IAM-037: token creation by non-interactive callers). A token-authenticated
create call must satisfy all of the following:

- The new token has the presenting token's type and owner.
- Its expiry is no later than the presenting token's expiry, and it is never non-expiring, even
  when the presenting SAT is (R-AUTH-026).
- Its scope is no broader than the presenting token's scope. Each new grant (an element of
  `repositories` or, from P1, `builds`) must equal a presenting grant of the same part with a
  subset of its actions, and `inherit`, `admin` and `system` items may only be kept or dropped.
  When the presenting token is bound to endpoints, the new token must be bound to a non-empty
  subset of them ([endpoints.md](endpoints.md) R-EP-011).
- It may rotate itself (`selfRotatable`) only if the presenting token may (Q-AUTH-89).
- The presenting token is still live when the new token is written: the creating transaction locks
  it and every token on its `derived_from` chain and refuses with 401 `invalid_token` when one of
  them was revoked or expired meanwhile, also when a replica's cache still accepted the presenting
  token within the revocation bound of R-AUTH-023 (Q-AUTH-89).

**Tokens an Owner issues** ([Q-AUTHZ-177](authorization.md#q-authz-177--what-a-project-administrator-may-do-with-service-accounts-and-their-tokens), [Q-AUTHZ-208](authorization.md#q-authz-208--four-project-roles-reader-developer-maintainer-owner)).
A token that an Owner of a project, acting without the system capability, issues for a service account of the project is
never non-expiring (the administrator rule of R-AUTH-026 applies to administrators of Quader only), lives at most `auth.tokens.sat.max_ttl`, has `admin: false`
and no `system` item (422 `invalid_scope`), and is not self-rotatable (422 `validation_failed` at `/selfRotatable`,
[Q-AUTH-192](#q-auth-192--a-token-a-project-administrator-issues-is-not-self-rotatable)); repository grants, `inherit` and an
`endpoints` binding are allowed.

**An external caller issues no technical token** (R-AUTH-044, [Q-AUTHZ-428](authorization.md#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)). A technical token and a new secret of one
answer an external user, through its session or any of its tokens, `403 external_cannot_issue`, an administrator's and an Owner's
alike. A token it issued before it became external reads as external from then on (Q-AUTHZ-430).

This holds for `Bearer` and for Basic with a token as password. A token can never mint a
credential that outlives or outranks itself. The new token records the presenting token in
`derived_from`, and revoking the presenting token revokes it too (R-AUTH-029). Otherwise a thief
could mint a child from a stolen token before the leak is noticed and keep it after the stolen
token is revoked.

**Refusals.** The following answer 403 with the code shown:

| Caller or request | Code |
|---|---|
| A CIT | `ci_token_restricted` |
| The local administrator | `break_glass_restricted` |
| The anonymous principal | `credentials_required` |
| A PAT for a different user: an `owner` field naming anyone but the caller. Administrators cannot either, because there is no impersonation (Q-AUTH-7); automation uses service accounts. No other path creates or rotates a PAT for another user (R-AUTH-030). | `forbidden` |

**Request:**

```json
{
  "description": "laptop npm",
  "ttlSeconds": 2592000,
  "scope": {"inherit": true},
  "selfRotatable": false
}
```

**Response 201** (the secret appears only here):

```json
{
  "id": "0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e11",
  "type": "pat",
  "token": "qdr_pat_3kQ9…",
  "hint": "qdr_pat_3kQ9",
  "owner": {"kind": "user", "name": "alice"},
  "description": "laptop npm",
  "scope": {"inherit": true, "admin": false, "repositories": [], "system": []},
  "createdAt": "2026-10-28T10:00:00Z",
  "expiresAt": "2026-11-27T10:00:00Z",
  "selfRotatable": false
}
```

**Errors:**

| Status | Code or cause |
|---|---|
| 400 | `non_expiring_not_allowed` (R-AUTH-026), `description_required` |
| 401 | Not authenticated, or `reauthentication_required` |
| 403 | The codes above, `derivation_exceeds_parent` (derivation rule violated), `non_expiring_restricted` (R-AUTH-026), and `pat_not_allowed` (R-AUTH-017) |
| 409 | `token_limit_reached` (R-AUTH-026) |
| 422 | `invalid_scope`, `invalid_ttl`, `ttl_exceeds_maximum` ([Q-ARCH-1531](architecture.md#q-arch-1531--a-refused-lifetime-or-scope-of-a-token-is-422-in-the-management-api)) |

The creating transaction locks the owner's `principal` row (`SELECT … FOR UPDATE`) before it
counts the owner's active tokens against `max_active_per_principal` (R-AUTH-026), so concurrent
creates on different replicas cannot exceed the limit.

Each success writes `token.created` with ID, type, owner, scope, expiry and `createdVia`, never
the secret.

Acceptance criteria:

- `curl -s -X POST -H "Authorization: Bearer $PAT" -d '{"description":"ci","ttlSeconds":3600}' https://quader.test/api/v1/tokens`
  returns 201 when `$PAT` expires later than 1 h. With `ttlSeconds` beyond `$PAT`'s expiry it
  returns 403 `derivation_exceeds_parent`.
- `curl -u x:$PAT -X POST … /api/v1/tokens` behaves like the Bearer call, so Basic with a token
  counts as token authentication.
- A CIT gets 403 `ci_token_restricted`.
- An administrator's session with recent authentication posts `{"owner": "bob", "description":
  "x"}` to `POST /api/v1/tokens` and gets 403 `forbidden`; no token row is written.

### R-AUTH-028 · Listing and inspecting tokens
Priority: **MVP** · Covers: TOK-026, TOK-027, TOK-028, ADMAPI-043, ADMAPI-044

A token record states `ownerIsAdmin`: whether the owner holds the administrator role at the time of the read
([Q-AUTH-209](#q-auth-209--a-token-and-a-service-account-state-whether-the-owner-holds-the-administrator-role)). A token with `scope.admin` is
inactive as an administrator's while it is `false`. The field is present for a caller who holds `identities:read` and on the caller's
own tokens, and absent for anyone else, such as a holder of `tokens:read` alone
([Q-AUTH-428](#q-auth-428--the-administrator-role-of-a-token-owner-or-a-service-account-is-shown-only-to-a-holder-of-identitiesread-and-to-the-owner-itself)).

**List:** `GET /api/v1/tokens`, with these filters:

| Filter | Values or meaning |
|---|---|
| `owner` | `me`, a username, `sa:<name>` (an account of no project) or `sa:<projectKey>/<name>` (a project's account) |
| `type` | `pat`, `sat` or `cit` |
| `state` | `active` (default), `expired`, `revoked` or `all` |
| `expiresBefore`, `expiresAfter` | Expiry bounds |
| `lastUsedBefore` | Find stale tokens |
| `limit`, `cursor` | Paging per [api-and-ui.md](api-and-ui.md) |

**Visibility:**

- Non-administrators see only their own tokens. Their `owner` is forced to `me`, also where it names an account that does not
  exist, so the list does not tell a foreign account from a missing one
  ([Q-AUTH-699](#q-auth-699--the-owner-filter-answers-a-missing-account-as-a-foreign-one)); an Owner of a project lists the tokens of
  its accounts besides (R-AUTHZ-026).
- **The line of a narrowed token.** Through a token whose scope does not inherit the owner's rights
  (`inherit: false`, also with `admin: true`), the own tokens are that token and its line: the
  tokens whose `derived_from` chain leads to it or to one of its rotation predecessors, so a rotated
  token keeps what it created before. The list shows only those, and `GET /api/v1/tokens/{id}` of any
  other token of the owner answers 404 like a token that does not exist (Q-AUTH-199). A session and
  an inheriting token see every token of the owner.
- Administrators, and tokens with `tokens:read`, see all tokens.

**Inspect:**

- `GET /api/v1/tokens/{id}` returns one token.
- `GET /api/v1/tokens/current` returns the token that authenticates the request (404
  `not_a_token` for sessions).
- `GET /api/v1/auth/whoami` returns `{"principal": {"kind", "name", "id", "groups"}, "credential":
  {"type", "tokenId", "scope", "expiresAt"}}` for any credential; a session shows `type: "session"`,
  `null` for `tokenId` and `scope` (Q-AUTH-44), and as `expiresAt` its end without another request: the earlier of its
  absolute and its idle deadline (R-AUTH-011, [Q-AUTH-686](#q-auth-686--whoami-states-a-sessions-end-without-another-request)).

**Record fields:** `id`, `type`, `hint`, `owner`, `description`, `scope`, `createdAt`,
`createdBy`, `createdVia`, `expiresAt`, `lastUsedAt`, `lastUsedAddr`, `state`, `revokedAt`,
`revokedBy`, `revocationReason`, `rotatedFrom`, `selfRotatable`. CITs add `ciContext` as
defined by [ci-federation.md](ci-federation.md). Neither the secret nor its hash is ever
returned.

**Not visible.** A token the caller may not see answers 404, not 403, so that IDs cannot be
enumerated.

Acceptance criteria:

- `alice` listing tokens sees only her own. `GET /api/v1/tokens/{id-of-bob's-token}` with her
  PAT answers 404.
- `curl -H "Authorization: Bearer $PAT" https://quader.test/api/v1/tokens/current` returns that
  token's `expiresAt` and scope.
- `alice`'s PAT with scope `{"repositories": [{"repositories": ["web/npm-local"], "actions": ["read"]}]}`
  derives a child. `GET /api/v1/tokens` with that PAT lists the PAT and its child only, and
  `GET /api/v1/tokens/{id}` of another PAT of `alice` answers 404; through a session of `alice` both
  list and read show every token of hers.

### R-AUTH-029 · Token revocation
Priority: **MVP** · Covers: TOK-030, TOK-031, TOK-032, ADMAPI-045, ADMAPI-046

**Endpoints:**

| Method and path | Effect | Caller | Status codes |
|---|---|---|---|
| `DELETE /api/v1/tokens/{id}` | Revoke one token | owner (through a token whose scope does not inherit, only that token and the tokens derived from it), owner of the service account (P1), administrator, `tokens:revoke` | 204, 403 (a CI token), 404 |
| `DELETE /api/v1/tokens/current` | Revoke the presenting token, reason `owner` | any token: PAT, SAT or CIT | 204 |
| `DELETE /api/v1/users/me/tokens` | Revoke all own tokens | user: a session, or a token that inherits the owner's rights (R-AUTH-024) | 204, 403 |
| `DELETE /api/v1/users/{username}/tokens`, `DELETE /api/v1/service-accounts/{name}/tokens` | Revoke all tokens of a principal | administrator | 204, 404 |
| `DELETE /api/v1/projects/{projectKey}/service-accounts/{name}/tokens` | Revoke all tokens of a project's service account | administrator, `tokens:revoke`, an Owner of the project | 204, 404 |
| `POST /api/v1/tokens/revoke` | Revoke by value: `{"token": "qdr_…"}` | anyone; no authentication needed | 202; 200 with `{"id", "owner"}` for administrators; 400 if the syntax check fails |

**Revocation by value.** The endpoint is open to unauthenticated callers (decided in Q-AUTH-6).
Possession of a live token already allows revoking it (`DELETE /api/v1/tokens/current`). The open
endpoint extends that to finders who cannot or should not use the token, including a
secret-scanning service. Through the rotation cascade below, it also lets the holder of a stale,
already rotated value revoke the live successor; that is deliberate. Its rules:

- The response does not reveal whether the token existed, except to administrators.
- It is rate-limited per R-AUTH-038.
- The reason is recorded as `leaked`, together with the caller's address.
- A link to one stored file (`qdr_lnk_`, [storage.md](storage.md) R-STOR-112) is taken the same way: its live link is revoked for
  good, `file.link.revoked` records the reason `leaked` with the caller and its address (journaled, so a Bastion drops it within one
  feed poll), and an administrator receives its ID and its creator. A link has no rotation, so there is no cascade
  ([Q-STOR-541](storage.md#q-stor-541--a-leaked-link-is-handed-in-where-a-leaked-token-is)).

**Common rules:**

- Revocation is in force on every replica within the revocation bound of R-AUTH-023
  (`auth.revocation_bound`), with or without Valkey. The revoking transaction records the change
  in the change area `auth`, the cascade below included.
- **Cascade.** Revoking a token MUST revoke, in the same transaction, every unrevoked token whose
  `derived_from` chain leads to it, with reason `parent_revoked`. A revocation with reason
  `leaked` (revocation by value) additionally follows `rotated_from` forward and revokes the
  rotation successors and their derived tokens, because a thief may have rotated the stolen token
  first. The revoking transaction locks the token and its tree before the cascade statement runs,
  so a token derived from the tree at the same moment is either refused or revoked with it
  (Q-AUTH-89).
- The forward cascade of a by-value revocation also runs when the presented token is already
  revoked or expired, as long as its row still exists (retention, R-AUTH-023). The presented
  token's own revocation fields stay unchanged. Quader cannot tell a holder's rotation from a
  thief's, so a leaked predecessor always ends the chain; the legitimate holder creates a new
  token.
- Revoking all tokens of a user also ends the command-line logins the user approved and no tool collected, whose tokens do not exist yet
  ([Q-AUTH-701](#q-auth-701--withdrawing-a-persons-credentials-ends-the-command-line-logins-the-person-approved)).
- Revoking an already revoked or expired token answers 204, so the operation is idempotent.
- Every revocation writes `token.revoked` with reason and actor. The revocations of CI tokens by a
  mapping, an issuer or the bulk revoke of [ci-federation.md](ci-federation.md) R-CI-020 write
  `ci.token.revoked` instead, at most 1,000 token IDs per event, with the cause; one CI token revoked
  through the endpoints above writes both ([Q-CI-38](ci-federation.md#q-ci-38--the-revocation-reason-of-a-ci-tokens-row-and-the-events-of-a-revocation)).
- **Self-revocation.** `DELETE /api/v1/tokens/current` revokes the presenting token of every
  type, CI tokens included, with revocation reason `owner`; `revoked_by` is the token's owner
  principal. [ci-federation.md](ci-federation.md) R-CI-028 asserts this reason for the
  self-revocation that ends each job's `script` (Q-CI-7).
- **The line of a narrowed token.** A caller that revokes a token as its owner through a token whose scope does not
  inherit the owner's rights (`inherit: false`, also with `admin: true`) reaches only the presenting token and its
  line of R-AUTH-028: the tokens whose `derived_from` chain leads to it or to one of its rotation predecessors. Any other token of
  the same owner, a sibling, the parent or an inheriting token, is not visible to it and answers 404 (R-AUTH-028),
  unless the scope holds `tokens:revoke`, which admits the caller for every owner's token. A session and an
  inheriting token revoke every token of the owner. The rule holds for PATs and SATs alike (Q-AUTH-199).
- CITs are revoked by administrators, by themselves through `current` (above), or by disabling or
  deleting their identity mapping or CI issuer ([ci-federation.md](ci-federation.md) R-CI-017).
- Creating a token never revokes another one.
- Token rows are removed only by the retention job (R-AUTH-023), or by deleting the owner.

Acceptance criteria:

- A link handed in is revoked with the event's reason `leaked`, journaled as a revoke; again or unknown it changes nothing (unit,
  `internal/filelinks`, `TestR_AUTH_029_ALeakedLinkIsRevokedByItsValue`, milliseconds; against PostgreSQL in
  `TestR_STOR_112_ALinkOpensOneFileToWhoeverHoldsItUntilItIsRevokedOrTheFileIsDeleted`).
- `curl -X POST -d '{"token":"'$PAT'"}' https://quader.test/api/v1/tokens/revoke` without
  credentials answers 202. `npm whoami` with `$PAT` gets 401 within 2 s. The audit trail shows
  `token.revoked` with reason `leaked`.
- `DELETE /api/v1/tokens/current` with a SAT makes that SAT unusable. The other SATs of the
  account keep working.
- `DELETE /api/v1/tokens/current` with a CIT answers 204, the CIT gets 401 on its next request,
  and the audit trail shows `token.revoked` with reason `owner`.
- A PAT derives a child PAT through `POST /api/v1/tokens`. Revoking the parent by value makes the
  child fail with 401 within the revocation bound, and the audit trail shows `token.revoked` with
  reason `parent_revoked` for the child.
- A SAT is rotated with `overlapSeconds: 0`, so the predecessor is already revoked with reason
  `rotated`. Posting the predecessor's value to `POST /api/v1/tokens/revoke` answers 202, and the
  successor fails with 401 within the revocation bound.
- `alice`'s PAT with scope `{"repositories": [{"repositories": ["web/npm-local"], "actions": ["read"]}]}`
  derives a child and revokes it (204). `DELETE /api/v1/tokens/{id}` of another PAT of `alice` with the same
  PAT answers 404 and the other PAT keeps working; through a session of `alice` it answers 204.

### R-AUTH-030 · Token rotation
Priority: **P1** · Covers: TOK-024

Rotation replaces a token's secret while keeping its description, scope and owner. It is how
holders renew long-lived credentials without the issuer. Quader issues no refresh tokens and has
no refresh grant (decided in Q-AUTH-3); no endpoint returns a `refresh_token`.

Rotation is renewal, not a response to a leak. A token that may have leaked is revoked
(R-AUTH-029) and replaced by a newly created token. Rotation would keep the leaked value valid
during the overlap, and a revocation by value of the leaked value also ends its successors
(R-AUTH-029).

**Endpoints.** Rotation hands out a new secret, so its callers follow the creation rules of
R-AUTH-027, not the revocation rules of R-AUTH-029:

| Endpoint | Token | Callers |
|---|---|---|
| `POST /api/v1/tokens/{id}/rotate` | PAT | Only its owner: through a session with recent authentication (R-AUTH-011), or through a token of the owner under the derivation rule (R-AUTH-027), so the rotated token's scope and new expiry must not exceed the presenting token's (403 `derivation_exceeds_parent`). A presenting token whose scope does not inherit the owner's rights rotates only itself and its line (R-AUTH-028): any other token of the owner answers 404 as a token it does not see, or 403 `forbidden` when its scope's `tokens:read` lets it see the token (Q-AUTH-199) |
| `POST /api/v1/tokens/{id}/rotate` | SAT | Administrators who are not external (session with recent authentication, or token with `admin: true`; an external one `403 external_cannot_issue`, [Q-AUTHZ-428](authorization.md#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)), owners of the service account (P1), or a SAT of that account under the derivation rule; a SAT whose scope does not inherit the account's rights only on itself and its line, with the answers of the PAT row (Q-AUTH-199). Outside its line it still rotates as an administrator when it is one (the account holds the administrator role and the scope has `admin: true`); that rotation has no presenting parent, so the successor keeps the predecessor's lineage and no derivation limits apply, as for an administrator's session |
| `POST /api/v1/tokens/current/rotate` | PAT or SAT | The token itself, only if it was created with `selfRotatable: true`. This is the one case in which a token extends its own lifetime; the holder opted in at creation. |

Nobody else may rotate. Administrators and holders of the system item `tokens:revoke` can revoke
another user's PAT but not rotate it, because the new secret would act as that user (Q-AUTH-7);
they get 403 `forbidden`. The local administrator gets 403 `break_glass_restricted`.

The request body is `{"overlapSeconds": 0}`, with a maximum of 86400.

**The new token:**

- has the original TTL (`expires_at − created_at`), capped by the current maximum
  (R-AUTH-026) and by the expiry of every token it is derived from;
- keeps the `derived_from` of the token it replaces, so revoking the token that one was derived
  from revokes the successor too; rotated through another token of the owner under the derivation
  rule, it is derived from that token instead (Q-AUTH-89);
- records `rotatedFrom` and `createdVia: rotation`;
- for a SAT, belongs to the predecessor's technical token (R-AUTH-045), so its name, its budget subject, its rule and its
  consumption go on ([usage-and-limits.md](usage-and-limits.md) R-LIM-038);
- comes back in the R-AUTH-027 response shape.

**The predecessor** gets `expires_at = min(expires_at, now + overlap)`. With overlap 0 it is
revoked with reason `rotated`.

**Restrictions:**

- Expired or revoked tokens cannot be rotated (404). There is no grace period after expiry.
- A token that was already rotated cannot be rotated again, also during its overlap (404): a
  rotation has one successor, also when two rotations run at the same moment (Q-AUTH-89).
- A rotation counts against `max_active_per_principal` (R-AUTH-026) as a create does, except for
  the predecessor it replaces; the rotation of a PAT applies `pat.allowed_groups` (R-AUTH-017).
- CITs cannot be rotated.
- Every rotation writes `token.rotated`. A self-rotation also flags the owner's token list, so a
  thief perpetuating a stolen token through self-rotation is visible: the legitimate holder's
  copy stops working.

Acceptance criteria:

- Rotate a SAT with `overlapSeconds: 3600`. Both secrets work, and after one hour only the new
  one does.
- `POST /api/v1/tokens/current/rotate` with a token created without `selfRotatable` gets 403.
- An administrator's session with recent authentication gets 403 `forbidden` from
  `POST /api/v1/tokens/{id of alice's PAT}/rotate`; `DELETE /api/v1/tokens/{same id}` succeeds.
  A token whose scope is `{"system": ["tokens:revoke"]}` behaves the same way.
- `alice`'s PAT with scope `{"inherit": true}` gets 403 `derivation_exceeds_parent` when it rotates
  her PAT with `{"inherit": true, "admin": true}`.
- `alice`'s PAT with scope `{"repositories": [{"repositories": ["web/npm-local"], "actions":
  ["read"]}]}` gets 404 when it rotates any token of hers that is not derived from it, also one with
  the same scope and a shorter lifetime, and 403 `forbidden` when its scope adds `tokens:read` and her
  roles grant it; it rotates a child derived from it (201), and the successor is derived from the
  presenting PAT.
- Such a PAT, created through a session with `selfRotatable: true`, derives a child and rotates itself
  with `overlapSeconds: 3600`; its successor reads, rotates and revokes the child, and answers 404 for
  the predecessor itself.

### R-AUTH-031 · Last-used tracking
Priority: **P1** · Covers: TOK-029

**What is recorded.** Tracking is always on and has no switch. Every successful authentication
by a token records `last_used_at` and `last_used_addr` (the client address as determined in
[architecture.md](architecture.md), which owns the trusted-proxy handling). Bearer, Basic and
NuGet API-key presentations count alike.

**Write strategy.** Writes are coarsened and batched:

- each replica aggregates uses in memory. Requests write this buffer and never read it, so it is
  per-replica state that no answer depends on (R-AUTH-042). A use is noted by the authentication
  stage once the whole authentication has succeeded, after the endpoint binding and the groups of
  the owner (R-EP-011), so a token that is refused is not a use (Q-AUTH-180). The stage gets the recorder as an input of its own, which the composition root must give it (Q-AUTH-183);
- it flushes every 60 s, and at shutdown before the pools close
  ([architecture.md](architecture.md) R-ARCH-024), with one `UPDATE … WHERE last_used_at IS NULL
  OR last_used_at < $ts − granularity`. The condition keeps each token's row at one change per
  `granularity`, whatever the number of replicas that saw it. `$ts` is the replica's clock capped at
  the database's `now()`, so a replica whose clock runs ahead cannot leave a time that later uses
  never beat (Q-AUTH-180);
- updates are best effort. A failed flush is dropped and counted in a metric, and never fails a
  request. A replica killed without a drain loses at most one interval of uses. At shutdown the
  loop is ended and its batch in flight finished before the final flush (Q-AUTH-180);
- a flush never waits for a token's row that another transaction holds (the expiry notice, a
  revocation, another replica's flush): it skips that row and drops its use, which the token's next
  use records again ([Q-ARCH-1329](architecture.md#q-arch-1329--the-flush-of-the-tokens-last-uses-skips-a-row-another-transaction-holds)).

**Use.** `lastUsedBefore` in R-AUTH-028 finds stale tokens: a token that was never used, and one
last used before the instant. A token that was never used has `lastUsedAt: null`. The token screens
filter with it ("Not used for (days)").

**Build status.** Built ahead of its milestone ([Q-AUTH-178](#q-auth-178--the-last-use-of-a-token-is-recorded-through-a-write-only-buffer)):
`internal/auth/token/lastused.go` holds the buffer, `internal/app/wire_identity.go` runs its flush
loop and flushes it at shutdown, and the `UPDATE` is `IdentityTouchTokensLastUsed`. The priority
label stays P1, because the requirement keeps its place in the roadmap tables. Two points of the
build: the flush is one statement for the whole batch, which locks its rows `FOR NO KEY UPDATE SKIP
LOCKED`, so two replicas that flush together never wait for each other; and the address is stored without an IPv6 zone, which
PostgreSQL does not take in `inet`. A replica that has no client address for a presentation (a
command, a test) records the time and leaves the address as it was.

Configuration:

```yaml
auth:
  tokens:
    last_used_granularity: 5m # default; 1s to 24h
```

Acceptance criteria:

- After `npm install` with a PAT, the token's `lastUsedAt` is within the last 6 minutes. After
  100 further requests within one minute, spread over three `web` replicas, the token's row has
  changed at most once.
- A `web` pod deleted gracefully 10 s after the only use of a token writes that use before it
  exits.

### R-AUTH-032 · Token expiry notifications
Priority: **MVP** · Covers: IAM-038

**Daily task.** The task `token-expiry-notice` (R-AUTH-043), which runs once per slot on a
`worker` replica, finds active PATs and SATs whose `expires_at` falls within `expiry_notice` and
whose `expiry_notified_at` is null. For each one, in one transaction, it:

- sets `expiry_notified_at` with `UPDATE … WHERE id = $1 AND expiry_notified_at IS NULL`;
- writes the event `token.expiring` (owner, token ID, hint, description, `expiresAt`), only when
  that update changed the row, so two runs that overlap (a job resumed on another worker while
  its first claimant still runs) write one event.

The event goes to the audit trail and to webhook subscribers
([operations-and-observability.md](operations-and-observability.md)). Rotation creates a new
row, which starts unnotified.

**Other surfaces:**

- The UI shows the owner a banner listing their tokens that expire within the notice period.
  For service accounts, the banner goes to administrators and owners.
- `GET /api/v1/tokens?expiresBefore=` gives the same list.
- The gauge `quader_tokens_expiring{type}` counts tokens inside the notice period.
- Email notification (TOK-023) is deferred to P2; it needs the mail server of the operations
  page.

Configuration:

```yaml
auth:
  tokens:
    expiry_notice: 168h  # default (proposed): 7 days; runtime-adjustable (R-AUTH-040)
```

Acceptance criteria:

- A PAT expiring in 3 days produces exactly one `token.expiring` event across two task runs on
  two `worker` replicas, also when the first run's pod is deleted mid-run and the second worker
  resumes it.

## Client authentication

### R-AUTH-033 · Client authentication matrix
Priority: **MVP** · Covers: TOK-033, TOK-034, PKG-NPM-005, PKG-NPM-006, PKG-NPM-011, PKG-NUGET-017, PKG-NUGET-018, IAM-036, ADMAPI-055, FMT-013

Every client presents a Quader token (R-AUTH-022). The table lists the supported forms; the
endpoint routes themselves belong to the format pages.

| Client | Configuration (example) | Wire form | Accepted |
|---|---|---|---|
| npm, pnpm, Yarn 1 | `//quader.example.com/api/npm/web/npm-all/:_authToken=${QUADER_TOKEN}` in `.npmrc` ([npmrc auth settings](https://docs.npmjs.com/cli/configuring-npm/npmrc#auth-related-configuration)) | `Authorization: Bearer <token>` | yes |
| npm, pnpm, Yarn 1 | `//quader.example.com/api/npm/web/npm-all/:_auth=<base64(any:token)>` | `Authorization: Basic …` | yes; the username is ignored |
| Yarn 2+ | `npmAuthToken: ${QUADER_TOKEN}` or `npmAuthIdent: "any:${QUADER_TOKEN}"` in `.yarnrc.yml` | Bearer or Basic | yes |
| npm interactive | `npm login --registry=https://quader.example.com/api/npm/web/npm-all/` | web login (R-AUTH-034) or legacy login (R-AUTH-035); stores `_authToken` | yes |
| NuGet (dotnet, nuget.exe, Visual Studio) | `packageSourceCredentials` with `Username=<any>` and `ClearTextPassword=<token>` in `nuget.config` ([reference](https://learn.microsoft.com/en-us/nuget/reference/nuget-config-file#packagesourcecredentials)) | Basic after a 401 challenge ([authenticated feeds](https://learn.microsoft.com/en-us/nuget/consume-packages/consuming-packages-authenticated-feeds)) | yes |
| NuGet push, delete, relist | `dotnet nuget push … --api-key <token>` or `nuget setapikey <user>:<token>` | `X-NuGet-ApiKey` ([publish resource](https://learn.microsoft.com/en-us/nuget/api/package-publish-resource)) | yes; rules below |
| ansible-galaxy | `token=` in `ansible.cfg`, `ANSIBLE_GALAXY_SERVER_<NAME>_TOKEN` or `--token` ([formats/ansible.md](formats/ansible.md) R-ANS-006) | `Authorization: Token <token>`, on the routes that declare the scheme only; method `galaxy_token` | yes |
| ansible-galaxy | `username=` and `password=`, or `~/.netrc` for a role archive | Basic | yes; the username is ignored |
| Cargo | `cargo login --registry <name>` (the token on standard input) or `CARGO_REGISTRIES_<NAME>_TOKEN`, with `credential-provider = "cargo:token"` ([formats/cargo.md](formats/cargo.md) R-CARGO-009, R-CARGO-022) | `Authorization: <token>` without a scheme, on the routes that declare it only; method `bare_token`. A stored `Bearer <token>` is sent as Bearer | yes |
| `gem push`, `gem yank` | `GEM_HOST_API_KEY` or the repository URL's entry in `~/.gem/credentials` ([formats/rubygems.md](formats/rubygems.md) R-GEMS-008) | `Authorization: <token>` without a scheme, on the routes that declare it only; method `bare_token` | yes |
| Conan 2 | `conan remote login <remote> <any user>` (the token at the prompt) or `CONAN_LOGIN_USERNAME_<REMOTE>` and `CONAN_PASSWORD_<REMOTE>` ([formats/conan.md](formats/conan.md) R-CONAN-008) | Basic once at `v2/users/authenticate`, which answers the same token; then `Authorization: Bearer <token>` | yes; the username is ignored |
| R, renv, remotes, pak; curl for an upload | the token in the netrc file (`machine <host> login <any user> password <token>`), read by R 4.6's `options(netrc)` and `curl --netrc`; or `install.packages(…, headers = c(Authorization = "Bearer <token>"))` ([formats/cran.md](formats/cran.md) R-CRAN-006) | Basic, or Bearer | yes; the username is ignored |
| Mix with Hex, rebar3 | `HEX_REPOS_KEY` for the registry and `HEX_API_KEY` for the API, with `--no-oauth-exchange` and `oauth_exchange => false` ([formats/hex.md](formats/hex.md) R-HEX-007, R-HEX-022) | `Authorization: <token>` without a scheme, on the routes that declare it only; method `bare_token` | yes |
| code-server | `EXTENSIONS_GALLERY` with `authorizationHeaderToken` taken from `QUADER_TOKEN` of the environment ([formats/vsx.md](formats/vsx.md) R-VSX-006, R-VSX-024) | `Authorization: Bearer <token>` on every request | yes |
| `ovsx publish`, `ovsx unpublish`, `ovsx create-namespace` | `OVSX_PAT`, with the repository URL as `--registryUrl` ([formats/vsx.md](formats/vsx.md) R-VSX-027) | `Authorization: Bearer <token>`, since the constant `api/version` names 1.3.0 or later (Q-VSX-110) | yes; a request with `?token=` is refused with 401 on an endpoint with `auth.anonymous` (Q-VSX-112); `X-OpenVSX-Token` is not read |
| VSCodium, Kiro, Theia, `ovsx get` | the gallery's or the registry's URL alone ([formats/vsx.md](formats/vsx.md) R-VSX-004, R-VSX-006) | no credential: the anonymous subject (R-AUTH-037) reads a `public` repository on an endpoint with `auth.anonymous` | no credential is sent; a token in the URL is not read |
| Generic (curl, CI scripts, other formats) | — | Bearer or Basic | yes |
| Browser UI | — | `__Host-qdr_session` cookie | `/api/v1` all methods; `/files` `GET` and `HEAD`, and `PUT` and `DELETE` with CSRF (R-AUTH-012); package-protocol endpoints `GET` and `HEAD` only |

**NuGet API-key rule (PKG-NUGET-018).** The rule applies on the API-key endpoints:

- The value is examined first. If the value, or its part after the last `:`, is a well-formed
  Quader token (prefix, length, checksum), that token is the credential and the
  `Authorization` header is ignored. Both forms are accepted: a bare token (what
  `dotnet nuget push --api-key` and a publish that passes a single value send) and
  `<any user>:<token>` (the `setapikey` convention). This settles the catalog's open point.
- If that token is invalid (unknown, expired, revoked, or its owner disabled), the request gets
  401. It does not fall back to the `Authorization` header (R-AUTH-001).
- A value, or its part after the last `:`, that begins with `qdr_` but is not well-formed (truncated, mistyped, a wrong checksum) is
  a damaged token: 401 `invalid_token` without a lookup, no fall-back. A damaged key so never lets another credential of the
  client push in its place.
- Otherwise, for example the placeholder `az` that some setups pass, the header value is ignored
  and the `Authorization` header applies.
- With `auth.clients.nuget_api_key_header: false`, `X-NuGet-ApiKey` is never examined and only
  the `Authorization` header applies.
- Only the first `X-NuGet-ApiKey` header line is read, as for `Authorization`; whitespace around the
  value is not part of it. A value that carries no token is not a credential, so it is
  neither validated nor counted by the failed-credential throttle (R-AUTH-038).
- A token in the header passes the same steps as a `Bearer` token: the endpoint's token rules
  (R-EP-010, R-EP-011), validation, the throttle, the last use (R-AUTH-031). The principal's
  credential method is `api_key`, which the audit event records (R-AUTH-041); the request log and
  `quader_auth_attempts_total` name it `nuget_apikey`
  ([operations-and-observability.md](operations-and-observability.md) R-OPS-015).
- The session cookie is never a credential on an API-key endpoint (R-AUTH-001 item 3,
  Q-AUTH-187), so a cross-site `POST` relist from a signed-in browser is unauthenticated.

The NuGet clients send the API key and the source credentials independently, so both
conventions work. When a request carries both a token API key and Basic credentials, the API
key decides, even if the two tokens belong to different principals; the audit event names the
API key's owner. The username part of `user:token` is ignored, like the Basic username.

**Authentication styles across formats (FMT-013).** The authentication stage (R-AUTH-001) is the
same for every format, so no format parses credentials of its own. Each client style of FMT-013
maps to it as follows:

| Client style | What reaches Quader | Quader's rule |
|---|---|---|
| Token in the client configuration, per registry URL or per scope (npm, pnpm, Yarn) | Bearer, or Basic from a registry-keyed `_auth`, `username` plus `_password`, or `npmAuthIdent` | Accepted. npm 9 and later read only registry-keyed auth lines, so setup instructions never offer the unkeyed legacy `_auth`. A scope (`@acme:registry=…`) authenticates through the auth line of the registry URL it names. When each client attaches credentials, and the `always-auth` and `npmAlwaysAuth` settings that follow from it, are in R-NPM-004 ([formats/npm.md](formats/npm.md)). |
| Username and token per package source (NuGet) | Basic after a 401; the API key on push, delete and relist | Accepted, with the API-key rule above. Any non-empty username works, because Quader ignores it. |
| `.netrc`, or credentials inside the repository URL (`https://user:token@host/…`) | Basic. The client turns them into an `Authorization` header; userinfo never appears in the request target ([RFC 9110](https://www.rfc-editor.org/rfc/rfc9110) §4.2.4) | Accepted on every package-protocol endpoint and on `/files/`. Quader never reads credentials from the request path or query (R-AUTH-001). |
| A client that rejects certain usernames, for example email addresses | Basic | Any username works, because Quader ignores it. |
| A client that cannot authenticate at all, or not for some operations | No credential | Served only as the anonymous subject (R-AUTH-037): it reads the repositories whose artifacts are `public` ([authorization.md](authorization.md) R-AUTHZ-033), on an endpoint that admits requests without a credential. Quader has no per-repository switch that bypasses the authentication stage. A format page that needs anonymous access for a client names the level it needs. |
| A client that sends configured credentials only after a 401 (NuGet) | No credential at first | A repository whose artifacts are not `public` answers 401 with the challenge, so the client retries with its credentials and its reads are authorized and attributed per principal ([formats/nuget.md](formats/nuget.md) R-NUGET-012). A `public` repository answers without a challenge, so its reads are anonymous. |

FMT-013 is MVP for its npm and NuGet rows, which the first two rows and the last row settle. The
other rows of FMT-013 keep their format's priority and are specified on their format pages
under the rules of this table.

**`whoami` rendering.** The npm `whoami` endpoint ([formats/npm.md](formats/npm.md)) answers
`{"username": "<name>"}`:

| Principal | Rendered name |
|---|---|
| User | Username |
| Service account | `sa:<name>` for an account of no project, `sa:<projectKey>/<name>` for a project's (R-AUTH-020) |
| CI token | `ci:<CI issuer name>/<mapping name>`, or `ci:<CI issuer name>/<projectKey>/<mapping name>` when a project's tier owns the token: the owner principal's reference (R-AUTH-016) |
| Anonymous | Gets 401 |

**Basic switch.** `auth.clients.basic.enabled` turns off Basic token presentation everywhere
(IAM-036, ADMAPI-055). This breaks NuGet restore and `_auth` users, and (P1) every OCI registry
client: the token service takes the Quader token as Basic or as the password of the OAuth 2.0 form,
which counts as a Basic presentation, so Docker, Podman and containerd get no registry token
([formats/oci.md](formats/oci.md) R-OCI-004, Q-OCI-57). Nor can a Conan client log in, whose login is Basic alone
([formats/conan.md](formats/conan.md) R-CONAN-008). It holds at every Bastion ([bastion.md](bastion.md) R-BAS-019). The default is on, and the settings response
warns when it is off. Basic with a password is impossible regardless (R-AUTH-014).

Configuration:

```yaml
auth:
  clients:
    basic:
      enabled: true           # default (proposed)
    nuget_api_key_header: true  # default (proposed)
```

Acceptance criteria:

- `npm whoami --registry=https://quader.test/api/npm/web/npm-all/` with `_authToken` prints
  `alice`. With `_auth=$(printf 'whatever:%s' "$PAT" | base64)` it prints `alice` as well.
- NuGet with credentials in `nuget.config`, all of which succeed:

  ```shell
  dotnet nuget add source https://quader.test/api/nuget/web/nuget-all/v3/index.json -n quader -u alice -p "$PAT" --store-password-in-clear-text
  dotnet restore
  dotnet nuget push Acme.Lib.1.0.0.nupkg -s quader --api-key "$PAT"
  ```

  Push with `--api-key az` and the credentials configured succeeds as well. Push with
  `--api-key "$REVOKED_PAT"` gets 401 even though valid credentials are configured.
- `curl -u ci:$SAT -T file.bin https://quader.test/files/web/generic-local/a/file.bin` deploys the
  file.
- With a `.netrc` entry `machine quader.test login any password <PAT>`, `curl --netrc
  https://quader.test/api/npm/web/npm-all/lodash` answers 200. `curl "https://any:$PAT@quader.test/files/web/generic-local/a/file.bin"`
  downloads the file. A request whose path or query contains the PAT but which has no
  `Authorization` header gets 401.
- `dotnet nuget push … --api-key "$PAT"` with valid source credentials of another user stores
  the package, and the deploy's audit event names the PAT's owner as actor.

### R-AUTH-034 · npm web login
Priority: **P1** · Covers: PKG-NPM-008, AUTHN-044

npm's default `npm login` opens a browser and polls for a token. The protocol is from
[npm-profile](https://github.com/npm/npm-profile) (verified against its `lib/index.js`) and
[npm login](https://docs.npmjs.com/cli/commands/npm-login). Quader serves it on top of the
OIDC session.

**Flow:**

1. **Start.** `POST /api/npm/{projectKey}/{repoKey}/-/v1/login` needs no credential and takes one start of `auth.flow_starts`
   (R-AUTH-038). It is an identity route of the npm format, which answers through the format host's command-line login
   ([Q-AUTH-640](#q-auth-640--npms-login-routes-are-identity-routes-of-the-format-the-repository-must-exist-and-no-right-on-it-is-checked),
   [ADR-334](../decisions.md#adr-334--the-format-contract-gains-identity-routes-and-the-hosts-command-line-login)). It looks no
   repository up and answers every name alike; the approval checks the address
   ([Q-AUTH-8180](#q-auth-8180--the-approval-of-npms-web-login-checks-the-address-the-start-does-not)). Quader creates a pending `cli_login` row
   with the address and the host the client spoke to (expiry `auth.cli_login.ttl`) and answers 200:

   ```json
   {"loginUrl": "https://quader.example.com/ui/cli-login/<publicId>",
    "doneUrl":  "https://quader.example.com/auth/cli/<pollSecret>"}
   ```

   Both URLs are absolute `https` URLs, as npm requires, on the web interface's origin: the page and `/auth/cli/` are the family `ui`,
   which a further endpoint does not serve, so a login started there names its `ui_base_url`, `server.base_url` by default
   ([endpoints.md](endpoints.md) Q-EP-111, Q-EP-112). An endpoint that names no page or refuses an unbound personal token, which the login
   mints, offers no web login: the start answers 404 with that reason, as with `npm_web_login` off, and npm falls back to its legacy login
   (Q-EP-113, [Q-AUTH-3980](#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential)).
   `publicId` is 16 random bytes and `pollSecret` 32 random bytes, both base64url; only their hashes are stored. The `pollSecret` is
   known only to the requesting client.

2. **Approval.** The approval page needs a session. Without one, the UI starts the OIDC login
   with `return_to` set to the page. The page reads `GET /api/v1/auth/cli-logins/{publicId}` and
   shows:
   - the client kind and the registry URL, on the host the client spoke to;
   - at an address that names no npm repository the approver can see (`registryFound: false`), that no token is made for it and that the
     registry address of npm's configuration should be checked, with the denial as the one thing to do;
   - the requesting address and user agent, and the request time;
   - the resulting token's lifetime and scope;
   - a warning to approve only a login the user just started;
   - an additional prominent warning if the browser is in another network than the requesting address, judged as the poll binding
     below judges a poll (the configured prefixes and equivalent ranges, also in mode `off`; exact addresses in mode `exact`); no
     warning where one address is IPv4 and the other IPv6, or either is unknown
     ([Q-AUTH-692](#q-auth-692--the-approval-pages-warning-compares-the-network-the-poll-is-bound-to)), but a note that names both
     families ([api-and-ui.md](api-and-ui.md) Q-UI-2188). Built: `Elsewhere` and `OtherFamily` of
     [binding.go](../../internal/auth/clilogin/binding.go), units `TestR_AUTH_034_TheApprovalWarningComparesTheNetworkThePollIsBoundTo`
     and `TestR_AUTH_034_TheApprovalPageWarnsOfAnotherNetworkNotOfAnotherFamily`;
   - the refused polls (address binding below): their count and the address and time of the last
     one, with the text "Quader
     refused to hand the token to a poll from <address>, outside the network that started this
     login. If that was your own npm, your network uses several egress addresses: create a token
     in your profile and enter it at npm's password prompt, or ask an administrator to list the
     address range. If it was not you, deny this login." The page refreshes the record every 2 s
     while it is open, so a refusal before or after the decision appears without a reload.

   `POST …/approve`, with an optional narrower `scope` or shorter `ttlSeconds`, or `POST …/deny`
   needs CSRF and recent authentication. Each answers 204. A decision is final and is bound to
   the deciding user. The record and both decisions take a UI session only (`403 session_required` for a token), and the local
   administrator, who holds no tokens, gets `403 break_glass_restricted`
   ([Q-AUTH-644](#q-auth-644--the-approval-api-takes-a-ui-session-only)). The token the approval mints has, unless the approver
   narrows it, the approver's own rights; the page offers "only this registry" as the narrower choice
   ([Q-AUTH-641](#q-auth-641--npms-login-mints-the-approvers-rights-and-offers-only-this-registry)). The approval checks the token's
   creation and npm's address at once, so a login whose token the client could not receive, or whose address names no npm repository the
   approver sees (`422 login_registry_not_found`), is refused on the page
   ([Q-AUTH-643](#q-auth-643--the-approval-checks-the-tokens-creation-and-a-failure-at-the-poll-ends-the-clients-wait)).

3. **Polling.** `GET /auth/cli/{pollSecret}` answers:

| State | Response |
|---|---|
| Pending | 202, body `{}`, `Retry-After: 2`. npm parses the body as JSON before checking the status, so the body must be JSON. |
| Approved | Mint the PAT (`createdVia: npm-web-login`, no description: the token lists word it "npm login on <time>" from `createdVia` and `createdAt`, Q-UI-1653), mark the row consumed, answer 200 `{"token": "qdr_pat_…"}`. The secret is generated at this moment and is never stored. Its lifetime is the decided one, capped again by the personal token maximum in force ([Q-AUTH-647](#q-auth-647--the-tokens-lifetime-is-capped-by-the-personal-token-maximum-at-the-offer-and-at-the-mint)). |
| Denied | 403 `{"error": "denied"}` |
| Expired, consumed, withdrawn or unknown | 404 `{"error": "not_found"}` |

**Polls on any replica.** Each poll reads the row from PostgreSQL; no replica keeps a login's state
(R-AUTH-042, Q-AUTH-12). An approved login is consumed with
`UPDATE cli_login SET status = 'consumed' WHERE id = $1 AND status = 'approved' RETURNING …`, in the
same transaction that inserts the PAT. Two polls of one `doneUrl` that reach two replicas at the
same moment therefore mint one token: the second finds no approved row and gets 404.

**A withdrawn approval.** Withdrawing the approver's credentials ends every login the approver approved and no tool collected, in the
same transaction, for every kind of login ([Q-AUTH-701](#q-auth-701--withdrawing-a-persons-credentials-ends-the-command-line-logins-the-person-approved)):

| Ends them | Leaves them |
|---|---|
| the revocation of all the user's tokens, by the user or an administrator | the revocation of one token |
| the end of one own session, of the other own sessions, of a user's sessions, of every session | a sign-out, a timeout, an eviction, a re-authentication |
| the disable of the user, with or without its tokens | the end of the sessions of a removed login provider (R-AUTH-009), which keeps the tokens too |

npm's poll then gets 404, the device grant's `expired_token` and Terraform's exchange `invalid_grant`; the login is started again.

npm treats any 4xx answer, on the start call or on a poll, as "web login unsupported" and falls
back to the username and password prompt. There, a user can still type a PAT as password
(R-AUTH-035). Quader documents this behavior; it cannot change it.

**Address binding (decided in Q-AUTH-8).** The `doneUrl` is a bearer URL: whoever polls it
first after the approval receives the PAT, and its path passes through every proxy log between
npm and Quader. Quader therefore releases the token only to a poll from the network that started
the login. The client address is the one of R-ARCH-006 in [architecture.md](architecture.md);
IPv4-mapped IPv6 addresses are unmapped before comparing. A poll *matches* `requested_addr`
when `auth.cli_login.poll_binding.mode` says so:

| Mode | A poll matches when |
|---|---|
| `network` (default) | Its address equals `requested_addr`, or both have the same address family and share the first `ipv4_prefix` bits (IPv4, default 24) or `ipv6_prefix` bits (IPv6, default 56), or both lie in the same entry of `equivalent_ranges` |
| `exact` | Its address equals `requested_addr`, or both lie in the same entry of `equivalent_ranges` |
| `off` | Always. The settings response (R-AUTH-040) warns that H-20 is then fully live. |

Rules:

- A poll that does not match MUST get 404 `{"error": "not_found"}`, whatever the row's state,
  and MUST NOT consume an approval. npm treats that 404 as "web login unsupported" and falls
  back to legacy login (R-AUTH-035), so a legitimate client whose poll leaves the network gets a
  password prompt where it can enter a PAT.
- Each refused poll increments `refused_poll_count` and records `last_refused_addr` and
  `last_refused_at` on the row, under the row's lock (`SELECT … FOR UPDATE`). The approval page
  shows it (step 2). Quader writes `cli_login.poll_refused` (R-AUTH-041) in the same transaction
  when the refused address differs from the previous `last_refused_addr`, so concurrent refusals
  on several replicas write one event per new address, and no replica keeps a record of its own.
  The metric `quader_auth_cli_poll_refused_total` counts refusals, so operators see how often their
  network defeats the binding.
- `equivalent_ranges` lists CIDR blocks of the operator's egress pools whose addresses are not
  contiguous within the prefix. Startup MUST fail for an invalid entry, for an IPv4 entry wider
  than `/16`, and for an IPv6 entry wider than `/32`; switching the binding off takes `mode:
  off`. Startup MUST also fail for `ipv4_prefix` outside 16 to 32 or `ipv6_prefix` outside 32 to
  128.
- The binding is only as good as the client address. Behind an edge proxy (Ingress controller,
  Gateway, load balancer that terminates TCP), the address is the client's only when
  `server.trusted_proxies` lists that proxy (R-ARCH-006, R-HA-040). Otherwise every start and
  every poll carries a proxy address: the binding then admits every poll that passes the same
  proxy instance, attacker's included, and refuses legitimate polls that pass another instance.
  The settings response (R-AUTH-040) therefore warns when the mode is not `off` and
  `server.trusted_proxies` is empty. Quader cannot detect the edge proxy itself, so this is a
  warning, not a startup error.
- The binding applies to `client_kind = npm` only. The device flow (R-AUTH-036) carries its
  device code in a POST body, not in a URL, and binds the browser through the typed user code.

Quader's own logs redact the poll secret (R-AUTH-001); logs outside Quader are H-20.

**Turning it off.** With `auth.cli_login.npm_web_login: false`, step 1 answers 404, so npm uses
legacy login.

Data model (shared with R-AUTH-036):

```sql
CREATE TABLE cli_login (
  id                 uuid        PRIMARY KEY,
  public_id_sha256   bytea       NOT NULL UNIQUE,
  poll_secret_sha256 bytea       NOT NULL UNIQUE,  -- terraform: a value no one learns, replaced by the code's hash at the approval
  client_kind        text        NOT NULL CHECK (client_kind IN ('npm', 'device', 'terraform')),
  client_name        text,                         -- device flow: client_id given by the tool
  repository_key     text,                         -- npm: the address the login started on, '<projectKey>/<repoKey>', a repository or not
  user_code          text,                         -- device flow only
  requested_addr     inet,
  requested_ua       text,
  status             text        NOT NULL CHECK (status IN ('pending', 'approved', 'denied', 'consumed')),
  decided_by         uuid        REFERENCES principal (id) ON DELETE CASCADE,
  token_scope        jsonb,
  token_ttl          interval,
  token_self_rotatable boolean   NOT NULL DEFAULT false,  -- device flow: requested, approver may clear
  refused_poll_count integer     NOT NULL DEFAULT 0,  -- address binding, npm only
  last_refused_addr  inet,
  last_refused_at    timestamptz,
  last_polled_at     timestamptz,                  -- device flow: slow_down across replicas (R-AUTH-036)
  redirect_uri       text,                         -- terraform: the loopback redirect of the authorization request
  code_challenge     text,                         -- terraform: the S256 challenge
  oauth_state        text,                         -- terraform: the state the redirect echoes
  login_host         text,                         -- npm, terraform: the host the client logs in to, as the page names it
  created_at         timestamptz NOT NULL DEFAULT now(),
  expires_at         timestamptz NOT NULL
);
CREATE INDEX cli_login_expires ON cli_login (expires_at);  -- session-cleanup (R-AUTH-043)
```

The table has the backup export class `transient` ([backup-and-restore.md](backup-and-restore.md)
R-BAK-004): a restore ends every command-line login in progress.

Configuration:

```yaml
auth:
  cli_login:
    ttl: 10m                 # default (proposed)
    npm_web_login: true      # default (proposed)
    token_ttl: 720h          # default (proposed): 30 days; capped by the PAT maximum
    poll_binding:            # Q-AUTH-8
      mode: network          # default (proposed): network | exact | off
      ipv4_prefix: 24        # default (proposed)
      ipv6_prefix: 56        # default (proposed)
      equivalent_ranges: []  # default (proposed); example: ["198.51.100.0/27", "203.0.113.64/28"]
```

Acceptance criteria:

- `npm login --registry=https://quader.test/api/npm/web/npm-all/` prints a URL. Opening it, logging
  in through the test IdP and approving lets the command finish. `~/.npmrc` then contains
  `//quader.test/api/npm/web/npm-all/:_authToken=qdr_pat_`, and `npm whoami` prints the user.
- Polling the same `doneUrl` after success gives 404. A denied login makes npm stop polling.
- A login started at a name that is missing or that the approver may not see answers 200 like any other; its record says
  `registryFound: false`, approving it gets `422 login_registry_not_found`, and the login stays pending until it is denied or expires.
- A login approved and not collected gives 404 and mints no token once the approver revoked all tokens, ended one or the other sessions,
  or an administrator ended the approver's sessions or disabled the approver, also after an enable. A sign-out leaves it.
- Two polls of one approved `doneUrl`, sent at the same moment to two different `web` replicas:
  exactly one gets 200 with a token, the other 404, and
  `SELECT count(*) FROM api_token WHERE created_via = 'npm-web-login'` grows by one.
- The login starts from `198.51.100.10`. After the approval, a poll of the `doneUrl` from
  `203.0.113.7` gets 404, and the next poll from `198.51.100.10` receives the token. The approval
  page shows the refused address, and one `cli_login.poll_refused` event is written. The request
  log shows the poll path as `/auth/cli/[REDACTED]`.
- With the default mode, a login started from `198.51.100.10` and polled from `198.51.100.77`
  completes. With `mode: exact` the same poll gets 404, and with
  `equivalent_ranges: ["198.51.100.0/25"]` it completes again.
- A login started over IPv6 from `2001:db8:0:1::5` completes when polled from `2001:db8:0:2::9`
  (same `/56`) and gets 404 when polled from `2001:db8:1::9`.
- `equivalent_ranges: ["10.0.0.0/8"]` makes startup fail with a message naming the entry.
- With `server.trusted_proxies: []` and the default mode, `GET /api/v1/settings/auth` carries the
  trusted-proxy warning; with the ingress controller's pod CIDR listed, it does not.
- Approving from a session older than `recent_auth_window` triggers the silent re-authentication
  first (R-AUTH-011).

### R-AUTH-035 · npm legacy login and logout
Priority: **P1** · Covers: PKG-NPM-009, PKG-NPM-010

**Legacy login.** `PUT /api/npm/{projectKey}/{repoKey}/-/user/org.couchdb.user:{name}` carries
`{"name", "password", …}`. Users of `npm login --auth-type=legacy`, of Yarn 2+ `yarn npm login`
and of the web-login fallback type a username and, as password, an existing PAT or SAT:

| Password | Response |
|---|---|
| A valid PAT or SAT | 201 `{"ok": true, "id": "org.couchdb.user:<name>", "token": "<the same token>"}`. The client stores it as `_authToken`. No new token is minted, so legacy login cannot create credentials. The name is not read. |
| A valid PAT or SAT at a repository it may not see, or at a name that is no npm repository | 404, as for a missing repository |
| Anything else, also a token the endpoint refuses in a header (its type or its binding) | 401 in npm's error shape ([formats/npm.md](formats/npm.md) R-NPM-005) with the text "use an access token as password", the same for every name |

Legacy login never answers 409 and never creates a user. Its route is an identity route like the start, and it is always reachable
without a credential (R-AUTH-037): the password in the body is the credential, decided by the rules of the endpoint and then for the
repository ([Q-ARCH-14990](architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)), and
the `Authorization` header, in which npm sends the token line it holds, is not read
([Q-AUTH-8170](#q-auth-8170--on-a-route-of-npms-login-the-authorization-header-is-no-credential)). With
`auth.clients.npm_legacy_login` off it is the 401 before anything is read; `auth.clients.basic.enabled` does not concern it. A password
that is no token counts against `auth.credential_failures` of the address, as a credential the authentication stage refuses does
([Q-AUTH-645](#q-auth-645--a-refused-legacy-password-counts-as-a-refused-credential)).

**Logout.** `DELETE /api/npm/{projectKey}/{repoKey}/-/user/token/{token}` is what `npm logout` sends
([npm logout](https://docs.npmjs.com/cli/commands/npm-logout)):

- With `npm_logout_revokes` the token in the path and the tokens derived from it are revoked with the reason `npm-logout`, for whoever
  knows its value, as at `POST /api/v1/tokens/revoke` (R-AUTH-029) and out of the same budget `auth.token_revocations`. It is no report of
  a leak: the successor of a rotated token stays.
- The route answers 200 `{"ok": true}` for every token, a revoked, an expired and an unknown one included: npm leaves the credential in
  `.npmrc` on any error, and the answer tells nothing about the token.
- The route is open where the revocation by value is (R-AUTH-037). On another endpoint that admits no anonymous request the token in the
  path opens it, if the endpoint accepts that token.
- The path contains the token, so the redaction of R-AUTH-001 applies.

Configuration:

```yaml
auth:
  clients:
    npm_legacy_login: true   # default (proposed)
    npm_logout_revokes: true # default (proposed); a shared PAT dies everywhere on one logout
```

Both keys are npm's alone: no other client's login reads them ([formats/conan.md](formats/conan.md) Q-CONAN-3180).

Acceptance criteria:

- `npm login --auth-type=legacy --registry=…` with username `alice` and a PAT as password
  writes that PAT into `.npmrc`.
- `npm logout --registry=…` removes it from `.npmrc`, and the PAT gets 401 afterwards.
- With a token in `.npmrc` that no longer authenticates, `npm login` stores a new one and `npm logout` removes the line.

### R-AUTH-036 · Browser login handoff for other command-line tools
Priority: **P1** · Covers: AUTHN-044

Tools other than npm obtain a PAT through the OAuth 2.0 Device Authorization Grant
([RFC 8628](https://www.rfc-editor.org/rfc/rfc8628)). It shares `cli_login` and the approval
page with R-AUTH-034, but adds a user code that the user must type, which binds the browser to
the terminal they are looking at.

**Endpoints:**

| Method and path | Request | Response |
|---|---|---|
| `POST /api/v1/auth/device/authorize` | form fields `client_id=<tool name>` (free text, shown on the approval page; UTF-8 without control characters, else 400 `invalid_request`), optional `scope` (JSON scope, R-AUTH-024), optional `self_rotatable=true` | 200 `{"device_code", "user_code": "WDJB-MJHT", "verification_uri": "<web interface>/ui/device", "verification_uri_complete": "<web interface>/ui/device?code=WDJB-MJHT", "expires_in": 600, "interval": 5}`, on a further endpoint on its `ui_base_url`; 400 `unauthorized_client` on an endpoint that offers no browser login ([endpoints.md](endpoints.md) Q-EP-113) |
| `POST /api/v1/auth/device/token` | `grant_type=urn:ietf:params:oauth:grant-type:device_code&device_code=…` | 200 `{"access_token": "qdr_pat_…", "token_type": "Bearer", "expires_in": …}`; 400 `authorization_pending`, `slow_down`, `access_denied` or `expired_token` (§3.5), `invalid_grant` for a device code that is unknown or whose token was collected ([Q-AUTH-646](#q-auth-646--an-unknown-or-collected-device-code-answers-invalid_grant)) |
| `POST /api/v1/auth/device/verify` | JSON `{"userCode": "WDJB-MJHT"}` from the device page, with a UI session | 200 the login's record with the `publicId` the page addresses it by from now on ([Q-AUTH-642](#q-auth-642--the-device-page-addresses-a-login-by-a-public-id-the-typed-user-code-issues)); 404 for a wrong code, counted; 429 at the limit |

Both device endpoints need no credential, ignore a session and answer in the OAuth error shape of RFC 6749 §5.2 with Quader's
`requestId`, not problem details. The authorization takes one start of `auth.flow_starts` per address; over it, it answers 429
`slow_down` with `Retry-After`.

**Codes.** The user code has 8 characters from `BCDFGHJKLMNPQRSTVWXZ` (§6.1) and is compared
case-insensitively. The device code is the `pollSecret`.

**Wrong user codes.** §5.1 recommends rate-limiting user-code attempts. A wrong code does not name
a request, so attempts are counted per signed-in user, in the cluster-scoped limiter
`auth.device_code_failures` (R-AUTH-038). After `auth.rate_limit.device_code_failures` wrong codes
(5) within `auth.cli_login.ttl`, the page refuses further codes from that user with 429 until the
window ends, on every replica alike. While Valkey is unavailable, the limiter's per-replica share
applies ([architecture.md](architecture.md) R-ARCH-034).

**Polling pace.** `interval` is 5 s. Each poll reads and updates `last_polled_at` of its row in one
statement. A poll that arrives less than `interval` after the previous poll of the same device
code, on whichever replica, answers `slow_down`; §3.5 then makes the client add 5 s to its interval
for every later poll. An approved request is consumed with the conditional update of R-AUTH-034,
so it yields exactly one token however many replicas the polls reach. An approval withdrawn as in R-AUTH-034 answers `expired_token`.

**Approval.** The approval page requires the typed user code, a session, CSRF protection and
recent authentication.

**The issued token.** It is a PAT with `createdVia: device-login`, no description (the token lists word it "Command-line login on
<time>" from `createdVia` and `createdAt`, Q-UI-1653), and the lifetime
`auth.cli_login.token_ttl`, unless the approver chose a shorter one (R-AUTH-026). The token
response never contains a `refresh_token` (Q-AUTH-3). A tool renews its token in one of two
ways:

- by running the device flow again;
- by self-rotation (`POST /api/v1/tokens/current/rotate`, R-AUTH-030), if it asked for
  `self_rotatable=true`. The approval page shows that request, the approver may decline it, and
  the PAT records the outcome as `selfRotatable`.

**Terraform's login.** `terraform login <host>` and `tofu login <host>` take the authorization code grant of
[RFC 6749 §4.1](https://www.rfc-editor.org/rfc/rfc6749#section-4.1) with PKCE ([RFC 7636](https://www.rfc-editor.org/rfc/rfc7636)), which
the service `login.v1` of the host's discovery document announces ([formats/terraform.md](formats/terraform.md) R-TF-002,
[Q-TF-91](formats/terraform.md#q-tf-91--loginv1-announces-the-client-terraform-cli-the-ports-10000-to-10010-and-the-two-endpoints-on-the-host-asked)).
The login is a third `client_kind`, `terraform`, of the same table and the same approval page; the browser carries the code from the
approval to the client's loopback listener, so no poll is needed.

```mermaid
sequenceDiagram
  participant C as terraform login / tofu login
  participant B as Browser
  participant Q as Quader
  C->>Q: GET /.well-known/terraform.json (no token, or the one the login replaces)
  Q-->>C: login.v1: client, authz, token, ports
  Note over C: listens on 127.0.0.1, a port of 10000-10010
  C->>B: opens authz with client_id, redirect_uri, state, S256 challenge
  B->>Q: GET /api/v1/auth/code/authorize (cookie and header ignored)
  Q-->>B: 302 to server.base_url/ui/cli-login/{publicId}
  B->>Q: POST /api/v1/auth/cli-logins/{publicId}/approve (session, CSRF, recent sign-in)
  Q-->>B: 200 redirectUrl = http://localhost:port/login?code&state
  B->>C: GET the redirect
  C->>Q: POST /api/v1/auth/code/token (code, code_verifier, client_id, redirect_uri)
  Q-->>C: 200 access_token qdr_pat_…, once
```

| Method and path | Request | Response |
|---|---|---|
| `GET /api/v1/auth/code/authorize` | query `response_type=code`, `client_id=terraform-cli`, `redirect_uri`, `state`, `code_challenge`, `code_challenge_method=S256` | 302 to the approval page on `server.base_url` ([Q-AUTH-690](#q-auth-690--a-terraform-logins-redirect-is-the-loopback-of-the-announced-ports-and-its-approval-page-opens-on-serverbase_url)); 400 `invalid_request`, `unauthorized_client` or `unsupported_response_type`, shown in the browser and never sent to the redirect, `unauthorized_client` also on an endpoint that offers no browser login, whose discovery lists no `login.v1` ([endpoints.md](endpoints.md) Q-EP-113), and on a further endpoint the approval page opens on its `ui_base_url`; 429 `slow_down` over `auth.flow_starts` |
| `POST /api/v1/auth/code/token` | form `grant_type=authorization_code`, `code`, `code_verifier`, `client_id`, `redirect_uri` | 200 `{"access_token": "qdr_pat_…", "token_type": "Bearer", "expires_in": …}`; 400 `invalid_grant` for a code that is unknown, spent or expired or whose verifier or redirect does not match, `invalid_client`, `unsupported_grant_type`, `invalid_request` |

Both endpoints need no credential, and the first reads none: a browser whose earlier session has ended reaches the approval page and signs
in there. Nor does the token a client still holds for the host stop the login once it has run out, was revoked or its owner was disabled
([Q-AUTH-13850](#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)). Both answer in the OAuth error shape of the
device endpoints ([Q-API-566](api-and-ui.md#q-api-566--terraforms-login-has-two-endpoints-of-its-own-below-apiv1authcode)).
The approval answers 200 with
`redirectUrl`, which the page opens ([Q-API-567](api-and-ui.md#q-api-567--the-approval-answers-200-and-names-a-terraform-logins-redirect)).
A denial sends nothing to the loopback: both clients ignore an `error` there and keep waiting, so the page tells the person to stop the
client. The code, its single use and its refusals are
[Q-AUTH-689](#q-auth-689--a-terraform-logins-code-is-256-random-bits-in-place-of-the-poll-secret-and-a-wrong-exchange-spends-it); the token
is [Q-AUTH-688](#q-auth-688--a-terraform-logins-token-is-a-pat-that-reads-every-terraform-repository-of-the-person). A wrong verifier or
redirect writes `cli_login.poll_refused` with the reason `code_verifier` once, since it ends the login; the decisions write
`cli_login.approved` and `cli_login.denied` as for the other kinds.

Built in [code.go](../../internal/auth/clilogin/code.go) (`StartCode`, `ExchangeCode`, `CheckRedirect`), the approval's code in
[decide.go](../../internal/auth/clilogin/decide.go), the endpoints in [cli_login_api.go](../../internal/api/v1/cli_login_api.go)
(`AuthorizeCode`, `ExchangeAuthorizationCode`) and the host's offer in [wire_clilogin.go](../../internal/app/wire_clilogin.go)
(`CodeLogin`).

Acceptance criteria:

- A test client using a standard RFC 8628 library (for example `golang.org/x/oauth2`
  `DeviceAuth`) obtains a PAT after the approval in the browser. The PAT then works with `curl`.
- Polling faster than `interval` gets `slow_down`. Two polls of one device code 1 s apart, sent to
  two different `web` replicas, get `authorization_pending` and then `slow_down`.
- Six wrong user codes typed by one user, each submitted to another replica, get 429 for the sixth.
- The approval polled at the same moment on two replicas yields one token, as in R-AUTH-034.
- The token response contains no `refresh_token`. A PAT from a request with
  `self_rotatable=true` that the approver kept can call `POST /api/v1/tokens/current/rotate`; one
  whose approver declined it gets 403.
- `golang.org/x/oauth2` with `AuthCodeURL`, an S256 challenge and `Exchange` with the verifier obtains a PAT after the approval; a second
  exchange of the code gets `invalid_grant`, and so does the right verifier after a wrong one. A redirect off the loopback, a port outside
  10000 to 10010, a plain challenge and another `client_id` get 400 without a `Location`.
- `terraform login` and `tofu login` of a bound host whose repository is private complete through the approval page and store a
  `qdr_pat_` token that signs the approver in.
- With `endpoints.default.auth.anonymous: false` a standard OAuth client gets from the discovery document of a bound host to a token that
  works there, without a credential as with a token and a browser session that have run out
  (`TestR_AUTH_037_TerraformLoginOnAClosedInstallation`,
  [closed_default_test.go](../../test/integration/endpoints/closed_default_test.go), integration, 2.4 s).
- A refused token at the discovery document is counted once by the metric and the throttle and answered as no token, on an open and on a
  closed endpoint; 429 and 503 stand, and so does the 401 for another method, below a repository's path, on every other route and where the
  endpoint offers no login (`TestR_AUTH_036_ALoginIsNotStoppedByTheTokenItReplaces`,
  [stage_test.go](../../internal/auth/stage_test.go), unit), a Bastion's forward included
  (`TestR_AUTH_036_ABastionsForwardIsOfferedNoCodeLogin`, unit).

## Ollama keys

Ollama authenticates to a registry in one way only: its server process signs the token request with its own ed25519 key
(`~/.ollama/id_ed25519`); it sends no password and no token [read in Ollama's `server/auth.go` and `auth/auth.go` at
7a22a0ed, 2026-12-11]. A user who pulls a private model or pushes one with Ollama therefore registers the server's public key
([formats/ollama.md](formats/ollama.md) R-OLL-006).

### R-AUTH-049 · An Ollama key: an Ollama server's public key as a user's credential
Priority: **P2** · Covers: quader-only

Built (2026-12-12, package OL-P2 of the Ollama plan): the key read and fingerprinted by [ollamakey.go](../../internal/auth/ollamakey/ollamakey.go),
the type `olk` and its row in [service.go](../../internal/auth/token/service.go) (`releaseKey`, the migration `ollama_keys`), the operations in
[ollama_keys_api.go](../../internal/api/v1/ollama_keys_api.go). The screen `/user-settings/ollama-keys` comes with
[api-and-ui.md](api-and-ui.md) R-UI-284. Needed by [formats/ollama.md](formats/ollama.md) R-OLL-006.

- **What it is.** The public half of an Ollama server's key (`ssh-ed25519 AAAA… [comment]`), registered by a user. It acts with the user's
  rights within its scope, like a personal access token, and only through the signed token request of R-AUTH-050; on every other route a
  value of its form is no credential (401 `invalid_token`).
- **Stored** as a row of `api_token` of the type `olk` (the `type` check widens in the same change): `secret_sha256` is the SHA-256 of the
  key's SSH wire blob (the base64-decoded second field), which is also its OpenSSH fingerprint `SHA256:<base64>`, and `hint` holds that
  fingerprint ([Q-AUTH-681](#q-auth-681--an-ollama-key-is-a-row-of-api_token-of-its-own-type-found-by-its-fingerprint)); the column
  `public_key`, which only an `olk` row holds, keeps the line the user pasted, whose comment the key list shows
  ([Q-AUTH-684](#q-auth-684--an-ollama-keys-row-keeps-the-line-the-user-pasted)). The private half
  never reaches Quader, and Quader makes no key for a client ([Q-AUTH-683](#q-auth-683--the-user-pastes-the-servers-public-key-quader-makes-no-key-for-a-client)).
  `olk` is no token type of R-AUTH-022's table: it has no secret and no prefix, and the scanner pattern does not change. A key of another
  algorithm is refused with 422 `validation_failed` at `/publicKey` (Ollama makes ed25519 keys only).
- **One key, one owner.** A key active for one user is refused to another with 409 `conflict`, which names nobody; registering a key whose
  row is expired or revoked replaces that row in the same transaction (the hash is unique).
- **Its life and scope are a personal access token's:** the scope of R-AUTH-024, the PAT policy of R-AUTH-026, an endpoints binding
  (R-EP-011), revocation with every cause of R-AUTH-029 (a disabled principal and SCIM included), last use (R-AUTH-031), expiry notices
  (R-AUTH-032), the audit events `token.created` and `token.revoked` with the type `olk` (R-AUTH-041; an event names the key by its
  description and `token.created` and `token.revoked` keep the fingerprint in their details, [api-and-ui.md Q-UI-2066](api-and-ui.md#q-ui-2066--an-ollama-key-is-named-in-the-audit-log-by-its-description-its-fingerprint-a-detail)), and the limit of a principal's
  active tokens (counted per type, as a personal token's). A key is not rotated (403): the server's new key is registered as a key of its
  own. A service account holds no Ollama key yet (Deferred).
- **Listed with the keys.** The token lists of R-AUTH-028 show a key only when `type=olk` is asked for, so a token screen shows tokens;
  `GET /api/v1/ollama-keys` lists the caller's keys ([Q-AUTH-685](#q-auth-685--the-token-lists-show-an-ollama-key-only-when-its-type-is-asked-for)).
- **The endpoint's types.** `olk` joins the default endpoint's default `auth.token_types` (`[pat, sat, cit, lnk, olk]`, `tokenTypes`
  of [endpoints.go](../../internal/config/endpoints.go)); a further endpoint's default `[sat]` does not hold it ([endpoints.md](endpoints.md) R-EP-010).

| Method and path | What | Caller |
|---|---|---|
| `GET /api/v1/ollama-keys` | The caller's keys: fingerprint, comment, description, scope, expiry, last use | the user |
| `POST /api/v1/ollama-keys` | Registers `{publicKey, description, scope, ttlSeconds \| expiresAt}`; the endpoints binding is `scope.endpoints`, as for a token | a user with a session and recent authentication (R-AUTH-011), or a PAT under R-AUTH-027's derivation rule: the key's scope and expiry within the PAT's, `derived_from` the PAT |
| `DELETE /api/v1/ollama-keys/{id}` | Revokes the key (`owner`) | the user; an administrator through R-AUTH-029's routes |

Acceptance criteria:

- Unit (`internal/auth/ollamakey`): a fixed test key's fingerprint is the one `ssh-keygen -lf` prints for it, written into the test; an
  RSA key is refused (`TestR_AUTH_049_AKeyIsStoredByItsFingerprint`).
- Integration (`test/integration/identity`, against PostgreSQL through the API): a key registered with a PAT is derived from it and
  revoked with it; the key active for one user answers another 409 without naming the owner; the revoked row gives way to the same key's
  next registration; the token list shows the key only with `type=olk` (`TestR_AUTH_049_AKeyDerivedFromATokenEndsWithIt`).

### R-AUTH-050 · Ollama's signed token request
Priority: **P2** · Covers: quader-only

Built (2026-12-12, package OL-P2 of the Ollama plan): steps 1 to 3 in `ollamakey.VerifyRequest` of
[ollamakey.go](../../internal/auth/ollamakey/ollamakey.go), the value read by `PresentedFrom` and step 4 with the endpoint's rules in
`Stage.byOllamaKey` of [stage.go](../../internal/auth/stage.go); a registry token may name an `olk` key (`bindable` of
[token.go](../../internal/auth/registrytoken/token.go)). Needed by [formats/ollama.md](formats/ollama.md) R-OLL-006 and
[formats/oci.md](formats/oci.md) R-OCI-043.

The token service (`GET /v2/_token`, an exchange endpoint of R-AUTH-001) reads beside the credentials of R-OCI-004 step 2 Ollama's
signature, `Authorization: <base64 SSH public key blob>:<base64 ed25519 signature>` without a scheme, and presents the key to the
authentication stage as a credential of the type `olk`, so every rule of R-AUTH-001 and of the endpoint applies. The checks run in this
order; each failure answers 401 `UNAUTHORIZED` in the registry's error shape. Only a key the lookup rejects counts as a failed credential
of the address (R-AUTH-038):

1. The value parses: the first field an `ssh-ed25519` wire blob with a 32-byte key, the second a 64-byte signature.
2. `ts` is Unix seconds within 300 seconds of the server's clock either way
   ([Q-AUTH-682](#q-auth-682--the-timestamp-window-is-five-minutes-and-the-nonce-is-not-recorded)).
3. The signature verifies with the presented key over `GET,<URL>,<base64(hex(sha256("")))>`, where `<URL>` is the URL the client
   built: the scheme and the host with its port of the realm Quader issued (the response base URL, R-EP-003), which MUST come from the
   configuration ([Q-AUTH-811](#q-auth-811--a-signed-token-request-is-verified-only-against-a-configured-address)), the path `/v2/_token` and
   the raw query as received, byte for byte (Ollama signs `redirectURL.String()` after `values.Encode()`). A proxy that rewrites the
   query breaks it. A Bastion's forward arrives on the main installation's own host, and its realm is the Bastion's host (bastion.md
   R-BAS-017, Q-BAS-563), so the request a client signed for a Bastion verifies.
4. Only then is the key looked up: its fingerprint names an active `olk` row (R-AUTH-049), through the cache of R-AUTH-023 as a token's
   hash. An unknown key answers 401 whose message names the fingerprint and says where the user adds it (`/user-settings/ollama-keys`, R-UI-284).
5. The query's `service` and `scope` are read as in R-OCI-004; the registry token names the key as the credential it narrows (R-OCI-005).

Without a configured address (`server.base_url` unset, R-OPS-005) the request is refused before step 1 with a 401 that names the
setting. That refusal checks no credential and is not counted against the address.

A forged request costs no database read: the checks before step 4 need none. The `nonce` is not recorded
([H-3117](#h-3117--a-signed-token-request-can-be-replayed-for-five-minutes)).

Acceptance criteria:

- Unit (`internal/auth/ollamakey`): a request signed with Ollama's algorithm and a fixed key verifies; a changed byte of the query, a `ts`
  301 seconds off, an RSA key and another key's signature each fail before any lookup (`TestR_AUTH_050_TheSignedRequestIsOllamas`).
- Unit (`internal/auth`): the stage yields the key's owner for Ollama's request; a changed query, a late `ts` and a rewritten host are
  refused without a lookup and not counted against the address; an unknown key's 401 names its fingerprint and the page that adds it; an
  endpoint without `olk` refuses it; on a repository route the value is no credential; the registry token issued for the key is checked by
  the key's hash; a request signed for a Bastion's host verifies on the main installation's host with the Bastion's base URL; without a
  configured address a request signed for its own `Host` is refused, neither looked up nor counted
  (`TestR_AUTH_050_TheTokenServiceAuthenticatesOllamasSignedRequest`; the wiring: `TestR_AUTH_050_ASignedRequestIsVerifiedOverAConfiguredOrigin`).

## Anonymous access and abuse protection

### R-AUTH-037 · Requests without a credential
Priority: **MVP** · Covers: IAM-005, AUTHN-036, PKG-NUGET-016

**The anonymous subject.** A request that presents no credential at all runs as `anonymous`. A built-in principal row of the
kind `anonymous` exists as its actor; it cannot be deleted, cannot hold tokens or sessions, cannot be a group member, and no
policy entry, role binding, project membership or owner record may name it ([authorization.md](authorization.md)
R-AUTHZ-003, Q-AUTHZ-279). There is no principal `authenticated` any more: the level `internal` reads for every internal subject, every authenticated caller
but a user flagged external (R-AUTHZ-030).

**What it reads.** Exactly what a `public` visibility level admits ([authorization.md](authorization.md) R-AUTHZ-033,
R-AUTHZ-035). There is no runtime switch and no YAML ceiling of its own: the switch `anonymousAccess`, its ceiling
`auth.anonymous.allowed` and the repository field `requireAuthentication` are gone
([Q-AUTH-232](#q-auth-232--the-default-endpoints-authanonymous-is-the-operators-ceiling-of-public-content-and-the-runtime-switch-goes)).
The operator's ceiling is the endpoint's `auth.anonymous` ([endpoints.md](endpoints.md) R-EP-010). `false` closes content, not the
sign-in: a request without a credential is answered on the list "Always unauthenticated" below, where the endpoint holds the sign-in or
offers the login, and on nothing else, a stored `public` level included. While the default endpoint's is `false` no level can be set to `public`.

**Hard limits.** These hold whatever the levels say:

- `anonymous` never passes unsafe methods on `/api/v1/…`, read on the unescaped path the router routes by, so
  `POST /api/v%31/…` is refused like `POST /api/v1/…`; the always-open routes below are matched on the path as
  received, so an escape never opens one;
- it never holds an administration role or system scope;
- it cannot call token, session, profile or settings endpoints (401).

**Challenges:**

- If no `public` level admits the read of the addressed repository, the answer is 401 with the
  challenge of R-AUTH-002, never 403 or 404. Clients then send their configured credentials. This is
  how a NuGet client, which sends credentials only after a 401, is made to authenticate on a
  repository whose artifacts are not `public` (PKG-NUGET-016).
- The same 401 is given for a project or repository key that does not exist, so unauthenticated
  callers cannot probe project or repository names.
- Inside a repository whose artifacts are `public`, a missing package is 404.

**Always unauthenticated.** These routes are reachable without a credential whatever the endpoint's `auth.anonymous`: those of the
sign-in on the endpoint whose surface holds `ui`, the default endpoint
([Q-AUTH-1290](#q-auth-1290--a-closed-endpoint-keeps-its-sign-in-open)), and the start of a browser login on every endpoint that offers
it ([Q-AUTH-3980](#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential)).
None of them reads content. Elsewhere an endpoint that admits no anonymous request answers them with the 401 of an unknown path
(R-EP-005), the exchanges aside, whose credential is the ID token.

The sign-in:

- `GET /api/v1/auth/login-options`;
- `GET` and `HEAD` of `/api/v1/legal`, the imprint and the privacy notice the sign-in screen links to
  ([api-and-ui.md](api-and-ui.md) R-UI-225); like the login options it ignores the session cookie, so an ended session does not stand
  before them;
- `GET` and `HEAD` of `/api/v1/system/banner`, `/api/v1/system/theme` and `/api/v1/system/time-format`, which the sign-in screen
  shows or follows;
- `/auth/…`: `/auth/oidc/…`, `/auth/local/…`, `/auth/cli/…`, the sign-out and the connect of an account at a CI provider;
- `POST /api/v1/tokens/revoke`;
- the CI exchange (INV-10) and, from P1, the two npm trusted-publishing exchange routes
  (R-AUTH-001, [formats/npm.md](formats/npm.md) R-NPM-022);
- npm's legacy login and logout (R-AUTH-035);
- `:8081` operations;
- `GET` and `HEAD` of `/` (the redirect to the UI) and of the UI shell under `/ui/`: the static
  application carries no data, every
  screen reads through the management API, and an unauthenticated visitor must reach the sign-in
  screen (Q-AUTH-19).

The start of a browser login, where the endpoint names a page of the web interface and takes an unbound personal token:

- npm's login start (R-AUTH-034) and the device endpoints (R-AUTH-036);
- where its surface also holds `api`, Terraform's login (R-AUTH-036): `GET` and `HEAD` of `/.well-known/terraform.json`,
  `GET /api/v1/auth/code/authorize` and `POST /api/v1/auth/code/token`. The document then holds `login.v1` alone
  ([formats/terraform.md](formats/terraform.md) R-TF-002). A refused token is answered there as none (R-AUTH-001).

What [api-and-ui.md](api-and-ui.md) declares public, for example the OpenAPI document, is reachable without a credential on an
endpoint that admits anonymous requests only: the reads of projects, packages and search are declared so too.

**Closing it.** Lowering a level takes effect on every replica within the bound of R-AUTHZ-028, because levels are part of
the compiled grant index ([authorization.md](authorization.md) R-AUTHZ-036).

**What the UI and the read operations learn.** `GET /api/v1/auth/login-options` reports `publicContent` (R-AUTH-009). The
management API's reads that serve every caller (the format list, the guides, the manual, R-API-053, R-API-054) serve the
anonymous subject while `publicContent` is true and answer 401 otherwise.

Acceptance criteria:

- With every level `private`, `curl -si https://quader.test/api/npm/web/npm-all/lodash` gets 401.
- With project `web` and the artifacts of `npm-all` and its members `public`, the same call gets 200.
  `curl -si https://quader.test/api/npm/web/no-such-repo/lodash` and
  `curl -si https://quader.test/api/npm/no-such-project/npm-all/lodash` get 401, not 404.
- `curl -X POST https://quader.test/api/v1/projects/web/repositories` without credentials gets 401 whatever the levels, and so
  does `curl -X POST https://quader.test/api/v%31/projects/web/repositories`.
- With `endpoints.default.auth.anonymous: false` a browser without a session opens `https://quader.test/`, reaches the sign-in screen
  with its banner and legal links, and the local administrator signs in
  (`TestR_AUTH_037_AClosedInstallationLetsItsPeopleSignIn`, [closed_default_test.go](../../test/integration/endpoints/closed_default_test.go),
  integration, 2.4 s).
- There, without a credential, `GET /api/v1/projects`, `GET /api/v1/system/ping`, `GET /docs/`, `GET /v2/` and a file of a repository
  left `public` get 401 `credentials_required` (the same test, and
  `TestR_AUTH_037_AClosedEndpointWithTheWebInterfaceOpensTheSignInOnly`, [stage_test.go](../../internal/auth/stage_test.go), unit).
- An endpoint that admits no anonymous request and offers no browser login answers every route of a login's start with the 401 of an
  unknown path (`TestR_AUTH_037_AClosedEndpointOpensTheStartOfTheLoginsItOffers`, the same file, unit).

### R-AUTH-038 · Brute-force protection and rate limiting
Priority: **MVP** · Covers: IAM-042, ADMAPI-012, ADMAPI-050

**Threat model.** Token guessing is infeasible at 256 bits, and the checksum filters random
input before any database access. The limits below protect three things: the one password in
the system, the database from floods of well-formed fake tokens, and the endpoints that start
flows or create rows without authentication.

**Where the counters live (Q-AUTH-11).** Requests reach replicas at random and the replica count
changes with autoscaling, so every limit on callers on this page counts cluster-wide and gives
the same answer on every replica. The local administrator lockout counts in PostgreSQL; every other limit
on callers is a cluster-scoped limiter of [architecture.md](architecture.md) R-ARCH-034, counted in
Valkey. Only the Argon2id verification slots of R-AUTH-014 count per replica, because they protect
the replica's own memory, as `server.max_in_flight` does.

| Limiter | Bucket | Counts | Rate and burst |
|---|---|---|---|
| `auth.credential_failures` | client address; an IPv6 address counts as its `/64` ([Q-AUTH-704](#q-auth-704--rejected-credentials-and-ci-token-exchanges-count-an-ipv6-client-per-64)) | well-formed credentials a lookup rejected, a token once per replica and minute (count-only: checked before validation, counted after a rejection) | `failures_per_address` per minute |
| `auth.flow_starts` | client address; an IPv6 address counts as its `/64` (Q-AUTH-90) | every request to the endpoints listed below | `starts_per_address` per minute |
| `auth.token_revocations` | client address, as `auth.flow_starts` | every `POST /api/v1/tokens/revoke` and every npm logout, apart from the sign-in's budget so a flood of revocations from a shared address never blocks its sign-ins | `starts_per_address` per minute |
| `auth.flow_callbacks` | client address, as `auth.flow_starts` | every `GET /auth/oidc/*/callback` of a known provider, before its flow cookie is opened; apart from the start's budget, so a sign-in whose start was admitted is never refused at its callback by that start's count | `starts_per_address` per minute |
| `auth.device_code_failures` | principal ID | wrong user codes (count-only, R-AUTH-036) | `device_code_failures` per `auth.cli_login.ttl` |

Each limiter is registered with the configured value as burst and that value divided by its window
as rate, so R-ARCH-034's window *W* is one minute, or `auth.cli_login.ttl` for wrong device codes.

While Valkey is unavailable, each limiter answers from per-replica buckets at the configured value
divided by the live `web` replicas (R-ARCH-034), so the cluster-wide budget stays close to the
configured one, and `quader_ratelimit_fallback{limiter}` is 1. A limiter never fails a request
because Valkey failed, and Valkey being unavailable never makes a replica unready (INV-12).

**Local administrator lockout (cluster-wide, in PostgreSQL).** Failures are counted in PostgreSQL, not in
Valkey: the lockout guards a credential, and a Valkey failover or flush must not hand a guesser a
fresh threshold (INV-3, R-ARCH-034):

- `lockout.threshold` failures within `lockout.window` lock the account until
  `now + lockout.duration`;
- each attempt is counted before its password is verified, with one
  `INSERT … ON CONFLICT (account_key) DO UPDATE` statement, so attempts arriving on several replicas
  at the same moment are all counted and no more than `lockout.threshold` of them are verified
  before the failure that locks has committed; the attempt beyond that answers 429 unverified. A
  verified failure that brings the count to the threshold locks the account; a success resets the
  count; an attempt that was never verified (no slot, cancelled) is taken back (Q-AUTH-171); an attempt whose security key
  was refused (R-AUTH-048) is never reserved, so it counts nothing (Q-AUTH-617);
- every attempt reads the row, and no replica caches it, so a lock or an unlock is in force on
  every replica at once;
- during the lock, the local login answers 429 with `Retry-After`, even for the correct
  password;
- locks expire on their own, so nobody can lock out the recovery account permanently;
- an administrator (`POST /api/v1/users/{breakGlassName}/unlock`, 204) or
  `quader admin break-glass unlock` clears a lock early;
- the user record shows `lockedUntil`, and `GET /api/v1/users?status=locked` lists the account
  (ADMAPI-050);
- each lock writes `auth.breakglass.locked`, and each unlock `auth.breakglass.unlocked`, both with the outcome `warning`
  (R-AUTH-041).

The per-node counting weakness of the catalog's suspension mechanism does not apply.

**Failed-credential throttle (cluster-wide):**

- More than `failures_per_address` rejected credentials from one client address within the
  limiter's one-minute window, counted on all replicas together, put that address into throttled
  mode until the windowed count falls below the limit.
- **What counts:** a well-formed credential that a lookup rejected. That is a token that is unknown, revoked or expired, a download grant
  whose token is one of these or not the one it was signed for, a file link no row holds or whose creator is gone, and a session cookie as below.
- **What does not:** a credential refused without a lookup, by its form, checksum, MAC, signature, own expiry, or because the endpoint or
  the route does not take its kind ([Q-AUTH-36550](#q-auth-36550--a-credential-refused-without-a-lookup-is-no-failed-credential)). It is answered as before and
  counted in `quader_auth_attempts_total` with its reason. A disabled owner and a lookup PostgreSQL did not answer do not count either.
- A rejected token counts once per replica and minute, also when it is sent in parallel: the replica remembers the rejection
  (R-AUTH-023) and answers the repeats with 401 from there, in throttled mode too
  ([Q-AUTH-36551](#q-auth-36551--a-rejected-token-is-remembered-for-a-minute-read-once-and-counted-once)). A repeat is read and
  counted again when a change of the area `auth` was applied during the token's lookup, whose rejection is then not remembered, or when
  4,096 other rejected tokens pushed it out of the memory. Different rejected tokens count one each.
- A credential is a token or a session cookie. A well-formed cookie counts when it names no session at all; one whose session ended or
  expired does not, since a browser keeps presenting it until the person signs in again, and a malformed one costs no lookup
  ([Q-AUTH-20122](#q-auth-20122--a-session-cookie-that-names-no-session-counts-as-a-rejected-credential)). This holds for the
  authentication stage and for the pages below `/ui/`, which read the cookie themselves: there a throttled address is answered as a
  reader without a session, never with 429.
- The throttle is consulted only for a credential that the replica cannot answer from its caches or its memory of rejections
  (R-AUTH-023 step 2). A hit costs no Valkey round trip.
- In throttled mode, a request whose credential is neither in this replica's cache nor marked as
  recently validated gets 429 with `Retry-After` and is not validated. A successful validation
  from PostgreSQL marks the credential in Valkey for `recent_token_window`, under a key derived
  from its secret hash ([architecture.md](architecture.md) R-ARCH-030). Tokens and sessions validated recently
  on any replica therefore keep working on every replica, so colleagues behind the same NAT are not
  cut off, whichever replica their requests reach. A new session is marked when it is created, so a sign-in from a throttled address
  works.
- A marker only lets a credential be validated. Validation itself still reads PostgreSQL or the
  replica's own cache (R-AUTH-023), so a marker never authenticates anyone.
- While Valkey is unavailable, only the replica's own cache exempts a credential, and the
  limiter's per-replica share applies (above).
- Addresses in `exempt_cidrs` are never throttled. The list is asked with the full address, before an IPv6 address is folded to its
  `/64`, and a rejection of an exempt address counts nothing.
- The scan listener of `packages` ([architecture.md](architecture.md) R-ARCH-037) neither consults nor counts this throttle. Its one
  credential is a scan token ([formats/oci.md](formats/oci.md) R-OCI-037), which is refused or accepted by its MAC with no query, so a
  refused one costs an HMAC and nothing the throttle protects; and its one caller, the scanner, must not lock itself out after a clock
  step or a key-ring change has made its tokens fail for a while. A refused scan token still counts in `quader_auth_attempts_total`.

**Unauthenticated endpoints that start flows, create rows or run the password hash.** These are limited to
`starts_per_address` per minute and address (an IPv6 address per `/64`), cluster-wide:

- `/auth/oidc/*/start`;
- npm `-/v1/login`;
- `/api/v1/auth/device/authorize`;
- `POST /api/v1/tokens/revoke` and npm's logout, in their own limiter `auth.token_revocations`; the logout answers 200 beyond it and
  revokes nothing;
- `POST /auth/local/login`, whose Argon2id verification runs for every attempt (R-AUTH-014);
- `/auth/oidc/*/callback`, whose token request runs for every flow cookie that opens, in its own limiter
  `auth.flow_callbacks`. A callback over it answers 429 with `Retry-After` and leaves the flow cookie in place.

A browser sign-in's start writes no row (Q-AUTH-611), so there is no cap of pending flows: no number of addresses fills anything that
the sign-in of others needs. npm's login start and the device authorization each write a `cli_login` row; they are bounded per address
by `auth.flow_starts` and expire after `auth.cli_login.ttl`, and there is no cap across addresses either, because a cap would let anyone
block every command-line login (H-2721).

**Client address.** It is determined per [architecture.md](architecture.md), with a trusted
proxy list. Without that list, forwarded headers are ignored, so a spoofed `X-Forwarded-For`
cannot dodge the limits.

Data model:

```sql
CREATE TABLE auth_lockout (
  account_key         text        PRIMARY KEY,   -- 'break-glass'
  failures            integer     NOT NULL DEFAULT 0,
  window_started_at   timestamptz NOT NULL,
  locked_until        timestamptz
);
```

Configuration:

```yaml
auth:
  break_glass:
    lockout:
      threshold: 5          # default (proposed)
      window: 15m           # default (proposed)
      duration: 15m         # default (proposed)
  rate_limit:
    failures_per_address: 300  # default (proposed); per minute and address, cluster-wide; per-replica share while Valkey is unavailable
    starts_per_address: 30     # default (proposed); per minute and address, cluster-wide; per-replica share while Valkey is unavailable
    device_code_failures: 5    # default (proposed); per user within auth.cli_login.ttl, cluster-wide; per-replica share while Valkey is unavailable (R-AUTH-036)
    recent_token_window: 10m   # default (proposed); throttle exemption of a credential validated on any replica
    exempt_cidrs: []           # default (proposed)
```

Acceptance criteria:

- Five wrong local administrator passwords, spread across two replicas, lock the account on both. The
  correct password then gets 429 until `quader admin break-glass unlock` runs. Five wrong passwords
  sent at the same moment to three replicas lock it as well, and `valkey-cli FLUSHALL` does not
  unlock it.
- 400 requests with random well-formed tokens from one address within a minute, sent one after
  another, round robin over three `web` replicas, are validated at most 300 times; the rest get
  429. A PAT that was used
  successfully from that address on one replica within the previous 10 minutes still works during
  the burst on all three.
- With Valkey stopped, the same burst is validated at most 300 times across the three replicas,
  and `quader_ratelimit_fallback{limiter="auth.credential_failures"}` is 1 on each of them.
- 40 `GET /auth/oidc/corp/start` from one address within a minute, sent one after another, round
  robin over three replicas, get 429 from the 31st on.
- Unit (`internal/auth`, `internal/auth/token`): a credential refused without a lookup leaves the count as it is
  (`TestR_AUTH_038_ACredentialRefusedWithoutALookupCountsNothing`, `TestR_AUTH_038_ARegistryTokenRefusedByItsMACCountsNothing`).
- Unit (`internal/auth/token`): a rejected token sent again and again, or in parallel, costs one read and one count in a window
  (`TestR_AUTH_038_ARejectedTokenIsReadAndCountedOnceAWindow`,
  `TestR_AUTH_038_ParallelSendsOfARejectedTokenAreOneReadAndOneCount`); different ones count one each and trip the limit
  (`TestR_AUTH_038_DifferentRejectedTokensCountOneEach`); an accepted token, a disabled owner and a storage failure are not remembered
  (`TestR_AUTH_038_OnlyARejectedTokenIsRemembered`); an entry of the memory without a rejection accepts nothing
  (`TestR_AUTH_038_AnEntryWithoutARejectionAcceptsNothing`); a change that names the token ends its rejection
  (`TestR_AUTH_023_AChangeThatNamesARejectedTokenEndsItsRejection`).

## Provisioning

### R-AUTH-039 · SCIM 2.0 provisioning
Priority: **P1** · Covers: AUTHN-028, AUTHN-029, AUTHN-030, ADMAPI-035

Quader implements the SCIM 2.0 service-provider subset that IdPs need for user and group
lifecycle ([RFC 7643](https://www.rfc-editor.org/rfc/rfc7643),
[RFC 7644](https://www.rfc-editor.org/rfc/rfc7644)). The base path is `/api/v1/scim/v2`; with `auth.scim.enabled: false` (the
default) every SCIM route answers `404`. The routes are the family `scim` of an endpoint's surface, so an endpoint can serve the identity
provider and nothing else ([endpoints.md](endpoints.md) R-EP-005, [Q-EP-18010](endpoints.md#q-ep-18010--scim-is-a-route-family-of-its-own));
`meta.location` and `Location` name the endpoint the request came through (`TestR_EP_003_TheSCIMAddressesNameTheEndpointOfTheRequest`).

**Supported:**

| Resource | Operations | Notes |
|---|---|---|
| `/ServiceProviderConfig`, `/ResourceTypes`, `/Schemas` | GET | PATCH and filters (at most 1,000 results) supported; bulk, sort, ETag and change-password advertised as unsupported |
| `/Users` | GET (filter `userName eq`, `externalId eq`, `id eq`; `startIndex`, `count` up to 1,000), POST | `id` is the principal UUID; creation order, so a rename does not move a page |
| `/Users/{id}` | GET, PUT, PATCH, DELETE | PATCH applies to the record and is written as PUT writes it; renames are allowed when the new name is free, because policies reference IDs |
| `/Groups` | GET (filter `displayName eq`, `externalId eq`, `id eq`; `excludedAttributes=members`), POST | `displayName` must satisfy the group-name rule, otherwise 400 |
| `/Groups/{id}` | GET, PUT, PATCH (members add, remove, replace, `members[value eq "<id>"]`; `displayName`, `externalId`), DELETE | Memberships get source `scim` |

Media type `application/scim+json` (`application/json` is accepted alike). Errors use the SCIM error schema (`status`, `scimType`,
`detail`), the refusals of the chain below the base path (`401`, `429`) included; the request ID is in its header as on every answer. PATCH
accepts, beside the RFC's form, the quirks Microsoft's and Okta's published guides describe: the operation's name in any case, `"False"` as
a string, an operation without a path whose value is an object of attributes, `emails[type eq "work"].value`. An attribute Quader does not
keep is ignored. A name or `externalId` another resource holds is `409 uniqueness`; a value Quader refuses is `400 invalidValue`; a filter
outside `<attribute> eq "<value>"` is `400 invalidFilter`. A `startIndex` past the last resource, however large, answers `200` with the
total and no resources; one above 2,147,483,647 is read, and named in the answer, as that number. The routes are listed in the OpenAPI
document with free-form SCIM bodies, so that the route table and the authorization step know them; the protocol is SCIM's.

**Mapping:**

| SCIM attribute | Quader attribute |
|---|---|
| `userName` | Username, after the R-AUTH-007 normalization with the login provider's `username_prefix`; a `userName` filter value is mapped alike |
| `externalId` | `scim_external_id`, at most 1,024 bytes; a longer one is `400 invalidValue` |
| Primary `emails` value (else the one of type `work`, else the first) | Email |
| `displayName`, or `name.formatted`, or `name.givenName` and `name.familyName` | Display name |
| `active` | Status |

SCIM never writes the `external` flag (R-AUTH-044); an administrator keeps it.

**Who SCIM sees and writes** (the owner's decision of 2026-12-06, [Q-AUTHZ-380](authorization.md#q-authz-380--the-identity-provider-reaches-every-user-but-the-local-administrator-through-scim)):

- every user except the local administrator and the users of origin `system`; those two are a `404` on every SCIM route. There
  is no rule that keeps a last administrator ([Q-AUTHZ-360](authorization.md#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)): SCIM disables, deletes and renames role holders as
  any other user;
- a user of origin `jit` or `admin` is adopted at the IdP's first write of it: origin `scim`, `externalId` stored, `user.updated`
  with the fields `origin` and `externalId` ([Q-AUTH-662](#q-auth-662--scim-adopts-an-existing-user-at-its-first-write-never-a-group));
- only the groups of origin `scim`. A `displayName` another group holds answers POST `409 uniqueness`, and the filter does not
  return that group: a group of another origin carries an administrator's bindings and memberships and is never handed to the IdP;
- the IdP fills its groups fully, also a group an administrator bound to a role: the binding is the administrator's consent, as
  a mapped group of OIDC group sync is (R-AUTH-008). A leaked connector token can therefore make an account a role holder
  ([H-2730](../security/scim-provisioning.md#h-2730--a-leaked-scim-token-can-make-an-account-a-role-holder)).

**Lifecycle effects (AUTHN-030):**

- create: a user of origin `scim` with a pending link (R-AUTH-007) for `auth.scim.login_provider`; auto-join applies (R-AUTH-019);
  `active: false` creates it disabled;
- `active: false` disables the user with reason `scim` as in R-AUTH-016, with `revokeTokens: true`: its sessions end and its tokens
  are refused on every replica within the revocation bound; a user already disabled stays as it is;
- `active: true` enables a user that SCIM or the dormancy disabled; an administrator's disable stays (`409`, the reason in
  `detail`), and an administrator lifts it;
- DELETE deletes the user as in R-AUTH-016;
- a changed `userName` renames the user when the name is free (`409 uniqueness` otherwise); a user a declared role binding names keeps
  its name (`409`), as at a login with `sync_username` (Q-AUTHZ-235);
- SCIM-provisioned users are exempt from dormancy, because the IdP now owns their lifecycle.

**What an administrator may still do with a SCIM user** ([Q-AUTH-663](#q-auth-663--an-administrator-disables-and-deletes-a-scim-user-and-enables-only-what-an-administrator-disabled)):
disable and delete it (taking access away is never blocked), and enable it after an administrator's disable, which SCIM never lifts.
Its name, e-mail address, display name, identity links and an enable after a disable of SCIM or the dormancy answer
`409 managed_by_scim`. A SCIM group refuses name, description and member changes with `409 managed_by_scim` (R-AUTH-018).

**Linking to OIDC logins.** SCIM users are created with a pending link for `auth.scim.login_provider`. The first login completes
the link through one of two settings:

- `link_by: external_id_claim`: the configured claim (for example Entra ID's `oid`) must equal the SCIM `externalId`; the
  username claims no pending link of a SCIM user then;
- `link_by: username` (the default): the mapped username must equal `userName`
  ([Q-AUTH-664](#q-auth-664--the-link-rule-defaults-to-the-username)); startup refuses it when the login provider is a public
  issuer, where anyone chooses a name ([Q-AUTH-668](#q-auth-668--scim-links-by-name-only-behind-a-private-login-provider)).

**The connector** ([Q-AUTH-660](#q-auth-660--the-scim-connector-is-a-marked-service-account-without-any-role)). The IdP
authenticates with a token of the SCIM connector, the service account `scim` that `quader migrate` creates and marks
(`service_account.scim_connector`) while `auth.scim.enabled`. It holds no role, joins no group and stands in no permission policy (`409
managed_by_config`; the schema refuses all three, `AI012`); the SCIM routes accept a token of this account alone, as a bearer token: a session cookie and every other credential
answer `401`, another principal's token `403`. Its authority over users and groups is this requirement's rules, enforced in the
SCIM handler with a caller of source `scim`, never a grant. Every token of the account carries the empty scope, so on every other route
it reads public content alone; a request for one that names a scope is `422 invalid_scope`
([Q-AUTH-1360](#q-auth-1360--a-token-of-the-scim-connector-carries-the-empty-scope-and-no-policy-names-the-connector)).

**The connector's token** ([Q-AUTH-661](#q-auth-661--the-connectors-token-is-declared-in-the-values-or-issued-on-the-settings-page)),
a service-account token (`qdr_sat_`) of the technical token `scim`:

- declared: `auth.scim.token_file` (rendered by the chart from `scim.token.existingSecret`) holds the value; `quader migrate` stores
  its hash without an expiry, `created_via configuration`, as the connector's one live token (an issued one is revoked with reason
  `rotated`); a new value replaces it, a removed declaration revokes it, and a value that was revoked or expired is refused, so the
  run stops. Revoking or rotating it through the API, and issuing another, answer `409 managed_by_config`;
- not declared: `POST /api/v1/settings/auth/scim/token` (`settings:write`, recent sign-in) issues one with the lifetime of the
  service-account maximum; a second issue revokes the first with reason `rotated`;
- `quader admin scim token generate` prints a value in the issued format without a configuration or a database.

Configuration:

```yaml
auth:
  scim:
    enabled: false               # default
    login_provider: corp         # example: an ID of auth.oidc.providers, required while enabled (start-up error otherwise)
    link_by: username            # default; username | external_id_claim
    external_id_claim: oid       # example: required with link_by external_id_claim
    token_file: ""               # rendered by the chart from scim.token.existingSecret
    secret_name: ""              # rendered by the chart
```

**Settings status.** `GET /api/v1/settings/auth` carries `status.scim`: `enabled`, `endpoint`, `loginProvider`, `linkBy`, the live
token as `{declared, secretName, hint, createdAt, expiresAt}` or `null`, `lastRequestAt` (the token's last use, R-AUTH-031; no write
of its own), and the counts of the users and groups of origin `scim`.

**Audit and metric.** The existing `user.*` and `group.*` events with `details.source: scim` and the connector as actor (R-AUTH-041);
`quader_scim_requests_total{resource,operation,status}` (`resource` User, Group or discovery).

Acceptance criteria:

- An Entra ID or Okta SCIM test run (a recorded conversation replayed in CI) creates `bob`, adds him to `team-web` and sets
  `active: false`. Afterwards `bob`'s PAT gets 401 on every replica within the revocation bound, and the audit trail shows
  `user.disabled` with source `scim`.
- `GET /api/v1/scim/v2/Users?filter=userName%20eq%20%22bob%22` returns a ListResponse with `totalResults: 1`.
- The local administrator is a `404` on every SCIM route; an administrator bound to `admin` is disabled through SCIM.

## Connected accounts at CI providers

### R-AUTH-047 · Connected accounts at CI providers
Priority: **P1** · Covers: quader-only

A user connects an account at a CI provider to pick pipelines there ([ci-federation.md](ci-federation.md) R-CI-038). The account is
not an authorization input: what the user picks becomes a mapping's condition, and the mapping's authority is the user's right in
Quader. The owner's rule (2026-12-04): "Sollte der nutzer persönlich Credentials bereitstellen um eine CI zu durchsuchen, müssen die
Credentials kryptografisch an seinen Account gebunden werden, so dass niemand anders darauf zugriff bekommen/erschleichen kann. Es
muss für den Nutzer einfach sein, in seinen User-Settings eingepflegte Accounts zu finden und die Löschung dieser durchzuführen." The
mechanism is decided in [ci-federation.md](ci-federation.md#q-ci-71--a-pipeline-signs-in-with-its-jobs-oidc-id-token-only) Q-CI-71
and [Q-AUTH-613](#q-auth-613--a-provider-access-is-sealed-with-a-key-that-needs-the-session-cookie).

```mermaid
sequenceDiagram
    participant B as Browser (session cookie s)
    participant Q as api replica
    participant P as Provider
    B->>Q: GET /auth/connect/{p}/start (the session's cookie and its key)
    Q-->>B: 302 to authorize, flow cookie sealed with the ring (state, PKCE verifier, session, user)
    B->>P: authorize (client ID, state, S256 challenge)
    P-->>B: 302 /auth/connect/{p}/callback?code
    B->>Q: callback (flow cookie, session cookie)
    Q->>P: token (client secret file, code, verifier)
    P-->>Q: access token (+ refresh token, never decoded)
    Q->>P: GET /user (who it is)
    Note over Q: K = HKDF(s, salt = ring part per key ID, info = purpose, session, principal, provider, account)<br/>row = seal(token, K, AAD = table, column, session, account + binding)
    Q-->>B: 302 /ui/user-settings/connected-accounts?connect=connected
```

- **The account link** (`user_ci_account`) persists and holds no secret: principal, provider connection (R-CI-037), the provider's
  immutable account ID, login, how it was connected (`app` or `token`), connected and last used.
- **The access** (`user_ci_account_token`, backup class `transient`) is held only for the session that obtained it: the provider's
  access token, sealed with a key derived from the session cookie and the key ring, in a row keyed by session and account that ends
  with the session. A refresh token is never written. A pasted token (Forgejo, or a provider without an app registration) is
  checked by one call to the provider's user endpoint and sealed the same way. Only the UI session opens it: a personal access token,
  a service-account token, a CI token or a job carries no cookie, and the routes answer them 403 `session_required` first.
- **End:** every end of the session (logout, idle, absolute, a re-authentication of R-AUTH-011, an eviction, a revocation, a
  disabled user) deletes the session's access in the statement that ends it; session-cleanup deletes an access whose time ran out,
  also of a session that expired without a request (R-AUTH-043). Logout first opens the session's access and, after the end, revokes
  it at the provider where the provider has an API (GitHub `DELETE /applications/{client_id}/token`, GitLab `POST /oauth/revoke`),
  on its own goroutine within 15 s: a failed revocation never fails the logout. The user disconnects an account in the user settings
  ("Connected accounts", [api-and-ui.md](api-and-ui.md) R-UI-280), which also revokes the access of that session at the provider; an
  administrator on the user's page (`identities:write`), which revokes nothing at the provider (no cookie of the user).
- Neither the token nor the pasted value appears in an API answer, an audit event, a log line or an error text; the scrubber knows
  the providers' token prefixes (R-OPS-013). Audit events (category `identity`): `ci_account.connected`, `ci_account.disconnected`
  (`by` user, admin or configuration), `ci_account.used` and `ci_account.provider_revocation` (`outcome` revoked, failed or
  unsupported).
- Browser routes: `GET /auth/connect/{provider}/start?key=…&return_to=/ui/…` and `GET /auth/connect/{provider}/callback`
  ([endpoints.md](endpoints.md)); both answer with a redirect, back into the UI with `connect=connected|denied|expired|failed`. A connect
  starts only from a page of Quader: the start applies the origin rule of R-AUTH-012 (check 2) and otherwise returns with
  `connect=failed` and no flow cookie ([Q-AUTH-702](#q-auth-702--a-connect-starts-only-from-a-page-of-quaders-own-origin)). The start's
  address carries a key made of the session and the connection. It is in the answers that offer a connect and nowhere else; a start
  without it returns with `connect=failed` ([Q-AUTH-58710](#q-auth-58710--a-connect-starts-only-at-the-address-its-session-was-given)). A start of the
  break-glass session is refused
  ([Q-AUTH-614](#q-auth-614--connecting-needs-no-recent-sign-in-the-break-glass-session-connects-nothing-and-a-re-authentication-drops-the-access)).
- API: `GET /api/v1/users/me/ci-providers` (the connections and whether the section is offered), `GET|POST /api/v1/users/me/ci-accounts`,
  `DELETE /api/v1/users/me/ci-accounts/{id}`, `GET /api/v1/users/{username}/ci-accounts` (`identities:read`), `DELETE
  /api/v1/users/{username}/ci-accounts/{id}` (`identities:write`).
- The gap that remains is H-2571 of
  [security/connected-accounts.md](../security/connected-accounts.md#h-2571--code-running-inside-an-api-replica-sees-the-provider-access-of-the-sessions-it-serves).

Built (package P4 of the CI plan): [account](../../internal/ci/account/) (`Service`: `Start`, `Callback`, `Paste`, `Open`, `Used`,
`Disconnect`, `PrepareLogout`, `ApplyDeclared`; the four kinds in `kinds.go`), the seal in
[session_seal.go](../../internal/secrets/session_seal.go) (`RegisterSessionBound`, `SessionSealer`), the routes in
[connect.go](../../internal/api/login/connect.go), the API in [ci_accounts_api.go](../../internal/api/v1/ci_accounts_api.go), migration
00201 (the trigger `ui_session_end_ci_access`). Tests: `TestR_AUTH_047_SessionSealedAccess` (unit, the seal),
`TestR_AUTH_047_AConnectStartsOnlyFromQuadersOwnPages` (unit, the start's origin rule),
`TestR_AUTH_047_TheAccessIsSealedToTheSession`, `TestR_AUTH_047_TheAccessEndsWithTheSession`,
`TestR_AUTH_047_DisconnectPasteAndRemoval` (integration area `login`, against the provider double `test/cistub`).

**Acceptance criteria**

- After connecting, a second session of the same user cannot open the first session's access and is sent through the connect flow.
- Logout deletes the access and calls the provider's revocation; a failed revocation does not fail the logout.
- The start's address opened from a mail or from another site connects nothing and lands on Connected accounts with `connect=failed`.
- A personal access token at `/api/v1/users/me/ci-accounts` answers 403 `session_required`.

## Settings and audit

### R-AUTH-040 · Runtime authentication settings
Priority: **MVP** · Covers: ADMAPI-047, IAM-038, AUTHN-036

Values that administrators change at runtime live in one row in PostgreSQL. Everything else is
YAML (INV-15).

**Read:** `GET /api/v1/settings/auth` (administrator or `settings:read`) returns three groups:

- the effective runtime values, at the top level of the answer and in the shape `PATCH` takes, so
  that a body obtained by `GET` can be sent back (Q-AUTH-45);
- the YAML ceilings they are bound by;
- read-only status: providers with discovery state, local administrator enabled, its username, locked and the lockout rule of
  `auth.break_glass.lockout` (R-AUTH-038, [Q-AUTH-687](#q-auth-687--the-status-names-the-local-administrator-and-its-lockout-rule)),
  and the state of its password on the replica that answers (`passwordStatus`: `ok`, `unusable`,
  `superseded` or `not_applicable`; Q-AUTH-179, Q-AUTH-610), session timeouts, the client switches, the default and maximum lifetime of a
  Bastion token (`bastionTokens`, `auth.tokens.bst`, [Q-AUTH-691](#q-auth-691--the-settings-status-carries-the-bastion-tokens-lifetime)),
  the command-line login poll binding mode (R-AUTH-034, with a
  warning when it is `off`, and another when it is not `off` while `server.trusted_proxies` is
  empty), and the SCIM state.

**Change:** `PATCH /api/v1/settings/auth` (administrator, session with recent authentication or
token with `admin: true`; `If-Match` with the `ETag` of the `GET`, Q-AUTH-50) accepts:

```json
{
  "tokens": {
    "pat": {"defaultTTLSeconds": 7776000, "maxTTLSeconds": 31536000},
    "sat": {"defaultTTLSeconds": 7776000, "maxTTLSeconds": 31536000},
    "expiryNoticeSeconds": 604800
  }
}
```

**Validation:**

- Each value must be at least a minute and at most its YAML ceiling, and each default at most its maximum. Otherwise
  422 `invalid_ttl`, 422 `exceeds_ceiling` or 422 `default_above_maximum`, each with an `out_of_range` entry at the member that
  names its bounds in seconds (`min`, `max`), so that the screen says them at the field (R-API-009). This holds for every number of
  seconds ([Q-AUTH-813](#q-auth-813--a-number-of-seconds-is-bounded-before-it-becomes-a-duration)).
- Every change writes `settings.auth.changed` with the before and after values, and records
  itself in the change area `auth` in the same transaction, so every replica applies it within
  the revocation bound of R-AUTH-023. Its journal entry carries the two runtime maxima
  (`tokens.pat.maxTTLSeconds`, `tokens.sat.maxTTLSeconds`) before and after (R-AUTH-041).

The declarative configuration-as-code file (P1,
[operations-and-observability.md](operations-and-observability.md)) may set these values. It
uses the same validation.

Data model:

```sql
CREATE TABLE auth_settings (
  singleton            boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
  pat_default_ttl      interval,   -- NULL = YAML value
  pat_max_ttl          interval,
  sat_default_ttl      interval,
  sat_max_ttl          interval,
  expiry_notice        interval,
  updated_at           timestamptz NOT NULL DEFAULT now(),
  updated_by           uuid        REFERENCES principal (id) ON DELETE SET NULL
);
```

Acceptance criteria:

- `PATCH` with `maxTTLSeconds` above the YAML ceiling gets 422 `exceeds_ceiling` with `out_of_range` at the member.
- `PATCH` with `{"anonymousAccess": true}` answers 400: the member does not exist (R-API-003).
- `PATCH` with `{"newUsersExternal": true}` answers 400: the member does not exist; who is external is R-AUTH-044.

### R-AUTH-041 · Authentication audit events
Priority: **MVP** · Covers: OPS-022, OPS-023

This page defines the events that authentication emits.
[operations-and-observability.md](operations-and-observability.md) owns their storage, query
API, retention and log emission (INV-16).

**Event fields.** Every event carries:

- `actor`: kind, name and ID; `admin-cli` for commands; `anonymous`;
- `action`: the event type below;
- `outcome`: `success`, `failure`, `denied` (an authorization refusal) or `warning` (it happened, and an administrator should
  look: [Q-AUTH-402](#q-auth-402--a-warning-is-an-outcome-of-its-own)), plus a `reason` code;
- `source`: client address, user agent and the request's trace ID;
- `subject`: the affected principal or token;
- `details`: JSON.

**Warnings.** An event has no severity. `warning` is the one way the model says that something happened and that an
administrator should look at it, and the outcome filter of the audit log lists all of it. The events recorded with it:
`user.groups.claim_missing` and `user.groups.result_skipped` (R-AUTH-008); a sign-in with the local administrator, its lock
and its unlock (R-AUTH-014, R-AUTH-038); `cli_login.poll_refused`, reason `address_binding` (R-AUTH-034) or `code_verifier` (R-AUTH-036); and
`system.backup.completed` of a run that ended `completed_with_warnings`
([backup-and-restore.md](backup-and-restore.md) R-BAK-014).

Secrets never appear in events: no token values, hashes, session secrets, passwords, ID tokens
or authorization codes.

**Event types:**

| Event | Emitted by | Persisted |
|---|---|---|
| `auth.login.succeeded`, `auth.login.failed` | R-AUTH-006, R-AUTH-007; reasons from those pages; a failed one with what the provider's endpoint answered (`idp_endpoint`, `idp_status`, `idp_error_code`, `idp_failure`) | yes |
| `auth.breakglass.login`, `auth.breakglass.locked`, `auth.breakglass.unlocked` | R-AUTH-014, R-AUTH-038, R-AUTH-015 (`unlocked`, Q-AUTH-37); never outcome `success`: `warning` for a sign-in, a lock and an unlock, `failure` for a refused sign-in ([Q-AUTH-423](#q-auth-423--the-local-administrator-events-are-warnings-the-audit-model-has-no-severity)); `auth.breakglass.login` carries `usernameMatched` and never the presented username; with security keys declared, `securityKey` (the key of a sign-in, R-AUTH-048), `signatureCounter: not_grown` when the key's counter did not grow (Q-AUTH-20124) and for a refusal `factor` (`password` or `security_key`) with `check` | yes |
| `auth.logout`, `auth.session.ended` (admin, evicted, principal disabled, provider removed) | R-AUTH-009, R-AUTH-010, R-AUTH-013 | yes; idle and absolute expiry are not recorded |
| `ci_account.connected`, `ci_account.disconnected`, `ci_account.used`, `ci_account.provider_revocation` | R-AUTH-047: provider, account, login, `how`, `by` (user, admin, configuration), the call and count of a use, the `outcome` of a revocation; never a token | yes; `.used` and `.provider_revocation` asynchronous |
| `auth.csrf_failed` | R-AUTH-012; its actor is the session's user | yes, at most one per session and minute on each replica; a log-volume bound, not a count |
| `auth.credential.rejected` | R-AUTH-001 for malformed or unknown credentials | log stream and metric only, because of volume |
| `auth.registry_token.denied` | the OCI token service (P1, [formats/oci.md](formats/oci.md) R-OCI-034) for a token request the stage refused with 401: `reason` (`invalid_token`, `credentials_required`, `principal_disabled`), `credential` (`basic`, `bearer`, `form`, `ollama_key`, `none`, `unreadable`); the endpoint in the event's column | yes, asynchronous, deduplicated per client address, endpoint, reason and credential within `audit.token_rejection_dedup_window` (Q-OCI-53); no event per issued registry token |
| `token.rejected` | R-AUTH-023 for a revoked or expired token whose row exists | yes, at most one per token and hour in the whole cluster (R-AUTH-023 step 4); signals a leak or a stale client |
| `token.created`, `token.rotated`, `token.revoked`, `token.expiring` | R-AUTH-027 to R-AUTH-032 | yes |
| `user.created`, `user.updated`, `user.renamed`, `user.rename_conflict`, `user.disabled`, `user.enabled`, `user.deleted`, `user.dormancy_warning` | R-AUTH-007, R-AUTH-016, R-AUTH-021, R-AUTH-039 | yes; `details.source` is `jit`, `admin`, `scim`, `dormancy` or `admin-cli` |
| `user.avatar.set`, `user.avatar.removed` | R-API-055 (Q-AUTH-197); `details.source` is `self` or `admin`, with the `sha256` of the image and, for a set, its `size` and the `change` (`picture`, `cut`); never image bytes | yes |
| `user.groups.synced` | R-AUTH-008, with added and removed lists | yes, only when something changed |
| `user.groups.claim_missing` | R-AUTH-008, with provider, reason (`absent`, `wrong_type`, `overage`), the previous reason when the reason changed, and `onMissingClaim`; outcome `warning` | yes, once per change of the identity's state to missing or to another reason (Q-AUTH-400), not at every login; the metric counts every login |
| `user.groups.claim_returned` | R-AUTH-008, with provider, the reason the claim was missing for, `missingSince` and `onMissingClaim`; outcome `success` | yes, once when a login of an identity whose claim was missing delivers it again (Q-AUTH-401) |
| `user.groups.result_skipped` | R-AUTH-008, with provider, `skipped` (at most 20 results of the group rules that are no group name, each cut to 128 characters) and `count`; outcome `warning`, reason `invalid_group_name` | yes, once per change of the identity's set of skipped results to another set that is not empty ([Q-AUTH-422](#q-auth-422--a-skipped-result-of-a-group-rule-is-an-event-of-its-own-recorded-when-the-identitys-set-of-them-changes)), not at every login |
| `group.created`, `group.updated`, `group.deleted`, `group.members.changed` | R-AUTH-018, R-AUTH-039; `group.members.changed` lists the added and the removed members, each with its ID, its name and the source; it and `group.deleted` carry `membersExternal: true` for a group that marks its members external, `user.groups.synced` `externalAdded: true` when the user joined one (R-AUTH-044) | yes |
| `serviceaccount.created`, `serviceaccount.updated`, `serviceaccount.disabled`, `serviceaccount.deleted` | R-AUTH-020, R-AUTH-046; `details.level` (`instance`, `project`, `repository`), `details.repository` for a repository's account, `details.actions` on a change of its rights, `details.moved` with the old and new name when its repository moved | yes |
| `technicaltoken.created`, `technicaltoken.updated`, `technicaltoken.deleted` | R-AUTH-045: the account, the token's ID and name; `token.created` and `token.revoked` of its secrets carry `technicalToken` | yes |
| `bastion.created`, `bastion.updated`, `bastion.disabled`, `bastion.enabled`, `bastion.deleted` | R-BAS-004 ([bastion.md](bastion.md)); the token events of a Bastion token (`token.created`, `token.revoked`) carry `resource_type` `bastion` | yes; `bastion.disabled` and `bastion.deleted` carry a journal entry (Q-BAS-145, R-BAS-133), `bastion.updated` one when it removed networks (R-BAS-017) |
| `bastion.handover.enabled`, `bastion.handover.disabled` | R-BAS-071 ([bastion.md](bastion.md)): the switch of a registration's handover per blob | yes; `bastion.handover.disabled` carries a journal entry |
| `cli_login.approved`, `cli_login.denied` | R-AUTH-034, R-AUTH-036: `kind` (`npm`, `device`, `terraform`), `client` or `registry`, the requesting address; an approval also `ttlSeconds`, `selfRotatable` and `scope`; the approver as actor | yes |
| `cli_login.poll_refused` | R-AUTH-034 address binding, with the refused and the requesting address; R-AUTH-036 a Terraform login's code exchanged with a wrong verifier or redirect (reason `code_verifier`), with the refused address; outcome `warning` | yes, once per change of the refused address within a login, decided under the row's lock (R-AUTH-034); once per Terraform login, which the refusal ends |
| `settings.auth.changed` | R-AUTH-040 | yes |
| `user.external_changed` | R-AUTH-044: the user's ID and name, `external` before and after | yes |
| `group.external_changed` | R-AUTH-044: the group's ID and name, `membersExternal` before and after; the members are not each logged | yes |

**Revocation journal (MVP).** A database restore to time *t* undoes every access removal made
after *t* (H-37 in [ha-and-helm.md](ha-and-helm.md)). The events below are therefore flagged
`journal: revocation` in the event registry
([operations-and-observability.md](operations-and-observability.md) R-OPS-014). The audit writer
copies each one into the revocation journal of [ha-and-helm.md](ha-and-helm.md) R-HA-054, which
is MVP. `quader admin post-restore` re-applies it after a platform restore (Q-HA-9), and
`quader backup restore` re-applies it after a restore of a Quader backup
([backup-and-restore.md](backup-and-restore.md) R-BAK-024), with the backup's snapshot time as
*t*. An entry carries IDs and states, never a token value, hash or other secret.

| Event | The journal entry carries | Replay (R-HA-054) |
|---|---|---|
| `token.revoked` | Token ID and revocation reason; written for every token a revocation ends, including each token a disable with `revokeTokens` or a deletion of a user, service account or Bastion registration revokes (Q-AUTH-198) | Revoke the token with the cascade of R-AUTH-029; reason `leaked` also repeats the forward cascade over rotation successors |
| `token.rotated` | The predecessor's token ID, its new `expires_at` and `overlapSeconds` (R-AUTH-030) | Set the predecessor's `expires_at` to the earlier of its current and its journaled value; revoke it when the overlap was 0 |
| `user.disabled`, `user.deleted` | Principal ID and username; for `user.disabled` also `disabled_reason` and, for the reasons `admin` and `scim`, the account's origin and its login identities (provider, issuer, subject) | Disable the user, with the journaled reason for `user.disabled` and reason `admin` for `user.deleted`; an account the restored database does not hold is created disabled with the reason `admin` for `user.disabled` (rule below) |
| `user.updated` | Principal ID and username; `pendingLinksRemoved`, the providers whose pending link the update removed, on every update (an empty list when it removed none) | Remove the pending link of each provider from the user of the ID; a linked identity is never removed ([Q-AUTH-205](#q-auth-205--userupdated-carries-the-pending-identity-links-it-removed-and-the-replay-removes-them)) |
| `serviceaccount.disabled`, `serviceaccount.deleted` | Principal ID and name | Disable the service account |
| `serviceaccount.updated` | Principal ID and name on every update; for a repository's account `actions` before and after (R-AUTHZ-039) | Update rule with the comparator below: set the actions of the account of the journaled ID to the after-set, never add one; a narrowing on top of a broadening the restored database lacks disables the account. An entry without `actions` is already in effect |
| `group.deleted` | Principal ID and name | Delete the group |
| `group.updated` | Principal ID and name; `autoJoin` before and after, on every update; `renamedFrom`, the name before, when the update renamed the group | Update rule with the comparator below: clear the flag, never set it. A rename is not replayed as a rename: the group keeps its restored name and is detached from group synchronization ([Q-AUTH-206](#q-auth-206--a-group-renamed-after-the-restore-point-is-detached-from-group-synchronization-not-renamed)) |
| `bastion.disabled`, `bastion.deleted` | The registration's principal ID, name and the way of the disable ([bastion.md](bastion.md) R-BAS-004, Q-BAS-145, R-BAS-133) | Disable the registration in that way, never more lightly; hard for a deletion |
| `bastion.handover.disabled` | The registration's principal ID and name ([bastion.md](bastion.md) R-BAS-071) | Switch the registration's handover per blob off |
| `bastion.updated` | The registration's principal ID and name, and the networks removed, only when the change removed some ([bastion.md](bastion.md) R-BAS-017) | Remove those networks from the registration's list |
| `group.members.changed` | The group, and the removed memberships, each with its member and source (`manual`, `auto`, `scim`); `externalAdded`, the users who joined, by source, when the group marks its members external | Remove each removed membership with its source; set the `external` flag of each user who joined (rule below) |
| `user.groups.synced` | The user, and the removed memberships, each with its group and source `oidc:<providerId>`; `externalAdded`, the joined groups that mark their members external | Remove each removed membership with its source; set the user's `external` flag for a joined one (rule below) |
| `settings.auth.changed` | On every change: `tokens.pat.maxTTLSeconds` and `tokens.sat.maxTTLSeconds` before and after (`null` is the YAML value); the defaults and the expiry notice are not part of the entry | Update rule with the comparators below, value by value ([Q-AUTH-207](#q-auth-207--the-token-lifetime-maxima-are-journaled-and-the-replay-lowers-each-to-the-smaller-value)) |
| `user.external_changed` | Principal ID and username; `external` before and after (R-AUTH-044); when the flag was set, the account's origin and its login identities | Update rule with the comparator below: set the flag, never clear it; an account the restored database does not hold is created external and disabled (rule below) |
| `group.external_changed` | Principal ID and name of the group; `membersExternal` before and after (R-AUTH-044); when it was turned on `members`, the group's users by source, the 20,000 who joined last | The same comparator on the switch: turn it on, never off; set the `external` flag of the users whose membership the restored database lacks (rule below) |

- **Replay never deletes a user or service account.** A replayed deletion disables the principal,
  which already makes its tokens fail with `principal_disabled` (R-AUTH-016, R-AUTH-020), and
  keeps a mistaken or forged entry reversible. With reason `admin`, no OIDC login re-enables the
  user (R-AUTH-021 re-enables only `dormant`); an administrator deletes the user again.
- **An account younger than the restore point** ([Q-AUTH-72710](#q-auth-72710--a-disabled-or-external-account-younger-than-the-backup-is-created-disabled-by-the-replay)). An administrator's or SCIM's disable, and the external flag, hold for a
  person whose account the restored database lacks: the replay creates the account with the journaled ID, name and login identities, always
  disabled with the reason `admin`, without a membership and without the groups with auto-join. It grants nothing, also where
  just-in-time creation is off. A role that `authz.role_bindings` declares for the name is bound to the account by the next
  `quader migrate`, as to every account of that name, and acts once the account is enabled. An administrator enables it; SCIM's
  `active: true` answers `409 conflict` until then, also for a user that SCIM had disabled. A disable for dormancy and a deletion create
  nothing. An account that was disabled and then deleted comes back disabled, and the line of the deletion says to delete it again. Where
  another account holds the name, or the configuration gives it to the local administrator (R-AUTH-007), nothing is created; a login
  identity another account holds is not linked. The line says each, and names no subject. An entry with a name, an origin, a provider ID
  or a length Quader never writes is malformed.
- **Membership removals are the journaled part.** Every path that removes a membership writes one
  of the two membership events, including `PATCH /api/v1/users/{username}/groups` (as
  `group.members.changed`) and SCIM group changes. An added membership is never replayed.
- **Who a group made external** (R-AUTH-044, [Q-AUTH-27980](#q-auth-27980--a-restore-marks-who-a-group-had-made-external-and-brings-no-membership-back)). The replay sets the own flag of each user an
  entry names, unless the restored database holds exactly that membership (group, member, source) in a group that marks its members:
  that user is external through the group. The group itself may be unknown. When the replay of a rename deletes the `oidc:*` memberships
  of a marked group (Q-AUTH-206), it sets the flag of those members too. The local administrator is never marked, and service accounts
  have no such status. The line names whom the replay marked, at most 20.
- **Comparator for the external flag and a group's switch** (R-AUTH-044). `narrows(current, after)` is true when `after` is
  `true` (external narrows internal) or equals the current value of the user or group of the journaled ID, and false when `after`
  is `false` while the current value is `true`. Replay can therefore set either but never clear it; an entry that cleared it is
  skipped under case 2 of R-HA-054.
- **Comparator for the actions of a repository's account** (R-AUTHZ-039). `narrows(current, after)` is true when every action of
  `after` is in `current`.
- **Comparator for the auto-join flag** (R-AUTH-019). The same order: `narrows(current, after)` is
  true when `after.autoJoin` is `false` or equals the current flag. Replay clears the flag of the
  group of the journaled ID and never sets it; the group's name and description are not replayed.
- **A rename detaches.** A `group.updated` entry with `renamedFrom` sets `syncDetached` on the group of the journaled ID and
  removes its memberships of source `oidc:*`, unless the restored group already carries the journaled name (the restore point
  lies after the rename) or is detached (`already in effect`). Its name is never changed: a group sync matches by name, so a
  replayed name would hand the group's grants to whoever the identity provider puts into the group of that name (Q-AUTH-206). An
  entry whose `renamedFrom` or `name` is not a group name (R-AUTH-018) is malformed.
- **Comparator for the token lifetime maxima** (R-AUTH-026, R-AUTH-040). For each maximum, `narrows(current, after)` is true
  when `after` is not `null` and at most `current`, where `null` stands for the YAML value and is the longest. Replay sets each
  maximum to the smaller of its current and its journaled after-value and leaves a value that would grow; with a total order
  the suspension of R-HA-054 cannot occur. A runtime default above the new maximum is lowered to it, so the default never exceeds the
  maximum (R-AUTH-040). The parts of the entry (each maximum) are read independently: a part that is
  missing, or holds a maximum below 60 seconds (the least the API accepts) or above 100 years (`max=876000h`, the bound of
  `auth.tokens.pat.max_ttl` and `auth.tokens.sat.max_ttl` and of the settings API, so the producer never writes what the
  reader rejects), narrows nothing and takes no other part with it; an entry with no readable part is malformed.
- **Pending identity links.** Replay of `user.updated` deletes the pending links (`subject IS NULL`) of the providers in
  `pendingLinksRemoved` from the user of the journaled ID. A provider whose link the restored user holds linked, or does not
  hold, is `already in effect`; an unknown ID is `subject unknown`; the local administrator is never named (Q-AUTH-205). Every provider in the entry matches the provider-ID syntax of the
  configuration (`^[a-z0-9][a-z0-9-]{0,31}$`), at most 1000 of them; any other string makes the entry malformed before a statement
  runs, so a forged entry cannot make a statement fail and stop the replay. The same holds for the name of a `group.deleted` entry,
  which must be a group name.
- **Every revoked token has its entry.** A disable with `revokeTokens` and a deletion of a user,
  service account or Bastion registration record one `token.revoked` per token they revoke, in the
  transaction of the change, so enabling a restored principal again brings none of its tokens back.
  The events and their journal rows are written in batches, at a fixed number of statements for any
  number of tokens (Q-AUTH-198).
- **Not journaled.** The local administrator's `enabled` state, the YAML ceilings of R-AUTH-026 and the
  endpoints' `auth.anonymous` live in the configuration file, not in PostgreSQL, so a restore does not
  change them. The runtime default lifetimes and the expiry notice bound nothing a caller can ask for (a request may name any
  lifetime up to the maximum), and a profile change of `email` or `displayName` matches no identity (R-AUTH-007).

**Metrics.** Proposed names, which the operations page may rename:

- `quader_auth_attempts_total{method,outcome,reason}`
- `quader_auth_sessions_active`
- `quader_tokens_active{type}`
- `quader_tokens_expiring{type}`
- `quader_auth_cache_invalidations_total`
- `quader_auth_cache_bypassed_total{reason}` (`changes_stale`, R-AUTH-023)
- `quader_auth_ratelimited_total{limit}` (`credential_failures`, `flow_starts`, `flow_callbacks`,
  `device_code_failures`, `break_glass_lockout`, `break_glass_verifications`, `pending_flows`)
- `quader_auth_throttle_exempt_total{via}` (`cache`, `marker`; R-AUTH-038)
- `quader_auth_session_touch_failures_total` (R-AUTH-010)
- `quader_auth_lastused_flush_failures_total`
- `quader_auth_group_claim_missing_total{name,reason}` (`name` is the provider ID, Q-AUTH-39): every login with a missing
  group claim under `clear` or `keep`, also those that record no event because the identity's state did not change
  (R-AUTH-008, Q-AUTH-400)
- `quader_auth_cli_poll_refused_total`
- `quader_auth_cli_logins_total{kind,outcome}` (`kind` `npm` or `device`; `outcome` `started`, `approved`, `denied`, `issued`)

Acceptance criteria:

- The full acceptance suite of this page leaves no audit event containing `qdr_`, `eyJ` (a
  JWT) or the local administrator's password.
- A failed OIDC login with a wrong nonce produces exactly one `auth.login.failed` with
  `reason=nonce_mismatch` and the client address.

## Operation across replicas

### R-AUTH-042 · Authentication across replicas and roles
Priority: **MVP** · Covers: AUTHN-011, HA-001, HA-009

The Kubernetes Service hands every request to a random `api` replica, and a node drain can remove
any replica at any time (INV-12). Authentication therefore keeps nothing on a replica that a later
request needs (INV-18, [architecture.md](architecture.md) R-ARCH-032). This table is the complete
list of authentication state; a new kind needs a row here before it ships:

| State | System of record | What one replica keeps | Valkey's part | Valkey unavailable or emptied |
|---|---|---|---|---|
| Browser login flow: state, nonce, PKCE verifier, browser binding (R-AUTH-005) | the browser: the sealed flow cookie (Q-AUTH-611) | nothing; the key ring opens the cookie | none | unaffected |
| Connect flow of a connected account: state, PKCE verifier, session, user (R-AUTH-047) | the browser: a sealed flow cookie as Q-AUTH-611's | nothing; the key ring opens the cookie | none | unaffected |
| Access of a session to a connected account (R-AUTH-047) | `user_ci_account_token`, sealed with the session's cookie (Q-AUTH-613) | nothing; any replica opens it with the ring and the request's cookie | none | unaffected |
| npm web login and device login: approval, poll pacing, refused polls (R-AUTH-034, R-AUTH-036) | `cli_login` | nothing | none | unaffected |
| UI sessions, CSRF hashes, idle deadline (R-AUTH-010) | `ui_session` | cache entries (R-AUTH-023); per session the newest `last_seen_at` it has read, a lower bound of the row that only saves touch statements | change messages only | revocation bound kept by the change-log poll |
| Tokens, principal status, memberships, runtime settings | PostgreSQL | cache entries (R-AUTH-023) | change messages only | same |
| Rejected tokens (R-AUTH-023, Q-AUTH-36551) | PostgreSQL | `auth_token_rejections`: hash and type for one minute, at most 4,096 | change messages only | none: each replica reads and counts a rejected token itself |
| Token lookups, and every credential's while the freshness gate bypasses the caches (R-AUTH-023) | PostgreSQL | a query shared by concurrent requests for at most `auth.revocation_bound`, each waiting under its own context (Q-AUTH-181); nothing outlives it | none | unaffected |
| Local administrator lockout (R-AUTH-038) and password ledger (R-AUTH-014) | `auth_lockout`, `break_glass_password` | nothing | none | unaffected |
| Challenge of a local sign-in with a security key (R-AUTH-048) | the browser: the sealed cookie `__Secure-qdr_local_challenge` (Q-AUTH-618) | nothing; the key ring opens the cookie | none | unaffected |
| Challenges whose assertion was accepted (R-AUTH-048) | `break_glass_challenge_used` | nothing | none | unaffected |
| The local administrator's security keys (R-AUTH-048) | the configuration: public keys | the parsed keys | none | unaffected |
| The highest signature counter of each key (R-AUTH-048) | `break_glass_key_counter` | nothing | none | unaffected |
| Failed-credential throttle, flow starts, wrong device codes (R-AUTH-038) | none: disposable counters | fallback buckets while Valkey is unavailable | the counters | per-replica shares of each limit |
| Throttle exemption of recently validated credentials (R-AUTH-038) | none | its own cache | markers | only its own cache exempts |
| Last-used times (R-AUTH-031) | `api_token` | a write-only buffer until the next flush | none | unaffected |
| OIDC discovery documents and JWKS (R-AUTH-004) | the provider | its own copy | none | unaffected |
| Local administrator verifier and OIDC client secrets (R-AUTH-004, R-AUTH-014) | Kubernetes Secrets | read from the mounted files; the loaded local administrator file content, to notice a rotation | none | unaffected |
| Argon2id verification slots (R-AUTH-014) | none | the number of verifications running | none | unaffected; it protects the replica's own memory |
| De-duplication of `auth.csrf_failed` events (R-AUTH-041) | none | the minute of the last event per session | none | unaffected; it bounds log volume only |

Rules:
- **Every step on any replica.** The browser login's state travels sealed in its cookie, which every replica opens with the
  key ring, and the provider redeems its code once (R-AUTH-006 step 1). A step of a command-line flow reads its state from
  PostgreSQL and changes it with a conditional statement, so two replicas serving two steps of one flow at the
  same moment cannot both succeed: an approval
  mints one token (R-AUTH-034, R-AUTH-036), a first login links its identity once (R-AUTH-007),
  logins of one user and the session and token limits run under the principal's row lock
  (R-AUTH-006 step 10, R-AUTH-010, R-AUTH-027), a session's deadlines are decided from its row
  (R-AUTH-010), a local administrator password gets its generation once (R-AUTH-014), and a security key's
  challenge is claimed once (R-AUTH-048).
- **Valkey never decides who a caller is** (Q-AUTH-9, Q-AUTH-12). No session, token, flow, approval
  or lookup result is read from Valkey. What Valkey holds can make Quader answer 429 or run one more
  PostgreSQL lookup; it never turns a rejection into an acceptance and never keeps a revoked
  credential alive ([architecture.md](architecture.md) R-ARCH-030, H-49). A Valkey outage never
  makes a replica unready (INV-12).
- **Roles** (INV-2). The routes of this page are served by the client listener of `api` replicas (and of the development roles
  `web` and `all`). Only those replicas load the OIDC providers
  and the local administrator's password, and the chart mounts the OIDC client-secret and the local administrator Secrets
  into `api` pods only. `worker` replicas run the scheduled tasks of R-AUTH-043. `quader admin`
  (R-AUTH-015) runs in any pod and writes through the change log.
- **Background loops on `api` replicas** ([architecture.md](architecture.md) R-ARCH-001): the
  discovery refresh and JWKS refetch (R-AUTH-004), the re-read of the client-secret and the local administrator's
  files with the rotation check of R-AUTH-014 (R-AUTH-004, R-AUTH-014) and the last-used flush
  (R-AUTH-031). Every iteration carries a deadline, and
  none holds a database connection across an outbound call or a Valkey call.
- **Drain.** Every request of this page is short; the longest, the OIDC callback, is bounded by the
  three 10 s timeouts of R-AUTH-004 and R-AUTH-006 and finishes within the default drain of
  [architecture.md](architecture.md) R-ARCH-024. No flow needs a hand-over, and no rotation or
  limit depends on the replica that started it. A replica killed without a drain loses the
  callbacks it was serving, whose users start the login again, and one interval of last-used
  times (P1).

Acceptance criteria:
- In the `scatter` profile ([architecture.md](architecture.md) R-ARCH-032: three `web` replicas,
  every request to another replica), each of these completes: 50 browser logins, a
  re-authentication (R-AUTH-011), a logout, an npm web login, a device login, a token revocation
  followed by a request with the revoked token (401 on every replica), and a local administrator lockout.
- The same suite passes with Valkey stopped for its whole duration, and every replica stays ready
  with `"degraded":["valkey"]`.
- `valkey-cli FLUSHALL` in the middle of the suite makes no login, session or token request fail
  and revives no revoked token.
- The drain test of [architecture.md](architecture.md) R-ARCH-024, with a loop of 20 browser logins
  and 20 npm web logins added, completes every login.

### R-AUTH-043 · Scheduled authentication tasks
Priority: **MVP** · Covers: quader-only

The background work of this page runs as maintenance tasks of the job queue
([architecture.md](architecture.md) R-ARCH-016) on `worker` replicas, never on `web` replicas
(INV-2). The scheduler enqueues one job per slot, and the queue gives each job one claimant, so a
slot runs once in the cluster whatever the number of `worker` replicas. Each task works in batches
of at most 1,000 rows per transaction, is idempotent, and resumes on another worker when a drain
releases its job.

| Task | Does | Default schedule (proposed) | Owning requirement |
|---|---|---|---|
| `session-cleanup` | Deletes `cli_login` rows past `expires_at`, `ui_session` rows 30 days after their end, and the access of connected accounts whose time ran out | `*/10 * * * *` | R-AUTH-010, R-AUTH-034, R-AUTH-047 |
| `token-cleanup` | Deletes `api_token` rows, and the rows of a deleted Bastion registration's tokens, `retention_after_end` after expiry or revocation, and the technical tokens left without a secret | `40 3 * * *` | R-AUTH-023, R-AUTH-045 |
| `token-expiry-notice` | Writes `token.expiring` for tokens entering the notice period | `0 6 * * *` | R-AUTH-032 |
| `user-dormancy` (P1) | Disables dormant users and emits the dormancy warnings | `30 4 * * *` | R-AUTH-021 |

The schedules are keys of `maintenance.tasks.<name>`
([operations-and-observability.md](operations-and-observability.md) R-OPS-019). Expired command-line login rows
that wait for the next cleanup are never served: every read checks `expires_at`. A task whose run overlaps another run
of itself, because a job was resumed while its first claimant still ran, changes every row with a
conditional statement and writes events only for rows it changed (R-AUTH-021, R-AUTH-032).

Configuration:

```yaml
maintenance:
  tasks:
    session-cleanup: {enabled: true, schedule: "*/10 * * * *"}      # default (proposed)
    token-cleanup: {enabled: true, schedule: "40 3 * * *"}          # default (proposed)
    token-expiry-notice: {enabled: true, schedule: "0 6 * * *"}     # default (proposed)
    user-dormancy: {enabled: true, schedule: "30 4 * * *"}          # default (proposed); P1, R-AUTH-021
```

Acceptance criteria:
- With three `worker` replicas, one day of schedules produces exactly one job per slot of each
  task, and no `web` replica's instance ID appears in `job.locked_by` for them.
- A `worker` pod deleted gracefully during `token-cleanup` releases the job; another worker finishes
  it, and every row past retention is gone afterwards.

## Deferred

Catalog features of this area with priority P2 or Later, and quader-only extensions that are
not scheduled:

- IAM-012 (P2): "remember me" persistent login. The absolute session timeout plus IdP single
  sign-on cover the need.
- IAM-017 (P2): groups imported from a directory realm. OIDC group sync and SCIM replace it.
- IAM-035 (P2): encrypted client passwords. Not applicable, because there are no client
  passwords, only tokens.
- IAM-039 (P2): TOTP second factor. For Quader it is relevant only to the local administrator, whose second factor is a security
  key or passkey instead (R-AUTH-048, Q-AUTH-615); TOTP is not built.
- IAM-041 (P2): password expiration. Local administrator rotation is a Secret rotation (R-AUTH-014).
- IAM-050 (P2): SSH authentication.
- AUTHN-004 (P2): fallback from a directory to the internal password. No internal passwords.
- AUTHN-010 (P2): preset provider types (Google, GitHub, Cloud Foundry UAA). The generic OIDC
  type covers OIDC-capable IdPs.
- AUTHN-012 (P2): binding an internal account to an OAuth identity.
- AUTHN-013 (P2): automatic pairing of accounts by email. Deliberately not done; see R-AUTH-007.
- AUTHN-015 to AUTHN-021 (P2): SAML 2.0 service-provider login, configurations, encryption,
  group attributes, auto-redirect, single logout and directory group lookup.
- AUTHN-022 to AUTHN-027 (P2): LDAP and Active Directory login and group synchronization.
- AUTHN-031 (P2): trusted reverse-proxy header login.
- AUTHN-032, AUTHN-033 (P2): Crowd and Jira connector.
- AUTHN-034 (P2): mutual TLS client authentication.
- AUTHN-035 (P2): one-time-password second factor.
- AUTHN-041 (P2): SSH public keys on the profile.
- AUTHN-042 (P2): password self-service and reset. No passwords.
- AUTHN-043 (P2): legacy per-user API key. Tokens in every header position replace it.
- TOK-003 (P2): self-contained signed token format. Quader tokens are opaque (INV-8).
- TOK-011, TOK-013 (P2): project-role and project-membership scopes. A token reaches what its owner's
  project roles grant through the repository part of its scope (`web/*`, R-AUTH-024); a scope element that names
  a project or a role is not offered ([Q-AUTHZ-215](authorization.md#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members)).
- TOK-016 (P2): audience restriction. It is meaningful only with several trusting instances.
- TOK-020, TOK-021, TOK-022 (P2): revocability and persistence thresholds and the
  force-revocable flag. Not applicable, because every Quader token is stored and revocable.
- TOK-023 (P2): email notification before token expiry. It needs the mail server; events and the
  UI banner are MVP (R-AUTH-032).
- TOK-035 (P2): a companion command-line client with token handling. R-AUTH-036 serves any such
  client.
- TOK-036 to TOK-038 (P2): token-signing key pairs, custom certificates, key rotation. Not
  applicable to opaque tokens.
- TOK-039, TOK-040 (Later): cross-instance token trust and trust links.
- TOK-042 (Later): pairing tokens.
- TOK-044, TOK-046, TOK-047 (Later): legacy API keys and older or secondary token operations.
- ADMAPI-010, ADMAPI-011, ADMAPI-051, ADMAPI-052, ADMAPI-054 (P2): password change, expiry,
  encrypted-password and complexity operations. No passwords.
- ADMAPI-032 to ADMAPI-034, ADMAPI-036 (P2), ADMAPI-037 (Later): SAML, directory,
  reverse-proxy and Crowd configuration operations.
- ADMAPI-049 (Later): legacy API-key operations.
- ADMAPI-056 (P2): trust-root certificates of the token issuer.
- PKG-NPM-012 (P2): npm one-time-password challenge on writes. The second factor belongs to the
  IdP.
- PKG-NPM-014 (P2): `npm token` and `npm profile` endpoints. The Quader token API covers the
  need; these routes answer 404 per [formats/npm.md](formats/npm.md).
- quader-only (P2): OIDC back-channel and front-channel logout
  ([Back-Channel Logout 1.0](https://openid.net/specs/openid-connect-backchannel-1_0.html)). The
  `idp_sid` column is prepared.
- quader-only (P2): `private_key_jwt` client authentication at the IdP token endpoint.
- quader-only (P2): an optional `acr`/`amr` requirement per provider (H-18).
- quader-only (P2): an Ollama key of a service account (R-AUTH-049 gives keys to users only).

Not planned (Out of scope in the catalog): IAM-011, IAM-043, IAM-044, AUTHN-014, TOK-043,
TOK-045, TOK-048.

Handed to other pages, not deferred:

- [authorization.md](authorization.md): IAM-006, IAM-007, IAM-008 (administration and
  scan-related roles); IAM-019 to IAM-033 (permission policies); IAM-034 (anonymous grants by
  delegated managers); IAM-051 to IAM-068 (projects, roles and environments, P2 and Later).
- [ci-federation.md](ci-federation.md): IAM-040 (hiding global identity mappings from the Owners of
  projects, P2).
- No page in the ownership table claims IAM-046 to IAM-049 (signing key pairs, external secret
  managers, JAR signing keystore, trusted public keys; P2 and Later). They are package and
  secret infrastructure, not identity.
- No page in the ownership table claims IAM-045 (encryption of stored configuration secrets). It
  concerns upstream credentials, so [repositories-and-proxy.md](repositories-and-proxy.md) or
  [architecture.md](architecture.md) has to take it. This page stores no such secret: the OIDC
  client secret stays in a mounted file.

## Security notes

- **The IdP is trusted for identity and, through group sync, possibly for administrator
  rights.** A rule that maps an IdP group to a group bound to the administrator role
  (R-AUTH-008) makes the IdP's group administrators Quader administrators. Keep such rules
  exact (`match`, not `match_regex`), and review them like the role bindings themselves.
- **No linking by email or username.** Returning identities are found only by (`iss`, `sub`).
  First-login conflicts fail instead of merging (R-AUTH-007). This closes account takeover
  through a second IdP, a recycled email address or a user-editable `preferred_username`.
  Where an IdP lets users edit `preferred_username`, take the username from an immutable claim
  instead.
- **Plain SHA-256 is enough for token hashing.** The 256-bit random part makes the hash
  preimage-resistant without salt or stretching. The checksum only serves scanners
  (R-AUTH-022, R-AUTH-023).
- **The Basic username is not an identity claim.** Audit and `whoami` always show the token's
  owner, never the presented username (R-AUTH-001, R-AUTH-033).
- **Tokens in URLs.** Only npm logout puts a token into a path. Logs redact the token pattern
  everywhere, and query-string tokens are refused (R-AUTH-001, R-AUTH-035).
- **Revocation latency is a bounded promise**: ≤ `auth.revocation_bound` (2 s) on every replica,
  with or without Valkey. A replica that cannot prove the bound answers from PostgreSQL or with
  503, never from a stale cache (R-AUTH-023, Q-AUTH-10). Incident runbooks can rely on it.
- **Valkey is outside the authentication trust path.** No session, token, login flow, approval or
  lookup result is read from Valkey (Q-AUTH-9, Q-AUTH-12, R-AUTH-042). Someone who can write under
  Quader's Valkey prefix can make Quader refuse callers with 429, lift the cluster-wide throttle, or
  cause extra PostgreSQL lookups; they cannot authenticate anyone or keep a revoked credential
  alive ([architecture.md](architecture.md) H-49). The local administrator lockout lives in PostgreSQL, so
  a Valkey flush does not reset it (R-AUTH-038).
- **Anonymous access fails toward 401.** Probing unknown repository keys reveals nothing, and
  anonymous callers can never write through the management API, whatever a policy says
  (R-AUTH-037).
- **The local administrator** is administrator by construction; it signs in with the password and, once one is declared, a
  security key (R-AUTH-048). It is disabled by configuration in normal operation, restricted (no tokens), loud in the audit
  trail and in an alert, and locked out cluster-wide on guessing (R-AUTH-014, R-AUTH-038). Its Secret is mounted
  into `api` pods only (R-AUTH-042). A password rotation ends its sessions through PostgreSQL, so a
  drain of the replica that noticed it does not undo the end, and a replica of a rollout that starts with
  the new password ends them as well (R-AUTH-014, Q-AUTH-14, Q-AUTH-610). Residual risk: H-17.
- **Credential-minting needs a recent IdP round trip** (R-AUTH-011), and token-authenticated
  minting is bounded by the derivation rule (R-AUTH-027). Rotation counts as minting: it follows
  the same rules, and nobody but the owner can rotate a PAT (R-AUTH-030). A hijacked session or a
  narrow leaked token therefore cannot be turned into a broad, long-lived credential.

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-AUTH-1 · Where login provider configuration lives

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Configuration file only | The whole provider entry (connection, secret reference, claim mapping, gates, group rules) lives in the YAML file; the API shows it read-only | Login works before any administrator exists; the client secret never enters the database; every change is validated at startup before it serves anyone and goes through the same review as the rest of the deployment (Helm values, GitOps) | Every change needs a rollout of the replicas; no UI editing; during the rollout, a login started on a new replica can fail on an old one and must be retried |
| (b) PostgreSQL and API | Providers are created and edited through the API and UI, like the CI identity mappings | UI-editable; no rollout | The client secret must be sealed in the database (R-ARCH-021 key ring); an edit reaches every replica at once, so one wrong edit can lock out every OIDC administrator, and recovery then depends on local administrator |
| (c) File defines, API overrides | The file holds the entry, the database may override fields | Bootstrap from the file, convenience in the UI | Two sources of truth: the file no longer tells the operator what is in effect |
| (d) Split by concern | Connection and secret in the file; claim mapping, gates and group rules in the database | Group rules, the part that changes when teams change, become UI-editable without a rollout | The most security-sensitive part (which IdP group becomes administrator) moves to the less reviewed place; one provider is defined in two places |

**Choice:** (a) — login providers, including their claim mapping, gates and group rules, are configured only in the YAML file.

**Rationale:** Login is bootstrap-critical. It has to work before any administrator exists, and
it must not be breakable through the API it protects. (a) is the only option in which a provider
edit passes review and startup validation before it serves anyone. An entry that fails
validation keeps the new replica from becoming ready, the rolling update stalls with
`maxUnavailable: 0`, and the previous replicas keep serving logins (R-HA-020). A valid but wrong
entry, such as a mistyped client ID, is undone with `helm rollback`, which needs no working
login. In (b) and (d), a wrong edit reaches every replica within seconds, and undoing it needs the
API it just broke, so recovery depends on the local administrator. Group rules decide
who becomes administrator (security notes), so they belong in the reviewed, versioned file,
which rules out (d). The usual argument for (d) is that new teams need new rules, and
`match_regex` rules with `$1` expansion (R-AUTH-008) already cover new teams without an edit.
(b) would also need one more sealed secret. (c) leaves the operator unable to tell from the file
what is in effect. The cost of (a) is a rollout per change, which a Helm upgrade performs without
downtime (R-HA-020); a login that straddles the rollout is retried once.
[operations-and-observability.md](operations-and-observability.md) Q-OPS-6 decided the same for
configuration documents. The development agent would revisit this if operators report frequent
group-rule changes that `match_regex` cannot express. Then only the group rules would move to the
database (option d), behind recent authentication.

**Applied in the spec:** R-AUTH-004 states that the whole provider entry is file-only, that no
API or configuration-as-code document creates or changes a provider, and that a change takes
effect with a rollout. R-AUTH-007 now names the provider keys in their YAML spelling
(`public_issuer`, `login_requires_groups`, `match_regex`) in its prose and acceptance criteria.

### Q-AUTH-2 · Session cookie name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep `qdr_session`, `qdr_csrf`, `qdr_oidc_binding` | The INV-8 names; Quader sets `Secure`, `Path=/` and no `Domain` by convention | No change to INV-8 | A sibling subdomain or a plain-HTTP response can still plant or shadow a cookie of the same name (cookie tossing) |
| (b) `__Host-` for session and CSRF only | `__Host-qdr_session` and `__Host-qdr_csrf`; the binding cookie keeps `Path=/auth/oidc/` without a prefix | The browser enforces the flags of the two long-lived cookies | The login-CSRF defense of R-AUTH-005 still rests on a cookie a sibling subdomain can plant |
| (c) `__Host-` for all three | As (b), plus `__Host-qdr_oidc_binding`, whose path widens to `/` because the prefix requires it | The browser enforces host-only, `Secure` and `Path=/` for every Quader cookie, including the one that stops login CSRF | The binding cookie is sent on every request during its 10 minutes; INV-8 changes |

**Choice:** (c) — all three cookies carry the `__Host-` prefix: `__Host-qdr_session`,
`__Host-qdr_csrf` and `__Host-qdr_oidc_binding` (`Path=/`).

**Rationale:** The prefix turns a convention into a browser-enforced guarantee
([draft-ietf-httpbis-rfc6265bis](https://datatracker.ietf.org/doc/draft-ietf-httpbis-rfc6265bis/),
cookie name prefixes). Without it, a host under the same parent domain can set
`Domain=<parent>` cookies with a longer path that shadow Quader's. (b) protects the session but
leaves the login-CSRF defense open. The attacker starts a login in their own browser, logs in at
the IdP, and stops before the callback. They plant their `qdr_oidc_binding` value in the victim's
browser from a sibling host and send the victim the callback URL, and the victim ends up logged in
as the attacker ([RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.7). Only (c) closes that.
Widening the binding cookie's path costs a few bytes per request for 10 minutes: the cookie is
`HttpOnly` and useless without its flow row. Renaming now, before any code exists, costs three strings; renaming
later would log out every user. The owner's `qdr_` naming stays inside each name. The cookies
already carried `Secure`, so the prefix adds no new requirement on test setups. This changes
INV-8. The development agent would revisit it only if Quader had to share a session across
subdomains, which the one-origin design (R-ARCH-007) rules out.

**Applied in the spec:** Overview table and diagram, R-AUTH-001 (selection and log redaction,
which now includes the binding cookie), R-AUTH-005 (binding cookie name and `Path=/`),
R-AUTH-006 step 3, R-AUTH-010 (cookie line, the prefix rule, a cookie-tossing acceptance test),
R-AUTH-012 (CSRF cookie and Angular configuration), R-AUTH-013 (clearing needs `Secure` and
`Path=/`, or the browser keeps the cookie), and R-AUTH-033 (browser row). INV-8 must be amended,
and the start-up cookie-prefix check of the optional content origin (R-ARCH-029) is now always
satisfied; see the cross-page consequences.

### Q-AUTH-3 · Refresh tokens or rotation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Rotation only | Holders renew a token through R-AUTH-030 (rotate, optionally self-rotate) or by logging in again; no refresh grant | No fourth secret type and no prefix outside INV-8; serves package managers, which present static tokens anyway | A device-login tool keeps a long-lived PAT instead of a short access token plus a refresh token |
| (b) Refresh tokens for device-login clients | The device token endpoint also returns a refresh token; tools use the OAuth refresh grant | Short-lived access tokens for tools that can refresh | A new token type and prefix, refresh-token reuse detection ([RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.14.2), and only P1 device-login tools could use it |

**Choice:** (a) — Quader has no refresh tokens; rotation (R-AUTH-030) and repeated login are the
renewal paths.

**Rationale:** None of the MVP clients can run a refresh grant. npm, pnpm, Yarn, dotnet and
nuget.exe present a static token from a configuration file. A refresh token would serve only
the P1 device-login tools of R-AUTH-036. Those tools rerun the device flow, or self-rotate when
they asked for it and the approver allowed it. A refresh token is optional in the token response
([RFC 6749](https://www.rfc-editor.org/rfc/rfc6749) §5.1), so omitting it stays standard. (b)
would add a fourth secret type with its own reuse detection for no current client. The door
stays open: a new type gets a new prefix (ADR-019). Rotation is safe as the only renewal path
only if it cannot mint more than creation could, so R-AUTH-030 now applies the creation rules to
it (Q-AUTH-7). The development agent would revisit this if a first-party command-line client
(TOK-035, P2) needs short access tokens with unattended renewal.

**Applied in the spec:** R-AUTH-030 states that no refresh tokens exist and no endpoint returns
a `refresh_token`. R-AUTH-036 states that the device token response never contains one, names
the issued token's lifetime, adds the optional `self_rotatable=true` request that the approver
may decline (stored in `cli_login.token_self_rotatable`), and gains an acceptance criterion for
both.

### Q-AUTH-4 · Missing group claim

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `clear` | Remove the provider's synced memberships, continue the login, write a warning event | Fails closed: a broken mapper removes rights, never keeps them; the user can still log in with direct grants and manage tokens | A user whose administrator group comes from the claim loses it until the mapper is fixed |
| (b) `keep` | Leave the memberships unchanged | Nobody loses rights through an IdP hiccup | Stale rights survive removals at the IdP for as long as the claim stays missing; fails open |
| (c) `deny` | Fail the login with `groups_claim_missing` | Loudest signal | A mapper misconfiguration locks everyone out of the UI, including the people who must fix it; IdPs that omit the claim for users without groups lock those users out for good |
| (d) `clear` for an absent claim, `deny` for an overage marker | An absent claim usually means "no groups"; an overage means "has groups, too many to list" | Users with many groups get an explicit error instead of an empty UI | Locks out exactly the users with many groups, often administrators and leads; two behaviors for one setting |

**Choice:** (a) — `on_missing_claim` defaults to `clear`, with the warning event
`user.groups.claim_missing` naming the reason; `keep` and `deny` remain per-provider settings.

**Rationale:** Group sync decides rights, and the safe direction for an unknown group set is
fewer rights. (b) fails open. (c) and (d) turn a mapper error into a lock-out of the very
people who have to fix it. IdPs also commonly omit an empty group claim instead of sending `[]`,
which (c) would treat as an error (not verified per IdP in this repo). (a) keeps everyone able to
log in with their direct grants and makes the cause visible in two places. Administrators see the
event with `absent`, `wrong_type` or `overage`, and the metric counts it. The affected user sees
the reason on the profile (`groupClaimMissing`), which matters most when that user is the
administrator who just lost the administrator group and can no longer read the audit log. That
gives the explicit signal (d) wants without its lock-out. An administrator who loses rights this
way recovers through local administrator (R-AUTH-014), which exists for exactly that. The development
agent would revisit the default if overage turns out to be the normal case for a supported IdP.
Then resolving that IdP's group overage would be specified, not a change of the default.

**Applied in the spec:** R-AUTH-008 makes `clear` the default and adds the warning event, the
metric, the `groupClaimMissing` field on the user's own record, and acceptance criteria (absent
claim, overage marker, field cleared by the next complete login). R-AUTH-017 shows the notice on
the profile. R-AUTH-041 adds `user.groups.claim_missing` and the metric.

### Q-AUTH-5 · Dormancy default

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) On, 90 days | Users without an interactive login for 90 days are disabled with reason `dormant`; their next OIDC login re-enables them | Bounds the offboarding gap without SCIM (H-16) to 90 days; self-healing for active people | A user who only uses npm with a long-lived PAT must sign in to the UI once per quarter |
| (b) Off | No job; offboarding without SCIM relies on administrators disabling users | No surprise 401 for npm-only users | A departed person's PAT lives up to the PAT maximum of 365 days unless someone remembers to disable them |
| (c) No job; cap the PAT maximum at 90 days instead | Tokens die on their own, and renewing them needs a session | No disable state | Every `.npmrc`, CI variable and NuGet source must be updated every 90 days, which is more churn than one sign-in; shorter caps also hit users who follow the process |

**Choice:** (a) — dormancy is on by default with 90 days (P1, with R-AUTH-021).

**Rationale:** Quader's identity truth is the IdP, and without SCIM a person deactivated there
keeps working tokens. Failing to offboard is the costlier error. 90 days matches the default
PAT lifetime (R-AUTH-026), and creating a token needs a session, so users who follow the
default cadence sign in anyway. Only holders of long-lived PATs who never open the UI hit the
rule, and one sign-in fixes it. The 401 says so where the client shows it: npm prints the
`error` text of R-NPM-005, while NuGet clients show only the status, so their users learn it in
the UI. SCIM users, service accounts and CI tokens are exempt, so automation is never disabled by
it. (b) leaves the gap of H-16 open for a year per token. (c) moves the cost from one sign-in to
rewriting every client configuration. Dormancy is P1 like SCIM, so in the MVP the gap is closed
only by an administrator disabling the user; H-16 says so. The development agent would revisit
this when SCIM (P1) is in wide use. Dormancy then stays on as a backstop for users that SCIM does
not manage.

**Applied in the spec:** R-AUTH-021 states the default, its alignment with the PAT default, and
the hint in the 401 text, per endpoint family (problem `detail` on `/api/v1`, `error` and
`message` on npm endpoints). The configuration comment no longer calls the matter open. H-16
states that dormancy is P1.

### Q-AUTH-6 · Unauthenticated revoke-by-value

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Open to anyone | `POST /api/v1/tokens/revoke` takes a token value without authentication, rate-limited, and answers 202 whether or not the token existed | Anyone who finds a leaked token, including a secret-scanning service, kills it at once | An unauthenticated endpoint to rate-limit; with the rotation cascade, a stale predecessor value can revoke a live successor |
| (b) Administrators only | Only administrators revoke by value | Matches the catalog | A leaked token lives until an administrator acts; finders outside the organization cannot help |
| (c) Any authenticated principal | Any user, service account or CI token may revoke by value | No anonymous endpoint | External finders and scanning services have no account; no security gain, because revoking needs the value anyway |
| (d) Open, with a time-limited forward cascade | As (a), but the cascade to rotation successors runs only if the presented token was rotated less than a configurable time ago (for example 24 h) | A stale value found years later cannot end a live chain | A thief who rotated the stolen token long before the leak is found keeps the chain alive, which is the case the cascade exists for; one more setting |

**Choice:** (a) — revocation by value is open to unauthenticated callers, rate-limited, without
an existence oracle, and its forward cascade has no time limit.

**Rationale:** The endpoint adds exactly one capability beyond possession of a live token.
Because a by-value revocation follows the rotation chain forward (R-AUTH-029), the holder of a
stale, already rotated value can revoke its live successor. That is deliberate: Quader cannot
tell a holder's rotation from a thief's, and a leaked predecessor must end the chain. The
cascade must therefore also run for already revoked or expired predecessors, which R-AUTH-029
states. (d) limits that side effect, but it fails in the case the cascade exists for: a leak
found late, after the thief has rotated. The legitimate holder of a chain ended this way loses
nothing they could keep safely, and creates a new token. R-AUTH-030 now says that rotation is
renewal and never the response to a leak. Apart from that, the endpoint reveals nothing (202 for
every well-formed value) and needs the secret. Flooding is bounded by the checksum filter and
the per-address limit (R-AUTH-038). (b) leaves leaked tokens alive for hours or days, and (c)
excludes exactly the finders who are not users. The development agent would revisit this if the
endpoint is abused for denial of service against rotated tokens. Then (d) would be the fallback,
and the endpoint would stay open.

**Applied in the spec:** R-AUTH-029 restates the reason for the open endpoint, makes the forward
cascade explicit for already revoked or expired predecessors, and adds an acceptance criterion
for it. R-AUTH-030 states that a leaked token is revoked and replaced, not rotated.

### Q-AUTH-7 · Administrators issuing tokens for users

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No | A PAT is always created by its owner; automation uses service accounts (R-AUTH-020) | Audit attribution stays honest: every action under a PAT was enabled by that person; no impersonation path | A migration that wants per-user tokens needs each user to create one |
| (b) Yes, audited | Administrators create PATs owned by other users | Convenient for migrations and onboarding | It is impersonation: the token acts with the user's group rights and shows the user as actor, while the user never saw the secret |
| (c) Prepared by administrators, claimed by the user | An administrator defines description, scope and lifetime; the secret is minted only when the user claims it in their own session with recent authentication | Administrators can hand out a vetted scope during onboarding; only the user ever sees the secret | Saves the user only the choice of scope and lifetime, which the token dialog already offers; a second table and workflow for little gain |

**Choice:** (a) — no path gives anyone but the owner a secret for a PAT: administrators can neither
create PATs for other users (R-AUTH-027 answers 403 `forbidden`) nor rotate them (R-AUTH-030).

**Rationale:** A PAT acts with its owner's rights at use time, so an administrator-minted PAT
lets the administrator act as that person in every audit record. That breaks the attribution
INV-16 relies on. Rotation returns a fresh secret too, so letting administrators or holders of
`tokens:revoke` rotate another user's PAT, as the earlier rule "anyone who may revoke may rotate"
did, was the same impersonation through a side door. A narrow `tokens:revoke` token could even
have been turned into an administrator's full-power token that way. R-AUTH-030 now applies the
creation rules to rotation. The migration case does not need (b): tokens from another system
cannot be imported anyway, because they do not match the `qdr_` format. Automation gets service
accounts with their own grants, and from P1 named owners. Users get their own tokens through the
UI or npm login. (c) is safe but duplicates the token dialog. The development agent would revisit
this, and build (c), if onboarding with administrator-chosen scopes becomes a real need.

**Applied in the spec:** R-AUTH-027 names the `owner` field case in its refusal table and adds an
acceptance criterion for an administrator's attempt. R-AUTH-030 replaces "anyone who may revoke
the token" with per-type callers: a PAT only by its owner, a SAT by administrators, owners (P1) or
a SAT of the account, token-authenticated rotation under the derivation rule. It adds 403
`forbidden` for administrators and `tokens:revoke` holders on another user's PAT, and two
acceptance criteria.

### Q-AUTH-8 · Address binding of the npm web-login poll

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Exact address, on | A poll must come from exactly `requested_addr` | Strongest binding | Every multi-egress network, including address changes within one provider block, loses web login |
| (b) No binding | The first poll after approval receives the token, from anywhere | Web login works on every network | H-20 fully live: any real-time reader of a proxy or ingress log anywhere can collect the PAT |
| (c) Exact address plus operator-listed egress ranges | As (a), but addresses in one listed CIDR count as one | Fixes known pools without weakening the default | Every affected operator must find and list their pools before web login works |
| (d) Network binding plus operator-listed ranges | A poll matches when it comes from the same IPv4 `/24` or IPv6 `/56` as the start, or from the same listed range; `exact` and `off` stay selectable; refused polls are shown on the approval page and audited | Fixes the common multi-egress case out of the box; keeps outside log readers out; refusals become visible to the user and to operators | A log reader inside the same `/24` or `/56` is not stopped; address-family changes and non-contiguous pools still need a range or fall back |
| (e) Web login off by default | `npm_web_login: false` by default; `npm login` falls back to the legacy prompt, where the user enters a PAT created in the UI (R-AUTH-035) | No poll secret in any URL, so H-20 is not live at all; no binding code in the default path | Every npm user copies a token from the UI into a terminal prompt; the browser hand-off of PKG-NPM-008 is gone by default; a UI token defaults to 90 days instead of the 30 days of `cli_login.token_ttl`; the binding question returns as soon as an operator switches web login on |

**Choice:** (d) — `poll_binding.mode: network` by default (`ipv4_prefix: 24`,
`ipv6_prefix: 56`, `equivalent_ranges: []`), with refused polls shown on the approval page,
audited and counted, and a settings warning when the client address cannot be trusted.

**Rationale:** The page previously specified (a) as `bind_poll_address: true`. Behind NAT or
egress proxies with several egress addresses, the poll was refused, and npm treated that 404 as
"web login unsupported". It fell back to the legacy prompt, which only works with a PAT copied
from the UI. The attacker of H-20 reads proxy or ingress logs. If that reader shares the user's
egress, no binding mode stops them, exact match included; H-20 already says so. A reader outside
the user's network, for example through a breached log pipeline, would additionally need an
address in the user's `/24` or `/56` while the 10-minute flow is open. That is possible for a
neighbour in the same ISP or cloud block, which H-20 records, but not for log readers in general.
Network binding therefore keeps almost all of the protection of (a). It also accepts the address
changes that egress proxy farms and NAT pools produce within one allocation, and IPv6 privacy
addresses within one site. (b) gives up the protection although the remaining cost of keeping it
is a prefix comparison; weakening a control to save effort is not a trade Quader makes. (c) is
secure but makes web login fail by default exactly where it is most wanted, corporate networks.
(e) removes the risk by removing the feature. It replaces a residual that needs a log reader
inside the user's network within ten minutes with a manual copy step for every user and
longer-lived tokens. It stays one switch away (`npm_web_login: false`) for operators whose access
logs are widely readable.

Every mode depends on the client address of R-ARCH-006. Behind an edge proxy with
`server.trusted_proxies` empty, all polls carry the proxy's address, and the binding can no
longer tell the user's network from anyone else's. Quader cannot detect that state, so
R-AUTH-040 warns about it instead of failing. The refused-poll notice turns a silent fallback
into an explanation for the user and a warning when someone else polls, and the metric tells
operators whether they need a range.

Not verified, and this is the gap: how often real egress pools are contiguous within a `/24` or
`/56`, and how Yarn's `--web-login` reports a refused poll (npm falls back to the prompt, per
npm-profile). `equivalent_ranges` covers pools that are not contiguous, and the metric will show
how often that happens. The development agent would revisit the default if the refusal metric
shows frequent refusals in the field, or if npm adds a binding mechanism to web login that does
not rely on addresses.

**Applied in the spec:** R-AUTH-034 replaces `bind_poll_address` by `poll_binding` (`mode`,
`ipv4_prefix`, `ipv6_prefix`, `equivalent_ranges`) with a match table and startup validation. It
adds the refused-poll notice to the approval page and three columns to `cli_login`, limits the
binding to npm logins, states the dependency on `server.trusted_proxies`, and rewrites the
acceptance criteria, including one for the trusted-proxy warning. R-AUTH-040 warns when the mode
is `off`, and when it is not `off` while `server.trusted_proxies` is empty. R-AUTH-041 adds
`cli_login.poll_refused` and the metric. H-20 describes the residual risk of network binding and
of an untrusted client address.

### Q-AUTH-9 · Shared Valkey cache for session and token lookups

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

INV-3 lets Valkey hold caches shared across replicas. Each `web` replica fills its own session,
token and principal caches from PostgreSQL (R-AUTH-023). With n replicas and random distribution,
one credential in continuous use is therefore looked up by up to n replicas per `cache_ttl`; a
second level in Valkey would bring that down to about one.
[architecture.md](architecture.md) Q-ARCH-16 decided that no positive authentication result is
read from Valkey. This question checks that rule against its cost on this page.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) In-process only | Each replica caches; Valkey carries only the change messages of area `auth` | Valkey can never authenticate anyone; a cache hit needs no network round trip; nothing to distribute | Lookups grow with replicas × credentials in use: 20 replicas and 1,000 credentials in continuous use cost at most about 1,300 indexed lookups per second |
| (b) Valkey second level, plain entries | Replicas read validation results from Valkey before PostgreSQL | About one lookup per credential and `cache_ttl` in the cluster | Whoever can write under the prefix can store an entry for a secret hash of their choosing and then authenticate with that secret as any principal. Violates Q-ARCH-16. |
| (c) Valkey second level, sealed entries | Entries carry an HMAC under a key Valkey never sees | Forged entries are rejected | A writer can still put back an older sealed entry of a token revoked since. Binding each entry to the current epoch of area `auth` prevents that, but then every revocation, including each CI job's closing self-revocation, invalidates every entry. One more key to distribute and rotate; a miss costs a Valkey round trip and then still a PostgreSQL query. |
| (d) Sessions in Valkey | Valkey is the session store; PostgreSQL keeps no session rows | No session writes on PostgreSQL | A failover with asynchronous replication loses sessions or brings back ended ones. INV-3 forbids Valkey as the only copy of state whose loss costs correctness. The session list of R-AUTH-010 and the restore rule of [backup-and-restore.md](backup-and-restore.md) R-BAK-022 lose their source. |

**Choice:** (a) — sessions, tokens, principals and runtime settings are cached in each replica's
memory only; Valkey carries their change messages and nothing else.

**Rationale:**
- (b) hands authentication to anyone who can write to Valkey, and (d) makes a security decision
  depend on asynchronous replication. Both conflict with INV-3 and Q-ARCH-16.
- (c) closes forgery but not replay unless each entry is bound to the `auth` epoch, and with that
  binding every revocation empties the shared level. What it saves is small: a lookup by a unique
  32-byte key on an indexed column, through the main pool and the pooler
  ([architecture.md](architecture.md) R-ARCH-019).
- The cost of (a) grows with replicas × credentials in use, not with requests. The reference budget
  already counts 0 queries per request while caches are valid
  ([architecture.md](architecture.md) R-ARCH-027).
- Revisit if profiling at the reference load shows credential lookups above 10 % of PostgreSQL
  CPU. The first step is a longer `cache_ttl`, up to its 60 s ceiling, which costs no revocation
  latency since Q-AUTH-10; (c) with epoch binding is the second.

**Applied in the spec:** R-AUTH-023 names the in-process caches and states that no entry is
read from or written to Valkey; R-AUTH-010 refers to it for sessions; R-AUTH-042 lists the state;
the security notes state that Valkey is outside the authentication trust path.

### Q-AUTH-10 · Revocation bound when a replica cannot read the change log

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Until 2026-10-28, R-AUTH-023 promised 2 s while `LISTEN/NOTIFY` delivered and `cache_ttl` (15 s)
otherwise. Since [architecture.md](architecture.md) Q-ARCH-15, changes reach replicas through a
change log in PostgreSQL that every replica polls every second, with Valkey as a fast path that
can only evict early. Valkey's state therefore no longer affects the bound. What remains is a
replica that cannot poll, because PostgreSQL is unreachable from it or the poll has stalled.
Readiness removes such a replica only after `cluster.epoch_max_staleness`, which must be at least
the PostgreSQL readiness window of about 15 s ([ha-and-helm.md](ha-and-helm.md) R-HA-008).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Serve cache hits until `cache_ttl` | The earlier fallback | Cached credentials keep working through short PostgreSQL trouble | A token revoked through another replica stays usable on a cut-off replica for up to 15 s; the promise depends on the failure mode |
| (b) Fail closed at the revocation bound | A replica answers from its auth caches only while its last completed change-log poll started less than `auth.revocation_bound` (2 s) ago; otherwise it asks PostgreSQL, and a failed lookup gives 503 | One bound in every failure mode; the same principle as authorization's fail-closed rule ([authorization.md](authorization.md) R-AUTHZ-028) | During a PostgreSQL switchover, requests that would have been cache hits wait in the retry loop or get 503 |
| (c) Rely on readiness | Serve until the `invalidation` check removes the replica | No extra code | A gap of at least 15 s, and an edge proxy that still routes to the replica keeps getting answers |
| (d) Revocation hints in Valkey | Every hit checks a deny-list in Valkey | Fast | A Valkey outage or flush removes the hints, so the bound depends on Valkey again (INV-3); one round trip per request |

**Choice:** (b) — the auth caches answer only while the replica's view of the change log is younger
than `auth.revocation_bound` (2 s by default); otherwise the lookup goes to PostgreSQL, and a
failed lookup gives 503, never a cached acceptance.

**Rationale:**
- Revocation is the promise incident runbooks rely on. (b) is the only option under which it holds
  in every failure mode: Valkey down, failed over, flushed, partitioned from one replica or
  forging messages, and a replica cut off from PostgreSQL.
- The availability cost is small. Almost every request needs PostgreSQL anyway, for the item or
  package lookup ([architecture.md](architecture.md) R-ARCH-027), so a replica that cannot reach
  it does little useful work with a valid cache. Switchovers shorter than the retry budget are
  ridden out by the retry loop for the credential lookup as for the item query
  ([ha-and-helm.md](ha-and-helm.md) R-HA-009).
- The load cost is bounded. When a slow PostgreSQL delays the poll, the gate can trip on every
  replica at once. Concurrent lookups of one credential then share one query that is younger than
  the bound (R-AUTH-023), so the extra load grows with replicas × credentials in use, not with the
  request rate.
- The check needs no clock comparison. A poll reads every change committed before it started
  ([READ COMMITTED](https://www.postgresql.org/docs/current/transaction-iso.html#XACT-READ-COMMITTED)),
  and the replica measures the poll's age on its own monotonic clock.
- (c) leaves a gap of 15 s or more; (d) puts correctness into Valkey.
- Revisit if the gate trips in normal operation, that is if
  `quader_auth_cache_bypassed_total{reason="changes_stale"}` rises without a database incident.
  The poll's latency, not the bound, is then the problem to fix.

**Applied in the spec:** R-AUTH-023 (freshness gate, stated as stricter than the `invalidation`
readiness check at `cluster.epoch_max_staleness`; lookups of one credential shared while the
gate is closed, so a gate that trips everywhere does not multiply PostgreSQL's load; the bound in
every failure mode; the key `auth.revocation_bound` with its start-up check; acceptance criteria with Valkey stopped, the
Pub/Sub connection killed, forged messages, a failover, and PostgreSQL cut off); R-AUTH-010
(sessions follow the gate); R-AUTH-015, R-AUTH-018, R-AUTH-029, R-AUTH-037 and R-AUTH-040 name the
bound; the security notes. Cross-page: [architecture.md](architecture.md) R-ARCH-018 provides
`cluster.ChangesFreshWithin(d)`.

### Q-AUTH-11 · Brute-force counters and the failed-credential throttle across replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-038 counted rejected credentials and flow starts per replica in memory, and accepted that
"the effective cluster-wide limit is this value multiplied by the number of replicas". It exempted
credentials found in the replica's own positive cache. With the load spread at random over a
replica count that autoscaling changes, both broke. The limit moved with the replica count, and
whether a colleague behind a throttled NAT got 429 depended on the replica a request reached
(INV-18). [architecture.md](architecture.md) Q-ARCH-17 decided cluster-scoped counters in Valkey,
with per-replica shares as the fallback, for every class that limits callers.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per replica, in memory | The earlier rule | No round trip | The budget is multiplied by the replica count; a guesser gets a fresh throttle per replica; the exemption depends on the replica |
| (b) Cluster-wide counters in Valkey, exemption by the local cache only | Limiters of R-ARCH-034 | One budget on every replica | A colleague's token cached on one replica gets 429 on the others, so the answer still depends on the replica |
| (c) As (b), plus a Valkey marker for credentials validated on any replica in the last 10 minutes; the local administrator lockout stays in PostgreSQL | A successful validation from PostgreSQL sets a short-lived marker keyed by a hash of the secret hash; a throttled address may still validate a cached or marked credential | The same answer on every replica; a marker never authenticates, because validation still reads PostgreSQL or the own cache; Valkey round trips only on cache misses | One small Valkey key per credential in use; markers lost in a failover cost colleagues 429s, and only while an attack throttles their address |
| (d) (c) with the local administrator lockout in Valkey too | One store for every counter | Simpler | A failover or flush resets the count and gives a guesser a fresh threshold against the one password; INV-3 keeps state whose loss costs correctness in PostgreSQL |
| (e) Every counter in PostgreSQL | Counter rows | Durable | A write per rejected credential on the system of record, during exactly the flood the throttle exists to absorb |

**Choice:** (c) — the failed-credential throttle, the flow-start limit and the wrong-device-code
limit count cluster-wide in Valkey through R-ARCH-034, with per-replica shares while Valkey is
unavailable. Credentials validated on any replica within `recent_token_window` stay exempt through
a Valkey marker. The local administrator lockout stays in PostgreSQL, counted atomically and never cached.

**Rationale:**
- A limit that changes with the replica count is not a limit an operator can set, and a throttle
  whose exemption depends on the replica gives two answers to one request (INV-18). (c) fixes both.
- The marker stays inside Q-ARCH-16's trust line. It can lift the throttle for one credential and
  so cause one PostgreSQL lookup; it never accepts a credential. A writer under the prefix gains
  nothing by forging markers that deleting the counter would not give them as well
  ([architecture.md](architecture.md) H-49).
- The lockout guards a password that a person chose, and its count must survive Valkey's loss;
  (d) would weaken it for a little simplicity. (e) moves the flood onto the database.
- The wrong-device-code limit may live in Valkey, unlike the lockout. It guards a code of 20^8
  values that lives for 10 minutes and is typed by a signed-in user. A failover that resets the
  count gives that user five more guesses, which does not matter at that size.
- The throttle is consulted only on cache misses, so legitimate traffic, which hits the caches,
  pays no Valkey round trip ([architecture.md](architecture.md) R-ARCH-027).
- Revisit if markers show up in Valkey's memory (one key of under 100 bytes per credential in use)
  or if the miss path's round trip shows up in P-2.

**Applied in the spec:** R-AUTH-038 (the limiter table, each limiter's burst and window, cluster
scope and fallback, the marker, the local login under the per-address limit, the atomic and
uncached lockout, the configuration comments, acceptance criteria with and without Valkey); R-AUTH-036 (wrong user codes counted per
user, cluster-wide); R-AUTH-023 step 2. Cross-page: [architecture.md](architecture.md) R-ARCH-034
(a count-only form for limits that count failures), R-ARCH-030 (the marker key), H-49 and
R-ARCH-027.

### Q-AUTH-12 · Where multi-request login flows keep their state

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTH-611](#q-auth-611--a-browser-sign-ins-flow-state-lives-in-a-sealed-cookie-bound-to-the-browser)**: the browser login keeps its state in a sealed cookie the browser holds; the command-line logins keep their rows.

Three flows span several requests: the browser login (start, IdP, callback), the npm web login
(start, approval, polls) and the device login (authorize, approval, polls). Under random
distribution each step may reach another replica, and INV-18 allows PostgreSQL or Valkey for the
state such a protocol keeps.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) PostgreSQL rows | `oidc_login_flow` and `cli_login`; every poll reads the row; poll pacing and refused polls are columns of the row | Unaffected by Valkey's loss; conditional updates make every step single-use across replicas; the approval, which mints a credential, is recorded where audit and restore see it | One read per poll (every 2 s for npm, 5 s for the device flow) and a cleanup task |
| (b) Valkey keys that expire with the flow | Flow state as keys with a TTL | No cleanup task; poll reads leave PostgreSQL | The browser flow holds the PKCE verifier in clear and the command-line flows hold the approval that mints a PAT: a writer under the prefix could approve a pending login for an account of its choosing. A failover loses flows in progress. Valkey would decide access ([architecture.md](architecture.md) Q-ARCH-16). |
| (c) Rows in PostgreSQL, poll pacing and refusal counts in Valkey | A hybrid | A few writes less | Two stores for one flow, for the gain of one small write per poll |
| (d) Session affinity on `/auth/` | The edge routes a flow's requests to one replica, the assumption behind AUTHN-011 | No shared state | INV-12 forbids affinity, and a drain would break every flow pinned to the drained replica |

**Choice:** (a) — every multi-request login flow keeps its state in PostgreSQL, changes it with
conditional statements, and keeps nothing in a replica's memory or in Valkey.

**Rationale:**
- The flows carry secrets and decisions that mint credentials, so their state belongs where Valkey
  cannot change it (Q-ARCH-16), and where a Valkey failover cannot lose it (INV-3).
- The load is small. 100 logins pending at the same time cost at most 50 poll reads per second, each
  a lookup by a unique hash.
- Conditional statements make concurrent steps on different replicas safe: the callback consumes
  its flow once, and an approval mints one token.
- (d) is ruled out by INV-12 and by the drain requirement.
- Revisit if poll reads ever show up in PostgreSQL's load; (c) would then move the pacing column.

**Applied in the spec:** R-AUTH-005 (no state outside PostgreSQL; the `scatter` acceptance
criterion); R-AUTH-006 (the flow delete commits before the outbound calls, user and session in
one transaction after them); R-AUTH-034 (conditional consume; two concurrent polls mint one
token); R-AUTH-036 (`last_polled_at` makes `slow_down` work across replicas); R-AUTH-042; the
`session-cleanup` task of R-AUTH-043.

### Q-AUTH-13 · Idle-timeout tracking across replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-010 wrote `last_seen_at` at most once per 60 s per session and checked the idle timeout
against the session cache of the replica a request reached. With n replicas, each with its own
view, a replica that had not seen a session for an hour could end it as idle while the user
worked through the others.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Conditional touch; deadline decided from the row | A replica sends a conditional `UPDATE` of `last_seen_at` when a request arrives 60 s or more after the newest `last_seen_at` it has read; a cached entry whose idle deadline has passed is re-read before the session ends | At most one row change per session and minute whatever the replica count; every replica ends a session at the same moment | A session can end up to 60 s before its idle timeout after the last request |
| (b) Write on every request | `last_seen_at` on every authenticated UI request | Exact | One write per UI request on the system of record |
| (c) Sliding expiry key in Valkey | `SET … PX <idle_timeout>` per request decides idleness | Exact and cheap | A writer under the prefix could keep a stolen session alive, and a flush either ends every session or switches idle expiry off; session lifetime would depend on Valkey (Q-ARCH-16, INV-3) |
| (d) Each replica's own view | The earlier behaviour | No extra reads | Answers differ by replica (INV-18) |

**Choice:** (a) — `last_seen_at` is touched conditionally at most once per minute and session, and
idle expiry is decided from the row, never from one replica's view.

**Rationale:**
- (a) gives every replica the same answer at the cost of one write per active session and minute.
  (b) multiplies writes by the request rate, (c) hands a security property to Valkey, and (d) breaks
  INV-18.
- A 60 s imprecision on a timeout of an hour is below what a user notices. It never lengthens a
  session beyond `idle_timeout`, so the timeout stays an upper bound an operator can rely on; it
  can shorten a session by at most 60 s.
- The replica decides when to touch from the newest `last_seen_at` it has read, not from the time
  of its own last touch. That value is a lower bound of the row, so no touch the row needs is
  skipped; deciding from the own last touch would let the row fall up to 120 s behind and end
  sessions that early. The value only saves statements and never decides that a session has
  ended, so it is not state a later request depends on.
- Revisit if an installation needs idle timeouts below 5 minutes; the touch interval would then
  become a fraction of `idle_timeout`.

**Applied in the spec:** R-AUTH-010 (deadlines decided from the row, the conditional touch that
returns the row's value, the end window of `idle_timeout` − 60 s to `idle_timeout`, the principal
row lock for `max_per_user`, acceptance criteria across replicas); R-AUTH-011 (both deadlines from
the row); R-AUTH-041 (`quader_auth_session_touch_failures_total`); R-AUTH-042 (the kept value as
per-replica state).

### Q-AUTH-14 · Local administrator password rotation across replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A rotated local administrator Secret reaches each node on that node's kubelet schedule, within the 2 minutes
of [ha-and-helm.md](ha-and-helm.md) R-HA-030, so replicas hold the old and the new password side by
side for a while. Ending the sessions that the old password opened must therefore not depend on one
replica staying alive: a node drain can remove any replica at any time (INV-12).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each replica ends the sessions when it notices the change | Every replica that sees its file change ends every local administrator session created before that moment | No extra state | A session that a replica still holding the old file opens is ended only if that replica, or another still-old one, later notices the change; a drain that removes it first leaves the session alive until its absolute timeout (1 h by default), and the old password keeps working on lagging replicas until each switches |
| (b) Rotation hold recorded in PostgreSQL | The first replica that notices the change records `password_changed_at` in the lockout row and ends every earlier local administrator session in the same transaction; every replica refuses the local login for `rotation_hold` (2 min) | The end is one committed transaction, independent of the noticing replica; no replica, old file or new, opens a session while replicas disagree; the check rides on the lockout row every attempt reads anyway | Local administrator login is unavailable for 2 minutes after a rotation; a kubelet slower than the hold, or a rollout that replaces every pod before any notices, escapes it (H-52) |
| (c) Verifier fingerprint in PostgreSQL | Each session records a fingerprint of the password file it was opened with; replicas accept only sessions with the newest fingerprint | Also catches a rotation that no running replica notices | A fingerprint of a plaintext password file is an offline-guessable verifier in the database unless it is keyed; keying it with the stored-secret key ring makes it change on key rotation and differ between replicas during step 2 of that rotation ([architecture.md](architecture.md) R-ARCH-021). "The password is never stored in PostgreSQL" would hold only in letter. |
| (d) No automatic end | The operator runs `quader admin break-glass end-sessions` after rotating | Nothing to build | A manual step forgotten in exactly the incident in which the rotation matters |

**Choice:** (b) — the first replica that notices a changed local administrator password opens a rotation
hold in PostgreSQL and ends every earlier local administrator session in the same transaction; every
replica refuses the local login with 503 `break_glass_rotating` until the hold ends.

**Rationale:**
- (a) depends on the replicas that held the old file surviving until they notice, which a drain
  does not guarantee. (b) makes the end one transaction, so it holds whichever replica disappears.
- The hold closes the window in which a replica still holding the old file accepts the old
  password, for as long as the kubelet keeps the 2 minutes of R-HA-030. Refusing the new password
  too keeps the rule simple and costs a 2-minute wait on a rare operator action; `Retry-After`
  says how long.
- (c) would catch more, but it puts a password-derived verifier into the database, which
  R-AUTH-014 keeps free of the password, or ties it to the key ring's own rotation. (d) is the fallback the operator keeps for
  H-52.
- Revisit if the chart starts rolling the pods on Secret changes, which makes the case of H-52 the
  normal one; then (c) with a fingerprint keyed by a dedicated key, not the key ring, would be
  weighed. Done in [Q-AUTH-610](#q-auth-610--a-local-administrator-session-carries-the-generation-of-its-password), which closes
  H-52 and keeps the hold.
- *Amended on 2026-12-03 ([Q-AUTH-610](#q-auth-610--a-local-administrator-session-carries-the-generation-of-its-password)):* the hold
  and `rotation_hold` are removed. The window it closed, a replica with the old file accepting the old password, is closed by
  the ledger, so the hold only cost the 2 minutes.

**Applied in the spec:** R-AUTH-014 (rotation coordinated in PostgreSQL, the 503 during the hold,
`rotation_hold`, acceptance criteria with the noticing replica force-deleted; also the per-request
rejection of local administrator sessions when the account is disabled, and the Argon2id verification
slots); R-AUTH-015 (`status` shows the hold); R-AUTH-038 (`password_changed_at` in
`auth_lockout`); R-AUTH-042; H-52. Cross-page: [architecture.md](architecture.md) R-ARCH-030
lists the rotation hold with the local administrator lockout in PostgreSQL.

### Q-AUTH-15 · Token lineage pointers without a foreign key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`api_token` names two other tokens: `rotated_from` (the predecessor of a rotation, R-AUTH-030) and
`derived_from` (the parent of a token created under the derivation rule, R-AUTH-027). The sketch in
R-AUTH-023 declared both as `REFERENCES api_token (id) ON DELETE SET NULL`. The table registry of
[backup-and-restore.md](backup-and-restore.md) R-BAK-004 allows one cycle-breaking column per table,
and a self-referencing foreign key is a cycle.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Foreign key on one column, plain `uuid` on the other | One `CycleBreak` column, the other lineage pointer has no integrity | Integrity for one pointer | Two pointers of one kind treated differently for no reason; a restore must fill one column afterwards |
| (b) Both are plain `uuid` columns (chosen) | A pointer may name a row that the retention task has deleted | No restore ordering, no cycle; the lineage cascades of R-AUTH-029 read the pointers with a partial index and never need the parent row to exist | A pointer to a deleted token stays instead of turning `NULL` |
| (c) Extend the registry to several cycle-breaking columns | `CycleBreak` names a list | Keeps both foreign keys | A change of R-BAK-004 and of the restore algorithm for two pointers that need no integrity |

**Choice:** (b).

**Rationale:** `token-cleanup` deletes rows after `retention_after_end`, oldest first, so a lineage
pointer to a deleted parent is the normal end state of a long chain, and `SET NULL` would only erase
the evidence that there was a parent. The cascades of revocation walk from a parent to its children by
the pointer, never from a child to a parent that must exist. The development agent would revisit it if
a requirement needs to read a deleted parent's fields through the child.

**Applied in the spec:** R-AUTH-023 data model (`rotated_from`, `derived_from` are plain `uuid`);
migration `00007_identity.sql` indexes both columns where they are set.

### Q-AUTH-16 · Principal integrity enforced in the database

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTH-233](#q-auth-233--the-built-in-row-of-authenticated-goes-the-row-of-anonymous-stays-as-an-actor)**: only the built-in row of `anonymous` remains, and the database refuses every grant that names it.

R-AUTH-016 to R-AUTH-020 and R-AUTHZ-010 state rules that a foreign key cannot express: the
built-in principals `anonymous` and `authenticated` exist once and cannot be deleted or renamed;
only users and service accounts are group members; only users hold sessions; a role is bound to a
user, a group or a service account only; each name follows the rule of its kind.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Application checks only | Every writer validates | Nothing in the schema | `quader admin`, journal replay, SCIM and the API are separate writers; one forgotten check is a built-in principal deleted or a role bound to `authenticated` |
| (b) `CHECK` per kind and guard triggers (chosen) | `CHECK` on `principal.name` by kind, a unique index on the built-in kinds, a trigger that refuses changes to the two built-in rows, and one generic trigger `principal_kind_guard` that names the kinds a principal column may reference (SQLSTATE `AI001`) | Every writer, present and future, meets the same rules; the cost is one primary-key lookup per insert of a membership, a token, a session or a binding | The rules are in two places (API validation answers with the specified 4xx before it gets there) |
| (c) A `kind` column in every subtype table with a composite foreign key | Declarative | No triggers | Changes the sketched tables of R-AUTH-016 to R-AUTH-020, and PostgreSQL does not allow the generated column the pattern needs |

**Choice:** (b). The built-in principals have the fixed identifiers
`00000000-0000-0000-0000-000000000001` (`anonymous`) and `00000000-0000-0000-0000-000000000002`
(`authenticated`), seeded by the migration, so code and the revocation journal name them without a
lookup.

**Rationale:** these are authorization-relevant invariants; a violation is a privilege error, not a
cosmetic one. The triggers fire on row writes only: the `TRUNCATE` of a restore (R-BAK-021) is not
blocked, and the seeded built-in rows are loaded back from the backup.

**Applied in the spec:** R-AUTH-016 data model (a paragraph under the sketch: name rule per kind, the
built-in rows with their identifiers, the guard triggers).

### Q-AUTH-17 · The command-line login table ships with the login state

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTH-611](#q-auth-611--a-browser-sign-ins-flow-state-lives-in-a-sealed-cookie-bound-to-the-browser)**: `oidc_login_flow` and the pending-flow count are gone; `session-cleanup` still deletes the expired rows of `cli_login`.

`cli_login` belongs to the P1 command-line logins (R-AUTH-034, R-AUTH-036). Two MVP rules read it
before those requirements exist: `max_pending_flows` counts the unexpired rows of `oidc_login_flow`
and `cli_login` together (R-AUTH-038), and `session-cleanup` deletes the expired rows of both
(R-AUTH-043). R-AUTH-015 and R-BAK-004 already assign the table its export class `transient`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Create it with the P1 work | The MVP count and the cleanup have no table to read | Nothing unused in M1 | The MVP queries need a special case for a table that does not exist, or a migration in the middle of the P1 work changes the pending-flow count |
| (b) Create it with the login state of M1 (chosen) | The table exists empty until R-AUTH-034 ships | The count and the cleanup are written once; the sketch of the specification is the schema | An empty table in M1 |

**Choice:** (b), in `00008_login.sql`, with the columns of R-AUTH-034 unchanged.

**Applied in the spec:** none; the sketch of R-AUTH-034 is the schema, created by `00008_login.sql`.

### Q-AUTH-18 · The journal entry of `settings.auth.changed`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTH-232](#q-auth-232--the-default-endpoints-authanonymous-is-the-operators-ceiling-of-public-content-and-the-runtime-switch-goes)**: the switch `anonymousAccess` is gone; the entry is still written on every change and carries the two token maxima.

R-AUTH-041 flags `settings.auth.changed` for the revocation journal "only when the change sets
`anonymousAccess`". The registry rule of R-OPS-014 makes an entry of a type that one page owns alone
`required`: an event written without an entry fails its transaction. The two sentences do not fit
together for a change of a token lifetime.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `journal_entry: optional` | The producer supplies an entry only for a change of `anonymousAccess` | Matches the sentence of R-AUTH-041 | R-OPS-014 allows `optional` only for the shared types `package.published` and `package.deleted`; a producer bug could drop a narrowing without failing |
| (b) Always supply the entry (chosen) | Every change carries `anonymousAccess` before and after; the type is `required` | One rule for all producers; the replay comparator treats an unchanged value as a no-op | A lifetime-only change writes a journal row that replay skips |

**Choice:** (b).

**Rationale:** the comparator `narrows(current, after)` already returns true when the value is
unchanged, so replay does nothing for such an entry. A journal row per settings change costs nothing
at the rate administrators change settings, and a type that cannot be written without its entry
cannot lose a narrowing silently. Revisit if a second producer of `settings.auth.changed` appears.

**Applied in the spec:** none beyond this block; `internal/audit/events_identity.go` registers the
type as `required` and `token.SettingsStore.Update` always supplies the entry.

### Q-AUTH-19 · Which unauthenticated requests the stage lets through

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTH-232](#q-auth-232--the-default-endpoints-authanonymous-is-the-operators-ceiling-of-public-content-and-the-runtime-switch-goes)**: there are no anonymous switches; a request without a credential that is not on the fixed list reaches the decision point as the anonymous subject, where the endpoint admits it, and the levels decide it.

R-AUTH-001 item 4 makes a request without a credential anonymous "if R-AUTH-037 allows it", and
R-AUTH-037 lists the endpoints that are always reachable, "whatever api-and-ui.md declares public".
The management API declares each operation as public, authenticated or permission-bound
(R-API-008) and checks it per route; the stage runs before the route is known to the handlers.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The stage answers 401 whenever the anonymous switches are off | Simplest reading of item 4 | One rule | `GET /api/v1/system/ping` and the OpenAPI document, declared public, are unreachable with the default settings |
| (b) The stage lets every management request through as anonymous | The per-operation check decides | Public operations work | The switch no longer applies to the repository reads under `/api/v1/` that the files area adds; the stage reports an anonymous principal where R-AUTH-037 says "off" |
| (c) The stage asks which operation the request matches (chosen) | `EndpointRules.PublicRoute` is filled from the OpenAPI document: an operation declared `public`, or public by a switch, is reachable without a credential; the fixed list of R-AUTH-037 (`/auth/`, login options, device endpoints, revocation by value, the CI exchange, the npm login start) is reachable as well; every other request follows the switches | The switch means what R-AUTH-037 says; public operations work whatever the switch says | The stage depends on the route table through the composition root |

**Choice:** (c). Anonymous never passes an unsafe method on `/api/v1/` unless the route is in the
fixed list (the hard limit of R-AUTH-037). A request to an exchange route
(`POST /api/v1/auth/oidc/token` and the two npm exchange routes) reaches the handler as anonymous
without its `Authorization` header being read (R-AUTH-001).

**Rationale:** (c) keeps both promises of the specification. The M0 bridge
`system.bootstrap_anonymous_read` opened reads of the management API to anonymous callers on the
default endpoint (removed on 2026-11-28, [Q-AUTHZ-16](authorization.md#q-authz-16--the-dev-profile-bridge-systembootstrap_anonymous_read-in-the-new-engine)). Revisit when the authorization area decides anonymous reads of repository content under
`/api/v1/`: it must then read `anonymousAccess` itself.

**Applied in the spec:** R-AUTH-037 "Always unauthenticated" names `GET` and `HEAD` of `/` and of the
UI shell under `/ui/`, also on a closed endpoint that serves them ([Q-AUTH-1290](#q-auth-1290--a-closed-endpoint-keeps-its-sign-in-open)): an unauthenticated visitor must load the application to reach the sign-in screen
(api-and-ui.md, sign-in criteria), and the shell holds no data. Code: `auth.EndpointRules.PublicRoute`,
`app.publicRoute`, `auth.alwaysOpen`; the start of a browser login, `auth.loginStart` (Q-AUTH-3980).

### Q-AUTH-20 · Where the failed-credential throttle trips

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-038 puts an address into throttled mode when it has "more than `failures_per_address`" rejected
credentials in the window, and its acceptance criterion says that 400 requests with random
well-formed tokens are "validated at most 300 times". With the count-only limiter of R-ARCH-034 as
written (`Exceeded` is true when the weighted count *exceeds* the burst), 300 counted failures leave
the address open, and the 301st request is validated: 301 validations.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Exceeded above the burst | As R-ARCH-034 words it | Matches "more than" | The acceptance criterion fails by one |
| (b) Exceeded at the burst (chosen) | The 301st request is the first refused | Matches "at most 300 times"; also true of the per-replica shares | One request fewer than "more than" |

**Choice:** (b). The `auth.LocalLimiter` of `internal/auth` implements it; the cluster limiter of the
API area (`Exceeded` of R-ARCH-034) must use the same comparison for E1.8 to hold across replicas.
Which rejections count is decided by [Q-AUTH-36550](#q-auth-36550--a-credential-refused-without-a-lookup-is-no-failed-credential)
and [Q-AUTH-36551](#q-auth-36551--a-rejected-token-is-remembered-for-a-minute-read-once-and-counted-once). A disabled owner and a storage failure do not.

**Rationale:** a limit documented as 300 must admit 300. Revisit when the cluster limiter lands and
its own test pins the comparison.

**Applied in the spec:** R-ARCH-034's count-only form reads "reports whether … reaches burst", and
`kv.Limiter.Exceeded` compares with `>=`; its unit test pins the comparison.

### Q-AUTH-21 · What the login flow hands to the provisioner

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`principal.LoginClaims` carried the claim values and the group-claim values. The provisioner has no
provider configuration, yet `jit`, `sync_username`, `create_groups`, `on_missing_claim` and the issuer
decide what it writes (R-AUTH-007, R-AUTH-008).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The provisioner reads the provider configuration | It imports the login area's types | Login passes less | The principal package would import the OIDC configuration, against the layer order of `m1-contracts.md` |
| (b) The login flow passes the policy with the claims (chosen) | `LoginClaims` gains `Issuer`, `EmailVerified`, `GroupSync`, `ClaimState`, `KeepOnMissing`, `CreateGroups`, `JIT`, `SyncUsername` and `Source`; `Groups` are the Quader group names the mapping rules produced | The package stays below the login area; the unit of work is one call | The login flow applies the gates that need raw claims (`require_verified_email`, `login_requires_groups`, `on_missing_claim: deny`) before it calls |

**Choice:** (b). This block states the one contract of the seam; Q-AUTH-36 only says where the mapping runs.

- `LoginClaims`: `Provider`, `Issuer`, `Subject` (the identity key is `(Issuer, Subject)`), `Username` (mapped:
  NFC, ASCII only, folded, prefix applied), `Email`, `EmailVerified`, `DisplayName`, `Groups` (Quader group names, valid under
  R-AUTH-018), `GroupSync` (bool: `group_sync.enabled`), `ClaimState` (`""` usable, or `absent`, `wrong_type`,
  `overage`), `KeepOnMissing` (`on_missing_claim: keep`), `CreateGroups`, `JIT`, `SyncUsername` and `Source`
  (`audit.Source`). The deny policy and the gates are the login's: it never calls the provisioner for them.
- The refusals are the errors `ErrUsernameTaken`, `ErrPendingLinkUnverified`, `ErrNotProvisioned`, `ErrUserDisabled`,
  `ErrUsernameInvalid` and `ErrBreakGlass` (`errors.Is`); the login maps them to the failure reasons `username_taken`,
  `pending_link_unverified`, `not_provisioned`, `user_disabled`, `username_invalid` and `local_administrator` of `auth.login.failed` and of its error page (`refusalReason` in `internal/auth/oidc/flow.go`). Any
  other error is a failure of the system (`provisioning_failed`, or 503 when PostgreSQL does not answer).
- The provisioner records `user.*` and `user.groups.*` events and the metric
  `quader_auth_group_claim_missing_total{name,reason}` (Q-AUTH-39: `name` is the provider ID); the login records `auth.login.*` and does not count the claim.
  With `GroupSync` it reads the identity's `last_claims` under a row lock with the transaction's `now()`, records
  `user.groups.claim_missing` or `user.groups.claim_returned` only when the state of the claim changes, and writes the new
  state with the other claims (R-AUTH-008, Q-AUTH-403).

The provisioner links the identity in `user_identity` (the table of `00008_login`) and completes a pending
link with a conditional update; two first logins of one identity on different replicas end with one
user, the loser retries once.

**Rationale:** the contract file lists the seam, not the policy; the additions are fields, so the
callers that fill only the first fields still compile. Revisit if the login area prefers to pass the
provider's configuration object through an interface.

**Applied in the spec:** none; `internal/auth/principal/principal.go`.

### Q-AUTH-22 · The payload kinds of the change area `auth`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-023 says a change "names the token ID with the hash of the ended credential, the session ID or
the principal ID". The area is shared by tokens, principals, memberships, settings (this area) and
sessions (login), and a change message is limited to 1 KiB.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every change flushes the four caches | Nothing to design | Always correct | Each CI job's closing self-revocation empties every replica's token cache |
| (b) Kinds with a precise reaction (chosen) | `token` (IDs and hashes), `principal` and `membership` (IDs), `group`, `settings`, `session`, `all`; a payload that does not fit becomes `all` | A revocation evicts one entry; a membership change touches only the principal cache | A cache must know the kinds; an unknown kind flushes |

**Choice:** (b). `token` evicts the named hashes from `auth_tokens`; `principal` flushes `auth_tokens`
(the cached owner status) and evicts the named principals; `membership` evicts the named principals
only; `group` and `all` flush; `settings` flushes `auth_settings`; `session` is the login area's and
the identity caches ignore it; the session cache (`auth_sessions`, which holds the principal's status) evicts the
named secret hashes on `session`, flushes on `principal`, `all`, an unlisted `session` and a payload it does not know,
and ignores `token`, `membership`, `group` and `settings`. The payload of `session` is
`{"t":"session","s":[{"i":"<session id>","h":"<hex SHA-256 of the cookie secret>"}]}`, one message per ended
session up to eight, then one message without the list ([change.go](../../internal/auth/principal/change.go)). Any other kind flushes every cache of the area (the coarse reaction is
always safe). The hash in a payload is the SHA-256 of a 256-bit secret: it is the database's lookup
key and cannot be inverted or used to authenticate.

**Rationale:** the revocation bound does not depend on the precision, only the load does.

**Applied in the spec:** none; `docs/developer/identity.md` has the table.

### Q-AUTH-30 · Provider entries as a list or a map

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The configuration framework (R-ARCH-020) decodes a list of structs only when its elements are flat; a provider entry nests
`claims`, `group_sync.rules`, `scopes` and `extra_auth_params`. A map of structs may nest, as `server.endpoints` does.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A list, as sketched | `providers: [{id: corp, …}]`; the framework learns nested list elements | The order of the file is the order of the buttons | A change of the framework's element rule and its JSON Schema, shared by every section, for one key; a duplicate ID is a validation rule instead of impossible |
| (b) A map keyed by the ID, with `order` | `providers: {corp: {…}}`; buttons sort by `order`, then by ID | The framework supports it today, like `server.endpoints`; an ID cannot appear twice; `QUADER_AUTH_OIDC_PROVIDERS` is a JSON object | The order is an explicit key instead of the position in the file |
| (c) Flatten the nested keys | `claims_username`, a comma-separated `scopes` | A flat list element | Unreadable keys; regular expressions inside comma lists |

**Choice:** (b) — `auth.oidc.providers` is a map keyed by the provider ID; the key `order` (default 0) sorts the login page,
ties by ID.

**Rationale:** The ID is already the unique key of a provider (it is part of the redirect URI), so a map states that in the
shape of the file and removes a duplicate-ID rule. The order of a handful of buttons is cheap to state explicitly, and an
explicit key survives a Helm values merge, which can replace a whole list but merges a map by key. (a) would change the
framework for every section to save one key. The development agent would revisit this if the configuration framework learns
nested list elements for another reason.

**Applied in the spec:** R-AUTH-004 (the map, the `id` as its key, the `order` key in the YAML block); R-AUTH-009 (the order of
the providers).

### Q-AUTH-31 · Verifying ID tokens: a JOSE library or a minimal verifier

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`go.mod` holds no JOSE library; the standard library verifies RSA PKCS#1 v1.5, RSA-PSS and ECDSA signatures.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A JOSE library | The ID token is parsed and verified by a third-party module | Wide algorithm and format coverage | A new dependency for one call site; JWE, `HS*` and embedded-key options that the login must refuse anyway, so the safe configuration is a set of switches to keep off |
| (b) A minimal verifier on the standard library | Compact JWS only; `RS256/384/512`, `PS256/384/512`, `ES256`, `ES384`; keys from the JWK Set by `kid`, of the algorithm's type and curve | About 250 lines that refuse everything else by construction: no `none`, no HMAC, no JWE, no `crit`, no key whose type or curve does not fit, no RSA key below 2048 bits | Quader maintains the parser; a provider that signs only with `EdDSA` or `ES512` cannot be used |

**Choice:** (b) — [internal/auth/oidc/jws.go](../../internal/auth/oidc/jws.go) verifies ID tokens with the standard library
only. Since [Q-CI-19](ci-federation.md#q-ci-19--the-jws-code-of-the-subject-token-validation-and-the-order-of-its-steps) the
verifier is the leaf [internal/auth/jws](../../internal/auth/jws), which the subject-token validation of the CI exchange shares;
the login keeps its algorithm list and its key selection.

**Rationale:** The ID token path needs one serialization and three key families, and the most common verifier bugs (algorithm
confusion between a public key and an HMAC secret, `none`, unchecked curves) are refusals a minimal verifier makes by not having
the code path. Unit tests pin each refusal, including an HS256 token keyed with the RSA modulus. The algorithm list covers the
defaults of common IdPs, Keycloak and Dex among them. The development agent would revisit this if a supported IdP signs ID
tokens only with an algorithm outside the list, or if Quader needs JWE.

**Applied in the spec:** R-AUTH-004 (the supported values of `allowed_signing_algs`).

### Q-AUTH-32 · Provisioning and the session in one transaction or two

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-006 step 10 put user resolution, group sync and the session into one transaction. The seam between the login (WP1.1) and
the identity packages (WP1.2) is `principal.Provisioner.SignIn(ctx, claims)`, which owns its tables and its `user.*` events and
runs its own transaction.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One transaction across the seam | The provisioner takes the login's transaction | Exactly the sketch | The provisioner's interface carries a transaction type of the store layer, and its retry on a unique violation (R-AUTH-007) must restart the session part too |
| (b) Two transactions, each with the principal row lock | `SignIn` commits the user and the memberships, then the session store locks the row again and creates the session | The seam stays a plain call; each part serializes concurrent logins of one user on its own; no user is half-created | A failure between the commits leaves the memberships of that login in force without a session (H-91) |

**Choice:** (b) — the provisioner and the session commit separately; both lock the user's `principal` row first.

**Rationale:** What step 10 protects is that concurrent logins of one user apply claims, memberships and the session limit one
after the other, and that no user is half-created. Both hold in (b): the provisioner's transaction is atomic, and the session
transaction counts under the lock. What (b) adds is a login whose session insert fails after the memberships committed. Those
memberships are what the IdP vouched for at that moment, the same state an abandoned login leaves; H-91 records it. (a) would
put a transaction type into a domain contract that two work packages implement in parallel. The development agent would revisit
this if the identity area offers a variant of `SignIn` on a caller's transaction; the login then joins both parts.

**Applied in the spec:** R-AUTH-006 step 10. Security: H-91 in
[security/login-and-sessions.md](../security/login-and-sessions.md#h-91--provisioning-and-the-session-commit-in-two-transactions).

### Q-AUTH-33 · An enabled local administrator without a password file

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Revised by
[Q-AUTH-20120](#q-auth-20120--the-local-administrator-is-off-unless-the-configuration-turns-it-on-and-on-needs-a-password-file): the
account is off by default, and (a) applies to a configuration that turns it on.

`auth.break_glass.enabled` defaulted to true, and R-AUTH-014 refused to start a `web` replica without a readable password file.
The chart mounts no local administrator Secret yet, and every replica started from the defaults (the server and smoke tests, the dev
profile) would stop.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse to start, as sketched | No password file, no `web` replica | The misconfiguration is loud | Every deployment that does not configure the account crash-loops, the chart included, until it mounts the Secret |
| (b) Default `enabled: false` | The account exists only when configured | Secure by default; the refusal stays for a configured account | A fresh installation has no UI sign-in before an OIDC administrator exists; a change of the specified default |
| (c) Enabled without a file means unusable | The replica starts, warns, and refuses every local login with 403 `local_login_disabled`; a configured file that cannot be read, a weak plaintext or a weak hash still stops it | Keeps the default and the refusal for every configured file; fails closed | The misconfiguration of "enabled but never mounted" is a warning, not a stop |

**Choice:** (c).

**Rationale:** (a) would break every deployment that does not use the account, because the default is on; (b) changes a
product default the owner chose for the first sign-in. (c) keeps both decisions and makes the only failure "no local administrator
login", which is the safe direction. Every configured path is still checked at start. The development agent would revisit this
when the chart mounts the generated Secret by default: the empty path is then a misconfiguration, and (a) applies again.

**Applied in the spec:** R-AUTH-014, disabled account.

### Q-AUTH-34 · The common-password list under a 20-character minimum

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-014 asked for at least 20 characters and no entry of an embedded list of the 10,000 most common passwords. The widely
used list of that size (SecLists `10k-most-common.txt`, 10,000 entries, SHA-256
`68782d6a4a19a4768d5f15dd66bd534e7a33055cc755411e33f16d18c50fdcce`) has no entry of 20 or more characters; its longest has 18.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Embed the list | 75 KB and its licence notice in the binary | The letter of the requirement | A check that can never refuse a password the length rule accepted |
| (b) No list while the minimum is 20 | The length rule alone | No dead code, no third-party file | A shorter minimum later must bring the list back |

**Choice:** (b).

**Rationale:** The two rules are applied in sequence; every password the list refuses is shorter than 20 characters and already
refused. An embedded list would carry a licence obligation for a branch that cannot execute. The development agent would revisit
this if the minimum length is lowered below 19 characters or a longer list is adopted.

**Applied in the spec:** R-AUTH-014, password strength.

### Q-AUTH-35 · The test IdP of the dev profile

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

E1.1 asks for a test IdP in the dev profile. The owner's toolstack provides OIDC client credentials through guided-traffic's
dex-operator (v2.4.7), which renders a Dex configuration from custom resources. Two exit criteria constrain the choice: R-AUTH-013
(RP-initiated logout against the test IdP ends the IdP session) and R-AUTH-008 (the test IdP sends a groups claim for its users).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Dex through dex-operator | The owner's standard | One operator less to learn | Dex v2.46 serves `end_session_endpoint` only behind the experimental `DEX_SESSIONS_ENABLED` flag with a `sessions` block, and checks `post_logout_redirect_uri` against the client's `postLogoutRedirectURIs`. dex-operator renders neither a `sessions` block nor `postLogoutRedirectURIs` on `DexStaticClient`, and no `staticPasswords` (users with groups would be hand-written `passwords.dex.coreos.com` objects). R-AUTH-013's criterion cannot be met through the operator. |
| (b) Keycloak with a realm import | One Deployment, a realm file with two users, two groups and the client | RP-initiated logout, the groups claim through a mapper and the users are standard Keycloak; the realm file is reviewable and versioned | A second IdP besides the owner's standard, for the dev profile only |

**Choice:** (b) — Keycloak in [deploy/dev/keycloak.yaml](../../deploy/dev/keycloak.yaml), as E1.1 says.

**Rationale:** The gap of (a) is in the operator, not in Dex itself: the operator cannot render the logout configuration
R-AUTH-013's criterion needs. Quader's login is generic OIDC, so the choice binds nothing outside the dev profile. The
development agent would revisit this when dex-operator renders the sessions block, post-logout redirect URIs and users with
groups; the realm file then becomes custom resources.

**Applied in the spec:** none; E1.1 of the roadmap already names Keycloak. Applied in the repository: the dev profile and
[local-profile.md](../developer/local-profile.md).

### Q-AUTH-36 · Where the claim mapping, the gates and the group rules run

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The provider entry (R-AUTH-004, R-AUTH-007, R-AUTH-008) is the login's configuration; the user and membership tables are the
identity area's.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The login maps, the provisioner writes | The login applies the username rule, the gates and the group rules and hands the provisioner the identity key, the mapped values, Quader group names and the sync policy | The provisioner never reads the provider configuration; a gated identity creates no user, because the gates run before provisioning | The provisioner contract grows by the mapped fields |
| (b) The provisioner maps | The login hands over the raw claims and the provider entry | One place for everything about users | The identity area depends on the login's configuration; a gate failure can come after a user was created |

**Choice:** (a) — the login maps and gates, the provisioner writes. The fields and the refusals of the seam are those of
Q-AUTH-21; `Groups` holds the mapped Quader group names ([principal.go](../../internal/auth/principal/principal.go)).

**Rationale:** Gates that run before provisioning are stricter than the sketch requires ("gates run before the session is
created"): no just-in-time user exists for an identity the provider entry refuses. The provisioner keeps what it owns (the
link, the race of a first login, the memberships of source `oidc:<provider>`, the `user.*` events). The development agent would
revisit this if SCIM (R-AUTH-039) needs the same mapping; it would then move into a package both import.

**Applied in the spec:** none; applied in the contract `principal.LoginClaims` (Q-AUTH-21) and
[m1-contracts.md](../developer/m1-contracts.md).

### Q-AUTH-37 · The event of a local administrator unlock

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-015 says every `quader admin` command writes an audit event; R-AUTH-041 had no event for clearing a lockout.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `auth.breakglass.unlocked` | A transactional event with severity `high` and whether a lock was in force | Pairs with `auth.breakglass.locked`; one name for the command and the API of wave 2 | One more name in the permanent registry |
| (b) Reuse `auth.breakglass.locked` with an outcome | No new name | — | The name says the opposite of what happened |

**Choice:** (a).

**Rationale:** A lock and its early removal are both security-relevant, and a SIEM rule needs to tell them apart by name. The
development agent would revisit this only if the audit catalog of R-OPS-016 adopts a generic form for such pairs.

**Applied in the spec:** R-AUTH-041, event table.

### Q-AUTH-38 · A namespaced group rule on a public issuer

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-007 refused, on a public issuer, a `match_regex` "whose literal prefix ends in `/`", while its acceptance criterion
accepts `acme/quader-(.+)`, whose literal prefix is `acme/quader-`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The literal prefix starts with a namespace | The prefix contains `/` after at least one character | Matches the criterion and the intent (a namespace the organization owns) | — |
| (b) The literal prefix ends in `/` | As worded | — | Refuses the criterion's own example |

**Choice:** (a), checked with Go's `regexp.LiteralPrefix` on the anchored pattern.

**Rationale:** The criterion states the intent; the wording was a slip. The development agent would revisit this if an issuer's
namespaces were not path-shaped.

**Applied in the spec:** R-AUTH-007, providers with open registration.

### Q-AUTH-39 · The provider label of the group-claim metric

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-008 named `quader_auth_group_claim_missing_total{provider,reason}`; the label list of R-OPS-007 has no `provider`, and a
family with another label stops start-up.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `name` holds the provider ID | An allowed label with a bounded value set (the configured IDs) | No change to R-OPS-007 | The label says less than `provider` |
| (b) Add `provider` to R-OPS-007 | A new allowed label | The specified name | A change of the label rules of every family for one metric |

**Choice:** (a).

**Rationale:** The value set is bounded by configuration either way; `name` is the label R-OPS-007 already allows for a
configured object's name. The development agent would revisit this if more authentication metrics need a provider label.

**Applied in the spec:** R-AUTH-008 and R-AUTH-041 (the metric's labels).

### Q-AUTH-40 · Who owns the shared authentication metrics, and in which order the login is wired

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Both areas count into `quader_auth_attempts_total`, `quader_auth_ratelimited_total` and `quader_auth_cache_bypassed_total`
(R-AUTH-041), and each had registered the family with its own help text, which the registry refuses. The session store is the
identity stage's `session.Validator`, and the OIDC login calls the identity area's provisioner: the two need each other's
components.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every package registers, the second reuses | The help texts must be identical | No shared object | A help text edited in one place breaks start-up in the other |
| (b) The identity area owns the families (chosen) | `principal.Metrics` is built once per replica (the identity area's `metrics`); the session store and the login take it as an option and count with its methods | One registration, one help text; a nil value counts nothing | The login packages import `principal` for the metrics, which they import anyway |

**Choice:** (b). The wiring is split in two steps after the identity area, which builds the metrics: `wireSessions` (the session
store) runs after `wireIdentity` and before `wireAuth`, which passes the store to the stage; `wireLogin` (the OIDC and local administrator
login) runs after it and takes the identity area's provisioner and the limiter `auth.flow_starts`. The change payload of a session end is `principal.Change` (Q-AUTH-22).

**Rationale:** the identity area registers the families first on every replica, and an option that is a pointer to its type
keeps the unit tests of both packages free of a registry. The development agent would revisit the split if a third area needs
a component of the login before the identity area is wired.

**Applied in the spec:** none; [login.md](../developer/login.md#seams-to-the-other-areas) and
[m1-contracts.md](../developer/m1-contracts.md#wiring-order).

### Q-AUTH-41 · The ETag of the runtime authentication settings

Status: **Reversed** by [Q-AUTH-50](#q-auth-50--users-groups-and-service-accounts-carry-a-revision-so-does-the-authentication-settings-row). The tag was the change time of the row in microseconds (`updated_at`, forced to grow by one microsecond per update), chosen to avoid a migration; a restore sets such a tag back to the restored row's time, and the rule of R-BAK-022 does not reach it. `auth_settings.revision` is a registered revision column now, and `token.Settings.Revision` reads it.

### Q-AUTH-42 · A disabled service account keeps its tokens

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-016 revokes the tokens of a disabled user by default. R-AUTH-020 says disabling a service account "makes all its tokens fail with
`principal_disabled`" and names no revocation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Revoke by default, like a user | `revokeTokens` defaults to `true` | One rule for both | Re-enabling a bot means creating and distributing its tokens again |
| (b) Fail, do not revoke (chosen) | `revokeTokens` defaults to `false`; `true` revokes them | Matches the page: a pause that a pipeline survives | A disabled account's tokens stay valid for the day it is enabled |

**Choice:** (b): `POST /api/v1/service-accounts/{name}/disable` takes the optional body `{"revokeTokens": false}`.

**Rationale:** a user comes back with a login; a service account comes back with its tokens. The development agent would revisit this if
the owner wants disabling to be the incident response (then the default turns to `true`).

**Applied in the spec:** none; the operation's description in `api/openapi.yaml`.

### Q-AUTH-43 · The permission of each identity operation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-016 to R-AUTH-040 say "administrator" for most operations and name the system scope items of R-AUTH-025 for some. R-API-008 needs one
declaration per operation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `role: admin` everywhere | Every administration operation needs the role | Simple | A narrow token (`identities:read`) could not read; the acceptance criterion of R-AUTH-025 (`GET /users` with a read-only SAT) fails |
| (b) The capability of R-AUTHZ-010 (chosen) | Reads `identities:read`, changes `identities:write`, revoking all tokens of a principal `tokens:revoke`, the settings read `settings:read` and write `settings:write`; the local administrator unlock `role: admin` | A role like `auditor` (R-AUTHZ-011) works without a change; system scopes narrow any of them | More declarations to keep right |

**Choice:** (b). Operations of the caller on itself (`/users/me…`, `/tokens/current…`, `POST /tokens`, `whoami`) are `authenticated` and
decide in the handler: the owner of a token revokes it, anyone with `tokens:read` sees it, otherwise it answers 404 (R-AUTH-028);
`POST /service-accounts/{name}/tokens` and `POST /tokens/{id}/rotate` are `authenticated` because a token of the account itself may call
them under the derivation rule. The session list of another user is `identities:read`, ending its sessions `identities:write`.

**Rationale:** the declarations follow the table of R-AUTHZ-010. The development agent would revisit the session list (a source address
and a user agent are personal data) if the owner wants it behind `identities:write`.

**Applied in the spec:** none; the `x-quader-permission` of each operation in `api/openapi.yaml`.

### Q-AUTH-44 · The shape of `whoami`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-028 gives `{"principal": {"kind", "name", "id"}, "credential": {"type", "tokenId", "scope", "expiresAt"}}` and does not say what a
session shows; the UI shell shows the groups of the principal (R-API-021).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The page's shape only | `credential.type` has no value for a session | Exactly the page | The UI cannot tell a session from a token, and a session has no groups to show |
| (b) The page's shape plus `principal.groups` and `credential.type: session` (chosen) | A session shows `type: "session"` and `null` for `tokenId`, `scope` and `expiresAt` (its `expiresAt` since [Q-AUTH-686](#q-auth-686--whoami-states-a-sessions-end-without-another-request) its end); the principal lists its group names | The UI reads one answer | One member beyond the page |

**Choice:** (b); `principal.kind` is `user`, `service_account`, `ci` or `break_glass`.

**Rationale:** the member is additive. The development agent would revisit it if `GET /api/v1/authz/me` carries the groups.

**Applied in the spec:** R-AUTH-028 (the `whoami` sentence).

### Q-AUTH-45 · The settings document can be sent back

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Changed by [Q-AUTH-232](#q-auth-232--the-default-endpoints-authanonymous-is-the-operators-ceiling-of-public-content-and-the-runtime-switch-goes)** and [Q-AUTH-230](#q-auth-230--a-user-is-external-through-its-own-flag-or-a-group-that-marks-its-members-external): the runtime value at the top is `tokens`.

R-AUTH-040 lists three groups for `GET` and a flat body for `PATCH`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `{runtime, ceilings, status}` | The read nests the runtime values | Mirrors the three groups | A `GET` body cannot be sent back |
| (b) The runtime values at the top, `ceilings` and `status` next to them (chosen) | `{anonymousAccess, tokens, ceilings, status}` | A `GET` body is a valid `PATCH` body (the two groups are ignored), as R-API-013 asks | The groups are not symmetrical |

**Choice:** (b).

**Rationale:** R-API-013 wants a body obtained by `GET` to be patchable. The development agent would revisit this when a settings
resource of another area picks a different shape.

**Applied in the spec:** R-AUTH-040 (the `GET` description).

### Q-AUTH-46 · An idempotent create is one transaction with its idempotency row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Choice (b) of the
first decision was replaced by (a) in M2 (Q-AUTH-174).

`Idempotency.Do` (R-API-014) gives the operation a transaction in which it inserts the idempotency row, and the identity services open
their own transactions: the audit event, the change message and the limit check of a token create have to commit with the change.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The creating methods take the transaction (chosen) | `Manager.CreateUserTx(ctx, tx, …)`, `CreateGroupTx`, `CreateServiceAccountTx`, `Service.CreateTx`, `RotateTx`; the methods without `Tx` open a transaction and call them | Explicit, the pattern of `repository.Service.CreateTx`; a read after a write of the same call sees it because the `Tx` form reads on the transaction; nothing in the context changes what a database call means | Two entry points per method; the callers that need the transaction (the idempotent creates) name it |
| (b) The context joins the transaction | `principal.Join(ctx, tx)`; the manager and the token service run on `principal.Joinable`, whose `InTx` and `Read` use the joined transaction | The domain code is untouched | A context value changes what a database call means; only the API sets it; the reader cannot see from the call that it is part of a transaction |
| (c) Two transactions | The change commits, then the row | No change | A crash between them repeats the change on the retry, and a token would be created twice |

**Choice:** (a). A replay of a create that issued a token value answers `409 token_already_issued` with the token ID, because the value is
stored nowhere (`Outcome.SecretID`).

**Rationale:** the change, its event and its idempotency row commit or roll back together, with the retry of the outer transaction around
the whole call. The callers outside the API (the command line, the provisioner, the tests) keep the methods without `Tx`. Q-AUTH-174
records the details of the flip. The development agent would revisit this if a third area needs the same and a shared form in `meta` is better.

**Applied in the spec:** none; [identity.md](../developer/identity.md).

### Q-AUTH-47 · Creating a service account does not bind a role

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`principal.AdminBinder` lets `quader admin service-account create --admin` bind the role in the creating transaction. R-AUTH-020 offers no
such member on `POST /api/v1/service-accounts`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An `admin` flag on the create | The API binds the role | One call | The request of R-AUTH-020 has no such member; `identities:write` would imply `roles:write` |
| (b) No flag (chosen) | The role is bound through the role-binding API of the authorization area, which checks `role_not_allowed` | The binding has one door | Two calls |

**Choice:** (b). The manager of the running replica has no `AdminBinder`.

**Rationale:** `identities:write` must not imply `roles:write`. The development agent would revisit this if the owner wants a single call.

**Applied in the spec:** none.

### Q-AUTH-48 · A session list is one page

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Cursor paging as every list | `limit` and `cursor` | Uniform | A user holds at most `auth.sessions.max_per_user` (20 by default) |
| (b) `{items, nextCursor: null}` (chosen) | The envelope of a page, without parameters | The shape is the same; no cursor code for 20 rows | The bound is the setting's, not the API's |

**Choice:** (b).

**Rationale:** the setting bounds the list and a cursor on a short list is noise. The development agent would revisit this if
`max_per_user` may be raised into the hundreds.

**Applied in the spec:** none; the operation's description.

### Q-AUTH-50 · Users, groups and service accounts carry a revision, so does the authentication settings row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-API-012 gives every mutable configuration resource an integer revision as its ETag and requires `If-Match` on its `PUT` and `PATCH`. R-AUTH-016, R-AUTH-018 and R-AUTH-020 named none, Q-API-25 therefore left the three identity resources last-write-wins (H-135), and Q-AUTH-41 derived the settings tag from a time.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep last-write-wins | Q-API-25 and Q-AUTH-41 stand | No migration | Two administrators overwrite each other; the restore rule does not reach the settings tag |
| (b) A column per table | `app_user`, `user_group` and `service_account` each get `revision`, `auth_settings` too | Each table is its own resource | Three registrations; every writer of the principal row must bump the right one |
| (c) One column on `principal`, one on `auth_settings` (chosen) | Migration `00013_identity_revisions` adds `principal.revision` (the ETag of a user, a group or a service account, which are one `principal` row plus the row of their kind) and `auth_settings.revision`; both are registered with `meta.RegisterRevisionColumn`, so a restore raises them by 2^32 (R-BAK-022) | The three kinds share the column; a rename and a status change are on the row anyway | A member on the kind table must reach the principal row |

**Choice:** (c). The revision grows by triggers on the tables that hold a member of the representation: `principal` (name, status), `app_user` (e-mail, display name, disabled reason), `user_group` (description, auto-join), `service_account` (description) and `user_identity` (every insert, update and delete of a link), each `WHEN` the value differs, so a sign-in that changes nothing, and the counters `last_login_at` and `last_interactive_auth_at`, do not move it. No writer (the API, the sign-in, a later SCIM client) can forget it. Group membership is edited as deltas and carries no tag (R-API-012), so it does not bump the group's revision. The settings revision is set by the update statement itself, which is conditional on the expected revision (`revision = $expected OR $expected < 0`), so the check and the write are one statement. `PATCH /users/{username}`, `/groups/{name}`, `/service-accounts/{name}` and `/settings/auth` require `If-Match`; `GET` answers the `ETag` and honours `If-None-Match`; the update compares under the row lock of the principal (`checkRevision`). The patch structs (`UserPatch.Expected`, `GroupPatch.Expected`, `SettingsPatch.Expected`) and the `UpdateServiceAccount` parameter take the revision the caller loaded or `errs.AnyRevision`; the zero value matches no revision, so a caller that forgets it gets a 412, not a blind write. The representations carry no revision member ([Q-API-43](api-and-ui.md#q-api-43--the-revision-of-an-identity-resource-is-in-the-etag-not-in-the-body)).

**Rationale:** the compare-and-write has to be in the transaction that writes, and the triggers keep the revision true for writers that do not exist yet. The development agent would revisit the triggers if a representation member is added to a table without one (a test lists the members that bump), and would then add it to the trigger's `WHEN`.

**Applied in the spec:** R-AUTH-016, R-AUTH-018, R-AUTH-020 (the `PATCH` rows: `412`, `428`), R-AUTH-040 (`If-Match` with the `ETag` of the `GET`). Closes H-135.

### Q-AUTH-89 · A rotated token keeps its lineage, and lineage changes are serialised

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A derived token that rotated itself had no `derived_from`, so revoking its parent by ID left the successor alive and
uncapped. A create read its parent before its transaction and locked only the owner, so a revocation running at the same
moment missed the uncommitted child; two rotations of one token both committed a successor.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Revocation by ID follows `rotated_from` forward, as revocation by value does | Revoking a token ends its rotation successors | One rule for both revocations | The holder who revokes a predecessor to end its overlap kills the successor it just switched to; the link breaks once the retention task deleted an intermediate row |
| (b) The successor keeps the lineage (chosen) | It keeps the predecessor's `derived_from`, or is derived from the presenting token when another token of the owner authenticates the rotation, and is capped at the expiry of every token on that chain | A parent's revocation reaches every successor of its children through one pointer that retention does not break; ending an overlap stays possible | A rotation authenticated by another token moves the lineage to that token |

**Choice:** (b), together with: the creating transaction locks the tokens the new one hangs on with their `derived_from`
chains (`FOR UPDATE`, in id order) and refuses when one is revoked or expired by then (401 `invalid_token` for the presenting
token, 404 for the rotated one); a revocation locks the token's tree in a statement of its own before the cascade, which then
sees every child that committed while it waited; a token that was already rotated is not rotated again (404); a rotation
counts against `max_active_per_principal` except for the predecessor it replaces, and a PAT rotation applies
`pat.allowed_groups`; a derived token may be `selfRotatable` only if its parent is.

**Rationale:** the derivation rule says no token outlives or outranks the token it came from, and rotation must not be a way
around it. Revocation by value keeps following rotations for the leak case. The development agent would revisit (a) if the
owner wants revoking a predecessor to end its successors as well.

**Applied in the spec:** R-AUTH-027 (derivation rule: `selfRotatable`, the lock), R-AUTH-029 (the tree lock), R-AUTH-030 (the
new token, the restrictions).

### Q-AUTH-90 · `auth.flow_starts` counts an IPv6 client per `/64`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTH-611](#q-auth-611--a-browser-sign-ins-flow-state-lives-in-a-sealed-cookie-bound-to-the-browser)**: the cap it protected is gone with the flow rows; the `/64` bucket of `auth.flow_starts` stays.

`max_pending_flows` is one cluster-wide cap. Counted per address, one IPv6 host with a `/64` starts flows from as many
addresses as it likes and fills the cap for everyone (503 `too_many_pending_logins` for ten minutes).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per address | As before | Simple | One `/64` fills the cap |
| (b) An IPv6 address per `/64` (chosen) | IPv4 per address, IPv6 per network | The cost of filling the cap becomes several hundred networks; a `/64` is what one subscriber or host commonly holds | Clients behind one `/64` share 30 starts per minute |
| (c) A share of `max_pending_flows` reserved per address | Per-address cap of pending rows | Bounds one address directly | A second counter in PostgreSQL per start; still one address per IPv6 host address |

**Choice:** (b) (`auth.AddressBucket`).

**Rationale:** the limiter exists to bound unauthenticated row creation per client, and an IPv6 client is a network. The cap
stayed fillable by many distinct networks; that residual was H-211, closed by [Q-AUTH-611](#q-auth-611--a-browser-sign-ins-flow-state-lives-in-a-sealed-cookie-bound-to-the-browser).

**Applied in the spec:** R-AUTH-038 (the bucket of `auth.flow_starts`, the endpoint list). [Q-AUTH-704](#q-auth-704--rejected-credentials-and-ci-token-exchanges-count-an-ipv6-client-per-64)
makes the same bucket the rule for rejected credentials and the CI token exchange.

### Q-AUTH-171 · A local administrator attempt is counted before it is verified

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The lockout read the row, verified the password and counted a failure afterwards. Attempts that ran at the same time, on one replica
or on several, were all verified before the failure that locks had committed, so a burst larger than `lockout.threshold` was
verified in full, and a correct guess in it logged in although the account was locked a moment later.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Lock the lockout row in the session-creating transaction | Refuse if locked | One check at the end | The burst is still verified in full; only the last step is guarded |
| (b) Count every attempt before it is verified, as a failure | The count rises first, a success lowers it | The simplest | The fifth attempt with the right password after four failures would lock the account |
| (c) Reserve the attempt, then settle it (chosen) | `ReserveLockoutAttempt` counts it atomically; attempts beyond the threshold are refused unverified; a verified failure at the threshold locks (`LockOnLockoutFailure`, one winner and one event); a success resets; an unverified attempt is released; the lock is read again after a successful verification | At most `threshold` verifications between two resets, on any number of replicas; the right password on the fifth attempt still logs in | The attempts that were refused while the admitted ones were in flight answer 429 although no lock is set yet, and count until the window passes or a success resets them |

**Choice:** (c). The 429 for a refused attempt carries `Retry-After: 1`; the lock itself keeps its duration.

**Rationale:** the lockout guards the one password in the system, and the guarantee it gives is the number of guesses, not the number
of locks. The development agent would revisit the `Retry-After` of an attempt refused in flight if operators see it in practice.

**Applied in the spec:** R-AUTH-038, the local administrator lockout paragraph.

### Q-AUTH-172 · A session is created only for an active principal

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`Create` locked the principal row to serialise logins and the session limit, but did not look at the status it locked. A disable
ends the sessions it knows about and holds the row until it commits; a login that waited for that lock then wrote a session for
a disabled user, and the session became valid when the user was enabled again.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Check the status before the lock | In the login | No change to the lock | The disable can commit between the check and the lock |
| (b) Return the status with the lock and refuse (chosen) | `LockPrincipal` returns `status`; anything but `active` is `session.ErrPrincipalNotActive` | Decided under the lock that the disable also takes | None |

**Choice:** (b). The OIDC login maps it to the reason `user_disabled`; the local administrator login answers `403 local_login_disabled`.

**Rationale:** the status and the sessions of a principal change under one lock, so the check belongs under it. The development agent
sees nothing to revisit here.

**Applied in the spec:** R-AUTH-016, the user record.

### Q-AUTH-173 · No Basic challenge for browsers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-002 named `Basic realm="quader"` as the challenge of every route outside the management API, so package clients
answer it with their configured credentials. A browser answers the same challenge with its native login dialog: on the
preview a request for `/favicon.ico`, or a download link opened without a session, asked for a user name and password
that Quader never accepts there.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep Basic everywhere outside `/api/v1/` | As written | Simple | Browsers show a login dialog Quader cannot satisfy |
| (b) Basic only on the package and raw-file routes, and only without Fetch Metadata (chosen) | Browsers send `Sec-Fetch-Mode`/`Sec-Fetch-Dest`, package clients do not; a browser and every other route get `Bearer realm="quader"` | No native dialog; npm, NuGet and curl keep the Basic challenge they answer | A non-browser client that sends Fetch Metadata gets Bearer |
| (c) Redirect browser navigations to the sign-in screen | Best experience for documents | Needs a return path outside `/ui/`, which `return_to` refuses (R-AUTH-009) | More than the dialog needs |

**Choice:** (b).

**Rationale:** Browsers have sent Fetch Metadata for years and package clients do not, so the header separates the two
without configuration. A 401 still carries a challenge (RFC 9110). The development agent would revisit this if a package
client starts sending Fetch Metadata, or when (c) is wanted for download links.

**Applied in the spec:** R-AUTH-002 (challenge table, acceptance criterion). Code: `auth.challenge`, `auth.fromBrowser`.

### Q-AUTH-174 · The identity writes take the caller's transaction (Tx forms)

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTH-46 chose a context that joins the transaction (`principal.Join`, `principal.Joinable`). The format contract and the
repository area use the explicit form (`repository.Service.CreateTx`), and four call sites of the management API relied on the hidden one.
Two points of the flip are not given by Q-AUTH-46: what a `Tx` form returns, and which reads of a token create run on the transaction.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `…Tx` for exactly the calls the API makes idempotent, reading the returned record on the transaction (chosen) | `CreateUserTx`, `CreateGroupTx`, `CreateServiceAccountTx`, `Service.CreateTx`, `Service.RotateTx`; the record is read with the queries bound to the transaction; the owner lock, the active count and the lineage of a token run on it | Small; every idempotent create of the API is covered; the returned record is what the transaction wrote, also when the outer transaction is retried | Every further call that becomes idempotent adds a `Tx` form |
| (b) A `Tx` form of every write of the manager and the token service | Twenty or so methods twice | One rule | Code nobody calls; each form is a surface to keep equal to its twin |
| (c) Keep the joining context and rename it | No change in the call sites | Nothing to rewrite | The reason of Q-AUTH-46 stays: a context value changes what a database call means |

**Choice:** (a). `RotateTx` is part of it because `rotateToken` and `rotateCurrentToken` are idempotent creates of a token value too. The
checks before the first write of a token create (the effective settings, `auth.tokens.pat.allowed_groups`) read the cached settings and
principal stores, which no row of the transaction can change, so they stay on those stores; the first write is the owner lock. A
rotation reads the token it rotates on the transaction. The secret of a token is generated inside the `Tx` form, so a retried
transaction never reuses one. Errors leave a `Tx` form as the domain's errors (`errs`), as before, so the handler maps them unchanged.

**Rationale:** the flip removes `principal.Join`, `principal.Joinable` and the second meaning of `InTx` and `Read`. The development agent
would revisit this if a path needs a domain read outside the transaction after a joined write (there is none), or if a third area needs
the same, when a shared form in `meta` becomes worth it.

**Applied in the spec:** Q-AUTH-46; [identity.md](../developer/identity.md).

### Q-AUTH-175 · The browser login routes are an edge package over plain calls of the login domain

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `oidc.Service` wrote the cookies, redirects, problems and the error page of `/auth/` itself, and got the edge functions
(problem writer, client address, event source, origin) injected as options. A domain package that renders HTML and holds
`http.ResponseWriter` cannot be tested without HTTP and cannot be reused by a second entry point.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `internal/api/login` parses and writes; `oidc.Service` takes plain inputs and returns plain outputs and errors (chosen) | `StartFlow`, `Callback`, `Logout`, `AdmitLocalLogin`, `LocalLogin`; a failed login is a `*oidc.LoginFailure` the edge renders as the page; every other failure is a problem the edge writes | The domain tests need no HTTP; the page template and the cookies are in one place; the edge imports `httpserver` and the domain does not need to | Two packages for one flow; the inputs are copied between them |
| (b) Keep the handlers in `oidc`, move only the template | Smaller | The injected edge functions stay | The domain keeps `http.ResponseWriter` |
| (c) Put the routes into `internal/api/v1` | One edge package | The login is not part of the management API (`/auth/` lies outside `/api/v1/`, in the ui family of R-EP-005) | `v1` grows by a second family |

**Choice:** (a). The domain methods are `StartFlow` and not `Start`, because `Service.Start` is the component's lifecycle call.
`session.Store.Logout` reads the request (cookie and both CSRF checks of R-AUTH-012), so the edge calls it and hands the result
(`session.LoggedOut`) to `Service.Logout`, which works out the end-session URL and records `auth.logout`. `oidc.Options` loses `Problem`,
`ClientAddr`, `Source` and `Origin`; the edge `login.Options` has the three conversions with the defaults of the endpoint's chain
(client address, event source, the origin of the base URL). The route patterns move to `internal/api/login`; `oidc.LoggedOutPath` stays,
because the domain builds the post-logout redirect URI from it (R-AUTH-003). `internal/api/login` may not import `internal/api/v1`
(architecture test, R-ARCH-002).

**Rationale:** the flow keeps every assertion of the HTTP level (`test/integration/login`), and the domain level gains tests without a
server. The development agent would revisit this if a second entry point of the login appears (a command-line login that is not the
device flow), which would be a third caller of the same domain calls.

**Applied in the spec:** R-AUTH-005, R-AUTH-006, R-AUTH-013, R-AUTH-014 (no change of behavior); [login.md](../developer/login.md).

### Q-AUTH-176 · The local login is admitted before its body is read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `POST /auth/local/login` checks, in this order, the origin (R-AUTH-012), the flow-start limit of the client address
(R-AUTH-038), whether the account is usable, and only then reads the body. The order is observable: a request over the limit, or one to a
disabled login, never reaches the JSON decoder, so garbage in the body does not turn a `429` or a `403` into a `400`, and an address over
the limit does not make Quader read bodies. With the split of Q-AUTH-175 the body belongs to the edge and the limit and the account to
the domain.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The edge decodes, the domain admits and verifies in one call | `LocalLogin(ctx, in)` checks the limit and the account | One call | A bad body answers `400` before a `429` or `403`; Quader reads and parses bodies of limited addresses |
| (b) The domain offers `AdmitLocalLogin` before the body and `LocalLogin` after it (chosen) | The edge: origin check, `AdmitLocalLogin`, decode, `LocalLogin` | The observable order of the specification stays; the origin check stays at the edge, where the request is | A second public call the edge must make in order |
| (c) The domain takes a decode callback | `LocalLogin(ctx, addr, decode)` | One call, the order inside | A closure over the request in a domain call; harder to test |

**Choice:** (b). `LocalLogin` does not count the limit again: the limiter is the take form and counts every request it is asked about.

**Rationale:** R-AUTH-014 and R-AUTH-038 fix the answers, and the answers depend on the order. The development agent would revisit this if
the limiter moves to the chain as a stage, when `AdmitLocalLogin` shrinks to the account check.

**Applied in the spec:** R-AUTH-014 (no change of behavior); [login.md](../developer/login.md).

### Q-AUTH-177 · The login options ignore the session cookie

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a browser keeps `__Host-qdr_session` after its session ended (`idle_timeout`, `absolute_timeout`, an end by an
administrator). The UI then calls `GET /api/v1/auth/login-options` with it; the stage evaluated the cookie, answered `401
session_expired`, and the sign-in screen never loaded. The cookie is `HttpOnly`, so the UI cannot drop it, and every retry sent it again:
the user stayed locked out until they deleted the site's cookies (found on an installation of `v0.5.0`, 2026-11-01). The handler of the
login options does not read the principal.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The cookie is ignored on the login options (chosen) | R-AUTH-001 item 3 adds the route to where the cookie is ignored, as on `/ui/` and `/auth/` | The sign-in screen loads whatever the cookie says; the rule that an invalid credential never falls through to anonymous stays whole | One more route in the path rule |
| (b) Every `401 session_expired` clears the cookie | `Set-Cookie` with `Max-Age=0`, as at logout (R-AUTH-013) | The browser stops sending a dead cookie anywhere | A request still in flight with the old cookie clears the cookie a login in another tab has just set, and signs that user out; the login screen still fails once before the retry |
| (c) An invalid session on an always-open route counts as no credential | The stage falls through to anonymous there | Covers every always-open route | Breaks the no-fall-through rule of R-AUTH-001; the device approval would answer `credentials_required` instead of telling the UI the session ended |

**Choice:** (a).

**Rationale:** The login options are public and carry nothing that depends on who asks, so the cookie has no meaning there; ignoring it is
the smallest change that keeps the sign-in screen reachable (R-AUTH-037, Q-AUTH-19). Every other route still answers an ended session
with `session_expired`, which the UI turns into its sign-in path. The development agent would revisit (b) if the UI meets a dead cookie
on a route it cannot recover from.

**Applied in the spec:** R-AUTH-001 item 3. Code: `sessionAllowed` in `internal/auth/stage.go`.

**Revisited on 2026-11-19 by [Q-AUTH-410](#q-auth-410--whoami-takes-the-cookie-of-an-ended-session-away-every-other-route-leaves-it).**
The revisit condition was met: the UI met a dead cookie on routes it could not recover from (W-21: the visitor mode of public
content, where every request answered `session_expired` and every page showed the error). Option (a) stays; option (b) is taken for
one route only, `whoami`, and since the revision of 2026-12-15 only for the `whoami` the person's choice to go on without a session
sends, so a page's load clears nothing.

### Q-AUTH-178 · The last use of a token is recorded through a write-only buffer

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the token screens offer the filter "Not used for (days)", which sends `lastUsedBefore`. R-AUTH-031 was P1 and nothing wrote
`api_token.last_used_at`, so the filter matched every token, and the manual said so (found on 2026-11-01). The owner's rule for the
UI is that no control is offered without a working backend. The design of the write already exists: R-AUTH-031 and the table of
write-only buffers of R-ARCH-032 describe a per-replica buffer that flushes every 60 s and at shutdown, one write per token and
`granularity`; the repository activity (R-REPO-012) and the download statistics are built the same way.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Record it, as R-AUTH-031 designs it (chosen) | `token.Service` notes every successful authentication in memory; a component flushes the batch every 60 s and at shutdown with one statement | The column and the filter are useful (finding stale and leaked tokens, H-19); the code follows the pattern of `repository.Activity`; the write load is bounded by tokens, not requests | One more write path and one more component to start and flush |
| (b) Remove the filter and the column from the UI and the API | `lastUsedBefore` is refused or ignored | No write path | Gives up the only signal for stale tokens; the API parameter is in the contract (R-AUTH-028); the audit trail does not record successful uses |
| (c) Write on every authentication | An `UPDATE` per request | Exact | A write per npm request; the case R-AUTH-031 exists to avoid |

**Choice:** (a). Every successful authentication by a token, from the cache or from PostgreSQL, notes `(token ID, now, client address)`
in a map under a mutex, which is all a request does. `auth.tokens.last_used_granularity` (default `5m`, 1 s to 24 h) is the
coarsening: the `UPDATE` changes a row only when it has no last use or the new one is at least a granularity newer, so one token costs
at most one row change per granularity whatever the number of requests and replicas, and one write per token and flush at most from a
replica. A failed flush is dropped, counted in `quader_auth_lastused_flush_failures_total`, logged, and never fails a request.
R-AUTH-031 keeps its P1 label and is built ahead of its milestone; the requirement text says so.

**Rationale:** the filter, the column and the contract exist, so recording is the smaller change than removing them; and the buffer
is a pattern the code base already carries. The development agent would revisit this if the flush of a very large number of
distinct tokens (the batch is one statement with one row per token) showed up in the PostgreSQL write profile, then by splitting the batch.

**Applied in the spec:** R-AUTH-031 (build status, configuration), the table of cached and buffered state, R-ARCH-024 step 6,
[operations-and-observability.md](operations-and-observability.md) (the metric). Code: `internal/auth/token/lastused.go`,
`internal/app/wire_identity.go` (`lastUsedComponent`), the statement `IdentityTouchTokensLastUsed`.

### Q-AUTH-179 · The local administrator status names the state of the password

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `status.breakGlass` of `GET /api/v1/settings/auth` held `enabled` and `lockedUntil`. With the account enabled and no
`auth.break_glass.password_file` (Q-AUTH-33), or a rotated file that does not hold a usable password (Q-AUTH-14), every local sign-in is
refused with `403 local_login_disabled`, while the settings screen said "Enabled." (found on 2026-11-01). Since
[Q-AUTH-20120](#q-auth-20120--the-local-administrator-is-off-unless-the-configuration-turns-it-on-and-on-needs-a-password-file) the first
case cannot start, and the value `not_configured` is gone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A `passwordStatus` member with four values (chosen) | `ok`, `not_configured`, `unusable`, `not_applicable` (the account is disabled) | Names the cause so the operator knows what to fix; an enumeration the UI can switch on | One more member in a representation that is read-only |
| (b) A boolean `passwordConfigured` | `false` when no file is configured | Smaller | Does not cover the rotated file that is not usable, the other way to be locked out |
| (c) Show the problem only in the log | The start-up warning of Q-AUTH-33 exists | Nothing to add | The settings screen is where an operator looks, and the log line is gone after a rotation |

**Choice:** (a). The value is the state of this replica: `unusable` is possible after a rotation that the replica noticed, and another
replica may not have noticed it yet. The member is read-only status, part of the settings document, which the holders of `settings:read` (`admin`, `security-admin`, `auditor`) can read; it
carries no part of the password, its length or its hash. Without a login service on the replica that answers, a configured file is reported as `unusable`, because nobody checked it. The screen shows the missing password as an error with the key to set, and
the unusable one with the effect (every local sign-in refused until the file is fixed).

**Rationale:** the member answers the question the operator has when a sign-in is refused, without exposing anything that helps an
attacker: whether a password file is configured is also visible to anyone who tries the form. The development agent would revisit
this if replicas disagree often enough to need a per-replica list.

**Applied in the spec:** R-AUTH-040 (the `status.breakGlass` member), `api/openapi.yaml` (`AuthSettingsStatus`). Code:
`oidc.Service.BreakGlassPassword`, `authsettings_api.go`, `web/src/app/features/settings/auth-settings.html`.

*Amended on 2026-12-03 ([Q-AUTH-610](#q-auth-610--a-local-administrator-session-carries-the-generation-of-its-password)):* a fifth value,
`superseded`: the replica that answers holds a password another replica's newer one replaced, so every local sign-in on it is refused
while the other values said `ok`. It is read from the ledger as the sign-in reads it; the screen says what it means and, behind the
info sign, to restart the replica's pod if the rotated Secret does not reach it.

### Q-AUTH-180 · What counts as a use of a token, and whose clock writes it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTH-178 records the last use. Three details decide whether the column can be trusted. `Check` noted the use before the stage
applied the endpoint binding and read the owner's groups, so a stolen token tried on an endpoint it is not bound to moved `last_used_at`
and `last_used_addr`. The flush loop ran on its own context, which `Stop` cancelled, so a slow periodic batch in flight at shutdown could be
lost. And the time written was the replica's wall clock, so a replica whose clock runs ahead left a time that every later, correct use looked
older than.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The stage notes the use after the whole authentication; the shutdown ends the loop and waits for it; the statement caps the time at `now()` (chosen) | `NoteUse(id, addr)` on the validator, called by the stage after the binding and groups succeed; `Flush` cancels the loop and waits, the loop writes under `context.WithoutCancel` with a 10 s bound; `least(u.at, now())` | "Every successful authentication" stays true and means what the stage accepted; no batch is cancelled by the shutdown; one clock decides the order | The validator has a second method the stage asks for |
| (b) Keep noting in `Check` and undo on refusal | A decrement path | None | A buffer that must be rolled back; a refused token still races the flush |
| (c) Use the database clock only | Stamp the time in SQL | One clock | The buffer would lose the moment of the use; a flush minutes later would stamp the flush time |

**Choice:** (a). A validator that does not implement `NoteUse` records nothing (the shell profile); `Service.Validate`, which has no stage, notes
nothing either. The cap only matters for a clock that is ahead; a clock that is behind writes an older time, which is true to its own view.

**Rationale:** the stage is the only place that knows the authentication succeeded, and the statement is the only place that knows both
clocks. The development agent would revisit this if a second consumer of `Check` needed the use noted.

**Applied in the spec:** R-AUTH-031 (write strategy). Code: `internal/auth/stage.go` (`UseNoter`), `internal/auth/token/lastused.go`,
`internal/app/wire_identity.go` (`lastUsedComponent.Flush`), the statement `IdentityTouchTokensLastUsed`.

### Q-AUTH-181 · Every request waits for a shared session lookup under its own context

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: while the change log is stale the session store shares one query per cookie between concurrent requests (R-AUTH-023). The
request that started the query ran it inline on a context cut loose from its own cancellation with a 10 s bound, so it alone ignored its
deadline, while the requests that joined respected theirs. A bound of 2 s on a read of the stored locale (Q-API-184), and the deadline of
any request, did not hold for the one that happened to start the lookup.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The query runs in its own goroutine; every request, the starter too, waits under its own context (chosen) | The shared query keeps the detached 10 s bound and finishes for the others | One rule for all requests of a flight; a cancelled starter no longer holds its caller | A goroutine per started flight |
| (b) Give the starter the request context | The query is cancelled with its starter | No goroutine | The joiners fail with the starter's cancellation, the case the detached context exists to prevent |

**Choice:** (a). The query keeps running up to its own 10 s after the request that started it gave up, so the number of lookups in flight is bounded
by the database pool and not by the requests still waiting; a flood of cookies that name no session is held by the throttle of R-AUTH-038 (Q-AUTH-20122). **Rationale:** the flight is shared state, so it must not belong to one request. The development agent would revisit this if
the goroutines showed up in a profile, then with a small worker. **Applied in the spec:** R-AUTH-023 (the shared lookup). Code:
`Store.sharedFill` in `internal/auth/session/store.go`.

### Q-AUTH-182 · The endpoint token-type check belongs to the token service, and a rotation applies it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the refusal of a binding to an endpoint that does not accept the token's type (R-EP-011) was made by the API handlers and the
command, three call sites around the service. `CreateServiceAccountToken` ran it before it decided whether the caller may create the token,
so any signed-in caller learned which endpoints exist and which token types they accept from a `400` against a `403`. Rotation copied the old
scope without the check, so a personal token bound to an endpoint that takes service-account tokens only (made before the check existed), or a
service-account token after an endpoint's `token_types` changed, rotated into a token that works nowhere.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The check is in `prepareCreate`, after the scope parse; a rotation applies it to the scope it copies, refusing with `422 invalid_scope` (chosen) | One place; the handlers authorize first and the service refuses last; the old token stays valid and can be revoked | Every caller has the rule; no oracle; a rotation never hands out a token that works nowhere | A configuration change can make a rotation fail until the binding is dealt with |
| (b) The check stays in the callers | Three call sites and a second scope parse in the command | None | Order of checks per handler; the command and any new caller must remember it |
| (c) A rotation copies the scope unchecked | A configuration change never blocks a rotation | The architecture review's wish | The new token is as useless as the old one, with a new value to distribute; nothing is gained |

**Choice:** (a). No path found where a rotation is the only way out: a token whose endpoint no longer accepts its type is already unusable
there and, bound to that endpoint only, everywhere else, so refusing loses nothing; the owner revokes it and creates one for an endpoint that
takes the type. A binding to a name no endpoint carries is still left to the scope parse (it is listed as unknown, R-EP-011), as before.

**Rationale:** authorization before validation is the order of every operation (R-API-008); the service is the one place all paths share. The
development agent would revisit the rotation half if an operator needed to rotate a token across a `token_types` change, then with an
override that rebinds the successor.

**Applied in the spec:** R-EP-011 (creation), R-AUTH-030 (rotation keeps the binding while valid). Code: `Service.prepareCreate`, `Service.prepareRotate`
(`internal/auth/token`); removed: `requireEndpointTypes`, `AuthServices.ScopeOptions`, the command's second parse. Tests:
`TestR_EP_011_TheServiceRefusesABindingTheTypeCannotUse` and the order test in `TestAPIOperations`.

### Q-AUTH-183 · The stage records the last use through an input of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the stage found `NoteUse` by asserting the token validator to `UseNoter`. A validator that wraps the token service would silently stop
the recording, and the last-used time (R-AUTH-031) would freeze without an error.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An explicit `auth.Options.Uses` (chosen) | The composition root passes the token service as `Uses` next to `Tokens`; nil records nothing | A missing recorder is a wiring fact, visible in `wireAuth`, which already refuses a missing token service | Two inputs for one object |
| (b) Keep the assertion | As built | None | The silent loss |

**Choice:** (a). The shell profile, which has no database, passes none. **Rationale:** a feature that must not fail silently must not depend on a
type assertion. The development agent would revisit this if a second stage-level recorder appeared. **Applied in the spec:** R-AUTH-031. Code:
`auth.Options.Uses`, `wireAuth`.

### Q-AUTH-184 · One liveness rule for Validate and Peek, and a recovered shared lookup

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `Peek` (Q-API-184) and `checkDeadlines` each spelled out the two deadline conditions. And the shared session lookup (Q-AUTH-181) runs in a
goroutine that no HTTP server recovers: a panic in the query would end the process, where before it ended one request, and leave `f.done` open.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `entry.live(now)` for both, and a deferred recovery in the lookup goroutine (chosen) | A panic becomes a `500` internal error for every waiter, the flight ends and is removed, the next lookup starts a new one | One rule; no process crash from a lookup | A recovered panic hides a bug unless it is logged (it is, at error level) |
| (b) Leave both | — | None | A rule that can drift in two places; a crash |

**Choice:** (a). The row read of the revalidation goes through `readRow`, which a test replaces. **Rationale:** the deadline rule decides who is
signed in, so it should exist once. The development agent would revisit this if a panic ever fired in production, then to find its cause.
**Applied in the spec:** R-AUTH-010, R-AUTH-023. Code: `entry.live`, `Store.readRow`, `Store.sharedFill`.

### Q-AUTH-185 · A peek uses the session cache and does not fill it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `Store.Peek` (Q-API-184) resolved a cookie through `lookup`, which fills the session cache on a miss. The redirect of `/ui/` right after a
sign-in therefore cached the session on the replica that answered it, before any request had validated it. The cache holds a row for `auth.tokens.cache_ttl`
(15 s), and a change of the row that sends no message (the time of the last authentication, which the re-authentication check R-AUTH-011 reads) reaches
the replica only when the entry expires. The end-to-end test E1.11 ("re-authentication, logout", all three Valkey modes) changes that time in the
database and expects every replica to refuse a token creation within four seconds; it failed on the replicas whose cache the redirect had filled.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A peek reads a cached entry but a miss is read from PostgreSQL, sharing the query of concurrent peeks, and not kept (chosen) | `Store.peekLookup`; only `Validate` fills the cache | A read-only call leaves the cache as it found it, as it leaves the row; the cache holds what authenticated requests asked for | A peek of an uncached session costs a query each time (the redirect of `/ui/` happens once per page load) |
| (b) Let a peek fill the cache | As built | One query per session and TTL | The cache is filled by a request that authenticates nobody, and the row it holds can be older than the change that no message announced |
| (c) Invalidate the entry when the row changes | A message on the re-authentication write | Exact | The product writes the time only by creating a new session, which already sends the message; the case is an out-of-band write |

**Choice:** (a). The real product path is unaffected: a re-authentication creates a session and ends the old one with a message. What (a) removes is
a cache entry that no authenticated request asked for.

**Rationale:** "changes nothing" should include the cache that later decisions read. The development agent would revisit this if the redirect of `/ui/` showed
up as a hot read, then with a short cache of its own that `Validate` does not read.

**Applied in the spec:** R-UI-045 (the locale redirect reads the session without keeping it). Code: `Store.peekLookup` in `internal/auth/session/store.go`.
Test: `TestR_AUTH_023_PeekLeavesTheCacheAsItFound`.

### Q-AUTH-186 · The stage learns an API-key route from the dispatcher's own match

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTH-001 item 1 examines `X-NuGet-ApiKey` only on the API-key endpoints, and a route declares that it is one (`Route.APIKey`,
Q-ARCH-266). The authentication stage is stage 6 of the chain and runs before the router hands the request to the dispatcher, which is where the
route is matched (R-ARCH-005). The stage therefore has to learn the route before it authenticates, without learning NuGet's paths and without
importing the format layer, which sits above it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A route predicate on `EndpointRules` (`APIKeyRoute`), wired by the composition root to `Dispatcher.APIKeyRoute`, which runs the dispatcher's own steps up to the match: the endpoint's surface, the prefix, the key shape, the clean path, `Format.Match` (chosen) | The stage asks the question only when the answer decides a credential: a token-shaped value in the header, or a session cookie the path rule would accept | Format-neutral; one matcher, so the stage and the dispatcher cannot disagree on the route; the pattern of `PublicRoute` for the management API; a request without the header pays nothing | A request with a token-shaped key is matched twice (once for the stage, once to serve it) |
| (b) The stage pre-matches NuGet's publish paths itself | A list of path shapes in `internal/auth` | No new seam | A second route table in the wrong layer that drifts from the routes (the reason Q-ARCH-266 rejected a path list) |
| (c) Authenticate inside the dispatcher for format routes, after the match | The dispatcher calls the stage | One match | Two places authenticate; the rate limits of step 7, which run before the dispatcher, bucket a package request by the principal of stage 6 (R-ARCH-005, [api-and-ui.md](api-and-ui.md)) |
| (d) Examine the header on every `/api/<format>/` request | No route knowledge | Simplest | Contradicts R-NUGET-012 ("only there"): a token in the header would become a credential on downloads and documents no client sends it to |

**Choice:** (a). The predicate is answered once per request at most (`routeAnswer` in the stage). It ignores the repository: whether the key names a
repository of the format is decided after authentication, as on every route, so a key on a push to a repository of another format is validated and the
request then answers `404`. A format without an API-key route costs a map lookup; a replica without the format host (the shell profile) has no predicate.

**Rationale:** the route's declaration is the one fact, and the dispatcher is the one place that turns a request into a route; asking it keeps both true.
The development agent would revisit this if the double match of a push showed in a profile, then by handing the matched route from the chain to the
dispatcher instead of matching again.

**Applied in the spec:** R-AUTH-001 item 1, R-AUTH-033 (the API-key rule), R-NUGET-012, R-ARCH-005 step 6, Q-ARCH-266 (its revisit). Code: `auth.EndpointRules.APIKeyRoute`, `auth.Options.APIKeyHeader`,
`auth.HeaderAPIKey`, `Stage.apiKey` in `internal/auth/stage.go`, `Dispatcher.APIKeyRoute` in `internal/api/dispatch/dispatcher.go`, `App.apiKeyRoute` in
`internal/app/wire_identity.go`. Tests: `TestR_AUTH_033_TheAPIKeyRule`, `TestR_NUGET_012_TheRouteIsAskedOnlyWhenACredentialDependsOnIt`,
`TestR_NUGET_012_TheDispatcherNamesTheRoutesThatTakeTheAPIKey`, `TestR_AUTH_033_TheAPIKeyOnARunningReplica` (`test/integration/apikey`).

### Q-AUTH-187 · The session cookie is refused on an API-key route by its declaration, not only by its method

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-012 says the cookie is accepted for `GET` and `HEAD` only and never on API-key endpoints, because a cross-site form can send `POST`,
which is the relist method. The path rule of R-AUTH-001 item 3 already ignores the cookie for every unsafe method on `/api/<format>/`, and NuGet's
API-key routes are `PUT`, `DELETE` and `POST`. Nothing ties the second sentence to the first: a format may declare `APIKey` on any method.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Rely on the method rule | As built before | No code | "Never on API-key endpoints" holds by NuGet's choice of methods, not by a rule; a later route breaks it silently |
| (b) The stage refuses the cookie on a route that declares the key, whatever the method (chosen) | The cookie branch asks the route predicate of Q-AUTH-186 once a cookie the path rule accepts is present | The sentence of R-NUGET-012 is a rule of the stage; a test covers a `GET` that declares the key | A browser `GET` with a cookie on a package route costs one route match |
| (c) `Register` refuses `APIKey` on a safe method | A contract check | Caught at start | A check in the format contract for a rule of the stage; it does not express "never" |

**Choice:** (b). The `POST` relist with only a cookie answers `401` either way; (b) keeps it so for any route a format declares.

**Rationale:** the rule should be where the credential is selected. The development agent would revisit this if browser downloads of package routes
showed the extra match in a profile, then with (c) instead.

**Applied in the spec:** R-AUTH-001 item 3, R-AUTH-033, R-NUGET-012 (session cookie). Code: `Stage.Authenticate` in `internal/auth/stage.go`. Tests:
`TestR_NUGET_012_NoSessionCookieOnAnAPIKeyRoute`, `TestR_NUGET_012_ASessionCookieIsNoCredentialOnAnAPIKeyRoute` (`test/integration/apikey`).

### Q-AUTH-188 · The write cases of E1.11 each get a token of their own, and a guard holds them to the write budget

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the cases R-API-014 and R-API-052 of `TestE1_11Scatter` (E1.11, set `access-long`) sent their writes with one
administrator token. The write class of [api-and-ui.md](api-and-ui.md) R-API-016 admits 50 requests per token in a sliding
window of 5 s, and a refused request counts as well. R-API-014 sends 18 writes: the create, 15 replays, the reused key and the
cleanup. R-API-052 sends 41: the create, 24 patches, three blocks of a repository with three uploads and its delete, and the
cleanup. That is 59 writes in about 5 s. A sleep of 150 ms per patch was meant to pace them; its comment still described the
token bucket that [Q-API-3](api-and-ui.md#q-api-3--cluster-wide-rate-limiting) replaced. On kind (commit 42f7a1d), two of five
runs of the two cases alone ended in a 429, on `patch v22` and on `create repository`. In the full set, the refused writes also
left the token without budget for the `unlock` of R-AUTH-042. CI had not hit it, because R-API-052 took 4.8 to 6.7 s there.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Pace the writes below the window | A sleep after every write of both cases, at least 100 ms, so that no 5 s holds more than 50 | One token | The pace has to be sized to every write of the case and to the window: the 150 ms covered only the patches, so the 59 writes fit into one window on a fast cluster. A later change of the class or of the case breaks it silently, and only in some runs. It also slows a case whose point is "at once" |
| (b) A token per case, and a guard of the token's write budget (chosen) | Each case mints its own administrator token (`freshAdmin`). `withWriteBudget` reads `q` and `w` of the member `"write"` of `RateLimit-Policy` from the answers and fails the write that would be the token's 51st before it is sent | 18 and 41 are both under 50, so no window can refuse a write of either case at any pace. A case that grows past the budget fails on every run, with a message that names the budget, instead of failing some runs with a 429 | Two more token creations and deletions. The guard counts every write of the token, not those of one window, so it is stricter than the limiter |
| (c) Wait out a 429 with `Retry-After` and repeat the write, as `walkRetry` does for reads | A retry in the cases | Robust | It hides that a case overruns the budget, and a repeated write muddles the replay case of R-API-014, which counts its replays |
| (d) Raise the write class in the dev profile | A higher `api.rate_limits.write` | No test change | E1.8 tests the product's defaults on the same profile, and the access-long set runs on CI with the values a customer gets |

**Choice:** (b). The 150 ms sleep and its comment go. The guard takes the smallest `q` it reads, because with Valkey stopped a
replica names its own share of the budget (R-ARCH-034).

**Rationale:** the budget is a fact that the product publishes on every answer, so the test can read it instead of guessing a
pace. A case that stays within one window's budget does not depend on the runner. The development agent would revisit this if a
case needs more writes than one window admits. The case would then be split over tokens; a guard that counts per window would
depend on the pace again.

**Applied in the spec:** none (R-API-016 is unchanged). Code: `writeBudget` and `withWriteBudget` in
[m1_env_test.go](../../test/e2e/m1_env_test.go), `TestE1_11Scatter` in [e1_11_scatter_test.go](../../test/e2e/e1_11_scatter_test.go).
Evidence (kind, 2026-11-02, e0c2cfa plus this change):
- With the guard on the old structure (one token for both cases), R-API-052 failed before the 51st write on the token, at
  `patch v22`. This was run once; the count does not depend on the pace, so every run fails there.
- With a token per case, `make e2e SET=access-long` was green three times in a row: 56 tests and subtests, 822 to 961 s.
- Without the sleep, R-API-052 took 0.8 to 1.4 s and R-API-014 0.2 to 0.3 s. On one token, those writes would all have fallen
  into one window.

### Q-AUTH-79 · How the end-to-end tests drive the browser login of E1.1 and disable the local administrator

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E1.1 and R-AUTH-042 need browser logins through the Ingress against the test IdP, 50 of them in one run, each
possibly with its start, its IdP page and its callback on three different replicas, and the local administrator disabled
and enabled again (R-AUTH-014). The harness of the dev profile has Go, kubectl and k6, no browser.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Playwright | A real browser drives the IdP's page | The page is really rendered; one tool for E1.1 and R-UI-047 | A Node toolchain and browser binaries in the e2e job; 50 logins in a browser take minutes; the UI screens R-UI-047 uses are still being built |
| (b) An HTTP client with a cookie jar | The Go test follows the redirects by hand, posts the IdP's login form (found by its form id) and keeps the cookies | No new tool; every redirect, the PKCE parameters, the cookies and the replica of each hop are visible to the test; fast | The IdP's page is parsed, not rendered, so a change of the IdP's theme can break it; it proves no JavaScript |
| (c) A fake IdP | As in test/integration/login | Fully controlled | It is not Keycloak, and E1.1 names Keycloak |

**Choice:** (b) for E1.1 and R-AUTH-042; (a) stays the tool of R-UI-047, whose journeys come with the screens
(`TestE1_11Journeys` runs `web/e2e` when it exists).

The local administrator is disabled the way an operator does it, with `auth.break_glass.enabled: false`, delivered as the
environment key `QUADER_AUTH_BREAK_GLASS_ENABLED` on the `web` Deployment (a rolling restart without a migration Job); the test
removes the variable again, whatever happens.

**Rationale:** The criteria are about what the replicas do with the flow, which (b) observes directly. The revisit
condition is a Keycloak change of the form markup, or the first UI journey that needs the IdP's page rendered.

**Applied in the spec:** none; [../developer/e2e.md](../developer/e2e.md#m1-tests) records the method.

### Q-AUTH-151 · Token scope patterns are validated by the authorization validators

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-024 says a malformed scope answers 422 `invalid_scope`. The scope validation checked only length and control characters, so a
malformed repository selector, package pattern or path pattern was stored and admitted nothing, silently.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A pattern grammar in the token package | Its own copy | No dependency on authz | A second grammar |
| (b) The validators of `internal/authz`, wired by the composition root (chosen) | `ScopeOptions.Pattern` calls `authz.ValidateSelector`, `ValidatePackagePattern`, `ValidatePathPattern`; `ScopeOptions.Action` and the system items come from `authz.Actions()` and `authz.Capabilities()`; the length limit is the one of R-AUTHZ-005 | One grammar, one list, one limit | A scope option that must be wired |

**Choice:** (b). A duplicate create of a user, group or service account answers 409 `already_exists` (Q-API-136).

**Rationale:** the rules that apply a scope judge it. The development agent would revisit this if token scopes get a syntax of their own.

**Applied in the spec:** none (R-AUTH-024 and R-AUTH-025 already say it).

### Q-AUTH-189 · The rules of a project service account are checked in the creating transaction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Superseded in part by [Q-AUTHZ-209](authorization.md#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones): a project's service account is named within the project without the prefix, so the checks `project_prefix_required` and `name_reserved_by_project` and the window of H-399 go; the project comes from the path of the project's routes, not from a `project` member.

Context: Q-AUTHZ-169 and Q-AUTHZ-176 give a project service account its project and a name that starts with the project's key; a global account takes no such name.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The manager checks them in the transaction that inserts the account, with the project row locked `FOR SHARE` (chosen) | `bindProject` reads the project, refuses an unknown one (422 `unknown_project`), a name without the prefix (422 `project_prefix_required`) and, for a global account, a name that a project's key and a hyphen start (422 `name_reserved_by_project`); a deletion of the project waits for the transaction | One place for the API, the command and every other caller; no window between the check and the insert | A global account and a project whose key and hyphen start its name, created at the same instant, can both succeed: the account's check reads the project keys and the project's check reads the account names, and the two share no lock (H-399, closed by Q-AUTHZ-209) |
| (b) The API handler checks | The handler reads the project first | Closer to the request | The command and the tests bypass it; the project can go between the read and the insert |

**Choice:** (a). An administrator of a project must send `project` and cannot create a global account (403 `forbidden`); the audit events of an account (`serviceaccount.*`) and of its tokens (`token.created`, `token.revoked`) carry `project`.

**Rationale:** the trigger `AI003` is the backstop of the schema, the manager is the contract of the code. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-020. Code: `internal/auth/principal/serviceaccounts.go`.

### Q-AUTH-190 · A project administrator issues, sees and revokes the tokens of its project's accounts through the token service's own rule

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Superseded in part by [Q-AUTHZ-208](authorization.md#q-authz-208--four-project-roles-reader-developer-maintainer-owner): the Owner of the project issues, sees and revokes these tokens, with the same bounds; the switch `managePolicies` and the answer `project_switch_off` go.

Context: Q-AUTHZ-177 lets a project administrator issue a token for a project service account and bounds it. Open: where the bound lives, and what the list, the read and the revocation show.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A flag of the create request, the check in the token service; visibility by the owner's project (chosen) | `CreateRequest.Delegated` makes a scope with `admin: true` or a `system` item a 422 `invalid_scope`; `Admin` stays false, so a lifetime of "never" is refused and the maximum applies; `GET /tokens`, `GET /tokens/<built-in function id>` and `DELETE /tokens/<built-in function id>` admit an administrator of the owner's project; a rotation does not; `owner=sa:<name>` of an account it does not administer is forced to the caller's own tokens as for any caller | Every caller of the service has the rule; no new setting | The rotation of such a token stays with an administrator or the account itself |
| (b) The handler alone | The API checks the scope | Smaller change | The command and the tests could issue a token the rule forbids |

**Choice:** (a). A caller that may not issue gets the same 403 `forbidden` whether the account exists or not; an administrator of the account's project with `managePolicies` off gets 403 `project_switch_off`.

**Rationale:** the account holds repository rights only, so its token carries no more; the rotation stays out because it would let a delegate extend a token beyond what it issued. The development agent revisits it when an installation wants delegates to rotate. The token's own rotation is closed by [Q-AUTH-192](#q-auth-192--a-token-a-project-administrator-issues-is-not-self-rotatable).

**Applied in the spec:** R-AUTH-020, R-AUTH-027, R-AUTH-028, R-AUTH-029. Code: `internal/auth/token/service.go`, `internal/api/v1/tokens_api.go`.

### Q-AUTH-191 · A project service account joins no group, in the code and in the schema

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-175 refuses a project service account as a group member (422 `project_account_not_groupable`); the trigger `AI002` is the backstop.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The membership writer refuses it before the insert, and the trigger's SQLSTATE is mapped to the same answer (chosen) | `changeMembers` asks whether a service account to add has a project; `postgres.IsState(err, "AI002")` turns the trigger's refusal into the same 422 | Every path that adds a member (create group, patch members) answers the same; a path added later is caught by the schema and answered, not a 500 | One helper in the postgres package |
| (b) The trigger alone | The insert fails | Less code | A 500 for a rule the client can fix |

**Choice:** (a).

**Rationale:** the rule has two enforcers so that neither a code path nor a manual SQL write can bring a global group's grants to a project account. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-018, R-AUTH-020. Code: `internal/auth/principal/groups.go`, `internal/meta/postgres/sqlstate.go`.

### Q-AUTH-192 · A token a project administrator issues is not self-rotatable

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-177 bounds a token a project administrator issues by the installation's maximum for service-account tokens, and Q-AUTH-190 keeps the rotation from the delegate. The security audit of phase 5a found that the create still passed `selfRotatable`: the token service did not refuse it, and `POST /tokens/current/rotate` gives each successor the original lifetime (R-AUTH-030), so the partner holding the token renews it for as long as it keeps rotating, beyond any end the project administrator set and without the switch `managePolicies`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse `selfRotatable: true` for a delegated create (chosen) | 422 `validation_failed` with `/selfRotatable` (`invalid_value`) in the token service, beside the scope rule of Q-AUTH-190; `false` and an omitted member are accepted | One check where the other delegated rules are; every caller of the service has it; the token's end is the one issued | A partner rotates its secret by asking the project administrator for a new token |
| (b) Allow it, and cap every successor at the end of the token the project administrator issued | The lineage carries the first token's expiry as a ceiling | Secret hygiene without extension | A ceiling stored per lineage, read by every rotation; more than this phase needs |
| (c) Ignore the member for a delegated create | The token is created without it | No error for the client | A request that says one thing is silently stored as another |

**Choice:** (a). An administrator of Quader still issues self-rotatable tokens for any account (R-AUTH-030).

**Rationale:** Q-AUTHZ-177 says the token lives at most the cap, and the derivation rule of R-AUTH-027 already forbids a token to outlive what issued it; self-rotation is the one path that extends a lifetime, and its holder here is the partner, not the project administrator. The development agent revisits (b) when a project asks for rotating partner credentials.

**Applied in the spec:** R-AUTH-027 (the paragraph on tokens of a project administrator). Code: `internal/auth/token/service.go` (`checkDelegated`).

### Q-AUTH-193 · The key and the hyphen alone are no project name, and the schema's refusal answers 422

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Superseded by [Q-AUTHZ-209](authorization.md#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones): a project's service accounts and repositories carry no prefix of the project key, so there is no prefix to complete and `AI003` no longer checks one.

Context: the trigger `AI003` of migration `00019_projects.sql` refuses a project service account whose name is the key and the hyphen alone (`web-`), while `bindProject` only asked for the prefix. Such a create passed the code's check, failed in the trigger and, with `AI003` unmapped, answered 500; the UI prefills `web-`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The code asks for at least one character after the hyphen, and `AI003` is mapped to the same 422 (chosen) | `bindProject` refuses `len(name) == len(key)+1` with 422 `project_prefix_required`; the insert's `AI003` answers the same through `postgres.IsState`, as `AI002` does (Q-AUTH-191) | The code and the schema state one rule; a path that misses the check answers 422, not 500 | — |
| (b) Map `AI003` only | The trigger decides | One change | The code states a weaker rule than the schema |
| (c) Accept `web-` and relax the trigger | The prefix alone suffices | Shorter names | A name that tells nothing but the project; the trigger changes in a new migration |

**Choice:** (a). The repository key of a project administrator's create follows the same rule (`internal/repository/project.go`), so the three names of a project read alike.

**Rationale:** a name in a project's space names something in it. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-020 (the name rule). Code: `internal/auth/principal/serviceaccounts.go` (`bindProject`, `prefixRequired`, `createServiceAccount`).

### Q-AUTH-194 · The e2e sign-ins wait out the local administrator rotation hold

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the internal-secrets-operator rotates `quader-break-glass` every 24 h on the dev cluster (`iso.gtrfc.com/rotate: 24h`); for `login.break_glass.rotation_hold` (2 m) after the replicas notice the new file, the local login answers 503 `break_glass_rotating` with a `Retry-After` (R-AUTH-014, Q-AUTH-14). A `TestE1_11Journeys` run on 2026-11-02, two minutes after a rotation, failed `01-sign-in` and `02-repository-and-files` at the local administrator sign-in. A fresh cluster in CI never meets the window.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The sign-in helpers wait for the `Retry-After` and ask again (chosen) | One Go helper (`test/e2e/rotationhold`, used by `browser.localLogin`) and one Playwright helper (`submitLocalForm` in `web/e2e/support.ts`, used by every local sign-in) retry on 503 with the code `break_glass_rotating` only, for at most 3 m in total, then fail with a message that names the hold | The designed answer is honoured where it is met; a manual rotation, or a rotation that falls into the middle of a run, is covered too; the operator's rotation stays a live exercise of R-AUTH-014 | A run inside the hold takes up to 3 m longer |
| (b) Take the rotation out of the dev profile (no `rotate`, or an interval of days) | The window shrinks or goes away | No wait in the tests | A window of days is still met once; without a rotation nothing exercises the operator path of Q-AUTH-14 on the dev cluster; the profile no longer resembles an installation that rotates |
| (c) Both | The helper and a longer interval | The wait is rare | Two mechanisms for one cause; the interval buys nothing the helper does not already give |
| (d) Wait once in the global setup | Probe before the first journey | One place | A hold that starts during the run (the 24 h rotation can) is still met; the probe needs a login or counts a failed credential |

**Choice:** (a). The interval of 24 h stays as it is.

**Rationale:** the 503 is the contract of R-AUTH-014, and `Retry-After` is how a client is told when to ask again; a test client that honours it exercises that contract instead of avoiding it. The retry is not a blind one: only 503 with `break_glass_rotating` is waited for, the wait is bounded by the 2 m hold plus a minute, and every other answer (401, 429 `break_glass_locked`, 503 `server_busy`) reaches the test's own assertion unchanged. The development agent revisits (b) when the waits cost more than a minute per run on a cluster that rotates daily.

*Amended on 2026-12-03 ([Q-AUTH-610](#q-auth-610--a-local-administrator-session-carries-the-generation-of-its-password)):* the hold is gone;
the helpers now wait out the same answer of a replica that still holds the replaced password, until its kubelet delivers the new one.
The package is `test/e2e/rotationwait`, the Playwright cap `rotationWaitCapMs`.

**Applied in the spec:** R-AUTH-014 and Q-AUTH-14 are unchanged. Code: `test/e2e/rotationwait/rotationwait.go` (`Wait`, with `rotationwait_test.go`), `test/e2e/m1_env_test.go` (`localLogin`), `web/e2e/support.ts` (`submitLocalForm`, `signInLocal`), `web/e2e/tests/01-sign-in.spec.ts`. Documentation: [e2e.md](../developer/e2e.md#the-local-administrator-rotation), [local-profile.md](../developer/local-profile.md).

### Q-AUTH-195 · Any authenticated caller reads an avatar

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the UI shows the avatar of other users: in the member lists of groups and projects, in the user list of an administrator, next to an audit row. The avatar is personal data a user chose to publish inside the installation (R-API-055).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every authenticated caller: a user, a service account, a CI token (chosen) | `x-quader-permission: authenticated` | The UI shows any user it can list; no capability to hold for a picture; consistent with the user's name, which an authenticated caller can read where it is shown | An image of a user is readable by every principal of the installation, a service account included |
| (b) The user and holders of `identities:read` | The picture follows the user record's permission | Narrower | A member list a project Owner can read would show broken images; the capability is for the administration of identities, not for display |
| (c) Anonymous too when anonymous access is on | `publicSwitch` | Works on a public instance | An anonymous reader learns pictures of users it cannot otherwise see; the digest is unguessable but the picture is personal |

**Choice:** (a). An anonymous caller gets `401`, also with anonymous access on. The route answers only for a digest that some avatar names (Q-API-207). The rule is a user's image's alone: the picture of a project or a repository follows its owner's own read ([Q-API-620](api-and-ui.md#q-api-620--the-picture-of-a-project-or-a-repository-is-read-under-its-owners-own-rule)). The image is in the user record of anyone allowed to read that record, and the pictures themselves are rendered wherever the UI shows a name.

**Rationale:** whoever can sign in to an installation sees the people in it. The development agent revisits this if the owner wants a per-user setting to hide the avatar (today a user cannot hide it from other users: H-559).

**Applied:** R-API-055 (Who); `api/openapi.yaml` (`getUserAvatarImage`: `x-quader-permission: {authenticated: true}`). Test: `TestR_API_055_AvatarLifecycle`.

### Q-AUTH-196 · A user sets and removes only their own avatar, an administrator removes any

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: an avatar is the user's own choice, and an image can be unwelcome (R-API-055); somebody has to be able to take it down.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A user sets and removes their own; the holder of `identities:write` removes another's; nobody sets another's (chosen) | `PUT`/`DELETE /users/me/avatar` for users and the local administrator; `DELETE /users/{username}/avatar` for `identities:write` | Moderation without impersonation: an administrator cannot put a picture into another person's profile; the permission is the one that already edits profile data (`PATCH /users/{username}`) | A pre-provisioned user who has never signed in has no avatar to remove, and an administrator cannot give one |
| (b) An administrator can also set | `PUT /users/{username}/avatar` | Provisioning with pictures | A picture that the person never chose, under their name |
| (c) No removal by others | A user removes their own | Smaller API | Content nobody but its owner can take down; the owner could be gone |

**Choice:** (a). Service accounts and CI tokens answer `403`: they have no user record. The local administrator is a user and may set one. Removal by an administrator is recorded with `details.source` `admin`; the user's own with `self` (Q-AUTH-197). The permission for another user's avatar is `identities:write`, which the role `admin` holds.

**Rationale:** the avatar is a member of the profile; the rule for the profile (an administrator corrects, the user is not asked) is kept for removal, and extended by no more than the harm requires. The development agent revisits this when SCIM provisioning (R-AUTH-039) is built and an avatar URL arrives from a directory.

**Applied:** R-API-055 (the endpoint table, Who); `api/openapi.yaml`; `internal/api/v1/avatar_api.go` (`ownAvatar`, `RemoveUserAvatar`). Tests: `TestR_API_055_AvatarLifecycle`, `TestR_API_055_AvatarRefusals`.

### Q-AUTH-197 · Setting and removing an avatar are two identity events without image bytes

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: R-OPS-016 requires every change of a user to be an audit event written with the change. An avatar is a member of the user's profile, set by the user and removed by the user or an administrator.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `user.avatar.set` and `user.avatar.removed`, category identity, transactional, no journal entry (chosen) | Two new types in `internal/audit/events_identity.go`; `details` `source` (`self`, `admin`), `sha256`, and `size` for a set | The log says who removed whose picture, and which; filterable by type | Two more types in the registry |
| (b) `user.updated` with `fields: ["avatar"]` | One type | No new type | The event schema of `user.updated` has `source` `jit`, `admin`, `scim`, `dormancy`, `admin-cli`: a user's own change has no value; a moderation cannot be told from a profile correction without a reading of `fields` |
| (c) No event | A picture is cosmetic | Nothing to write | An administrator's removal of a user's picture would leave no trace |

**Choice:** (a). The event is written in the transaction that changes `avatars` (`RecordTx`), so a change has its record or fails (R-OPS-015). The upload of the image the user already has records nothing, because nothing changed. No event holds image bytes; the digest names the object. Neither type carries the journal flag: removing a picture takes no access away.

**Rationale:** a distinct pair keeps `user.updated` meaning what its schema says, and the catalog is the place an auditor looks. The development agent revisits this when the log of avatar changes is read by a moderation workflow that wants the declared content type or the rejected uploads (a refused upload records nothing today).

**Applied:** [operations-and-observability.md](operations-and-observability.md) R-OPS-016; the event table of R-AUTH-041; `internal/audit/events_identity.go`; `internal/avatar/store.go` (`recordSet`, `record`); README (Audit event types). Test: `TestR_API_055_AvatarLifecycle`.

### Q-AUTH-198 · A disable or deletion journals every token it revokes, and clearing auto-join is journaled

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: a security review of the revocation journal (R-HA-054) found two identity changes that removed access without an entry.
A user or service account disabled with `revokeTokens`, or deleted, lost its tokens in one statement and journaled only the
principal: the replay disabled the restored principal, and an administrator who enabled it again brought its tokens back, a leaked
one included. Clearing a group's `autoJoin` (R-AUTH-019) journaled nothing, so after a restore every user created later joined the
group, and its grants, again.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One `token.revoked` with its entry `{tokenId, reason}` per revoked token, as `DELETE /users/{u}/tokens` and the deletion of a Bastion registration already write, the events and their journal rows inserted in batches of 500 (`audit.RecordAllTx`); `group.updated` carries the flag before and after on every update and is replayed by the update rule, which clears the flag and never sets it (chosen) | The token entries are the ones every revocation writes, so one handler replays them all; the audit trail lists every token a disable ended; the flag follows the precedent of the anonymous switch (Q-AUTH-18) | No new event; a revoke-all costs the same handful of statements for one token and for thousands (`TestR_AUTH_016_ADisableCostsTheSameStatementsForOneTokenAndForThousands`: 14 against 18) | A disable of a principal with many tokens writes as many audit rows; every group update ships a journal object, a few hundred bytes |
| (b) The entry of `user.disabled`, `serviceaccount.disabled` and the deletions lists the revoked token IDs; the replay revokes them | One journal object per change | A second replay path for tokens; the list is bounded by the object's 4 MiB cap, not by the data; the audit trail keeps only a count |
| (c) One `token.revoked` per token written one statement at a time | The code of `RevokeAll` as it was | Three round trips per token inside the transaction that holds the principal's lock |
| (d) A dedicated event for clearing auto-join | No journal object for a description change | One more event name for one flag, beside a `group.updated` that already names `autoJoin` in `fields` |

**Choice:** (a). Every revoke-all of a principal goes through `principal.RevokeAllTokensTx`, and every `token.revoked` through
`principal.RecordTokensRevoked`, the token service's included; a user's deletion now revokes its tokens before the row goes, as a
service account's did. The flag's comparator is `false` < `true`: a cleared flag is `applied`, a set flag `skipped` whatever the
forged before-state says, so case 3 of the update rule cannot occur. The name and description of a group are not replayed.
**Rationale:** the token entries close the gap with the mechanism that already exists, and the batch keeps the change's cost flat. A
producer that always supplies the flag cannot drop the narrowing by a bug. The development agent revisits (b) if the audit table's
growth from mass revocations becomes a retention problem.
**Applied:** R-AUTH-019, the journal table of R-AUTH-041, R-HA-054 table; `internal/audit/event.go` (`BatchRecorder`, `RecordAllTx`),
`internal/audit/recorder.go`, `queries/audit.sql` (`InsertRevocationOutbox` takes a batch), `internal/api/v1/audit_source.go`,
`internal/auth/principal/token_events.go`, `manager.go`, `serviceaccounts.go`, `groups.go`, `journal_replay.go`,
`internal/auth/token/revoke.go`, `bastion.go`, `internal/bastionmain/feed.go` (`group.updated` yields no feed entry).

### Q-AUTH-199 · A token whose scope does not inherit sees, revokes and rotates only itself and the tokens derived from it

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the token operations admitted the owner of a token by ownership alone. `DELETE /api/v1/tokens/{id}` revoked any
token of the caller's principal, `POST /api/v1/tokens/{id}/rotate` rotated any PAT of the owner (and a SAT of the same
account) whose scope was within the presenting token's, and `GET /api/v1/tokens` and `GET /api/v1/tokens/{id}` showed
every token of the owner with its description, scope and `lastUsedAddr`. None asked whether the presenting token's scope
inherits, so a token made for one repository could end its owner's other credentials, replace one of them with a value
only its holder knows (a rotation ends the old value after the overlap), and learn from which addresses the others are
used, which Q-API-214 closes for the session list. Q-API-214 closed the operations on the owner's account with a route
attribute; these four need the record of the target (whose token, derived from which), so a route attribute cannot
express their rule. The rule belongs to R-AUTH-028 to R-AUTH-030, so it is recorded on this page.

Which tokens a narrowed token reaches:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Its line: itself and the tokens whose `derived_from` chain leads to it or to one of its rotation predecessors (its `rotated_from` chain); another token of the owner needs a session, an inheriting token, or the capability that admits any owner's token (chosen) | One read of the chains (`IdentityTokenDescendsFrom`, `token.Service.DescendsFrom`) where the owner path admits the caller; the list filtered by the same chains in SQL (`ListFilter.Line`) | Without the predecessors it is the set the token's own revocation ends with it (the cascade of R-AUTH-029); the predecessors add what the token it replaced minted, which a successor may reach because a rotation keeps the scope unchanged, so a self-rotating token does not lose the children it made for a job; a token that minted a child still sees, ends or renews it | A narrowed token cannot clean up a sibling it did not mint; the owner signs in for that. The line is wider than the revocation cascade by the predecessors' children: revoking the successor does not end them, revoking the predecessor does |
| (b) Itself only | No lineage read | The smallest reach | A script that derives a short-lived child for a job cannot revoke it after the job, although revoking itself would end the child anyway |
| (c) The owner-rights rule of Q-API-214: a narrowed token is refused on every token but the presenting one | The same rule as the profile operations | One rule | As (b); and the rotation of a child, which the derivation rule already bounds, would be lost |
| (d) Bound only the rotation | Rotation is the path that hands out a new value | Smallest change | A leaked narrowed token still ends and reads every other credential of its owner |

How a token outside the line answers:

| Option | What it means | For | Against |
|---|---|---|---|
| (e) 404, as a token the caller may not see, on the list, the read, the revocation and the rotation (chosen) | The line is part of `visible`; the list leaves the others out | R-AUTH-028 already answers 404 for a token the caller may not see, so token IDs cannot be enumerated; one answer for all four operations, so a revocation does not tell what a read hides | A client cannot tell "not yours to touch" from "does not exist" |
| (f) 403 `forbidden` on the revocation and the rotation, the token readable | The first build of this decision | A precise refusal | Contradicts R-AUTH-028 once the read is narrowed: a 403 on `DELETE` would reveal a token that `GET` answers 404 for |

**Choice:** (a) with (e). A token is narrowed when its scope does not inherit the owner's rights (`inherit: false`, also
with `admin: true`); the rule applies where the owner path admits the caller, so a target owned by another principal is
decided as before (`tokens:read` or `tokens:revoke` through the decision point, an Owner of the account's project). A
narrowed token whose scope holds `tokens:read` sees, and one whose scope holds `tokens:revoke` revokes, its owner's tokens
as it does anyone's: the capability is named by its scope, and `DELETE /api/v1/users/{username}/tokens` would reach them
anyway. A rotation has no such way in: a token outside the line that the caller sees through `tokens:read` answers 403
`forbidden`, which reveals nothing the read did not; a narrowed SAT of an account with the administrator role whose scope
has `admin: true` rotates a sibling as an administrator, without the derivation limits, as an administrator's session
would. The line follows `derived_from` downwards from the presenting token and from each of its rotation predecessors:
a token keeps what it created across its own rotations (a successor carries the identical scope), a predecessor itself is
not part of the line (it ends with its overlap), and a token of the line rotated through an inheriting token leaves it,
because the successor is derived from the rotating token (Q-AUTH-89); rotated through a session it stays, because there is
no presenting token and the successor keeps the predecessor's `derived_from`. When an inheriting token rotates a token of
the line and the successor goes to another holder, the predecessor's children are reachable by both, through the line and
through the successor's predecessor; they keep their scope, so this widens who holds them, not what they can do. A chain the retention task cut ends at the
missing row, so the answer fails closed. `GET /api/v1/tokens/current` and `GET /api/v1/auth/whoami` show the presenting
token itself and are not affected.

**Rationale:** the scope is a promise that a token does only what it was made for; reading, ending or replacing the
owner's other credentials is not that, and what belongs to a token is what it minted, the set the revocation cascade
already defines, together with what its rotation predecessors minted, which it holds with the identical scope. The development agent
would revisit (b) if a derived token turns out to be handed to parties the parent's holder should not be able to stop.

**Applied:** R-AUTH-024 (operations on the owner's account), R-AUTH-028 (visibility, acceptance), R-AUTH-029 (table,
the line, acceptance), R-AUTH-030 (table, acceptance); `queries/identity.sql` (`IdentityTokenDescendsFrom`, the `line_root`
filter of `IdentityListTokens`), `internal/auth/token/revoke.go` (`Service.DescendsFrom`), `internal/auth/token/service.go`
(`ListFilter.Line`), `internal/api/v1/tokens_api.go` (`inLine` in `visible`, `ListTokens` and `rotationParent`),
`api/openapi.yaml` (`listTokens`, `getToken`, `revokeToken`, `rotateToken`), [tokens-and-credentials.md](../security/tokens-and-credentials.md).
Tests: `TestR_AUTH_028_ANarrowedTokenSeesItselfAndItsDerivedTokensOnly` (a token that leaves the line, a cut chain),
`TestR_AUTH_029_ANarrowedTokenRevokesItselfAndItsDerivedTokensOnly`, `TestR_AUTH_030_ANarrowedTokenRotatesItselfAndItsDerivedTokensOnly`
(the line across a self-rotation, a narrowed SAT with `tokens:read`, an administrator account's `admin: true` SAT).
### Q-AUTH-205 · `user.updated` carries the pending identity links it removed, and the replay removes them

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: F-72. `PATCH /api/v1/users/{username}` with `identities` removes the pending links it leaves out
(`IdentityReplaceIdentities` in `UpdateUser`). An administrator removes one when the provider's account of that username is
someone else. `user.updated` carried no entry, so after a restore the link was back, and the first login at that provider whose
claims carry the username took the user over (R-AUTH-007, pending link).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Flag `user.updated`; every update carries `pendingLinksRemoved`, empty when it removed none (chosen) | The statement that removes the links returns their providers; the replay deletes the pending link of each | The precedent of Q-AUTH-18 and Q-AUTH-198: a type that cannot be written without its entry cannot drop a narrowing; one event | Every profile change ships a journal object of a few hundred bytes |
| (b) A dedicated `user.identity.removed` | Only removals | No empty entries | One more event name beside a `user.updated` that already names `identities` in `fields` |
| (c) Not journaled | — | — | The takeover after a restore stays |

**Choice:** (a). The replay never removes a linked identity: the live change cannot either, and removing one would lock a user out
whom the entry does not name.
**Rationale:** the removal is the narrowing, and replaying it by provider on the user's ID cannot widen anything. The development
agent would revisit (b) if SCIM (R-AUTH-039) becomes a second producer of identity changes.
**Applied:** R-AUTH-016, R-AUTH-041 (the table and the bullet); [ha-and-helm.md](ha-and-helm.md) R-HA-054;
[bastion.md](bastion.md) R-BAS-015 (no feed entry); `internal/audit/events_identity.go`, `manager.go`, `journal_replay.go`.

### Q-AUTH-206 · A group renamed after the restore point is detached from group synchronization, not renamed

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: F-72. Group synchronization fills a group by name (R-AUTH-008). Renaming a group away from the name the identity provider
fills cuts it off from the provider's group; a restore brings the old name back, and the next login fills the group, with its role
bindings and policy entries, from the provider again. R-HA-054 never replays an identifying field.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Replay the rename | Set the journaled name when it is free | The live state | A forged entry renames an administrator group to a name the provider fills for everyone: an escalation; a name taken in the restored database has no replay |
| (b) Detach: the group keeps its name, the replay sets `syncDetached` and removes its `oidc:*` memberships; synchronization neither fills nor creates it (chosen) | A column of the group, a filter in the sync | Re-applies exactly what the rename took away, the provider's filling; a forged entry can only detach; no identifying field changes | One more state of a group, which only a replay sets and an administrator clears |
| (c) Suspend the group's grants | Remove its role bindings, policy entries and project memberships | Fails closed with what exists | Destroys an administrator's configuration for a rename |
| (d) Not journaled | A rename is no narrowing tool; the journaled removals of bindings and memberships are | Nothing to build | The rename an administrator chose comes undone |

**Choice:** (b). The entry of `group.updated` gains `renamedFrom` when the update renamed. The API shows `syncDetached` and takes
only `false`; a rename leaves it set, so an administrator decides explicitly that the provider may fill the group again.
**Rationale:** the narrowing a rename makes is "the provider's group of the old name no longer fills this group", and the detach is
that narrowing without the name. The development agent would revisit this if administrators need to detach a group by hand; then
`true` becomes a write of its own, journaled as a narrowing.
**Lockout and recovery:** a forged or mistaken rename entry for a group that carries a role binding removes the administrators who
reach the role only through the identity provider's group sync: the detach deletes their `oidc:*` memberships, and the group keeps its
binding. The replay prints one line for each detached group that holds a role binding, naming the roles. The check after the replay
uses the count of `IdentityAdminHolders` (R-HA-054): an active user or service account that holds
`admin` directly or through a group counts, so this lockout prints "no enabled administrator is left". Limits: a service account
counts as a holder (it can act, but nobody can sign in as it), and so does a holder without a usable identity (a user that no
identity provider account maps to); the warning says so, and the local administrator remains the way back in. Recovery: sign in with the local administrator (R-AUTH-014), then
`PATCH /api/v1/groups/<name>` with `{"syncDetached": false}`; the next sign-in of each administrator fills the group again.
**Applied:** R-AUTH-008, R-AUTH-018, R-AUTH-041; [ha-and-helm.md](ha-and-helm.md) R-HA-054; a migration adding
`user_group.sync_detached`; `internal/auth/principal/groups.go`, `provisioner.go`, `journal_replay.go`; `api/openapi.yaml`.

### Q-AUTH-207 · The token lifetime maxima are journaled, and the replay lowers each to the smaller value

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: F-72 asked to revisit R-AUTH-041's sentence that the token lifetime fields are not part of the entry of
`settings.auth.changed`. That sentence had no decision of its own: Q-AUTH-18 decided only that the entry is written on every
change. The runtime maximum of R-AUTH-026 binds every creator, administrators included; an administrator who lowers it after
*t* and restores to *t* lets tokens issued afterwards live up to the earlier maximum. The YAML ceilings are configuration and
are not restored.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep them out | As before | Nothing to build | The lowered maximum comes undone, unseen |
| (b) The two maxima, before and after, replayed value by value to the smaller (chosen) | The entry that Q-AUTH-18 writes on every change gains `tokens.pat.maxTTLSeconds` and `tokens.sat.maxTTLSeconds` | The bound every creator meets survives a restore; a total order, so the replay never suspends; a default above the new maximum is lowered with it | — |
| (c) The maxima and the defaults | Also the default lifetimes | — | A default bounds nothing: a request may name any lifetime up to the maximum |

**Choice:** (b). `null` stands for the YAML value and is the longest, so a journaled `null` never lowers anything.
**Rationale:** the maximum is the setting that narrows what a caller can obtain; the defaults and the expiry notice are
convenience. The development agent would revisit (c) if a default became binding for some creation path.
**Applied:** R-AUTH-026, R-AUTH-040, R-AUTH-041 (the table, the comparator, the not-journaled bullet); [ha-and-helm.md](ha-and-helm.md)
R-HA-054; `internal/auth/token/settings.go` (`Update`), `journal_replay.go`.

### Q-AUTH-208 · A shared credential lookup belongs to no request

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a finding of `TestHAFaults_PostgresOutage` (nightly runs 42677190569 and 42716465112): 1,893 and 2,137 requests during the outage ended at the client's 45 s or with a `500`, where R-HA-007 says a request stalls for up to `database.retry.max_elapsed` (30 s) and then answers `503`. The server's log places them all in the authentication stage: 484 `503` and 217 `500` on one replica, no principal, durations of 41 to 45 s, against requests past authentication that ended at 30.0 s. `principal.Flights`, which shares the token, principal and settings lookups while the freshness gate is closed, ran the lookup on the context of the request that started it and let a joined request run again if the error was a context error. The error of a used-up budget is one, as `Unavailable` keeps `context.DeadlineExceeded` as its cause: every joined request started a second lookup with a budget of its own, 60 s in all. And a starter whose client left at 45 s handed its `context.Canceled` to the requests that had joined it, which `DBErr` maps to a `500`. Reproduced by `TestR_AUTH_023_FlightsShareOnlyYoungLookups` (two lookups where one is due). The session store had this rule since Q-AUTH-181; `Flights` had not followed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Tell a budget that ended from a starter that left, and run again only for the second | A flag on the flight | Smallest change | A joined request still waits two budgets when the starter leaves, and the query still dies with one client |
| (b) The lookup runs on its own and every request waits under its own context, as Q-AUTH-181 (chosen) | A goroutine per started flight, the context keeps the request's values and not its end, a recovered panic is an internal error | One rule for the three lookups and the session store; a client that leaves takes nothing from the others; no second run, so the wait is one budget | A goroutine per flight while the gate is closed; a lookup that a client left still runs to its end |
| (c) Do not share while the gate is closed | Every request queries | No flight | The load the shared lookup exists to keep off a slow PostgreSQL |

**Choice:** (b). The lookup is bound by one minute, above the default budget and one statement, and not by the 10 s of the session store: a gate closes in exactly the failover that the budget rides out, so a shorter bound would turn that failover into `503`. The minute only ends a statement that hangs on a connection whose route is gone. **Rationale:** the flight is shared state, so it must not belong to one request. The development agent would revisit the fixed minute if `database.retry.max_elapsed` were ever set near it. Not verified: a run of `TestHAFaults_PostgresOutage` with the change. **Applied in the spec:** R-AUTH-023 (the shared lookup). Code: `Flights` in `internal/auth/principal/gate.go`.

### Q-AUTH-209 · A token and a service account state whether the owner holds the administrator role

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.
**Amended by [Q-AUTH-428](#q-auth-428--the-administrator-role-of-a-token-owner-or-a-service-account-is-shown-only-to-a-holder-of-identitiesread-and-to-the-owner-itself):**
the two fields are present only for a caller who holds `identities:read`, and `ownerIsAdmin` also on the caller's own tokens.

Context: a token with `admin: true` carries administrator power only while its owner holds the role (R-AUTH-024, R-AUTHZ-010), so a token can be inactive without any change to the token. The profile knew this for the caller's own tokens by asking the session for the caller's role; the token administration lists other people's tokens and the form of a service account's token has to know the account's role (Q-UI-213, "Not covered"). Neither could answer from what the API sent.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The records carry the fact: `Token.ownerIsAdmin` and `ServiceAccount.isAdmin`, derived from the role bindings at the time of the read (chosen) | One query per page (`IdentityAdminHolderIDs`): a binding on the principal, a binding on a group it belongs to, or the local administrator | No second call, the same words everywhere; no stored copy that could disagree with the bindings | The fact is the state at the read; the decision at use time is the decision point's (R-AUTHZ-010) |
| (b) A stored flag on the token set when the role changes | Written by the role binding | Cheap to read | A second source of truth next to the bindings, and a write fan-out on every change of a group's role |
| (c) The caller asks the user and group endpoints | `GET /users`, `GET /service-accounts` | No change of the records | `identities:read` is needed, which a holder of `tokens:read` alone lacks; one call per owner |

**Choice:** (a). `ownerIsAdmin` is present on every token read (list, single, current) and is `true` for a token whose owner holds the role, whatever the token's scope says; `isAdmin` is present on every service account and is `false` for a project's account, which holds no system role (R-AUTHZ-026). A token is not revoked when its owner loses the role (Q-UI-213); the field is what lets a screen say so. **Rationale:** the fact is derived from the bindings in one query, as `isAdmin` of a user already is (R-AUTH-016), and stored nowhere. The development agent would revisit it if a page of tokens makes the extra query measurable, or if a role can be held by anything other than a binding on the principal, a group of it or the local administrator.

**Security note:** who is shown the fact is narrowed by [Q-AUTH-428](#q-auth-428--the-administrator-role-of-a-token-owner-or-a-service-account-is-shown-only-to-a-holder-of-identitiesread-and-to-the-owner-itself): a holder of `tokens:read` alone no longer learns which token owners are administrators.

**Applied in the spec:** R-AUTH-020, R-AUTH-028, [openapi.yaml](../../api/openapi.yaml) (`Token`, `ServiceAccount`). Code: `Manager.AdminHolders` and the query `IdentityAdminHolderIDs` ([identity.sql](../../internal/meta/postgres/queries/identity.sql)), `ownerAdmins` in [tokens_api.go](../../internal/api/v1/tokens_api.go). Tests: `TestR_AUTH_028_TheRecordsStateWhetherTheOwnerIsAnAdministrator` in [admin_state_test.go](../../test/integration/identity/admin_state_test.go).

### Q-AUTH-428 · The administrator role of a token owner or a service account is shown only to a holder of `identities:read` and to the owner itself

Status: **Decided by the development agent** (the rule for other callers' records was set by the coordinator of the findings run of
2026-11-23; the owner's own tokens are the development agent's addition). It closes the gap H-836, which this page listed under
"What this does not cover" until then.

Context: [Q-AUTH-209](#q-auth-209--a-token-and-a-service-account-state-whether-the-owner-holds-the-administrator-role) put `ownerIsAdmin`
on every token answer and `isAdmin` on every service account answer, for every caller who may read the record. The records reach
three kinds of caller: a holder of `tokens:read`, who reads every token (R-AUTH-028); an Owner of a project, who reads the tokens and
the records of the project's accounts (Q-AUTHZ-177, R-AUTH-046); and the owner of a token. The system roles that hold `tokens:read`
(administrator, security administrator, auditor; [roles.go](../../internal/authz/roles.go)) also hold `identities:read`, whose user list
shows `isAdmin` and `adminVia` anyway (R-AUTH-016). A custom role with `tokens:read` and without `identities:read` learned from the
token list which users and service accounts are administrators: a fact its role was not given.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Both fields only for a holder of `identities:read`; `ownerIsAdmin` also on the caller's own tokens (chosen) | One question per answer, `identities:read` at the decision point; the owner's own tokens keep the field | Nothing is shown that the caller's role does not already show; the profile still marks an administrator token whose owner lost the role | The fields become optional; a screen must tell "absent" from `false` |
| (b) Both fields only for a holder of `identities:read`, the own tokens too | The same question for every record | One rule without an exception | A user who lost the administrator role no longer sees on the profile that its administrator token is inactive, although the session tells it its own roles |
| (c) Keep the fields for every reader, documented as a gap | Nothing changes | No change of the API | A custom role learns more than it holds |

**Choice:** (a). `Token.ownerIsAdmin` is present when the caller holds `identities:read`, or when the token's owner is the caller; it
is absent otherwise. `ServiceAccount.isAdmin` is present when the caller holds `identities:read` and absent otherwise: the only other
reader of an account is an Owner of its project, and a project's or a repository's account holds no system role (R-AUTHZ-026), so the
field said `false` there and loses nothing. An authorization state that cannot answer the question leaves the field out. A screen
treats an absent field as "not known": the token lists mark an administrator token as inactive only when `ownerIsAdmin` is `false`.

**Rationale:** the fact is the user list's, so the capability that reads the user list decides who learns it; a second capability
for one boolean would be a role nobody asks for. The own record is no disclosure, since the session states the caller's own roles.
The development agent would revisit it if a role can hold `identities:read` without seeing the user list, or if a project's account
could hold a system role.

**Applied in the spec:** R-AUTH-020, R-AUTH-028, [api-and-ui.md](api-and-ui.md) (the token administration), [openapi.yaml](../../api/openapi.yaml)
(`Token.ownerIsAdmin`, `ServiceAccount.isAdmin` leave `required`); [tokens-and-credentials.md](../security/tokens-and-credentials.md);
H-836 is closed. Code: `seesAdminRole` and `ownerRoles` in [tokens_api.go](../../internal/api/v1/tokens_api.go), `toServiceAccount` in
[groups_api.go](../../internal/api/v1/groups_api.go), `adminInactive` in [token-table.ts](../../web/src/app/shared/access/token-table.ts).
Tests: `TestR_AUTH_028_TheOwnersRoleIsShownOnlyWithIdentitiesRead` and `TestR_AUTH_020_AServiceAccountStatesItsRoleOnlyWithIdentitiesRead`
in [tokens_admin_fact_test.go](../../internal/api/v1/tokens_admin_fact_test.go); the token administration's spec in
[token-admin.spec.ts](../../web/src/app/features/tokens/token-admin.spec.ts).

### Q-AUTH-230 · A user is external through its own flag or a group that marks its members external

Status: **Decided by the owner on 2026-11-29** — (b) together with the user's flag of (a).

The correction. The owner's rule of 2026-11-11 was recorded here as "a user flag set by an administrator, as GitLab has it", with
option (b), groups marked external, refused as "not what the owner asked"; the development agent then added the installation
setting `newUsersExternal` on its own (the former Q-AUTH-231). Both were wrong. The owner on 2026-11-29: "newUsersExternal ist eine
absolute Schwachsinnsoption, die du allein entschieden hast. Komplett Ausbau dieses Parameters. Es wird genau so gebaut wie ich es
damals geschrieben habe. Es gibt eine oder mehrere Gruppen die Personen als externe markieren, ist eine Person in einer dieser
Gruppen, ist sie externer. Ist sie nicht in einer dieser Gruppen, ist sie interner. Genau so soll es gebaut sein!" A minute after:
"Schalter pro Person ebenfalls in Ordnung."

| Option | What it means |
|---|---|
| (a) A flag of the user, written by `identities:write` | Kept beside (b): "Schalter pro Person ebenfalls in Ordnung" |
| (b) One or more groups mark their members external | The owner's rule: a member of such a group is external |
| (c) Set from an identity-provider claim at every login | Not asked for; a group the provider fills does it through (b) |
| `newUsersExternal`, an installation default for new users | Removed: never asked for |

**Choice:** a user is external if its own flag is set or it is a member of at least one group whose switch `membersExternal` is on;
otherwise internal. Any number of groups may carry the switch, a group of any origin; the switch is set by a holder of
`identities:write` with recent authentication, as the flag. The status is derived where the groups are resolved (the principal
cache, R-AUTH-023), so it follows a change of the flag, of a membership and of a switch within the revocation bound.

**Applied in the spec:** R-AUTH-044, R-AUTH-016 (the user and group records, the API, the data model), R-AUTH-018, R-AUTH-040 (the
setting is gone), R-AUTH-041; [authorization.md](authorization.md) R-AUTHZ-030; [api-and-ui.md](api-and-ui.md) R-UI-025, R-UI-031,
R-UI-056; [visibility.md](../security/visibility.md) (H-882 closed).

### Q-AUTH-232 · The default endpoint's `auth.anonymous` is the operator's ceiling of public content, and the runtime switch goes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part
by [Q-AUTH-1290](#q-auth-1290--a-closed-endpoint-keeps-its-sign-in-open)**: the case it would be revisited for occurred, a sign-in is not content.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Drop `auth.anonymous.allowed` and `anonymousAccess`; the default endpoint's `auth.anonymous` is the ceiling (chosen) | `public` cannot be set while the default endpoint admits no request without a credential (409 `public_not_allowed`) | One key for "can anybody reach this installation without a credential"; it already decides every endpoint; no runtime switch beside the levels | An operator who wants anonymous requests for the setup endpoints only cannot have them without allowing `public` |
| (b) Keep `auth.anonymous.allowed` as the ceiling of `public` | Renamed role of the old key | Familiar | Two keys that both decide whether a request without a credential is served |
| (c) Keep the runtime switch as a master switch | The administrator turns all public content off at once | One click to close | The second mechanism the owner ruled out (Q-AUTHZ-263) |

**Choice:** (a). `GET /api/v1/settings/visibility` reports `publicAvailable` and lists the objects still set to `public` while it is
false; `login-options` reports `publicContent` in place of `anonymousAccess`.

**Rationale:** the endpoint's flag is the operator's decision about the door, and the levels are the administrator's decision
about the content; together they say everything the switch and its ceiling said. Closing all public content at once is lowering
the projects that are public, which is what an administrator would audit anyway. The development agent would revisit this if an
operator needs anonymous access on the default endpoint for something that is not content.

**Applied in the spec:** R-AUTH-037, R-AUTH-040, R-AUTH-009; [authorization.md](authorization.md) R-AUTHZ-003, R-AUTHZ-033;
[endpoints.md](endpoints.md) R-EP-010.

### Q-AUTH-233 · The built-in row of `authenticated` goes, the row of `anonymous` stays as an actor

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Delete `authenticated` and its kind; keep `anonymous` as the actor's row, refused by every granting table (chosen) | Migration `00075_principal_builtins.sql` | The stage keeps its fixed actor ID; nothing that records an actor changes; nothing can grant to either | A row that can hold nothing |
| (b) Delete both | No built-in row | Smallest table | Every place that records the actor of a request without a credential needs a new form |
| (c) Keep both, refuse them in the API | The rows stay, the API refuses | No migration | A database writer (replay, configuration as code) could still write a grant |

**Choice:** (a), with the guard `AI009` ([authorization.md](authorization.md) Q-AUTHZ-279).

**Rationale:** the anonymous row is the identity of an actor, not a grant target, and that use stays; `authenticated` has no use
left. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-016, R-AUTH-037.

### Q-AUTH-234 · The external flag is created with the user's row, moves the user's ETag, and asks its gate only when it changes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The insert of the user writes the creator's value, `false` unless `POST /api/v1/users` names `true`; a change moves `principal.revision`; the recent-authentication gate is called when the value would change (chosen) | One statement for the admin API, the first OIDC login and SCIM; the user's ETag reflects the flag | A body obtained by `GET` and sent back does not ask again | The trigger of the revision lists one more column |
| (b) The flag in a table of its own | A row per external user | The user row stays as it was | One more join on every principal load |

**Choice:** (a), migrations `00074_external_users.sql`. A change records `user.external_changed` with the user by ID and the value before and
after (journaled), notifies the change area `auth`, and the principal cache derives the status from the flag and the groups for every
request of a session or a token (R-AUTH-044); a job that continues a request reads it again with the groups. A group's switch
(`user_group.members_external`, migration `00166_groups_mark_external.sql`) takes the same path: it moves the group's revision, asks the
same gate, records `group.external_changed` and flushes the principal cache (change kind `group`).

**Rationale:** the flag belongs where the user's status lives, and the cache that holds the groups is the one place that can derive
the status from both.

**Applied in the spec:** R-AUTH-044, R-AUTH-040.

### Q-AUTH-235 · The 401 that the decision point answers to a caller without a credential takes the challenge of the route's family where the problem is written

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `httpserver.Problem` replaces the generic `Bearer` challenge of an Unauthenticated error by `Basic realm="quader"` on the package and raw-file routes, for a request without Fetch Metadata (chosen) | One place; the stage's own 401 and the decision point's agree | A package client that gets the refusal of a read by the decision point retries with its configured credentials (R-AUTH-002, R-NUGET-012); no handler knows the family | The error is copied when it is written |
| (b) The decision point gets the request | It builds the challenge | No rewrite | The engine knows routes it was built not to know |

**Choice:** (a). The default endpoint admits a request without a credential (R-EP-010, R-AUTH-037), so the decision point refuses a read of a
repository that is not `public` as often as the stage refused a request with no credential before; the table of R-AUTH-002 holds for both.
`Problem` hands a path with an error shape to the format's writer before it reads the challenge, and the format dispatcher writes its own
refusals through that writer directly; so the dispatcher keeps every format it serves behind `httpserver.PackageChallenge` as well
(`challenged` in [errors.go](../../internal/api/dispatch/errors.go)). Without it a format that passes the error's challenge on (npm,
Debian, a format on `formats.Base`) answered `Bearer`, and a client that sends its credentials only after a Basic challenge never sent
them (integration area `apikey`, 2026-11-12).

**Rationale:** the challenge belongs to the route, not to the reason of the refusal. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-002.

### Q-AUTH-400 · A missing group claim is recorded when it changes, not at every sign-in

Status: **Decided by the owner on 2026-11-18** — selected from the options below at the walk of the frontend (W-14).

Context: every sign-in through a provider that sends no group claim wrote `user.groups.claim_missing` with the outcome
`failure`; on the owner's installation that was half of the audit log, each entry red, though every one of those sign-ins
succeeded. What the entry is for: an administrator must notice that a provider stopped sending groups, because with `clear` its
users silently lose the memberships from it, and with `keep` they keep memberships they may no longer be entitled to.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only at the change (chosen) | One entry when an identity's claim goes missing (or its reason changes), one when it is back; nothing while the state stays | The log says when the provider changed and when it recovered; the stored state already holds the last state | A reader who wants "is it still missing?" looks at the user's page or the metric, not the log |
| (b) Only when memberships were removed | An entry only when `clear` removed something | Ties the entry to an effect | With `keep` nothing is ever removed, so the riskier case, rights that outlive the provider's groups, would never be logged |
| (c) As before, but as a warning | One entry per sign-in, not red | No logic of state | Still half of the log |
| (d) Group sync off by default without rules | A provider without group rules does not sync | Removes the case for most installations | Changes a default for a logging problem; a provider with rules still floods the log |

**Choice:** (a). The table of R-AUTH-008 says which sign-in records what; the metric keeps counting every sign-in.

**Rationale:** the owner's. (b) was rejected because with `keep` nothing changes and the riskier case would never be logged.

**Applied in the spec:** R-AUTH-008 (the state, its events, the acceptance criteria), R-AUTH-041 (the event table).

### Q-AUTH-401 · The return of the claim is an event of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A new type `user.groups.claim_returned`, outcome `success`, with the provider, the reason the claim was missing for and `missingSince` (chosen) | Two types, one for each direction | The action filter and a webhook subscription tell the two apart; the name says what happened, in the `<domain>.<object>.<event>` form with the past tense last (Q-OPS-37) | One more type in the catalogue |
| (b) The same type with the outcome `success` and a detail `state: returned` | One type | No new name | "claim missing" with the outcome success reads as a contradiction in the list; a filter on the action finds both directions |
| (c) No event for the return | The state on the user's page goes away | Nothing to add | The log shows when the provider broke and never when it recovered; a reader cannot tell how long users were without their groups |

**Choice:** (a), registered like its sibling: category `identity`, transactional, webhook on, no journal entry (it removes no
access; a removal by `clear` is the journaled `user.groups.synced` of the same sign-in).

**Rationale:** the two directions are two facts an administrator filters for. The development agent would revisit it if the
catalogue gets a general notion of a state that is entered and left, of which this would be one instance.

**Applied in the spec:** R-AUTH-008, R-AUTH-041.

### Q-AUTH-402 · A warning is an outcome of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the event table called the severity of `user.groups.claim_missing` `warning`, the code wrote it with the outcome
`failure`, and the audit model has an outcome (`success`, `failure`, `denied`) and no severity; the list shows the outcome.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A fourth outcome `warning`: it happened, and an administrator should look (chosen) | The table's check, the writer, the query filter, the API's enum and the list learn one value | The list, the filter and the export show it with no new column; every reader of the outcome sees it; no event type is special in the UI | An outcome is about how the action ended, and a warning is partly a judgement of the producer |
| (b) A severity per event type in the registry, derived by the API | `info`, `warning`, `high` beside the outcome | Would also carry the `high` of the local administrator events | The claim event's outcome would become `success` and the list would show "success" for it; a new field in the API, the export and the list for one value in use |
| (c) A stored severity column | Severity per row | Per-event severity | A schema step and a column nobody fills but one producer |
| (d) Keep the outcome `failure` | Nothing changes | None | The sign-in succeeded; the list shows it red |

**Choice:** (a), migration `00078_audit_outcome_warning.sql`. `user.groups.claim_missing` is the one producer.

**Rationale:** the reader of the log meets the outcome first, so that is where "look at this" belongs; a severity beside an
outcome of `success` would ask the reader to read two columns to learn one thing. The development agent would revisit it when
a second axis is needed: the local administrator events, which the table of R-AUTH-041 calls of severity `high`, are recorded with the
outcome `success` and carry no field for it.

Since then: the local administrator events are recorded as warnings and the table no longer names a severity
([Q-AUTH-423](#q-auth-423--the-local-administrator-events-are-warnings-the-audit-model-has-no-severity)); the other producers of the
outcome are listed in R-AUTH-041.

**Applied in the spec:** R-AUTH-041; [operations-and-observability.md](operations-and-observability.md) R-OPS-015 (the
table), R-OPS-017 (the filter); [api-and-ui.md](api-and-ui.md) R-UI-037 (the list).

### Q-AUTH-403 · The state of the claim is compared and written under the lock of the identity's row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The state stays in `user_identity.last_claims`; the sign-in reads it with `SELECT … FOR UPDATE` and the transaction's `now()`, decides, and writes the new state, the event and the memberships in the same transaction (chosen) | No schema step; `since` is the time of the sign-in's transaction | Two sign-ins of one identity on two replicas see each other's state, so one change is one event; `since` lies just before the `occurredAt` of the entry that began it (Q-BAS-52670) | A row lock for the length of a sign-in's transaction, which already updates the user's row |
| (b) Columns `group_claim_state`, `group_claim_since` on `user_identity` | The state as columns | Queryable without JSON | A schema step for what one JSON member holds; the API reads one member already |
| (c) Read the last event of the identity from the audit log | No stored state | None | The log is append-only evidence with a retention, not state; a retention cut would turn the next sign-in into a "first" one |

**Choice:** (a). The lock is taken only when group sync is on; the user's row (`app_user`) is updated by every sign-in before,
so two sign-ins of one user already wait for each other there.

**Rationale:** the stored state was there and was the basis the owner's choice names; it needed a time and a comparison, not a
new home. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-007, R-AUTH-008.

### Q-AUTH-410 · `whoami` takes the cookie of an ended session away; every other route leaves it

Status: **Decided by the owner on 2026-11-19** for the outcome ("Option A", W-21): a browser whose session has ended lands on the
sign-in screen, which says so and offers to sign in or, while there is public content, to continue without signing in; it does not
run on silently as a visitor, and the server does not count a dead cookie as no credential. **Decided by the development agent**
for how the cookie goes — selected from the options below; it stands until the owner objects.

Context: a browser keeps `__Host-qdr_session` after its session ended (`idle_timeout`, `absolute_timeout`, an end by an
administrator); the cookie is `HttpOnly`, so the UI cannot delete it. The stage answers it with `401 session_expired` on every
route that accepts the cookie (R-AUTH-001, wanted). The UI took any 401 of `whoami` at load for "not signed in" and, with
`publicContent` true, ran as a visitor that still sent the dead cookie: `GET /api/v1/formats`, the projects and the banner all
answered 401, where the same requests without the cookie answer 200, and every page showed "The session has ended. Sign in
again." (found by the owner on 2026-11-19 on **Guides**). For the owner's outcome the browser has to stop sending the cookie, or
"Continue without signing in" leads into the same errors.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The `401 session_expired` of `GET`/`HEAD` `whoami` clears both cookies as the sign-out does; every other route leaves them (chosen) | Two `Set-Cookie` lines with `Max-Age=0` on the one answer the UI asks at load | The browser drops the cookie at its next load; the sign-in screen and "Continue without signing in" work without a cookie; the rule of R-AUTH-001 that a refused credential never falls through stays whole | A `whoami` in flight with the old cookie clears a cookie that a sign-in in another tab has just set (H-1004) |
| (b) Every `401 session_expired` clears the cookies | Option (b) of Q-AUTH-177 | Covers clients other than the UI | The window of (a) on every request of every open tab, not on one request at a load: the reason Q-AUTH-177 rejected it |
| (c) An invalid session cookie counts as no credential | The stage falls through to anonymous | No UI change | Rejected by the owner on 2026-11-19: the person believes they are signed in and would miss their private projects without a word; it breaks the no-fall-through rule |
| (d) A route of its own that forgets the cookie, `POST /auth/session/forget` | The UI calls it after `whoami` answered `session_expired` | The clearing is an explicit act | One more route and one more request with the same window; it needs an origin check of its own, since a dead session has no CSRF token to check |

**Choice:** (a), until the revision of 2026-12-15 chose (e). The 401 stays a rejection, with the code, the detail and the challenge it had; only the
answer of that one route adds the two clearing lines of R-AUTH-013 and `Cache-Control: no-store` (Q-AUTH-413).

**Rationale:** the UI asks `whoami` once per load (`authGuard`, R-UI-004), so the window Q-AUTH-177 named for (b) is one request
wide: a sign-in in another tab that sets its cookie while that request is in flight, and whose cookie the answer then clears. Its
worst outcome is one more sign-in, never a wrong principal; it was named as H-1004 until the revision below closed it.
The answer cannot be used to sign anyone out: a live session's cookie is never cleared, and a cross-site subresource request does
not carry the `SameSite=Lax` cookie at all.

**Revised on 2026-12-15 by the development agent** — selected from the options below; it stands until the owner objects. The
window option (a) accepted was live (H-1004 of [login-and-sessions.md](../security/login-and-sessions.md), closed by this
revision): the `whoami` a page's load sends cleared, so a tab that loaded while another completed a sign-in could undo that
sign-in. The owner's outcome stays: the sign-in screen with the notice, and "Continue without signing in" into a working visitor
session. The browser cannot drop the
`HttpOnly` cookie itself, and a `Set-Cookie` cannot say "only if the cookie is still the one I was sent", so the question is which
answer may carry the clearing lines.

| Option | What it means | For | Against |
|---|---|---|---|
| (e) Only `whoami?forgetEnded=true` clears; the UI sends it once the person has chosen to go on without a session ("Continue without signing in", or the dialog of an end during use, Q-UI-713) (chosen) | The load's `whoami` answers `session_expired` and leaves the cookies; the choice's `whoami` validates the cookie the browser sends at that moment | No automatic request clears anything; a sign-in completed in another tab before the choice is found live by that very request and kept; the verdict, the answer and every rule of Q-AUTH-411 to Q-AUTH-414 stay; no new route | One query parameter; its answer can still cross a sign-in in another tab that completes within its own round trip, as a sign-out's can |
| (f) No answer clears; the next sign-in overwrites the cookies | The cookie stays until a sign-in, a sign-out or the end of the browsing session | Nothing to race | "Continue without signing in" leads into a visitor whose every request answers `session_expired`: against the owner's outcome |
| (g) "Continue without signing in" posts the sign-out | `POST /auth/logout` ends nothing for a refused cookie and clears it | No new parameter | With a sign-in completed in another tab meanwhile, the CSRF cookie of that session passes and the click ends it |
| (h) The UI sends its requests without credentials while it is a visitor | `credentials: 'omit'` | Nothing is cleared | A download by link and every other navigation still carry the cookie and answer `session_expired` |

**Choice:** (e). **Rationale:** the clearing becomes an answer to the person's act and stops being a side effect of a load: the
sign-in that H-1004 lost is now either live when the choice's request arrives (and is kept) or completes within that one round
trip of the person's own click, the same as a sign-out sent at the same moment. Besides that request, the sign-out clears, the next
sign-in replaces, and the browser drops the cookie at the end of its browsing session; meanwhile the cookie opens nothing. The
development agent would revisit this if a sign-in that does not hold is reported again from a browser with several tabs.

**Applied in the spec:** R-AUTH-001 (the normative rule and an acceptance criterion), R-AUTH-002 (the code's meaning), R-AUTH-013;
Q-AUTH-177 (revisited); [api-and-ui.md](api-and-ui.md) R-UI-004, R-UI-057, Q-UI-710 to Q-UI-713; `api/openapi.yaml`
(`getWhoami`, `forgetEnded`). Code: `endedSessionAnswer` in [stage.go](../../internal/auth/stage.go), `ClearingCookies` in
[cookie.go](../../internal/auth/session/cookie.go), `errs.WithCookies`; `goOnWithoutSession` and `doLoad` of
[session-store.ts](../../web/src/app/core/session-store.ts). Tests: `TestR_AUTH_002_WhoamiClearsAnEndedSessionsCookieOnlyWhenAsked`
in [stage_whoami_test.go](../../internal/auth/stage_whoami_test.go), `TestR_AUTH_001_EndedSessionOverTheAPI` in
[api_test.go](../../test/integration/login/api_test.go), [auth-guard.spec.ts](../../web/src/app/core/auth-guard.spec.ts),
[session-store.spec.ts](../../web/src/app/core/session-store.spec.ts).

### Q-AUTH-411 · The cookies are cleared in the answer, after what the stage records; a session that cannot be checked keeps its cookie

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: before the stage answers `session_expired` it has done what it does for every refused session cookie: the validator has
read the session (cache or row, R-AUTH-023), ended a row whose idle or absolute deadline has passed (R-AUTH-010; neither end is
audited, R-AUTH-041), and the stage has counted the failure in `quader_auth_attempts_total` (method `session`, reason `invalid`).
A database that does not answer is a 503, never a 401 (R-AUTH-001).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The clearing lines are part of the 401 the chain writes after the stage returned; only `session.ErrInvalid` produces them (chosen) | The metric and the end of the row come first; the answer carries the lines | Nothing that is recorded depends on the clearing; a failed write of the row's end does not keep the cookie, because the deadline has passed by the row either way | None found |
| (b) Clear on any answer of `whoami` that is not 200 with a session | A 503 clears too | The browser forgets the cookie in more cases | A database outage would sign every user out at their next load |
| (c) Clear before the cookie is validated | `whoami` with a cookie always clears it | Simplest | Signs every live session out |

**Choice:** (a). **Rationale:** the clearing is a consequence of the verdict "this cookie names no live session" and of nothing
else; a 503 is no verdict. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-001. Code: `bySession` and `endedSessionAnswer` in [stage.go](../../internal/auth/stage.go).

### Q-AUTH-412 · Every refused cookie gets the same clearing answer

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the validator refuses a cookie of the wrong form without a lookup, and a well-formed one that names no session, an ended
one, a revoked one or one of a disabled user after its lookup (`Store.Validate`); all of them are `session.ErrInvalid`, and the stage
answers all of them with the same `401 session_expired` (R-AUTH-002).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Clear for every refused cookie, with the same status, body and headers (chosen) | No case is told apart | The answer says nothing about which sessions exist; a malformed cookie, which a browser can hold after a change of the format, is cleared too | None found |
| (b) Clear only a cookie that names a row with `ended_at` | A narrower clearing | Touches only what certainly was a session | The difference between the answers would tell a holder of a guessed or stolen cookie whether it ever named a session; a malformed cookie would stay forever |

**Choice:** (a). **Rationale:** the stage already does not distinguish; the clearing follows the same verdict, so it adds no
oracle. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-001, R-AUTH-002. Tests: the subtest "a malformed cookie and an ended session's cookie get the same
answer" of `TestR_AUTH_002_WhoamiClearsAnEndedSessionsCookieOnlyWhenAsked`.

### Q-AUTH-413 · Only `GET` and `HEAD` clear, with `no-store` and the challenge of the route

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `whoami` is a `GET` route. The stage evaluates the session cookie on `/api/v1` for every method, before the CSRF check
of R-AUTH-012, so a refused cookie on an unsafe method answers `session_expired` before any CSRF check runs. The sign-in and the
sign-out answers send `Cache-Control: no-store`; a problem answer of the stage sends no `Cache-Control`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `GET` and `HEAD` of the route clear, with `Cache-Control: no-store`; the challenge and the body stay those of every `session_expired` (chosen) | The methods the route serves | No cross-site form can make a clearing answer (it posts, and a `POST` to `whoami` clears nothing); no cache between browser and Quader keeps an answer that sets cookies, as for the sign-in and sign-out answers | None found |
| (b) Every method of the path | A `POST` clears too | One rule less | A method the route does not serve would carry a side effect |
| (c) No `Cache-Control` | As every other problem answer | No special case | A 401 is not stored by default, but an answer that sets cookies says so explicitly, as the other answers of the login do |

**Choice:** (a). The answer sets no CSRF cookie and needs no CSRF check: it removes the CSRF cookie with the session cookie and
grants nothing. **Rationale:** the clearing belongs to the request the UI makes when the person goes on without a session
(Q-AUTH-410) and to nothing else. The development
agent records no revisit condition.

**Applied in the spec:** R-AUTH-001; `api/openapi.yaml` (`getWhoami`, the 401's headers).

### Q-AUTH-414 · Every replica answers the same; the endpoint rule decides first

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a session ended on one replica (a sign-out, an end by an administrator) reaches the others through the change area
`auth` within `auth.revocation_bound`, or through their read of the row while the change log is stale (R-AUTH-023); a deadline
is decided from the row by every replica (Q-AUTH-13). The session cookie is evaluated only on an endpoint whose surface holds
`ui` (R-EP-010) and only on a replica that has the login area.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The clearing is decided by the stage's own verdict, after the endpoint rule and the path rule (chosen) | Where the verdict is `session_expired`, the answer of `whoami` clears; where the cookie is not read, nothing changes | One source of truth: a replica that learned of the end through the revocation path answers exactly as the one that ended the session; an endpoint without sessions and a replica without the login area keep answering `whoami` without the cookie, unchanged | During the revocation bound a replica that has not learned of the end still accepts the session, as for every other route (R-AUTH-023) |
| (b) A replica clears only what it ended itself | Local knowledge | None | Answers would differ by replica, and a session ended elsewhere would keep its cookie |

**Choice:** (a). **Rationale:** the clearing adds no state and no decision of its own, so it inherits the replica behaviour and
the endpoint rules of the verdict it follows. The development agent records no revisit condition.

**Applied in the spec:** R-AUTH-001. Tests: the subtests for an endpoint that does not accept the session cookie, a replica
without sessions and a token beside the cookie in `TestR_AUTH_002_WhoamiClearsAnEndedSessionsCookieOnlyWhenAsked`.

### Q-AUTH-415 · A technical token is a named line of secrets of a service account, and its identity is the budget's subject

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The model
is the owner's (W-26 decisions 6, 12, 13 of 2026-11-19); its form in the schema is the development agent's.

Context: a token row is replaced on rotation (R-AUTH-030 writes a new row with `rotated_from`), so a token's ID cannot carry a budget
that "keeps its consumption" across a rotation, and the owner wants each token named for its system.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A row `technical_token` (ID, account, name) that every SAT row names; rotation and a new secret keep it (chosen) | The identity is apart from the secrets | One stable ID for budgets, rules and history; a unique name per account; an ended token can get a new secret without losing its rule | A table more; every SAT must name one |
| (b) The ID of the first token of a rotation chain, copied by rotation | A column `series_id` | No table | The name has no home; after every secret ended, a new token starts a new series and loses its rule |
| (c) The account | One budget per account | — | Against the owner's decision 6 |

**Choice:** (a).

**Rationale:** the owner separates the rights (the account) from the budget (the token); (a) gives the budget an object of its own
that outlives its secrets. The development agent would revisit this if personal tokens get budgets of their own (they do not: a PAT
counts against its user).

**Applied in the spec:** R-AUTH-045, R-AUTH-020, R-AUTH-022, R-AUTH-026, R-AUTH-027, R-AUTH-030;
[usage-and-limits.md](usage-and-limits.md) R-LIM-001, R-LIM-038.

### Q-AUTH-416 · An ended technical token gets a new secret and keeps its name, its budget and its history

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `POST …/{tokenName}/secrets` for a technical token without a live secret, under the creation rules (chosen) | Renewal after expiry or revocation | A system's limit and history survive an expired secret; a leaked secret is revoked and replaced under the same name, as R-AUTH-030 asks ("revoked and replaced by a newly created token") | A second way to get a secret besides rotation |
| (b) Only rotation | — | One way | Rotation refuses an expired or revoked token (R-AUTH-030), so an expired token's rule and history would be lost |
| (c) A new technical token of the same name after deleting the old one | — | No new operation | The rule and the history go with the delete |

**Choice:** (a), refused with 409 while a secret is live, so it never doubles a token that rotation would renew.

**Rationale:** the budget is a setting of the system, not of the secret. The development agent would revisit this if a new secret
should require a fresh review of the token's scope (it does: the request names the scope anew).

**Applied in the spec:** R-AUTH-045.

### Q-AUTH-417 · A repository's service accounts are administered by the project's Owners

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An Owner of the project and `identities:write` (chosen) | The project's administration | Credentials are administration; the repository's configuration is an Owner's already (R-AUTHZ-006); no new right | A maintainer of the project cannot issue a token for its repository |
| (b) A holder of `manage` on the repository | A repository-level right | Delegation per repository | `manage` is content administration; a holder could mint a credential with every action on the repository that outlives its own membership |
| (c) A new repository role | — | Fine-grained | A role model the owner did not ask for |

**Choice:** (a).

**Rationale:** a technical token is a credential that outlives the person who made it; the project's Owner is the one who answers for
the project's credentials. The development agent would revisit this if teams ask to delegate one repository's accounts without the
whole project.

**Applied in the spec:** R-AUTH-046; [authorization.md](authorization.md) R-AUTHZ-026, R-AUTHZ-039.

### Q-AUTH-418 · The command issues a secret of a named technical token, and the migration deletes the stored SATs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: every SAT is a secret of a technical token (R-AUTH-045), so `quader admin token create` needs one, and the SATs stored before
technical tokens existed name none.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `--name` (default `admin-cli`): a new technical token of that name, or a new secret of it while it has no live secret; the migration deletes the stored SATs (chosen) | The bootstrap gets a named token like every system | One rule for every secret; a database with SATs migrates | A second run within the secret's lifetime answers `409 technical_token_active`; stored SATs stop working |
| (b) A technical token per run, named after the time | No conflict | Rerunnable | Names that say nothing; the account's 100 fill up |
| (c) The migration fails on stored SATs | A fresh database | Nothing is deleted | An installation cannot start before someone deletes the database |

**Choice:** (a). **Rationale:** pre-alpha has no installation to keep (CLAUDE.md); a migration that stops would take the owner's
playground down, a deleted SAT is replaced through the account's page in a minute. The development agent would revisit this when an
installation must keep its service-account tokens across the change.

**Applied in the spec:** R-AUTH-015, R-AUTH-045. Code: `cmd/quader/admin_identity.go`, migration 00080.

### Q-AUTH-419 · An Owner of the project does not rotate the secret of a technical token; it issues a new one

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-UI-181 shows an Owner the rotate action, while rotation of a SAT is an administrator's or the account's own (R-AUTH-030,
Q-AUTHZ-177: a rotation copies the scope and the lifetime of a secret an administrator may have issued, non-expiring included).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An Owner revokes and issues a new secret (Q-AUTH-416) with a scope it chooses; **Rotate** is offered to the administrator role (chosen) | The rule of R-AUTH-030 stays | An Owner never holds a secret it could not have issued | An Owner renews with a short gap instead of an overlap |
| (b) An Owner rotates | As R-UI-181 reads | An overlap for an Owner too | A non-expiring or longer-lived secret of an administrator would be copied by an Owner |

**Choice:** (a). **Rationale:** the bounds of an Owner's credentials (R-AUTH-027) hold for every secret it obtains. The development
agent would revisit this if rotation capped the successor at an Owner's bounds.

**Applied in the spec:** R-UI-181. Code: `web/src/app/features/service-accounts/technical-tokens.ts`.

### Q-AUTH-420 · The delete of a technical token is declared with tokens:revoke

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `permission: tokens:revoke` (and an Owner below a project) in the declaration (chosen) | The shared authorization step decides | One declared capability, as `DELETE …/tokens` has; every role that holds `identities:write` holds `tokens:revoke` (R-AUTHZ-010) | A token scoped to `identities:write` alone deletes no technical token |
| (b) `authenticated` and the handler decides `identities:write` or `tokens:revoke` | As R-AUTH-045 first read | Both capabilities | The decision leaves the declaration (R-API-008), and the 404 of a project the caller is no member of must be rebuilt in the handler |

**Choice:** (a). **Rationale:** the delete revokes the token's secrets, which is what `tokens:revoke` names. The development agent
would revisit this if a role held `identities:write` without `tokens:revoke`.

**Applied in the spec:** R-AUTH-045, [api-and-ui.md](api-and-ui.md) R-API-082.

### Q-AUTH-421 · The command replaces a live secret only when it is told to, with `--replace`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `quader admin token create` refused while the technical token of its `--name` had a live secret (Q-AUTH-418), and its
message named the rotation of the API, for which the caller needs a token. The command is the way in for an operator who holds
none: the bootstrap of an installation, a lost token, a restored database. Found by the nightly of 2026-11-19 (`e2e (backup)`: the
second set on one cluster bootstraps its administrator again and failed with `technical_token_active`); before technical tokens
the command issued a token every time it ran.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `--replace` revokes the live secrets of that technical token (reason `admin`) and issues the new one; without it the command refuses and its message names `--replace` and `--name` (chosen) | The operator says that the secret in use may end | A command run twice by mistake ends nothing; the way on is in the message; one technical token per system stays the rule | Two steps that are not one transaction: a failure between them leaves the token without a live secret, and the command is run again |
| (b) The command always replaces | — | Rerunnable without a flag | A second run in a script ends a secret a system is using, silently |
| (c) Keep the refusal and document "revoke it first" | `quader admin token revoke --id` needs the secret's ID, which the operator reads from the database or the API | Nothing new | The operator without a token cannot list IDs through the API |

**Choice:** (a). **Rationale:** a local administrator command must work without a token, and must not end a secret in use unless asked.
The development agent would revisit this if the command gained a rotation with an overlap; nobody at the console needs the old
secret to keep working.

**Applied in the spec:** R-AUTH-015. Code: `tokenCreate` in [admin_identity.go](../../cmd/quader/admin_identity.go), tested in
`TestR_AUTH_015_TheTokenCommandNamesAProjectAccount`; the end-to-end suites' administrator is issued with it.

### Q-AUTH-422 · A skipped result of a group rule is an event of its own, recorded when the identity's set of them changes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTH-008 says that a result of a group rule that is no group name is "skipped with a warning event". The code
skipped it and wrote a log line at every sign-in; the audit log had nothing. The owner's decision at W-14
([Q-AUTH-400](#q-auth-400--a-missing-group-claim-is-recorded-when-it-changes-not-at-every-sign-in)) is the measure: an entry
per sign-in for a state that does not change is what made half of his audit log.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A new type `user.groups.result_skipped`, outcome `warning`, recorded when the identity's stored set of skipped results changes to another set that is not empty (chosen) | The set is `groupsSkipped` in the identity's `last_claims`, read and written under the lock of [Q-AUTH-403](#q-auth-403--the-state-of-the-claim-is-compared-and-written-under-the-lock-of-the-identitys-row) | The log says when a rule began to give a user a name that is none, once; the action filter and a webhook find it; no new table and no second lock | One more type in the catalogue; a rule that is wrong for 500 users writes 500 entries, each once |
| (b) The event at every sign-in that skips a result | No state | Nothing stored | The flood Q-AUTH-400 removed, for a mistake that stays until someone edits the configuration |
| (c) Once per provider and name in the whole installation | A table keyed by provider and name | The fewest entries; the mistake is in the provider's rules, not with the user | A table that grows with what the identity provider sends and needs its own retention; the entry does not say which users lack the group; a second lock beside the identity's |
| (d) A member `skipped` of `user.groups.synced` | No new type | One event for the whole synchronization | That event is written only when memberships changed and carries a journal entry; a skipped result changes no membership, so most would never be recorded |
| (e) The specification follows the code: skipped and logged | A change of wording | Nothing to build | A log line is gone with the log's rotation and is not where an administrator looks; a user who silently lacks a group is what the audit log's warnings are for |

**Choice:** (a). The event carries the provider, at most 20 of the names, each cut to 128 characters, and the count of all:
a claim has up to 1000 values and a result that is no group name can be any text, so the entry is bounded where the stored
state is. There is no event for the end, unlike
[Q-AUTH-401](#q-auth-401--the-return-of-the-claim-is-an-event-of-its-own): the correction of a rule shows as the
`user.groups.synced` that adds the membership, and a value that the provider no longer sends changes nothing in Quader. The
log line per sign-in is removed; the event has its copy in the log.

**Rationale:** the same reasoning as Q-AUTH-400, with the state where that decision put it, so one mechanism decides both
entries. The development agent would revisit it if an installation shows one wrong rule writing an entry for each of many
identities; (c) is then the form to take, with the table it needs.

**Applied in the spec:** R-AUTH-008 (the rule, **Skipped results and their event**, the
acceptance criterion), R-AUTH-041 (the event table, **Warnings**). Code: `skippedChange` in
[claimstate.go](../../internal/auth/principal/claimstate.go), `LoginClaims.SkippedGroups`, `mapClaims` in
[claims.go](../../internal/auth/oidc/claims.go), `IdentityLockGroupClaim` in
[identity.sql](../../internal/meta/postgres/queries/identity.sql).

### Q-AUTH-423 · The local administrator events are warnings; the audit model has no severity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTH-014 and the table of R-AUTH-041 called the severity of `auth.breakglass.login`, `auth.breakglass.locked` and
`auth.breakglass.unlocked` "high". An audit event has an outcome and no severity
([Q-AUTH-402](#q-auth-402--a-warning-is-an-outcome-of-its-own), which named this as its condition to revisit). The producers
wrote the constant `"severity": "high"` into the details of the three types and recorded a sign-in, a lock and an unlock with
the outcome `success`: the list showed the green icon, and no filter found what the specification called the events to notice.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The specification follows the model: none of the three events is a `success`; a sign-in, a lock and an unlock have the outcome `warning`, a refused sign-in keeps `failure`; the constant detail goes (chosen) | Three producers change an outcome; the schemas lose a field; no change of the table, the API or the UI | The list marks them and the outcome filter lists them with everything else an administrator should look at; one axis; a field that is the same in every event of a type says nothing | "warning" is a weaker word than "high"; `auth.breakglass.login` is never listed under `success` (the sign-in's `auth.login.succeeded` with `method: breakglass` is) |
| (b) The model learns a severity: a level per event type in the registry (`info`, `warning`, `high`), derived by the API, a column and a filter in the list | A field in the API, the export and the UI | Says "high" literally | A second axis for three types, which Q-AUTH-402 rejected as (b); `user.groups.claim_missing` would be a warning on both axes or `success` on one; a reader reads two columns to learn one thing |
| (c) A stored severity per row | A column of `audit_event`, an index for its filter | A producer could grade a single event | A schema step, a field of the export and a filter for three producers that all say the same |
| (d) A fifth outcome `high` | The check of the table, the filter, the enum and the list learn one more value | Says "high" literally | An outcome says how an action ended; two outcomes that both mean "look at this" need a rule for who uses which, and the refused sign-in, the worst of the cases, is a `failure` and would not be `high` |
| (e) Keep the constant detail and the wording | Nothing changes | Nothing to build | The specification keeps promising something the log shows nowhere |

**Choice:** (a). The rule is one sentence: no event of the local administrator is a `success`. An unlock is a warning as well,
also when no lock was in force (`was_locked: false`): the events of the account are noticed as a whole, and an administrator
who did not unlock it wants to see that someone did.

**Rationale:** what R-AUTH-014 wants is that the use of the recovery account is seen. In the model that is the outcome
`warning`, which the list shows and the filter finds; a level that only a detail carries is seen by nobody. The development
agent would revisit it when something has to rank the entries an administrator should look at against each other, such as
an alert or a webhook that pages for some of them and not for others: that needs levels, and (b) is then the form to take.

**Applied in the spec:** R-AUTH-014 (**Visibility**), R-AUTH-038, R-AUTH-041 (the event table, **Warnings**), H-17. The
detail schema of `auth.breakglass.login` also named a `username` that no producer wrote; it now names `usernameMatched`, which
they write. Code: [events_login.go](../../internal/audit/events_login.go), `Unlock`, `recordFailure` and `audit` in
[breakglass.go](../../internal/auth/oidc/breakglass.go); the API's description of `POST /api/v1/users/{username}/unlock`.

### Q-AUTH-609 · A system scope item is declared as the permission of `x-quader-permission`, not in an extension of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Found by the
reading of the findings on 2026-11-23: R-AUTH-025 and the extension table of R-API-002 named `x-quader-system-scope` as the declaration
of the scope item that admits an administration operation; the API document declares no operation that way, and 241 of its 370
operations declare `x-quader-permission: {permission: <capability>}`. The shared authorization step
(`parseRequirement` in [authorize.go](../../internal/api/v1/authorize.go)) refuses an operation without that declaration at start, and
`Engine.Require` ([decide.go](../../internal/authz/decide.go)) checks the capability against the roles and, for a token, against the
items of its scope (`capabilities`: a role's capability counts only when the scope names it, or the scope is `admin` and the owner holds
the role `admin`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The item is the `permission` of `x-quader-permission`; the specification drops `x-quader-system-scope` (chosen) | One declaration per operation, which the step enforces | The item list of R-AUTH-025 is the capability table of R-AUTHZ-010, so the capability and the item are one name; one place to read and to check | — |
| (b) Add `x-quader-system-scope` beside it | Two declarations | As the specification said | The same name twice on every operation; a second table that can disagree with the first, and an operation whose two declarations differ has no defined meaning |

**Choice:** (a). The code is the better side: an item and the capability it names cannot differ when they are one value.
**Applied in the spec:** R-AUTH-025 (**Declaring items**), [api-and-ui.md](api-and-ui.md) R-API-002 (the table of declarations, the
authorization declarations). Code: unchanged.

### Q-AUTH-610 · A local administrator session carries the generation of its password

Status: **Decided by the development agent under the owner's rule of 2026-12-02** (a question whose answer follows from the
product's purpose or a rule he already gave is decided, not presented). The rule here is his D5, "whether a revocation holds": a
narrowing holds at once, and a rotation of the local administrator's password is a revocation. Closes H-52: the rotation hold of
[Q-AUTH-14](#q-auth-14--local-administrator-password-rotation-across-replicas) opened only when a running replica saw its file change, so
a rollout that replaced every pod first, or a kubelet slower than the hold, left the sessions of the old password running until
their absolute timeout and let a late replica accept the old password.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A ledger of keyed fingerprints; the session carries its password's generation (chosen) | Every replica records its file at start and on change; a content first recorded later is newer; a replica holding an older one refuses, and only sessions of the newest generation are valid | Catches the rotation whoever sees it first, a starting pod included; no clock decides the order; nothing about the password becomes editable (D7) and no setting is added | A password once replaced never works again; two rotations within the propagation time can leave the earlier one newest if its kubelet is slower, until the operator rotates once more |
| (b) Keep the hold alone | As Q-AUTH-14 | Nothing to build | The case of H-52 stays, and a rollout started with the Secret change, the usual way, is that case |
| (c) Order by the mounted file's modification time | No ledger order | No counter | The time is the node's write time, not the Secret's; a replica's clock would decide what is revoked |

**Choice:** (a). The key of the HMAC is 32 random bytes in `break_glass_fingerprint_key`, sealed by the key ring and resealed by
`secrets-reencrypt`; it is not derived from the ring, so a rotation of the ring changes no fingerprint, and the database alone does
not give an offline guess of a plaintext password. The session stores the generation (the row of its fingerprint), not a second
copy of the fingerprint. The hold stays: a new password still opens it.

*Amended on 2026-12-03 (decided by the development agent under the owner's rule of 2026-12-02):* the rotation hold of Q-AUTH-14 is
removed, with `auth.break_glass.rotation_hold` and `auth_lockout.password_changed_at` (migration `00189`). A replica with the old file
refuses and a later sighting of the same password ends nothing, so the 2 minutes in which every replica refused protected nothing. Nothing
else read the hold: its callers were the sign-in (`checkLockout`), the ledger's record and `unusable`, and `quader admin break-glass status`
(`rotationHoldUntil`). A replica that holds a replaced password reports `passwordStatus: superseded` in the settings status (R-AUTH-040),
where it said `ok` while refusing every sign-in.

**Applied in the spec:** R-AUTH-014 (password rotation, acceptance criteria), R-AUTH-015 (`status` shows `passwordFirstSeenAt`),
[architecture.md](architecture.md) R-ARCH-021 (the sealed column). Code: [breakglass_ledger.go](../../internal/auth/oidc/breakglass_ledger.go)
and `CheckRotation` in [breakglass.go](../../internal/auth/oidc/breakglass.go), `Create` and `entryFrom` in
[store.go](../../internal/auth/session/store.go), migration `00178_break_glass_password`. Tests:
`TestR_AUTH_014_AReplicaWithAnOlderPasswordFileRefuses`, `TestR_AUTH_014_ASessionOfAReplacedBreakGlassPasswordDoesNotAuthenticate`,
`TestR_AUTH_014_BreakGlassPasswordStatus` (unit), `TestR_AUTH_014_ARotationNoRunningReplicaNotices`,
`TestR_AUTH_014_ARotationARunningReplicaNotices` (integration area `login`).

### Q-AUTH-611 · A browser sign-in's flow state lives in a sealed cookie bound to the browser

Status: **Decided by the development agent under the owner's rule of 2026-12-02** (a question whose answer follows from the
product's purpose or a rule he already gave is decided, not presented). The rule here is availability of sign-in for everyone.
Closes H-211: every start wrote a row of `oidc_login_flow`, and one cluster-wide cap, `auth.rate_limit.max_pending_flows`
(100,000), answered `503 too_many_pending_logins` to everyone once a few hundred addresses or `/64` networks had filled it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Seal the flow into a cookie bound to the browser binding (chosen) | The start writes nothing; the callback opens and checks the cookie; the provider redeems a code once | No number of addresses fills anything on the server; no table, cap, cleanup or setting; any replica opens it with the key ring | The server no longer consumes a flow: a copied cookie and binding pass again, but only with a fresh code, which the provider issues only to a new authorization request; up to 2 KiB of cookie per flow travel to the callback |
| (b) A share of the cap per address (Q-AUTH-90 (c)) | Each address holds at most a few pending rows | Bounds one address | Does nothing against many addresses; a second counter per start |
| (c) A larger cap | `max_pending_flows` raised | Nothing to build | Grows only linearly with the attacker's addresses, and the table with it |

**Choice:** (a). R-AUTH-005 describes the cookie. Its expiry is sealed and checked by the server; `Max-Age` only tidies the
browser. The callback removes the cookie whatever the outcome, so a reload finds no flow. `auth.flow_starts` per address stays,
and so does `auth.flow_callbacks`, which now bounds the token requests a presented cookie can cause. `return_to` stays refused,
not cut, above its bound, which falls from 2,048 to 1,024 bytes: a cut path is another page or a broken percent-encoding, and
`/ui/` is what the product already does with every path it refuses; the UI's own routes are far shorter. The setting
`auth.rate_limit.max_pending_flows`, the problem `too_many_pending_logins` and the table `oidc_login_flow` go (migration
`00186_oidc_login_flow_drop`).

The command-line logins (R-AUTH-034, R-AUTH-036, built since) keep their rows in `cli_login`: the poller is a terminal that
holds no cookie of the browser, and the approval that mints a token must be seen once by the poll on any replica. Their pending
rows are bounded per address by `auth.flow_starts`; a filled table costs those logins only, because the browser sign-in no longer
shares a cap with them ([H-2721](#h-2721--distributed-starts-fill-cli_login-without-a-cap)).

**Applied in the spec:** R-AUTH-005 (the flow cookie, the bound of `return_to`), R-AUTH-006 (steps 1 to 3), R-AUTH-015 (after
a restore), R-AUTH-038, R-AUTH-042, R-AUTH-043; [backup-and-restore.md](backup-and-restore.md) R-BAK-004. Code:
[flowcookie.go](../../internal/auth/oidc/flowcookie.go), `StartFlow` and `callback` in [flow.go](../../internal/auth/oidc/flow.go),
`HandleStart` and `HandleCallback` in [login.go](../../internal/api/login/login.go). Tests:
`TestR_AUTH_006_ACallbackRefusesAFlowCookieThatIsNotThisBrowsersLiveFlow`, `TestR_AUTH_005_TwoFlowsInOneBrowserBothComplete`,
`TestR_AUTH_005_TheFlowCookieOfTheLongestReturnPathStaysUnder2KiB` (unit), `TestR_AUTH_042_BrowserLoginAcrossReplicas`
(integration area `login`).

### Q-AUTH-612 · A write's credential is authenticated again when its body has arrived

Status: **Decided by the development agent under the owner's D5 rule** (a narrowing ends the old grant at once; "whether a
revocation holds"). Closes H-104: R-AUTHZ-015's commit-time re-check decided the write again on the grants, for the subject the
request began with, so a token revoked or a session ended while a large upload ran still committed it. What made it real was a
stolen token whose holder starts a large upload before the revocation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The re-check reads the credential again by its ID (chosen) | `JobStanding.Reauthenticate`: the token or the session row from PostgreSQL, the principal through its cache, before the new index is begun; `/files/` through `Caller.Recheck`, a format's write through `Host.recheck` | One indexed read per write that waited for its body; the reader the delete job already uses; no new setting | A write pays the read even when nothing changed |
| (b) Run the authentication stage again on the request | The stage once more, with the secret of the headers | Exactly the stage's rules | Counts and audits a second attempt, its throttle and rejection events; the stage is behind the chain, not reachable from the host |
| (c) Ask the token and session caches by hash | The hash kept in the request | No query in the steady state | The hash travels beyond the stage; nothing gained over (a) at the rate of commits |

**Choice:** (a). `authz.Reauthenticator` is the seam: the decision point does not authenticate, so the files handler and the format
host take it beside their decider (`rawfiles.Options.Credentials`, `formathost.Options.Credentials`; the composition root requires it
for every host that serves requests). A revoked token is 401 `invalid_token`, an ended session 401 `session_expired`, a disabled or
deleted principal 401 `principal_disabled`, each with a challenge; nothing is committed, the spool goes as an aborted upload's does.
An expiry does not refuse, as for the delete job (Q-AUTHZ-261). A subject without a token or a session (anonymous, a certificate, a
system subject) has nothing to read again.

*Amended on 2026-12-03 (under the same D5 rule):* the re-check also reads the principal's groups and its external status again,
through the principal cache as its status (one entry holds all three), and the write is decided on them: a member removed from the granting
group while the body arrived no longer commits (it did, because the write was decided on the groups the request began with). The
reader is the stage's own (`principal.Store.Groups`, the same store), so the groups are the ones a new request would get, within
`auth.revocation_bound`. A CI token's principal is its mapping, which is no group's member (`memberRef` admits users and service
accounts): its groups stay empty, as the stage's, and its group grants come from its frozen bundle, decided on the new index. The
subject keeps what was lost (`authz.Subject.Narrowed`); a refusal that the groups and status the request began with would have
allowed is 403 `forbidden` whose sentence names it ("… is no longer a member of the group writers …"), also for a read that would
be 404: the request knew the repository when it began. No new setting.

| Changed while the body arrived | Answer |
|---|---|
| Member removed from the only granting group | 403 `forbidden`, the sentence names the group |
| Member removed from one of two granting groups | the write commits |
| User marked external | decided as external (R-AUTHZ-030); a refusal the mark alone causes says so |

**Applied in the spec:** R-AUTH-023 (revocation latency), [authorization.md](authorization.md) R-AUTHZ-015. Code:
[standing.go](../../internal/auth/standing.go) (`Reauthenticate`), [jobsubject.go](../../internal/authz/jobsubject.go)
(`Reauthenticator`, `Subject.Renewed`), `DecideOn` in [decide.go](../../internal/authz/decide.go), `caller` in
[handler.go](../../internal/api/rawfiles/handler.go), `recheck` in [state.go](../../internal/formathost/state.go). Tests:
`TestR_AUTHZ_015_AWritesCredentialIsAuthenticatedAgainWhenItsBodyArrived`, `TestR_AUTHZ_015_AFormatsWriteIsDecidedAgainWhenItCommits`,
`TestR_AUTHZ_015_ARefusalOfANarrowedSubjectNamesWhatItLost` (unit), `TestR_AUTHZ_015_ADeployIsDecidedAgainWhenItCommits`
(integration area `transfer`).

### Q-AUTH-613 · A provider access is sealed with a key that needs the session cookie

Status: **Decided by the development agent under the owner's words of 2026-12-04** ("… müssen die Credentials kryptografisch an seinen
Account gebunden werden, so dass niemand anders darauf zugriff bekommen/erschleichen kann"), as the coordinator chose it (CI decision
1); recorded here by package P4.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Seal with a key derived from the session cookie and the key ring, access token only, ended with the session (chosen) | HKDF(cookie secret, salt = the ring's derivation per key ID, info = purpose and binding); AAD = table, column, session, account and the binding | Neither the database and the ring, nor a cookie and a dump, open it; a token, a job or another session carries no cookie | A new session connects again (one redirect, silent at most providers) |
| (b) Seal with the key ring, as `repository_secrets` | The envelope of R-ARCH-021 | Kept across sign-ins | An operator with the database and the ring opens every value (H-1188, H-1304) |
| (c) A passkey (PRF) per user | A key wrapped by the authenticator | Kept, and the operator is out | A credential type Quader does not have; not every authenticator offers PRF |

**Choice:** (a). The column is registered as session-bound (`secrets.RegisterSessionBound`): `KeyRing.Seal` and `Open` refuse it, and
it is not one of `secrets.Columns()`, so the start-up's `RequireKeys`, the key-ring status, the re-encryption job and the backup's key
IDs never count it; a row under a key the ring lost is simply an access that no longer opens. The salt is derived per key ID
("quader ci-account v1"), so a rotation of the ring needs nothing.

**Rationale:** the account is not an authorization input; holding the access longer than the session buys one redirect and costs
the guarantee the owner asked for. The development agent would revisit (a) if users of token-only providers ask for a kept token,
then with (c).

**Applied in the spec:** R-AUTH-047; [architecture.md](architecture.md) R-ARCH-021 (the session-bound column);
[security/connected-accounts.md](../security/connected-accounts.md).

### Q-AUTH-614 · Connecting needs no recent sign-in, the break-glass session connects nothing, and a re-authentication drops the access

Status: **Decided by the development agent** (decisions f and g of the CI plan, package P4); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No recent sign-in; break-glass refused; a re-authentication ends the old session's access (chosen) | The connect starts from any user session; the new session of a re-authentication connects again | One rule: the access is bound to one cookie; connecting widens no right in Quader | One redirect after a re-authentication |
| (b) Recent sign-in before connecting | As for minting a token (R-AUTH-011) | — | Protects nothing a stolen session could not already do: the account grants nothing in Quader |
| (c) Reseal at the re-authentication | The callback holds the old and the new cookie | No redirect | A second path through the seal for a rare event |

**Choice:** (a). The trigger of migration 00201 deletes the access of a session whatever ends it, `reauth_rotated` included; the
break-glass session (emergency access) gets 403 `forbidden`.

**Rationale:** the account is read-only access at the provider and the user's own; the break-glass login is for emergencies. The
development agent would revisit (a) if re-authentications became frequent enough that the redirect annoys.

**Applied in the spec:** R-AUTH-047, R-AUTH-011.

### Q-AUTH-615 · The second factor is a security key declared by its public key in the values

Status: **Decided by the owner** (2026-12-06, #25-D1: "gerne Option A, sorge aber dafür, dass mehrere Security-Keys/Passkeys
registriert werden können.").

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Security key or passkey (WebAuthn); its public key declared in the values; a public page turns a key into the snippet (chosen) | `auth.break_glass.security_keys`, several, any one signs in | Nothing read out of the cluster, the database or a backup signs in; phishing-resistant; the values rule it, recovery is a values edit | A key or passkey must be at hand in the emergency; works only under the RP ID; a browser step |
| (b) TOTP; the seed a second key of the password's Secret | A code field on the form | Works at every address | Whoever reads the Secret reads the seed too, so it protects against a leaked password only; the seed must never rotate |
| (c) Both, either suffices | — | Each one's protection | Twice the tests and documentation |

**Choice:** (a), with several keys: each entry is named, any one signs in, and the registration page turns each further key into an
entry of its own. A factor enrolled through the UI and kept in PostgreSQL was not an option: it would need a database command to
recover and would be state the values cannot override (the owner's rule that the values file rules declared settings, 2026-11-30).

**Applied in the spec:** R-AUTH-048, R-AUTH-014, H-17.

### Q-AUTH-616 · Without a declared security key the password alone signs in

Status: **Decided by the owner** (2026-12-06, #25-D2: "Option A").

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Yes; the settings status and the session's banner say "password alone" (chosen) | No key declared is the sign-in of R-AUTH-014 | Setup stays one Secret; the tests and the development profile that sign in as local administrator stay as they are | H-17 stays live where no key is declared |
| (b) No; with the account enabled and no key, 403 `security_key_not_declared` | A key is mandatory | H-17 closes | A browser ceremony before the setup path the account exists for; every test that signs in as local administrator needs a software authenticator |

**Choice:** (a). Whoever enables the account decides its strength by declaring a key.

**Applied in the spec:** R-AUTH-048, R-AUTH-014, H-17.

### Q-AUTH-617 · A refused key costs no lockout count and no verification, and is answered as a wrong password

Status: **Decided by the development agent** (W25 plan, 2026-12-06); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The key first; a refused key is not counted and takes no Argon2id slot; one 401 `invalid_credentials` for either factor; user verification preferred, not required (chosen) | The order of R-AUTH-048 | Forging an assertion is infeasible, so counting it protects nothing and would let anyone lock the account; a flood without a key costs no 64 MiB verification; the answer is no oracle for the password | A guesser without a key learns nothing, a guesser with a stolen key still meets the lockout |
| (b) Count a refused key like a wrong password | — | One counter | Anyone can lock the recovery account without a key (H-210 stays live) |
| (c) Answer which factor failed | `invalid_password` and `invalid_security_key` | A clearer message | Tells a guesser with a stolen key that the password was right |

**Choice:** (a). The audit event names the factor and the check, for the administrator who reads it. User verification (a PIN or a
biometric) is not required: the password is the knowledge factor, and an emergency must not fail on a key without a PIN.

**Applied in the spec:** R-AUTH-048, R-AUTH-038.

### Q-AUTH-618 · The challenge travels sealed in a cookie, and an accepted challenge is claimed in PostgreSQL

Status: **Decided by the development agent** (W25 plan, 2026-12-06, and the build); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The challenge sealed in a cookie; the accepted ones claimed in `break_glass_challenge_used`, before the password is verified (chosen) | The challenge route writes no row; the claim is one statement, expired claims go in the same statement | Q-AUTH-611's rule that a start writes no row; a credential's guard never lives in Valkey (INV-3); a replayed assertion takes no Argon2id slot; the session's creation stays as it is | A wrong password after an accepted key spends the challenge: the UI draws a new one for every attempt anyway |
| (b) Claim the challenge in the session's transaction | — | A challenge is spent only by a sign-in | A replayed assertion with a guessed password reaches the verification; the session store learns of challenges |
| (c) Challenges as rows from the start | — | — | A start that writes a row lets any address fill a table |

**Choice:** (a). No WebAuthn library is added and no CBOR is parsed: the registration page hands the public key as
SubjectPublicKeyInfo (`getPublicKey()`), so the verification is about 250 lines over the standard library's ECDSA, Ed25519 and RSA. The
signature counter was not tracked at first; since
[Q-AUTH-20124](#q-auth-20124--a-signature-counter-that-does-not-grow-is-reported-not-refused) one that does not grow is reported.

**Applied in the spec:** R-AUTH-048, R-AUTH-042.

### Q-AUTH-619 · The relying party ID is the host of the base URL, the registration page is public, and a removed key ends its sessions

Status: **Decided by the development agent** (W25 plan, 2026-12-06, and the build); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) RP ID derived from `server.base_url`; registration page without a sign-in; a replica refuses a removed key's session and ends it at start (chosen) | No setting; the page writes nothing; the rule of a removed login provider | No invented option; recovery with every key lost and the IdP down; older replicas of a rollout cannot end what newer ones opened | A key does not sign in at an additional base URL on another domain (H-2587) |
| (b) An RP ID setting | `auth.break_glass.rp_id` | Any parent domain | A knob nobody asked for; a wrong value breaks every key |
| (c) Every replica ends a removed key's session on a request | As a disabled account | Faster end | A replica of the older configuration would end the sessions of a newly declared key during the rollout |

**Choice:** (a). The first replica of the rollout ends the removed key's sessions at its start.

**Applied in the spec:** R-AUTH-048.

### Q-AUTH-640 · npm's login routes are identity routes of the format: the repository must exist, and no right on it is checked

Status: **Decided by the development agent** (W-ID-A, 2026-12-06); it stands until the owner objects.

npm sends its login start, its legacy login and its logout to the registry URL, so the routes lie below the format's prefix, where the
dispatcher decides the route's action on the repository before any handler runs. A caller who logs in holds no right yet, and the
repositories people log in to are rarely public.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Identity routes of the format: a route flag skips the coarse check, the format host's command-line login answers (chosen) | `formats.Route.Identity`, `Host.Logins` ([ADR-334](../decisions.md#adr-334--the-format-contract-gains-identity-routes-and-the-hosts-command-line-login)) | Every request below the prefix still passes the dispatcher, so the Bastion marking and the read-only doors of R-BAS-013 hold; npm's error shape; the repository is resolved once | A change of the frozen contract |
| (b) Routes of the composition root beside the dispatcher | Handlers mounted at the three paths | No contract change | Breaks the rule that only the dispatcher serves below a package family (R-BAS-013) |
| (c) The read right as the coarse check | As every read route | No exception | A login at a private repository answers 401, and npm can never log in where it is needed |

**Choice:** (a). **Amended on 2026-12-26:** the repository is decided with the credential the login presents
([Q-ARCH-14990](architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)); a login's start looks
none up, and its approval does (Q-AUTH-8180).

**Applied in the spec:** R-AUTH-034, R-AUTH-035, [formats/npm.md](formats/npm.md) R-NPM-020, R-NPM-021, [architecture.md](architecture.md) R-ARCH-008.

### Q-AUTH-641 · npm's login mints the approver's rights and offers "only this registry"

Status: **Decided by the development agent** (planner's P9, W-ID plan, 2026-12-06); it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The approver's own rights by default, "only this registry" (`read` and `deploy` on the repository the login started at) as the narrower choice (chosen) | One click for a plain user, as a token of the profile page; the narrower choice covers install and publish | A default token reaches every repository the approver may read |
| (b) "Only this registry" by default | Narrow | A team that installs from one registry and publishes to another needs two logins |

**Choice:** (a). The approval API takes any `scope` the approver names (R-AUTH-024); a device keeps the scope it requested unless the
approver names another.

**Applied in the spec:** R-AUTH-034 step 2, R-AUTH-036.

### Q-AUTH-642 · The device page addresses a login by a public ID the typed user code issues

Status: **Decided by the development agent** (W-ID-A, 2026-12-06); it stands until the owner objects.

Only hashes of a login's public ID are stored, so the server cannot hand a device login's ID to the page that types its code.
`POST /api/v1/auth/device/verify` therefore issues a new public ID for the pending login of the code and answers it with the record;
the page reads, approves or denies by it, as npm's page does by the ID in its `loginUrl`. A second verification of the same code issues
another ID, and the earlier one stops working: the browser that typed the code last holds the login, which is the browser of the user
who looks at the terminal unless the code was passed on (H-15).

**Applied in the spec:** R-AUTH-036.

### Q-AUTH-643 · The approval checks the token's creation, and a failure at the poll ends the client's wait

Status: **Decided by the development agent** (W-ID-A, 2026-12-06); it stands until the owner objects.

The token is minted at the poll, in the transaction that consumes the approval. The approval runs every check of a token creation
that needs no transaction (scope, lifetime, `auth.tokens.pat.allowed_groups`) and refuses the approval with that problem, so the page
says why. What can only fail at the mint (the limit of active tokens reached in between, the approver disabled) answers the poll: npm
gets a 4xx, which ends its wait, the device the problem of the failure (a 4xx or 5xx, which ends a standard client's wait too); the approval stays and expires with the login.

**Applied in the spec:** R-AUTH-034 steps 2 and 3, R-AUTH-036.

### Q-AUTH-644 · The approval API takes a UI session only

Status: **Decided by the development agent** (W-ID-A, 2026-12-06); it stands until the owner objects.

The token an approval mints belongs to the person in the browser. A personal access token approving a login would mint a second
token from the first without the derivation rule of R-AUTH-027 and without a recent sign-in. The record, the verification and both
decisions therefore answer `403 session_required` to every credential but a UI session, as the connected accounts do (R-AUTH-047);
the decisions also need a recent sign-in (R-API-007). The local administrator, who holds no tokens, gets `403 break_glass_restricted`.

**Applied in the spec:** R-AUTH-034 step 2, R-AUTH-036, [api-and-ui.md](api-and-ui.md) R-API-007.

### Q-AUTH-645 · A refused legacy password counts as a refused credential

Status: **Decided by the development agent** (W-ID-A, 2026-12-06); it stands until the owner objects.

npm's legacy login validates a token that arrives in a body, so it would otherwise be a way to try well-formed fake tokens against
PostgreSQL that the failed-credential throttle does not see. The authentication stage decides the password as a presented credential, with
the throttle of the client's address (`auth.credential_failures`, R-AUTH-038): a refused password counts, and a throttled address
gets 429 for a password the caches do not know.

**Applied in the spec:** R-AUTH-035, R-AUTH-038.

### Q-AUTH-646 · An unknown or collected device code answers invalid_grant

Status: **Decided by the development agent** (W-ID-A, 2026-12-06); it stands until the owner objects.

RFC 8628 §3.5 names `expired_token` for an expired device code and leaves an unknown one to RFC 6749's `invalid_grant`. A login row
outlives its expiry until the cleanup deletes it (R-AUTH-043): while it exists the poll answers `expired_token`, afterwards, and for a
device code that never existed or whose token was collected, `invalid_grant`. Every one of them ends a standard client's wait.

**Applied in the spec:** R-AUTH-036.

### Q-AUTH-647 · The token's lifetime is capped by the personal token maximum at the offer and at the mint

Status: **Decided by the development agent** (W-ID-A, 2026-12-06); it stands until the owner objects.

`auth.cli_login.token_ttl` (30 days) is offered unless the effective personal token maximum (R-AUTH-026, R-AUTH-040) is shorter; the
record says when it cut the offer (`ttlCapped`). The approver may choose at least 60 seconds and at most the offer. At the mint the
decided lifetime is capped again by the maximum then in force, so a maximum lowered between approval and poll holds.

**Applied in the spec:** R-AUTH-034, R-AUTH-036.

### Q-AUTH-660 · The SCIM connector is a marked service account without any role

Status: **Decided by the development agent** (W-ID plan P2, 2026-12-06, and the build); it stands until the owner objects.

R-AUTH-039 bound the connector account to "the administrator role or the narrower identity role" with the scope
`identities:read`/`identities:write`. There is no identity role (R-AUTHZ-010), and a token of `identities:*` never holds `roles:write`,
so under Q-AUTHZ-69 it could not deactivate an administrator.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A service account `scim` that `quader migrate` creates and marks; no role, no membership; the SCIM routes accept its token alone and apply R-AUTH-039's rules in the handler (chosen) | The token's power is exactly SCIM's; on every other route it is an account with nothing | A leaked token reaches no repository, policy, CI mapping or other token | The SCIM handler, not the decision point, enforces who may be changed |
| (b) A service account bound to `security-admin` | The decision point decides | No handler rule | The token would reach policies, CI and tokens; it still could not change an administrator |
| (c) A new system role `identity` | A role of its own | A grant like any other | A role whose holders the IdP could then fill; one more capability set to review |

**Choice:** (a). The schema refuses a role binding, a group membership or a policy entry of the marked account (`AI012`), and the API
answers `409 managed_by_config`. An unmarked instance account named `scim` is marked by `quader migrate` only while it holds no role, no
membership, no policy entry and no technical token; otherwise the run stops and names what to remove. Its tokens carry the empty scope
(Q-AUTH-1360).

**Applied in the spec:** R-AUTH-039. Code: [00215_scim_connector.sql](../../internal/meta/postgres/migrations/), the connector in
[scim.go](../../internal/auth/principal/scim.go), the handler's admission in [service.go](../../internal/scim/service.go).

### Q-AUTH-661 · The connector's token is declared in the values or issued on the settings page

Status: **Decided by the development agent** (W-ID plan P1, 2026-12-06, and the build); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Declarable in the values (`scim.token.existingSecret`, read by `quader migrate` alone, read-only on the API and the screen) and, when not declared, issued on the settings page; `quader admin scim token generate` (chosen) | The Bastion's declared token (R-BAS-127) for SCIM | "Values file rules them all"; a fresh database gets the same token back; an installation without GitOps issues it in one click | Two paths to document |
| (b) Issued on the screen only | One path | Simple | A restore or a fresh database loses it; it cannot live in a Secret the IdP's setup also reads |
| (c) Declared only | One path | Simple | An installation without a Secret workflow has no way |

**Choice:** (a). Declared, the value is the connector's one live token, stored without an expiry; a new value replaces it at the
next rollout, a removed declaration revokes it, and a value Quader revoked (perhaps as leaked) or that expired is never stored again:
the run stops. Revoking, rotating or issuing beside it answers `409 managed_by_config`. Issued, it has the lifetime of the
service-account maximum, and a second issue revokes the first with reason `rotated`.

**Applied in the spec:** R-AUTH-039; [tokens-and-credentials.md](../security/tokens-and-credentials.md). Code:
[scim.go](../../internal/auth/token/scim.go), [migrate_scim.go](../../internal/app/migrate_scim.go),
[admin_scim.go](../../cmd/quader/admin_scim.go), [_scim.tpl](../../deploy/helm/quader/templates/_scim.tpl).

### Q-AUTH-662 · SCIM adopts an existing user at its first write, never a group

Status: **Decided by the development agent** (W-ID plan P3, 2026-12-06, and the build); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) SCIM sees every user but the local administrator and the system users, and adopts a `jit` or `admin` user at its first write; it sees only groups of origin `scim` (chosen) | An installation whose people signed in by JIT switches to SCIM without a failure per user | The IdP finds the user by its filter and takes it over | An administrator's own user becomes the IdP's |
| (b) SCIM sees only users it created | No adoption | Nothing changes hands | Every existing user's create fails `409 uniqueness`; offboarding never reaches them |
| (c) SCIM adopts groups too | Groups change hands as users do | Symmetric | A group carries an administrator's bindings and project memberships; handing it to the IdP silently moves control |

**Choice:** (a). The adoption writes origin `scim` and the `externalId` and records `user.updated` with the fields `origin` and
`externalId`. A group of another origin answers a POST of its name `409 uniqueness` and is not returned by a filter.

**Applied in the spec:** R-AUTH-039.

### Q-AUTH-663 · An administrator disables and deletes a SCIM user, and enables only what an administrator disabled

Status: **Decided by the development agent** (W-ID plan P4, 2026-12-06, and the build; amended in W-ID-D the same day); it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Disable and delete stay; name, e-mail, display name, identity links and an enable after a disable of SCIM or the dormancy answer `409 managed_by_scim`; an administrator enables after an administrator's disable; SCIM's `active: true` lifts only a disable of SCIM or the dormancy (chosen) | Taking access away is never blocked; giving back what the IdP took is the IdP's, giving back what an administrator took is an administrator's | The emergency path stays and can be undone; the IdP owns the identity | Two kinds of disable to tell apart (`disabledReason`) |
| (b) An administrator changes everything | No refusal | Flexible | The next SCIM write overwrites the change silently; an enable gives back what the IdP took |
| (c) An administrator changes nothing of a SCIM user | Pure ownership | Simple | An emergency disable waits on the IdP |

**Choice:** (a), Q-AUTHZ-69's own rationale: ending sessions and revoking tokens only take access away. The external flag
(R-AUTH-044) stays an administrator's: SCIM never writes it.

**Amended in W-ID-D:** as first built, an administrator's enable of every SCIM user answered `409 managed_by_scim`, also after an
administrator's own disable, which SCIM's `active: true` refuses to lift too: such a user could only be deleted, and the IdP, which still
holds it as active, sends no `active: true` that could reach it. The enable now passes when `disabledReason` is `admin`
([user page](api-and-ui.md#q-ui-1802--a-scim-users-page-says-so-keeps-its-fields-read-only-and-offers-enable-only-after-an-administrators-disable)).

**Applied in the spec:** R-AUTH-039, R-AUTH-016.

### Q-AUTH-664 · The link rule defaults to the username

Status: **Decided by the development agent** (W-ID plan P5, 2026-12-06, and the build); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `link_by: username` by default, `external_id_claim` for providers whose tokens carry the directory ID (chosen) | The first login claims the pending link whose username equals the mapped one | Works behind Dex, whose ID tokens carry no `oid` | A pending link is claimed by its username alone (H-2516, closed by Q-AUTH-668) |
| (b) `external_id_claim` by default | The claim must equal the `externalId` | Immune to a chosen username | Fails behind a broker that forwards no directory ID |

**Choice:** (a). With `external_id_claim` the username claims no pending link of a SCIM user, so the link of a SCIM user cannot be
taken by a login whose user chose its name. Since [Q-AUTH-668](#q-auth-668--scim-links-by-name-only-behind-a-private-login-provider)
`link_by: username` is refused behind a public issuer.

**Applied in the spec:** R-AUTH-039. Code: [provisioner.go](../../internal/auth/principal/provisioner.go),
[claims.go](../../internal/auth/oidc/claims.go).

### Q-AUTH-665 · The SCIM routes are listed in the OpenAPI document with SCIM's own bodies and errors

Status: **Decided by the development agent** (the build, 2026-12-06); it stands until the owner objects.

The plan called SCIM "a protocol, not in the generated API". Every route below `/api/v1/` must be in the document: the route
table refuses a route that is not, and the authorization step decides by the document's declaration (R-API-002, R-API-008).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fifteen SCIM operations in the document with free-form `application/scim+json` bodies, the SCIM error response and `authenticated: true`; the handler admits the connector alone (chosen) | The OAuth token exchange's pattern (R-CI-007) | The route table, the authorization step and the reference know them | The generated clients carry operations no screen calls |
| (b) An exemption of `/api/v1/scim/` from the document's check | A protocol outside the API | The document stays the API's | A route nobody checks; a second rule for the route table |

**Choice:** (a). The If-Match rule (R-API-012) exempts SCIM's PUT and PATCH: SCIM advertises ETag as unsupported. The chain's refusals
below `/api/v1/scim/v2/` are answered in SCIM's error shape.

**Applied in the spec:** R-AUTH-039; [api-and-ui.md](api-and-ui.md) R-API-007 (the issue of the token needs a recent sign-in).

### Q-AUTH-666 · A CI token's triggering users and service accounts are read with every request

Status: **Decided by the development agent on 2026-12-09**, when R-CI-024's evaluator was built; it stands until the owner objects.

Context: a CI token's bundle names, per contribution, the user who triggered the job and the service accounts whose grants it carries,
by principal ID ([ci-federation.md](ci-federation.md) Q-CI-106). R-CI-024 bounds the token by the user's rights "at use time", and an
account disabled after the exchange gives nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The stage reads them with every request, through the principal cache (chosen) | Status, kind, name, external flag and groups of each, once per request; the commit-time re-check of a write and the explanation of a token read them again | A user disabled or an account removed while the token lives counts at the next request, as for every other credential; the cache answers the steady state | One cache read per named principal per request, at most 64 accounts and one user per contribution |
| (b) Freeze them at the exchange | No read at use | Cheapest | A disabled user's job keeps the person's rights for the token's life, which R-CI-024 rules out |
| (c) The evaluator reads them | — | — | The evaluator reads no store (R-AUTHZ-015) |

**Choice:** (a). A principal that is not found is left out and allows nothing; a store that does not answer fails the request as for
the token's own principal (503). The subject carries them as `CIPrincipals`, which only the stage, the re-check and the explanation set.
**Rationale:** the same rule as the token's own principal (R-AUTH-016), so "at use time" holds without a second cache. The development
agent would revisit the per-request read if a measurement shows it in a hot path.
**Applied in the spec:** R-AUTH-016, [ci-federation.md](ci-federation.md) R-CI-024, [authorization.md](authorization.md) Q-AUTHZ-422.
Code: `ciPrincipals` of [ci_principals.go](../../internal/auth/ci_principals.go), `accept` of [stage.go](../../internal/auth/stage.go),
`Standing` and `Reauthenticate` of [standing.go](../../internal/auth/standing.go), `Token` of
[explain_subject.go](../../internal/auth/explain_subject.go); `TestR_CI_024_TheStageReadsTheBundlesUsersAndAccountsNow`.

### Q-AUTH-667 · At a public login issuer a pending link needs more than the name

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Public issuer: the subject, or a verified address equal to the stored one; private issuer: the name (chosen) | | Nobody signs up at a public service with a chosen name and takes an account | Pre-provisioning at a public issuer needs the address or the subject |
| (b) The subject always | | Exact | Administrators rarely know it |
| (c) A verified address always | | One rule | Private IdPs without `email_verified` |

**Choice:** (a). The user create accepts a `subject` per identity and links it at once; a pending identity at a public provider without a
subject and without a stored address answers `422`. **Applied in the spec:** R-AUTH-007 (first login, providers with open
registration), R-AUTH-016.

**As built:** the domain of the two addresses is compared without regard to the case of its ASCII letters, every other character and the
local part (RFC 5321 §2.4) exactly, in Go ([Q-AUTH-900](#q-auth-900--the-domain-of-a-pending-links-address-ignores-the-case-of-ascii-letters-only)). With another `claims.email` than `email` no address is verified, so only
the subject links the account (Q-AUTH-703). A login that may not claim the link fails with `pending_link_unverified`
(Q-AUTH-671). The 422 is `subject_or_email_required`, its entry at `/email` with the reason `one_of_two`; a patch that leaves such a link on a user without an
address answers it too. A patch links a pending user by its subject (Q-AUTH-671). Code:
[pending.go](../../internal/auth/principal/pending.go), [users_api.go](../../internal/api/v1/users_api.go).

### Q-AUTH-668 · SCIM links by name only behind a private login provider

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The start-up refuses `auth.scim.link_by: username` when `auth.scim.login_provider` is public; `external_id_claim` stays (chosen) | | The same rule as Q-AUTH-667 for SCIM's users | One configuration more to set |
| (b) Allowed | | | H-2516 for SCIM |

**Choice:** (a). Code: `validateAuthIdentity` in [auth_identity.go](../../internal/config/auth_identity.go). **Applied in the spec:**
R-AUTH-039, R-AUTH-007 (providers with open registration).

### Q-AUTH-669 · `public_issuer` is true wherever users choose their own names

Status: **Decided by the development agent on 2026-12-09**; it stands until the owner objects.

Q-AUTH-667 and Q-AUTH-668 hold only where `public_issuer` says the truth. An issuer that an organization runs can still pass on
names its users chose: a broker such as Dex or Keycloak with a connector to GitHub, GitLab.com or a social login forwards the
upstream account's name.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `public_issuer: true` wherever users choose or change their own usernames, a connector of a public service behind a private issuer included (chosen) | The setting names who controls the username claim | The pending-link rule and the group-rule checks hold where the risk is | An administrator has to know what the broker's connectors forward |
| (b) `public_issuer: true` only for an issuer with open registration | The setting names who runs the issuer | Simple to decide | A GitHub connector behind a private Dex hands a pending account to whoever registers the name |

**Choice:** (a). **Applied in the spec:** R-AUTH-007 (providers with open registration); the configuration reference
([sign-in-and-identity.md](../manual/administer/sign-in-and-identity.md)) and
[login-and-sessions.md](../security/login-and-sessions.md).

### Q-AUTH-671 · A pending link the sign-in may not claim has a reason of its own, and a patch links it by the subject

Status: **Decided by the development agent on 2026-12-09**; it stands until the owner objects.

Context: Q-AUTH-667 refused a first sign-in at a public issuer that may not claim a pending link with `username_taken`, which tells
the real person that someone else holds the name. And the subject could be given only at the create, so a pending user had to be
deleted and created again to be linked.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A reason `pending_link_unverified` whose error page says what to do; a patch's identity takes a `subject` and links it (chosen) | The page names the two ways out: the verified address, or an administrator who links the account | The person learns the account waits for them; the administrator keeps the user, its groups and its grants | The reason tells a stranger who chose the name that an account of it waits for its first sign-in, where `username_taken` told only that the name is held |
| (b) Keep `username_taken`, link by deleting and creating again | Nothing to build | — | The real person asks for a name that is theirs; a delete drops the user's memberships and grants |

**Choice:** (a). The error page speaks English or German by `Accept-Language`, as the web interface's locales. A patch's identity with
a subject replaces the user's pending link of that provider with the linked identity; the same subject again changes nothing; a subject
that is another user's, or a provider at which the user is linked to another subject, answers `409 identity_already_linked`. The
replaced pending link is named in `pendingLinksRemoved` of `user.updated` (Q-AUTH-205), so a replay after a restore removes the link
the administrator narrowed to one subject rather than bringing back the claim by address. On a user who has a linked identity
already, the subject needs `roles:write` ([Q-AUTHZ-550](authorization.md#q-authz-550--another-login-on-an-account-in-use-needs-roleswrite)).
**Rationale:** the stranger learns nothing that changes what they can do: the link still needs the mailbox or the subject.
**Applied in the spec:** R-AUTH-007 (first login, acceptance criteria), R-AUTH-016 (the `PATCH` row), Q-AUTH-21's refusals. Code:
`claimPendingLink` in [pending.go](../../internal/auth/principal/pending.go), `patchIdentity` in
[manager.go](../../internal/auth/principal/manager.go), [page.go](../../internal/api/login/page.go);
`TestR_AUTH_007_APendingLinkAtAPublicIssuerIsNotClaimedByTheName` (integration), `TestR_AUTH_006_ErrorPage` (unit).

### Q-AUTH-680 · A download grant ranks between Authorization and the session cookie

Status: **Decided by the development agent on 2026-12-10**, building package TF-2; it stands until the owner objects.

Context: [endpoints.md](endpoints.md) R-EP-021 makes a download grant in the query a credential where `Authorization` is absent. Its
place among the sources, its method name and its answer on a route that does not declare it were open.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Within item 2, after the header and before the cookie; method `grant`; a grant on any other route is `401 invalid_grant` (chosen) | A grant is read only without `Authorization`; a browser's cookie never decides beside it | The item numbers the spec cites stay; the URL decides what a link to it opened, whoever clicks it; a stray grant is a refusal, never an anonymous read | A signed-in user who opens a grant URL acts as the grant's token |
| (b) After the cookie | The cookie wins in a browser | The user's own session decides | The same URL answers differently by who opens it; a revoked grant behind a cookie goes unnoticed |
| (c) A grant on an undeclared route is ignored | The request is anonymous | Lenient | A credential that is present and invalid would fall through to anonymous, against this requirement's rule |

**Choice:** (a). A parameter's name is read as sent: an escaped name (`qdr%5Fsig`) is no grant's. The method `grant` names the source in
the audit actor, the request log and `quader_auth_attempts_total`, beside the token's ID.
**Applied in the spec:** R-AUTH-001 item 2; [endpoints.md](endpoints.md) R-EP-021, Q-EP-105 to Q-EP-107. Code: `Stage.Authenticate` and
`byGrant` of [grant.go](../../internal/auth/grant.go); `TestR_EP_021_AuthorizationDecidesOverAGrant`,
`TestR_EP_021_AGrantDecidesOverTheSessionCookie`.

### Q-AUTH-681 · An Ollama key is a row of api_token of its own type, found by its fingerprint

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A row of `api_token` of the type `olk`, `secret_sha256` the key's fingerprint (chosen) | The key is a credential beside the tokens | Scope, expiry, endpoints binding, revocation and its causes, last use, notices, audit and the cache exist once and apply unchanged | A column named for a secret holds the hash of a public value |
| (b) A table `ollama_key` of its own | A key is no token | Clean naming | Every mechanism of (a) a second time, and a second place a disabled user's credentials must end |
| (c) A user's SSH keys, shared with Git over SSH | One key list per user | One screen | Git over SSH (AUTHN-041) is deferred; a Git key authenticates a person at a terminal, an Ollama key a server process, and sharing them would give a Git key a registry's rights |

**Choice:** (a). The column's name is the only cost, and the fingerprint is what a user compares with `ssh-keygen -lf`.
**Applied in the spec:** [R-AUTH-049](#r-auth-049--an-ollama-key-an-ollama-servers-public-key-as-a-users-credential); ADR-382.

### Q-AUTH-682 · The timestamp window is five minutes and the nonce is not recorded

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ts` within 300 seconds either way; the nonce is not recorded (chosen) | A signed request can be used again inside the window | No state; a replay yields a registry token of the scope signed, which lives 300 seconds (`oci.token_lifetime`) and is what the response gave anyway | A captured request works for five minutes (H-3117) |
| (b) The window and every nonce recorded once in PostgreSQL | Replays refused | Closes H-3117 | A write per token request on the pull path; a table to clean |
| (c) The nonce recorded in Valkey | Replays refused while Valkey runs | Cheap | Valkey never decides who a caller is on this page; without it the check is per replica |
| (d) No time check | — | Clocks never matter | A captured request works forever |

**Choice:** (a). The request and its response cross the same TLS connection; whoever can read the one reads the other.
**Applied in the spec:** [R-AUTH-050](#r-auth-050--ollamas-signed-token-request), [H-3117](#h-3117--a-signed-token-request-can-be-replayed-for-five-minutes); ADR-382.

### Q-AUTH-683 · The user pastes the server's public key; Quader makes no key for a client

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The user pastes `id_ed25519.pub` (chosen) | One copy of one public line | The private key never leaves the server; ollama.com asks the same (`https://ollama.com/settings/keys`, Ollama's FAQ) | A step on the server's machine |
| (b) Quader makes a key pair and shows the private half once | No file to read | — | A private key through a browser; replacing the server's key changes its identity at ollama.com too |
| (c) The first request of an unknown key is offered to the signed-in user to accept | No copy | — | A screen that binds an unknown key to whoever clicks it, which a link can bring a user to |

**Choice:** (a). **Applied in the spec:** R-AUTH-049, [api-and-ui.md](api-and-ui.md) R-UI-284, [formats/ollama.md](formats/ollama.md) R-OLL-019; ADR-382.

### Q-AUTH-684 · An Ollama key's row keeps the line the user pasted

Status: **Decided by the development agent on 2026-12-12**, building package OL-P2 — selected from the options below; it stands until the
owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A column `public_key` that only an `olk` row holds (chosen) | The line as pasted, comment included | The key list shows the comment, which names the server (`user@host`); the fingerprint can be computed again from it | A column for one type |
| (b) The comment in `description` | No new column | — | Overwrites what the user wrote, or loses the comment |
| (c) Only the fingerprint | Nothing more stored | Least data | A user who has three servers tells them apart by a hash, which is never the plain way ([api-and-ui.md](api-and-ui.md) R-UI-283) |

**Choice:** (a). A check ties the column to the type. **Applied in the spec:** R-AUTH-049; ADR-382.

### Q-AUTH-685 · The token lists show an Ollama key only when its type is asked for

Status: **Decided by the development agent on 2026-12-12**, building package OL-P2 — selected from the options below; it stands until the
owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `GET /api/v1/tokens` without `type` leaves `olk` out; `type=olk` lists keys (chosen) | Tokens on the token screens, keys on their own list | The token screens show no row whose hint is a fingerprint and offer no rotation a key refuses; an administrator still finds every key | A filter with a default that is not "everything" |
| (b) Every list shows keys beside tokens | One list | — | The own token screen shows keys by their fingerprint and offers a rotate that answers 403 |
| (c) The token routes do not know keys at all | Clean separation | — | An administrator could not find or revoke a user's key through R-AUTH-028 and R-AUTH-029 |

**Choice:** (a). `GET`, `DELETE /api/v1/tokens/{id}` reach a key by its ID as any token. **Applied in the spec:** R-AUTH-049; ADR-382.

### Q-AUTH-686 · whoami states a session's end without another request

Status: **Decided by the development agent on 2026-12-14**, building package RS-20 — selected from the options below; it stands until the
owner objects. Built: `ExpiresAt` of `session.Info` ([store.go](../../internal/auth/session/store.go) `expiresAt`), passed by the stage
as the credential's `ExpiresAt` to [sessions_api.go](../../internal/api/v1/sessions_api.go).

The UI's warning before a session ends ([api-and-ui.md](api-and-ui.md) R-UI-002) needs the end. A session ends at the earlier of two
deadlines (R-AUTH-011); the idle one moves with every request, the absolute one never.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `credential.expiresAt` holds the earlier deadline as of the answer (chosen) | One member, one meaning for every credential: when it stops authenticating | No member beside the token's; the value is the one that matters now | A later request makes it stale; the reader reads it again before it acts |
| (b) Two members, the absolute and the idle deadline | Both facts | A reader sees which one ends the session | Two members for one question; a reader still has to take the earlier |
| (c) Seconds left instead of a time | No clock comparison | Immune to a browser's wrong clock | A second meaning beside the token's `expiresAt`; stale as soon as it is read |

**Choice:** (a). The idle deadline counts from the replica's kept `last_seen_at`, a lower bound of the row's, so the value is never later
than the session's real end. **Applied in the spec:** R-AUTH-028.

### Q-AUTH-687 · The status names the local administrator and its lockout rule

Status: **Decided by the development agent on 2026-12-14**, building package RS-20 — selected from the options below; it stands until the
owner objects. Built: `authSettings` of [authsettings_api.go](../../internal/api/v1/authsettings_api.go).

[api-and-ui.md](api-and-ui.md) R-UI-032 shows the local administrator's lockout state and threshold with **Unlock**, which is
`POST /api/v1/users/{username}/unlock` of the account's name.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `status.breakGlass` adds `username` and `lockout` (`threshold`, `windowSeconds`, `durationSeconds`) from the configuration (chosen) | The page reads one answer | The values are configuration, read-only like the rest of the status | Two members more |
| (b) The page reads the user list for the account and shows no rule | No change of the answer | — | A second read and a permission (`identities:read`) the settings' reader may lack; no threshold |

**Choice:** (a). The name is no secret of the account (its password and keys are); a reader of the settings is an administrator or holds
`settings:read`. **Applied in the spec:** R-AUTH-040.

### Q-AUTH-688 · A Terraform login's token is a PAT that reads every Terraform repository of the person

Status: **Decided by the development agent on 2026-12-14**, building package FC-30 — selected from the options below; it stands until the
owner objects. Built: `TerraformScope` of [code.go](../../internal/auth/clilogin/code.go), `ViaTerraformLogin` of
[token/service.go](../../internal/auth/token/service.go).

Both clients use the token they store for everything they do with the host: discovery, module and provider versions, downloads. Neither
publishes; Quader's upload is curl's (R-TF-004). The authorization endpoint is one path of the installation, which knows the host but not
the repository bound to it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A PAT of `createdVia: terraform-login`, scope read on `@any:terraform`, lifetime `auth.cli_login.token_ttl` capped by the PAT maximum, which the approver may shorten (chosen) | One token per login, listed and revoked with the person's tokens as "Terraform login on <time>" ([Q-UI-2133](api-and-ui.md#q-ui-2133--a-terraform-logins-token-is-listed-as-a-terraform-login-on-its-time)) | Covers what the clients do on every host of the installation with one login; no write right leaves the browser; the person's existing token page revokes it | Reads every Terraform repository the person reads, not only the one bound to the host (H-3655) |
| (b) Scope read on the one repository bound to the host | The narrowest token (a virtual repository's members are read through it, R-AUTHZ-009) | Least privilege | The repository must travel through the authorization request, a parameter of the announced endpoint the client keeps; every host needs a login of its own |
| (c) The person's whole rights, as npm's default | The device grant's default | Nothing to explain | A Terraform client never writes; a stored file with write rights on every repository is a gift |

**Choice:** (a). No refresh token, as for the device grant (Q-AUTH-3): the person runs the login again. **Applied in the spec:** R-AUTH-036,
[formats/terraform.md](formats/terraform.md) R-TF-009, [api-and-ui.md](api-and-ui.md) R-UI-004.

### Q-AUTH-689 · A Terraform login's code is 256 random bits in place of the poll secret, and a wrong exchange spends it

Status: **Decided by the development agent on 2026-12-14**, building package FC-30 — selected from the options below; it stands until the
owner objects. Built: `issueCode` of [decide.go](../../internal/auth/clilogin/decide.go), `ExchangeCode` of
[code.go](../../internal/auth/clilogin/code.go).

RFC 6749 §4.1.2 asks for a short-lived code of single use and §10.5 for its revocation when it is used twice. The row already has a
column whose hash finds it under a lock and whose consumption mints exactly one token.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The approval issues 256 random bits, whose SHA-256 replaces `poll_secret_sha256` in its transaction; the code lives until the row expires (`auth.cli_login.ttl`); a known code with a wrong verifier or redirect ends the login (chosen) | The poll secret of a pending terraform row is a random value no one learns | One lock and one conditional consumption for every kind; an intercepted code is spent by its first wrong try and yields nothing; the code is never stored in plain | The code may be exchanged until the login's end, not within a minute |
| (b) A column of its own with a lifetime of 60 s | A separate code | Closer to the RFC's "maximum of 10 minutes", narrower window | A column and an index more for the same lock; a slow client loses a login the person approved |
| (c) A failed exchange counts but leaves the code valid | A counter per row | A client's mistake can be retried | Gives an attacker who holds the code tries at the verifier, which PKCE is meant to make useless |

**Choice:** (a). A refusal of the authorization request and a denial are never sent to the loopback: the browser shows them, and an
`error` at the loopback would only name the refusal to a listener that may not be the client. **Applied in the spec:** R-AUTH-036.

### Q-AUTH-690 · A Terraform login's redirect is the loopback of the announced ports, and its approval page opens on server.base_url

Status: **Decided by the development agent on 2026-12-14**, building package FC-30 — selected from the options below; it stands until the
owner objects. Built: `CheckRedirect` and `StartCode` of [code.go](../../internal/auth/clilogin/code.go).

Both clients listen on `127.0.0.1` on a free port of the announced range and send `http://localhost:<port>/login` (their
`command/login.go`). The host a client logs in to may be a bound host (R-EP-006) where the person has no session.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `http`, the host `localhost`, `127.0.0.1` or `[::1]`, a port from 10000 to 10010, the path `/login`, nothing else; the approval page opens on `server.base_url`, or the request's base URL where none is set (chosen) | The redirect must name the machine the browser runs on | The code never leaves that machine; the page opens where the person's session lives | A client with another path or port is refused |
| (b) Any loopback port and path (RFC 8252 §7.3) | The native-app rule | Every loopback client | Nothing announces such a client; a wider door for no client |
| (c) The approval page on the host asked | The page beside the client's host | One address | A bound host carries no UI session (R-EP-006), so the person signs in again or cannot |

**Choice:** (a). The approval page names the host the client asked, so the person sees which host the token is for. **Applied in the
spec:** R-AUTH-036, [api-and-ui.md](api-and-ui.md) R-UI-004.

### Q-AUTH-691 · The settings' status carries the Bastion token's lifetime

Status: **Decided by the development agent on 2026-12-14**, building package SW-6a — selected from the options below; it stands until the
owner objects. Built: `authSettings` of [authsettings_api.go](../../internal/api/v1/authsettings_api.go).

The token dialog of a Bastion starts with the installation's default lifetime and is bounded by its maximum
([api-and-ui.md](api-and-ui.md#q-ui-2137--the-bastion-tokens-lifetime-starts-with-the-installations-default) Q-UI-2137); the UI could not
read either. `auth.tokens.bst` is configuration only, never a runtime setting.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `status.bastionTokens` (`defaultTTLSeconds`, `maxTTLSeconds`) of `GET /api/v1/settings/auth` (chosen) | The read-only status, as the sessions and the command-line login | The answer the token lifetimes already stand in; `PATCH` ignores the status, so a body obtained by `GET` can still be sent back | A Bastion's value in the authentication settings |
| (b) `tokens.bst` beside `pat` and `sat` | The runtime group | The same shape as the others | `tokens` is what `PATCH` takes; a member it cannot write breaks Q-AUTH-45 |
| (c) A route of the Bastions | `GET /api/v1/bastions/token-lifetime` | Beside the screen | A route for two configuration values |

**Choice:** (a). Every role that may issue a Bastion token (`endpoints:write`: admin, security-admin) reads the settings (`settings:read`).
**Applied in the spec:** R-AUTH-040.

### Q-AUTH-692 · The approval page's warning compares the network the poll is bound to

Status: **Decided by the development agent** on 2026-12-14 (SW-6b) — selected from the options below; it stands until the owner objects.
Built: `Elsewhere` of [binding.go](../../internal/auth/clilogin/binding.go), `cliLoginBody` of
[cli_login_api.go](../../internal/api/v1/cli_login_api.go).

Context: `addressDiffers` compared the browser's address with the starting one exactly, while npm's poll is bound to the network
(`/24`, `/56`, equivalent ranges, Q-AUTH-8). A browser over IPv6 beside npm over IPv4 on the same machine, or another address of the
same egress pool, was warned of its own login ([api-and-ui.md](api-and-ui.md) H-2760).

```mermaid
flowchart LR
  A["starting address,<br/>browser's address"] --> K{"both known,<br/>same family?"}
  K -- no --> N["no warning"]
  K -- yes --> M{"Matches of the poll binding<br/>(mode off judged as network)"}
  M -- yes --> N
  M -- no --> W["prominent warning"]
```

| Option | For | Against |
|---|---|---|
| (a) Judge it as the poll binding judges a poll; mode `off` by its prefixes; an IPv4 and an IPv6 address say nothing (chosen) | One network is one place for the token and for the warning; the operator's equivalent ranges count for both | A login started from an IPv4 address and approved over IPv6 from another machine is not warned of |
| (b) Keep the exact comparison | Warns of every difference | Warns on every dual-stack network, so people learn to ignore it |
| (c) Warn of a pair of families as of another network | Never silent | Warns of a dual-stack machine's own login, which is the gap |

**Choice:** (a). The warning decides nothing: the token still goes only to a poll the binding admits. The refused polls stay on the page.
Since 2026-12-16 the page names a pair of families in a note, by the owner's answer to H-2760 ([api-and-ui.md](api-and-ui.md) Q-UI-2188).
**Applied in the spec:** R-AUTH-034, [api-and-ui.md](api-and-ui.md) R-UI-004.

### Q-AUTH-693 · A value without a scheme is the token only where the route declares it, and its syntax comes first

Status: **Decided by the development agent** on 2026-12-17 (CARGO-1) — selected from the options below; it stands until the owner
objects. Built: `credentialHeader` and `schemeAnswer` of [stage.go](../../internal/auth/stage.go).

Context: Cargo sends its stored token verbatim, `Authorization: <token>` ([formats/cargo.md](formats/cargo.md) Q-CARGO-5). Until now
a header without a scheme was no Quader token anywhere (`unsupported_scheme`), and the stage asked the dispatcher's match only for the
scheme `Token`.

```mermaid
flowchart LR
  H["Authorization value"] --> S{"its scheme"}
  S -- "Bearer, Basic" --> T["token checks"]
  S -- "Token, or none (no space)" --> R{"route declares<br/>that form?"}
  S -- "another" --> U
  R -- "yes: galaxy_token, bare_token" --> T
  R -- "no" --> U["401 unsupported_scheme,<br/>no lookup"]
  T --> C{"syntax and checksum"} -- "fail" --> M["401 malformed,<br/>no lookup"]
  C -- "pass" --> L["lookup, type, binding, scope"]
```

| Option | For | Against |
|---|---|---|
| (a) A value with no space is the bare form; the stage asks the route once, for that form or `Token` only; on a declaring route it is the token as presented, through the syntax step, then the lookup; elsewhere `unsupported_scheme` (chosen) | A damaged token on a Cargo route is `malformed`, as a damaged `Bearer` token is; Bearer, Basic and no header cost no route match | Every header without a space asks the dispatcher's match once |
| (b) The syntax step first, the route asked only for a well-formed value | No route match for junk | A damaged token on a Cargo route is `unsupported_scheme`, unlike the same token as `Bearer` |
| (c) A well-formed value without a scheme is a token on every route | No route match at all | Widens R-AUTH-001 for every endpoint, the management API included, for one client family |

**Choice:** (a). A token sent bare to any other route is `401 invalid_token` with the route's challenge, counted in
`quader_auth_attempts_total` as `unsupported_scheme`, never looked up and never counted by the throttle, as the scheme `Token` there.
**Applied in the spec:** R-AUTH-001, R-AUTH-033. Tests: `TestR_CARGO_009_ABareTokenIsAQuaderTokenOnlyOnARouteThatDeclaresIt`,
`TestR_CARGO_009_TheRouteIsAskedOnlyForAHeaderWithoutAScheme`, `TestR_GEMS_008_ABareTokenIsReadOnRubyGemsPushAndNotOnItsReads`
([bare_token_test.go](../../internal/auth/bare_token_test.go)).

### Q-AUTH-695 · No caller changes the local administrator through the user operations

Status: **Decided by the development agent** on 2026-12-23 (SR-001) — selected from the options below; it stands until the owner
objects. Built: `UpdateUser`, `enableUserTx`, `memberRef` and `PatchUserGroups` of
[manager.go](../../internal/auth/principal/manager.go), the trigger `user_identity_not_break_glass` (SQLSTATE `AI013`).

Context: the local administrator is administrator by its kind and holds no role binding, so the guard of
[authorization.md](authorization.md) Q-AUTHZ-69 did not see it. A holder of `identities:write` could link a subject of a login provider
to it and sign in as it wherever the account was on and no security key was declared.

| Option | For | Against |
|---|---|---|
| (a) Refused to every caller: profile, identities, external flag, enable, groups from either side; a trigger refuses the identity row (chosen) | One rule with disable and delete, which were refused already; what the account is comes from the configuration and is written again at every start | An administrator cannot correct a display name nobody reads |
| (b) Refused without `roles:write` only | As for any other administrator | A link an administrator adds by mistake still turns a provider's subject into the emergency account, past its password, lockout and alert |

**Choice:** (a), 409 `break_glass_immutable`, before the guard asks for `roles:write`. Ending its sessions stays with
`identities:write`: it takes access away. Migration 00351 deletes nothing: a link an earlier release accepted signs in nobody
(Q-AUTH-696). **Applied in the spec:** R-AUTH-014, R-AUTH-016.

### Q-AUTH-696 · A login that resolves to the local administrator fails with a reason of its own

Status: **Decided by the development agent** on 2026-12-23 (SR-001) — selected from the options below; it stands until the owner
objects. Built: `signInOnce` of [provisioner.go](../../internal/auth/principal/provisioner.go), `refusalReason` of
[flow.go](../../internal/auth/oidc/flow.go).

Context: a link can reach the table past the trigger, as a restore loads its rows with the triggers off. The sign-in then refuses by
itself. With which reason?

| Option | For | Against |
|---|---|---|
| (a) `local_administrator` (chosen) | `auth.login.failed` tells an administrator that a provider's subject is linked to the emergency account, which only a tampered or restored table holds | One more reason |
| (b) `user_disabled` | No new reason | The account is not disabled, and the audit log hides the one case worth looking at |

**Choice:** (a). The check comes right after the principal is read, before the profile, the name and the groups are written; the
rollback gives back a pending link the login had claimed. **Applied in the spec:** R-AUTH-007, R-AUTH-014.

### Q-AUTH-697 · A session's method and its principal agree, or the session is none

Status: **Decided by the development agent** on 2026-12-23 (SR-001) — selected from the options below; it stands until the owner
objects. Built: `entryFrom` and `Create` of [store.go](../../internal/auth/session/store.go).

Context: a session read the kind of its principal from the user's row alone, so an `oidc` session of the local administrator acted as
it, with the provider's timeouts, and the check of the password's generation (Q-AUTH-610), which looks at the method, passed it by.

| Session's method | Local administrator | Any other user |
|---|---|---|
| `break_glass` | valid | none |
| `oidc` | none | valid |

| Option | For | Against |
|---|---|---|
| (a) The two must agree at every read of the row and when the session is written (chosen) | One comparison closes both directions; every reader of a session goes through it | — |
| (b) Read such a session as an ordinary user | The browser stays signed in | A user that is the local administrator's row, with whatever else reads that row |

**Choice:** (a). A read answers as for an ended session (401 `session_expired`); `Create` answers `ErrOtherMethod` under the
principal's lock. **Applied in the spec:** R-AUTH-010, R-AUTH-014.

### Q-AUTH-698 · The local administrator bounds no CI job

Status: **Decided by the development agent** on 2026-12-23 (SR-001) — selected from the options below; it stands until the owner
objects. Built: `triggeringUser` of [exchange_derived.go](../../internal/ci/exchange_derived.go).

Context: the exchange resolves the user who triggered a job by the same (issuer, subject)
([ci-federation.md](ci-federation.md) R-CI-024). A bound to the local administrator already gave nothing at use, where only a user
counts; the exchange froze it all the same.

| Option | For | Against |
|---|---|---|
| (a) The tier is refused whatever `if_unknown` says, with the detail `triggering_user_local_administrator` (chosen) | The job fails at its sign-in with the reason in the audit log | One more detail |
| (b) As no user: `if_unknown` decides | No new detail | `mapping_only` would drop the bound, so the job got more than with it |

**Choice:** (a). **Applied in the spec:** R-AUTH-014, [ci-federation.md](ci-federation.md) R-CI-024.

### Q-AUTH-699 · The owner filter answers a missing account as a foreign one

Status: **Decided by the development agent** on 2026-12-23 (SR-213) — selected from the options below; it stands until the owner
objects. Built: `listOwner` of [tokens_api.go](../../internal/api/v1/tokens_api.go).

Context: `GET /api/v1/tokens?owner=sa:<ref>` of a caller without `tokens:read` answered its own tokens for an account it does not
administer and an empty page for one that does not exist, so the names of accounts and projects could be probed.

| Option | For | Against |
|---|---|---|
| (a) The caller's own tokens for both (chosen) | The documented answer for a foreign account (Q-AUTH-190) stays | An Owner who misspells an account of its project sees its own tokens |
| (b) An empty page for both | A filter that matches nothing lists nothing | Reverses the forced filter for every caller and every owner it names |

**Choice:** (a). A holder of `tokens:read` still gets an empty page for an account that does not exist. **Applied in the spec:**
R-AUTH-028.

### Q-AUTH-700 · A shared session read copies the row's part of the entry whole

Status: **Decided by the development agent** on 2026-12-23 (SR-006) — selected from the options below; it stands until the owner
objects. Built: `entryRow` and `copyForRequest` of [store.go](../../internal/auth/session/store.go).

Context: the requests that share one read of a session row (R-AUTH-023) each get a copy of the entry. The copy listed its fields by hand
and left out the security key's name, so while the change log was not fresh a declared key's session was refused, and one of a key no
longer declared was admitted once no key was declared.

| Option | For | Against |
|---|---|---|
| (a) Copy the one missing field | One word | The next field is forgotten the same way |
| (b) Split the entry: what the row says is one struct, copied by value; only the kept `last_seen_at` and its lock stand outside (chosen) | No field of the row can be left out | Touches the lines that build an entry |

**Choice:** (b). Both answer a person the same; (b) removes the cause.
`TestR_AUTH_023_ASharedLookupKeepsEveryFieldOfTheSession` requires every field to survive the copy. **Applied in the spec:** R-AUTH-048.

### Q-AUTH-701 · Withdrawing a person's credentials ends the command-line logins the person approved

Status: **Decided by the development agent** on 2026-12-24 (SR-068) — selected from the options below; it stands until the owner
objects. Built: `CLILoginWithdraw` and `CLILoginWithdrawAll` of [login.sql](../../internal/meta/postgres/queries/login.sql), run by
`RevokeAll` ([revoke.go](../../internal/auth/token/revoke.go)), `EndForPrincipal`, `EndOne`, `EndExcept` and `EndAll`
([end.go](../../internal/auth/session/end.go)) and `disableUserTx` ([manager.go](../../internal/auth/principal/manager.go)).

Context: an approval stores who decided; the token is minted at the next poll or exchange. Revoking all tokens or ending the sessions left
the approved login alive, so a new token of the person appeared up to `auth.cli_login.ttl` (10 minutes) later; a disable did the same once
the user was enabled again.

| Option | For | Against |
|---|---|---|
| (a) Withdrawing a person's credentials ends the logins the person approved and nobody collected (chosen) | No column and no check in the poll; revoking all tokens includes the one about to be minted | Ending one session also ends an approval another session of the person gave; every withdrawal must carry the statement |
| (b) Store the approving session and ask at the mint whether it was withdrawn | Exact; the rule the delete jobs have (Q-AUTHZ-261) | A column and a second mechanism, since the revocation of all tokens still needs (a); a sign-out right after an approval would end the login |
| (c) Document it beside H-15 | No code | Breaks the promise of the button a person under attack reaches for |

**Choice:** (a). The price of its breadth is one repeated login. The statement comes first in its transaction, before the person's row is
locked or written: a poll locks the login's row first and the person's second, so the two do not deadlock, and a poll that came first
has minted a token the revocation then finds. A SCIM update that renames and deactivates a user at once has written the person's row
before; a deadlock there is repeated by the database layer (R-ARCH-019). It sets `expires_at` to the row's `created_at` and not to `now()`: `now()` is the start of a
transaction, and a poll that began before the withdrawal would still read a later expiry and mint. A refused exchange
([Q-AUTH-689](#q-auth-689--a-terraform-logins-code-is-256-random-bits-in-place-of-the-poll-secret-and-a-wrong-exchange-spends-it)) ends
its login the same way. What it does not reach is
[H-4981](../security/command-line-login.md#h-4981--an-approval-given-while-the-approvers-credentials-are-withdrawn-still-mints-its-token).
**Applied in the spec:** R-AUTH-010, R-AUTH-015, R-AUTH-016, R-AUTH-029, R-AUTH-034, R-AUTH-036.

### Q-AUTH-702 · A connect starts only from a page of Quader's own origin

Status: **Decided by the development agent** on 2026-12-24 (SR-065) — selected from the options below; it stands until the owner
objects. Built: `HandleConnectStart` of [connect.go](../../internal/api/login/connect.go).

Context: `GET /auth/connect/{provider}/start` begins a connect for the session of the cookie, which travels with any link a person
opens. It refused only `Sec-Fetch-Site: cross-site` and `same-site`, so a link opened from a mail (`none`), or a client that sends no
such header, started one.

| Option | For | Against |
|---|---|---|
| (a) The origin rule of R-AUTH-012 on the `GET`: an `Origin` of the base URL, or none and `Sec-Fetch-Site: same-origin` (chosen) | One condition with an existing function, the rule the local login applies | An address opened by hand connects nothing |
| (b) A `POST` with the CSRF token | The textbook form of a request that changes state | The UI's policy `form-action 'self'` may stop the redirect to the provider, so it needs an opening per provider or an answer that names the address; more code for the same protection |

**Choice:** (a). A refused start returns to Connected accounts with `connect=failed`, where one click on **Connect** works. A browser
sends `Sec-Fetch-Site` only to HTTPS and localhost, which costs nothing: the session cookie is `Secure`.

What browsers send, run on 2026-12-24 with the UI, a provider double and Playwright's Chromium 156, Firefox 157 and WebKit 27.2:

| Start | `Sec-Fetch-Site` | Outcome |
|---|---|---|
| **Connect** on Connected accounts; the mapping editor's **Pick from GitHub…** | `same-origin` | connected |
| **Connect** opened in a new tab (⌘ or Ctrl and a click) | `same-origin`; WebKit `none` | connected; WebKit `failed` |
| The address opened directly | `none` | failed |
| A link on another site's page | `cross-site` | failed |

**Applied in the spec:** R-AUTH-047; [security/connected-accounts.md](../security/connected-accounts.md#who-can-start-a-connect).

### Q-AUTH-703 · `email_verified` vouches only for the claim `email`

Status: **Decided by the development agent** on 2026-12-24 (SR-067) — selected from the options below; it stands until the owner
objects. Built: `emailVerified` of [claims.go](../../internal/auth/oidc/claims.go), `validateClaims` of
[login.go](../../internal/config/login.go).

Context: the address of a login came from the configurable `claims.email`, its flag always from `email_verified`, which speaks of the
claim `email` ([OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html) §5.1). With another claim the flag vouched
for a value the provider never checked, and at a public issuer that pair claims a pending link (Q-AUTH-667).

| Option | For | Against |
|---|---|---|
| (a) The flag counts only while `claims.email` is `email`; the start-up refuses `require_verified_email: true` with another claim (chosen) | What OpenID Connect says the flag means; no new setting | An operator whose provider vouches for the mapped claim too cannot say so |
| (b) A setting `claims.email_verified` | Covers a provider with a flag of its own for its own claim | A setting for a case nobody has shown; a wrong value opens the hole again |
| (c) The start-up refuses another `claims.email` at a public issuer | The clearest message | Refuses a mapping used for display and search only, and leaves the flag wrong at a private issuer |

**Choice:** (a). With a mapped claim, users show an unverified address, and an account created ahead at a public issuer is linked by its
subject only. The start-up refuses the pair because every sign-in would fail with `email_unverified`. **Applied in the spec:** R-AUTH-007,
Q-AUTH-667.

### Q-AUTH-704 · Rejected credentials and CI token exchanges count an IPv6 client per `/64`

Status: **Decided by the development agent** on 2026-12-24 (SR-066) — selected from the options below; it stands until the owner
objects. Built: `NewAddressThrottle` and `AddressBucket` of [limiter.go](../../internal/auth/limiter.go), `throttle` of
[stage.go](../../internal/auth/stage.go) and `CheckAddress` of [exchange_service.go](../../internal/ci/exchange_service.go).

Context: `auth.credential_failures` and `ci_exchange_address` counted the full address, so a client with an IPv6 `/64` got a fresh
budget from each of its addresses. Tokens cannot be guessed; what went unbounded was the cost of refusing them.

| Option | For | Against |
|---|---|---|
| (a) One constructor builds the bucket, an IPv6 address as its `/64`; the stage, npm's legacy login and the recognition of a Bastion token take their throttle from it, and the CI token exchange counts on the same bucket (chosen) | The rule of the sign-in and the anonymous limits (Q-AUTH-90, R-LIM-002); the next place cannot forget the fold | In a cloud subnet of one `/64` a client with a stale token can throttle its neighbours ([H-82](../security/tokens-and-credentials.md#h-82--rejected-credentials-of-one-address-are-counted-together)) |
| (b) Document the gap | No code | An unauthenticated flood without a bound is what the limiter exists for |

**Choice:** (a). `auth.rate_limit.exempt_cidrs` and `ci.exchange.rate_limit.exempt_cidrs` are judged on the full address, before the
fold, so a list may name one host of a `/64`. **Applied in the spec:** R-AUTH-038,
[ci-federation.md](ci-federation.md) R-CI-021.

### Q-AUTH-810 · A claim set names each member once

Status: **Decided by the development agent** on 2026-12-24 (SR-261) — selected from the options below; it stands until the owner
objects. Built: `decodeClaims` of [idtoken.go](../../internal/auth/oidc/idtoken.go), `DecodeObject` of
[parse.go](../../internal/auth/jws/parse.go).

Context: an ID token's header and a CI token were read by a parser that refuses a repeated member; the ID token's payload and the userinfo
answer by one that keeps the last. [RFC 7519](https://www.rfc-editor.org/rfc/rfc7519) §4 allows both.

| Option | For | Against |
|---|---|---|
| (a) One parser for every claim set: one JSON object in UTF-8, each member once at any depth, nothing after it (chosen) | One rule for both sign-in paths, less code | A provider that repeats a claim signs nobody in; none is known |
| (b) Keep the last of two | No provider is refused | Two readers of the same kind of document |

**Choice:** (a). The reasons stay `id_token_invalid` and `userinfo_failed`; the log names the cause. **Applied in the spec:** R-AUTH-006
steps 7 and 8.

### Q-AUTH-811 · A signed token request is verified only against a configured address

Status: **Decided by the development agent** on 2026-12-24 (SR-262) — selected from the options below; it stands until the owner
objects. Built: `Stage.signedOrigin` of [stage.go](../../internal/auth/stage.go), `signedOrigin` of
[wire_identity.go](../../internal/app/wire_identity.go).

Context: an Ollama key's signature covers the URL the client asked. Without `server.base_url`, which only development allows (R-OPS-005),
Quader took that URL's host from the request itself, so the signature was bound to no host.

| Option | For | Against |
|---|---|---|
| (a) Without a configured address the request answers 401 and names the setting (chosen) | The host a signature is bound to is never the sender's choice; no setting | Trying Ollama keys locally needs `server.base_url` |
| (b) Document it | No code | The documentation costs as much as the fix |
| (c) Refuse to register a key without `server.base_url` | The user learns it earlier | A key registered under an earlier configuration stays usable |

**Choice:** (a), before the signature and the key are looked at. The refusal is not a failed credential of the address: nothing was
checked, and a count would lock a developer's other clients out. Its metric reason is `no_base_url`. **Applied in the spec:** R-AUTH-050,
[operations-and-observability.md](operations-and-observability.md) R-OPS-005.

### Q-AUTH-812 · A return address with a dot segment becomes `/ui/`

Status: **Decided by the development agent** on 2026-12-24 (SR-263) — selected from the options below; it stands until the owner
objects. Built: `SafeReturnTo` of [service.go](../../internal/auth/oidc/service.go).

Context: the redirect after a sign-in cleans its path and a browser resolves `.` and `..`, also percent-encoded, so a `return_to` below
`/ui/` could end elsewhere on the same origin.

| Option | For | Against |
|---|---|---|
| (a) A segment `.` or `..` before the query, with `%2e` read as `.`, gives `/ui/`; nothing else is decoded (chosen) | What the redirect and a browser resolve, the fragment included, which the redirect cleans as path | None found: the web interface builds no such address |
| (b) Compare the decoded path with its cleaned form and refuse encoded separators | Closes the path | Misses the fragment and refuses a page address with a scoped package name |

**Choice:** (a), wherever the segment stands, also where the cleaned path would stay below `/ui/`: one rule is easier to state than two.
The connect flow of R-AUTH-047 takes the same function. **Applied in the spec:** R-AUTH-005.

### Q-AUTH-813 · A number of seconds is bounded before it becomes a duration

Status: **Decided by the development agent** on 2026-12-24 (SR-264) — selected from the options below; it stands until the owner
objects. Built: `duration` of [authsettings_api.go](../../internal/api/v1/authsettings_api.go), `checkOverlap` of
[rotate.go](../../internal/auth/token/rotate.go).

Context: a lifetime above about 9.2 billion seconds wrapped when it was turned into nanoseconds, and a wrapped value inside the bounds was
stored in place of the refusal.

| Option | For | Against |
|---|---|---|
| (a) The handler cuts the number to just outside the bounds before the product, and the store refuses it as it refuses any other (chosen) | At the conversion, the only place that can wrap; the refusal and its bounds exist | The store relies on its caller for the conversion |
| (b) The settings carry whole seconds down to the store | One order of steps in one place | The type changes at every caller, for no other effect |

**Choice:** (a). The API description states 60 to 3,153,600,000 seconds. **Applied in the spec:** R-AUTH-040.

### Q-AUTH-750 · An RSA security key stays admitted, as a stated exception

Status: **Decided by the development agent** on 2026-12-24 (finding SR-069) — selected from the options below; it stands until the owner
objects.

The local administrator's key may be an RSA key of 2048 to 8192 bits (RS256), beside P-256 (ES256) and Ed25519 (EdDSA).

| Option | For | Against |
|---|---|---|
| **(a) Keep RS256, asked for last (chosen)** | An authenticator that signs with RSA alone can be registered; the operator writes the public key into the values, so nobody else brings one in | RSA stays in the sign-in of the most powerful account |
| (b) Refuse an RSA key and take RS256 out of the verifier, the registration page and the test authenticator | No exception, less code | May refuse an administrator's own device |

**Choice:** (a). The page's list is ES256, EdDSA, RS256 in the order of preference WebAuthn gives an authenticator
([security-key.ts](../../web/src/app/core/security-key.ts)). Which devices offer RS256 alone was not tested. Whoever wants no RSA declares
ES256 or EdDSA keys only. **Applied in the spec:** R-AUTH-048.

### Q-AUTH-900 · The domain of a pending link's address ignores the case of ASCII letters only

Status: **Decided by the development agent on 2026-12-24** (package SRI-PENDINGLINK-1, SR-307) — selected from the options below; it
stands until the owner objects.

Context: the domains were compared after Quader's Unicode case fold, which makes one letter of the two forms of the small sigma. In a
domain name they are two letters, so two different domains counted as one where the comparison decides who gets an account.

| Option | For | Against |
|---|---|---|
| (a) Lower A to Z, compare every other character as written (chosen) | The case rule of DNS; a few lines; only refuses more than before | `Ölmann.example` and `ölmann.example` are one domain and no longer match, nor does a name and its `xn--` form |
| (b) Convert both to their IDNA form | Exact for international domains | Refuses names a private mail domain may have, so equal addresses would need a rule of their own |
| (c) Another Unicode comparison (`strings.EqualFold`, lower case) | No new code | Joins the same or other letters IDNA keeps apart |

**Choice:** (a). A person whose verified address has the domain in another spelling reads `pending_link_unverified`; the administrator
corrects the stored address or links the account by its subject. **Applied in the spec:** R-AUTH-007, Q-AUTH-667. Code: `SameAddress` in
[pending.go](../../internal/auth/principal/pending.go).

### Q-AUTH-1290 · A closed endpoint keeps its sign-in open

Status: **Decided by the development agent on 2026-12-25** (package SRF-SIGNINOPEN-1) — selected from the options below; it stands
until the owner objects. **Amended by [Q-AUTH-3980](#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential)**:
the start of a browser login is open where the endpoint offers the login, not where it holds `ui`; everything else here stands.

Context: with `endpoints.default.auth.anonymous: false` the stage answered every request without a credential with 401, the web
interface and its sign-in included, so nobody could sign in through the browser; a live session did not help, since the shell under
`/ui/` reads no cookie. The flag had been the door of further endpoints, which have no web interface, until Q-AUTH-232 made the
default endpoint's the ceiling of `public`.

| Option | For | Against |
|---|---|---|
| (a) The routes of the sign-in stay open on the endpoint whose surface holds `ui`; `false` means that nothing is read or written without a credential there; an endpoint without `ui` keeps one 401 for everything (chosen) | One key with the meaning a person expects; it stays the ceiling of `public` | A closed default endpoint no longer answers every path alike |
| (b) Refuse `false` on the endpoint with `ui` at start | No state that cannot work | The operator loses the only ceiling of `public`; the most ordinary hardening becomes a failed rollout |
| (c) Document that the value switches the web interface off | No code | Nobody wants that value |
| (d) A second key for the ceiling of `public` | The door stays closed | Two keys decide whether a request without a credential is served (Q-AUTH-232), and there is still no sign-in |
| (e) As (a), and every operation declared public too | One condition less | The reads of projects, packages and search are declared public, and the decision point does not see the endpoint's door: a level left `public` would be read |

**Choice:** (a), with the fixed list of R-AUTH-037. A route joins the list together with the sign-in that needs it and a test of that
sign-in.

**Rationale:** a uniform 401 keeps an outside audience from learning which routes an endpoint serves (R-EP-005). That audience is on a
further endpoint, which cannot hold `ui`. The default endpoint is the address the company's people type into a browser, and with
`anonymous: true` it tells the same and more. What answers there and its bounds:
[login-and-sessions.md](../security/login-and-sessions.md#what-answers-without-a-credential-on-a-closed-installation).

**Applied in the spec:** R-AUTH-001, R-AUTH-037, Q-AUTH-19, Q-AUTH-232; [endpoints.md](endpoints.md) R-EP-001, R-EP-010, Q-EP-86;
[authorization.md](authorization.md) R-AUTHZ-003; [api-and-ui.md](api-and-ui.md) R-UI-004. Code: `EndpointRules.SignIn` in
[auth.go](../../internal/auth/auth.go), `noCredential` and `alwaysOpen` in [stage.go](../../internal/auth/stage.go).

### Q-AUTH-3980 · An endpoint offers a browser login where it takes its token, and the login's start then needs no credential

Status: **Decided by the development agent on 2026-12-26** (package SRF-TFLOGINCLOSED-1) — selected from the options below; it stands
until the owner objects. It amends Q-AUTH-1290 and [Q-EP-113](endpoints.md#q-ep-113--an-endpoint-that-names-no-page-answers-without-the-link-and-offers-no-browser-login).

Context: with `auth.anonymous: false` the discovery document and both code endpoints answered 401, so `terraform login` and `tofu login`
worked on no such installation. And npm's login and the device grant started on endpoints that refuse the token they mint.

Terraform's login on a closed endpoint:

| Option | For | Against |
|---|---|---|
| (a) The discovery document and both code endpoints open together, with a test of the whole login (chosen) | The login works; the document holds `login.v1` alone | A caller without a credential learns that a host is bound to a Terraform repository, not which |
| (b) Only the code endpoints open | One route less | The clients read the document first: the login still does not start |
| (c) Say that the login does not work there | No code | The people of the most ordinary hardening create their tokens by hand |

Where npm's login and the device grant start:

| Option | For | Against |
|---|---|---|
| (a) As before: on the endpoint with `ui`, and wherever anonymous requests are admitted | No change | A login that ends in a refused token; none on a closed further endpoint that would take it |
| (b) On the endpoint with `ui` alone | One address | A further endpoint for a company's people loses the login |
| (c) Where the endpoint names a page of the web interface and takes an unbound personal token (chosen) | One rule for the three logins; what starts also ends in a token that works | A further endpoint with the default credentials starts none; its operator accepts `pat` unbound first |

**Choice:** (a) and (c), without a setting of its own: `ui_base_url`, `auth.token_types` and `auth.bound_tokens_only` already say it.

- A route joins the open list with the sign-in that needs it and a test of that sign-in. An endpoint that offers no login keeps its one 401
  whole, a format's constant answer included
  ([Q-REPO-724](repositories-and-proxy.md#q-repo-724--an-endpoint-that-admits-no-anonymous-request-refuses-the-constant-answer-too)).
- Behind an opened route the format host refuses every read of the anonymous subject on an endpoint that admits none, before the decision
  point is asked: the levels never decide there.
- A credential sent to an opened route is evaluated as everywhere; a refused one stays 401, but at npm's login
  ([Q-AUTH-8170](#q-auth-8170--on-a-route-of-npms-login-the-authorization-header-is-no-credential)) and at the start of Terraform's
  ([Q-AUTH-13850](#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)).

**Applied in the spec:** R-AUTH-034, R-AUTH-036, R-AUTH-037; [endpoints.md](endpoints.md) R-EP-010, Q-EP-113;
[formats/terraform.md](formats/terraform.md) R-TF-002, Q-TF-91, Q-TF-92; [formats/npm.md](formats/npm.md) R-NPM-020. Code:
`BrowserLoginRefusal`, `OffersBrowserLogin` and `OffersCodeLogin` of [endpoint.go](../../internal/httpserver/endpoint.go), `loginStart` of
[stage.go](../../internal/auth/stage.go), `ClosedToAnonymous` of [access.go](../../internal/api/edge/access.go), read by `Host.Authorize` of
[host.go](../../internal/formathost/host.go).

### Q-AUTH-8170 · On a route of npm's login the Authorization header is no credential

Status: **Decided by the development agent on 2026-12-26** (package SRF-LOGINNAMES-1) — selected from the options below; it stands until
the owner objects. It amends Q-AUTH-645 and Q-AUTH-3980.

Context: npm sends the token line it holds for a registry with every request to it, its login and its logout included. A token that no
longer authenticated was refused there, so a person whose 30 days were over could neither log in again nor log out without editing
`.npmrc`.

| Option | For | Against |
|---|---|---|
| (a) As before: the header is decided first | No change | A login cannot replace the token it is there to replace; at the legacy login the header and the body can name two callers |
| (b) The start, the poll, the legacy login and the logout are decided as requests without a credential; each acts on the credential it carries itself (chosen) | One credential per request; login and logout work whatever the line holds; the start never used a caller | Whoever knows a token's value can end it at the logout too, which the revocation by value allows anyway |

**Choice:** (b).

- The logout revokes the token in its path by value, with its own reason and without following a rotation.
- An endpoint that admits no anonymous request and holds no `ui` opens the logout to a token it accepts, and to nothing else; its legacy
  login stays closed, because the token there goes into the client's configuration.
- The user document `GET -/user/org.couchdb.user:<name>` keeps the header: it answers for the caller. So does Terraform's discovery
  document, by a rule of its own ([Q-AUTH-13850](#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)).

**Applied in the spec:** R-AUTH-001, R-AUTH-035, R-AUTH-037, R-AUTH-038; [formats/npm.md](formats/npm.md) R-NPM-021. Code:
`ownCredential` and `loginStep` of [stage.go](../../internal/auth/stage.go), `RevokeAtLogout` of
[revoke.go](../../internal/auth/token/revoke.go), `Logout` of [npm.go](../../internal/auth/clilogin/npm.go).

### Q-AUTH-8180 · The approval of npm's web login checks the address, the start does not

Status: **Decided by the development agent on 2026-12-26** (package SRF-LOGINNAMES-1) — selected from the options below; it stands until
the owner objects. Built: `registryKnown` of [decide.go](../../internal/auth/clilogin/decide.go), `findsNpmRegistry` of
[cli_login_api.go](../../internal/api/v1/cli_login_api.go), the page's state of
[cli-login.html](../../web/src/app/features/cli-login/cli-login.html).

Context: a person who mistyped the registry has to hear of it before npm stores a token. The start has no credential, so what it said of
an address it would say to anyone.

| Option | For | Against |
|---|---|---|
| (a) The start looks the repository up | The terminal says it at once | Tells names to a caller nobody knows |
| (b) Nobody checks | No code | A token for an address that does not exist; the first install fails |
| (c) The record and the approval check it for the approver (chosen) | The approver is the person the token will belong to: what they see is what the login is good for | Told in the browser instead of the terminal |

**Choice:** (c). The record's `registryFound` says whether the address names an npm repository that is enabled and that the approver can
see, read again with every read of the page; a hidden one reads as a missing one. The approval refuses the login with
`422 login_registry_not_found` and leaves it pending, so the denial can end npm's wait at once. The check is the approver's read on the
endpoint of the web interface; the exposure of the endpoint npm spoke to is not part of it and decides the token's first request there.
Tests: `TestR_AUTH_034_AnAddressWithoutARegistryIsNotApproved`, `TestR_AUTH_034_TheRecordSaysWhetherTheAddressNamesARegistry` (unit);
integration `login`. **Applied in the spec:** R-AUTH-034; [api-and-ui.md](api-and-ui.md) R-UI-004.

### Q-AUTH-1360 · A token of the SCIM connector carries the empty scope, and no policy names the connector

Status: **Decided by the development agent on 2026-12-25** (package SRL-SCIM-1, SR-184) — selected from the options below; it stands
until the owner objects. Built: `connectorScope`, `scopeForAccount` of [scim.go](../../internal/auth/token/scim.go),
[00358_scim_connector_policies.sql](../../internal/meta/postgres/migrations/00358_scim_connector_policies.sql),
`scimConnectorNotGrantable` of [store.go](../../internal/authz/store.go).

Context: Q-AUTH-660 says the connector's token has nothing outside SCIM. Its scope inherited the account's rights, so it read every
repository of the level internal, and a permission policy could name the account.

| Option | For | Against |
|---|---|---|
| (a) The connector's tokens carry the empty scope, and policies refuse the account (chosen) | One place closes the class, a later kind of grant included; naming the connector gives a reason instead of an entry without effect | A migration; tokens issued before keep their scope until they are replaced |
| (b) Only refuse the account in policies | Smallest change | Repositories of the level internal stay readable |
| (c) Refuse the connector on every route but SCIM | Strongest separation | A special case on every request; public content needs no protection |
| (d) Document it | No code | A credential a third party holds reads internal repositories for no purpose |

**Choice:** (a). The scope is set where any secret of a service account is made, not only for the token `scim`, because the technical-token
routes issue further tokens of the account and the SCIM routes admit every one. A request that names a scope is `422 invalid_scope`.
Triggers on both tables of policy entries cover every writer. Stored tokens are not rewritten. **Applied in the spec:** R-AUTH-039,
Q-AUTH-660, [authorization.md](authorization.md) R-AUTHZ-021 and R-AUTHZ-022.

### Q-AUTH-2030 · A project holds at most 1,000 service accounts

Status: **Decided by the development agent** on 2026-12-25 (package SRI-ACCOUNTS-1) — selected from the options below; it stands until the
owner objects. Built: `checkProjectAccounts` of [serviceaccounts.go](../../internal/auth/principal/serviceaccounts.go).

Context: an Owner creates service accounts of the project and of its repositories, with a token too, and nothing counted them. The rights
of a repository's account are part of the authorization index, which every replica holds for every project (SR-316).

| Option | For | Against |
|---|---|---|
| (a) A constant: 1,000 accounts of the project and of its repositories together (chosen) | Bounds what one project's accounts add to the shared index, and with the limit per account its technical tokens; no setting | A chosen number, not a measured one |
| (b) A configuration key | An unusual installation raises it | A setting nobody asked for |
| (c) Document it | No code | An Owner's script reaches every other project's decisions |

**Choice:** (a). CI jobs use mappings, not accounts, so 1,000 is far above what a project needs. The account is counted in the
transaction of its create, on both paths; creates at the same moment may pass the bound by their number, which does no harm. Not counted
are the accounts of the instance and of the SCIM connector. A repository that moves brings its accounts along, whatever the project holds.
**Applied in the spec:** R-AUTH-020, R-AUTH-046.

### Q-AUTH-13850 · A login is not stopped by the credential it replaces

Status: **Decided by the development agent on 2026-12-26** (package SRF-TFLOGINSTALE-1) — selected from the options below; it stands until
the owner objects. It amends Q-AUTH-3980.

Context: `terraform login` and `tofu login` read the discovery document first and send it the token they hold for the host. Once that
token had run out, the 401 ended the login before the browser opened. The browser's step failed the same way on a session that had ended.

What the discovery document answers to a refused token:

| Option | For | Against |
|---|---|---|
| (a) The header is no credential there, as at npm's login (Q-AUTH-8170) | Smallest | A valid token decides what the document lists: every `init` at a repository that is not public would fail |
| (b) The refusal is counted, then the request is answered as one without a credential, only where the endpoint offers the login (chosen) | The login works with the client as it is; a valid token still decides; the caller learns nothing a caller without a token does not | One more exception to "a refused credential is a 401"; `init` with such a token at a repository that is not public finds no registry instead of the 401 |
| (c) The document names the services to everyone | The refusal comes at the registry's own route, where it is clearest | Reverses [Q-TF-92](formats/terraform.md#q-tf-92--an-anonymous-caller-who-may-not-read-the-repository-gets-loginv1-alone): a stranger learns which repository the host serves |
| (d) Say in the documentation to remove the token first | No code | The person has to find that page first |

What the browser's start does with an ended session:

| Option | For | Against |
|---|---|---|
| (a) The operation declares `x-quader-credentials: ignored` (chosen) | The mechanism exists, and the operation never used the caller; a stray header stops mattering too | None found |
| (b) The path rule of the session cookie leaves the route out | One line | A header is still judged; a second place to keep in step |
| (c) Sign in again and start over | No code | The login a person started to get a token ends in a JSON error |

**Choice:** (b) for the document and (a) for the browser's start: a refused token buys nothing, since the answer is the one any caller
without a token gets.

- The failed-credential throttle, the metric and the audit event of the rejected token see the refusal as before. `429` of the throttle
  and `503` of the storage stay: neither says that the token is bad.
- The 401 stays for every other method, for the document below a repository's path, where no login starts, and where the endpoint offers no
  login. A Bastion's forward is offered none, whatever the endpoint it arrives on offers.
- `init` with such a token gets at a public repository the whole document and the 401 one request later, at the registry's route.

**Applied in the spec:** R-AUTH-001, R-AUTH-002, R-AUTH-036, R-AUTH-037; [formats/terraform.md](formats/terraform.md) R-TF-002, R-TF-009,
Q-TF-92; [api-and-ui.md](api-and-ui.md) R-API-087; [usage-and-limits.md](usage-and-limits.md) R-LIM-003. Code: `Authenticate` and
`replacingLogin` of [stage.go](../../internal/auth/stage.go), `credentialStage` of
[wire_identity.go](../../internal/app/wire_identity.go), `authorizeCode` of [openapi.yaml](../../api/openapi.yaml).

### Q-AUTH-20120 · The local administrator is off unless the configuration turns it on, and on needs a password file

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It revises Q-AUTH-33.

Context: the binary's default was `auth.break_glass.enabled: true`. A configuration written by hand that named no password file started
with an account that could not sign in, and its operator learned that when the account was needed. The chart always set both keys.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Default `false`; `true` without `password_file` is refused by the configuration (chosen) | The account exists only where it was asked for and can be used | Nobody has an administrator account they did not ask for; "on" always means usable; one pass of `quader admin config validate` shows it | An existing hand-written configuration that sets only the file has to add `enabled: true` |
| (b) Default `true`, refuse without a file | The start names the missing file | Loud | Every configuration without the account has to turn it off |
| (c) The file alone turns the account on | One key less | Short | Two keys that contradict each other (`enabled: false` with a file) need a rule; the account comes on by a path, not by a decision |
| (d) Keep the warning | Nothing changes | — | The failure is found in the outage |

**Choice:** (a). The chart renders `enabled: true` with `secrets.breakGlass.existingSecret`, unless the values say `false`, and refuses
`true` without the Secret. A replica that starts with the account off logs a warning when no login provider is configured either (nobody
can sign in to the UI), and a note when a password file is configured that is not used. With "on without a file" impossible, the
status value `not_configured` of Q-AUTH-179 is removed.

**Applied in the spec:** R-AUTH-014, R-AUTH-040; [api-and-ui.md](api-and-ui.md) R-UI-031. Code: `AuthBreakGlass` of
[login.go](../../internal/config/login.go), `logDisabled` of [breakglass.go](../../internal/auth/oidc/breakglass.go),
[_helpers.tpl](../../deploy/helm/quader/templates/_helpers.tpl), [_validate.tpl](../../deploy/helm/quader/templates/_validate.tpl).

### Q-AUTH-20121 · A background mark of the UI keeps its own reads from counting as activity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: no view needs a reload (R-UI-213), so an open tab reads by itself, and each read moved the idle deadline. The idle timeout
therefore never ended the session of a tab that stayed in view.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each poll marks its own requests | `live()` and the banner's store set the mark | Says exactly which code asked | Every poll written later must remember it; the reads that follow a poll's answer (a version's report, `whoami`) are missed; a person who types for an hour in a form sends no request and is signed out |
| (b) One place marks every read while nobody uses the page: the HTTP interceptor, by the time of the last click, key, wheel or touch, or of the tab coming into view (chosen) | A `GET` or `HEAD` sent 60 s or more after the last act carries `Quader-Background: true` | Covers every poll there is and will be; a person who types or scrolls stays signed in through the tab's own reads | A tab's reads count for up to a minute after the last act; whoever only looks for the whole idle timeout is signed out, with the warning before |
| (c) The server knows the polled paths | A list of routes that never count | No client change | The same route is read by a person's click; the list grows with every view |

**Choice:** (b). The mark only ever shortens the sender's own session, so the server believes it from any client; it is honoured on `GET`
and `HEAD` alone, because a write is a person's act. A marked request resolves the session under the same lookup, deadlines and throttle
and writes nothing. The pages below `/ui/`, which read the reader's language and theme from the cookie, go the same way (Q-API-184).

**Applied in the spec:** R-AUTH-010; [api-and-ui.md](api-and-ui.md) R-UI-002, R-UI-213. Code: `BackgroundHeader` of
[stage.go](../../internal/auth/stage.go), `Store.Check` of [store.go](../../internal/auth/session/store.go),
[person-activity.ts](../../web/src/app/core/person-activity.ts), [interceptors.ts](../../web/src/app/core/http/interceptors.ts).

### Q-AUTH-20122 · A session cookie that names no session counts as a rejected credential

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a well-formed cookie costs one indexed query. The failed-credential throttle of R-AUTH-038 counted rejected tokens only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every refused cookie counts | One rule | Simple | A browser keeps the cookie of an ended session and its open tabs repeat it; an office behind one address would throttle itself every morning |
| (b) Only a cookie that names no row counts; the throttle is asked before a lookup, and a session validated a short time ago passes it (chosen) | The tokens' rule, with the tokens' counter and markers | What counts is what nobody was ever given, until the row of an ended session is deleted after 30 days | One Valkey write per lookup that finds a session |
| (c) A limiter of its own for cookies | Apart from the tokens' budget | Neither can use up the other's | An address gets two budgets for the same database |

**Choice:** (b). The marker is the tokens' (`auth.rate_limit.recent_token_window`), keyed by the cookie's hash; a new session is marked when it
is created. A session the replica holds in its cache passes without a question to Valkey. The stage answers 429 with `Retry-After`; the
pages below `/ui/` show the page of a reader without a session.

**Applied in the spec:** R-AUTH-038. Code: `Store.admitted` of [store.go](../../internal/auth/session/store.go), `uiSession` of
[ui_locale.go](../../internal/app/ui_locale.go).

### Q-AUTH-20123 · A worker repeats the end of a removed provider once no replica lists it any more

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `quader migrate` ends what a removed provider created before the pods roll. A sign-in through a replica of the older
configuration in the minutes after wrote its group memberships again, and they stayed until the next migration.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Repeat at the worker's start, at once | One call | Smallest | The worker often starts before the last older `api` replica is gone, so the case it is for can pass it by; a worker of the older configuration that restarts while a rollout adds a provider would end the new provider's sessions |
| (b) Repeat once after the worker's start, as soon as no live replica lists a provider this one does not (chosen) | Each replica writes its providers' IDs into its row of the replica registry; the worker looks once per heartbeat interval | Right for both directions of a rollout | One column; a small query per heartbeat until the rollout is over |
| (c) Repeat on a schedule | A task | Also covers a lost start | Work for ever for a case that ends with the rollout |

**Choice:** (b). A replica whose heartbeat has expired does not count as live. A replica of a release before this column lists no
provider, so in the one rollout that brings the column the wait does not see it. With nothing to end the repeat writes nothing.

**Applied in the spec:** R-AUTH-009. Code: [removed_providers.go](../../internal/app/removed_providers.go), `LoginProvidersElsewhere` of
[replica_list.go](../../internal/cluster/replica_list.go).

### Q-AUTH-20124 · A signature counter that does not grow is reported, not refused

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a hardware key counts its signatures; WebAuthn lets a relying party take a counter that does not grow as a sign that the key
exists twice. Quader did not read it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse the sign-in | The key stops working until it is taken out of the values | Strict | The account is the recovery path, and a reset key, a vendor's fault or two sign-ins at the same moment would close it during an outage |
| (b) Let it in, mark the audit event, count it and fire a critical alert (chosen) | Whoever answers the alert decides | The recovery path stays open; the event names the key and the address | The sign-in it reports has happened |
| (c) A line in the log | — | Nothing to add | Nobody reads it |

**Choice:** (b). The rule is WebAuthn's: with a counter or a stored one above 0, the new one must be higher; 0 after 0 is a key that
keeps none. The highest counter is kept, so the original key that signs in after its copy shows as well. The counter is judged once the
assertion is accepted, whatever the password then says, since the key's signature is what it is about. While PostgreSQL does
not answer, the sign-in gets 503, as at the claim of its challenge just before. Two sign-ins with one key at the same moment may reach the table in the other order and be
reported once.

**Applied in the spec:** R-AUTH-048, R-AUTH-041; [ha-and-helm.md](ha-and-helm.md) R-HA-045. Code: `advanceCounter` of
[breakglass.go](../../internal/auth/oidc/breakglass.go), `AdvanceBreakGlassKeyCounter` of the login queries.

### Q-AUTH-27980 · A restore marks who a group had made external and brings no membership back

Status: **Decided by the development agent** on 2026-12-28 (package GAP-1b) — selected from the options below; it stands until the owner
objects. Code: [journal_external.go](../../internal/auth/principal/journal_external.go). Tests: `journal_external_test.go` (unit),
`TestR_AUTH_044_WhoBecameExternalThroughAGroupStaysExternalAfterARestore` (integration area `backup`).

Context: joining a group that marks its members external narrows what a person reads. The replay adds no membership, so after a restore to
a point before the join the person was internal until an administrator repaired it. The same held for who had joined a group before
its switch was turned on, both after the restore point.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The entry names the person, and the replay sets their own flag (chosen) | `externalAdded` of the two membership events, `members` of the switch | Only narrows: no grant of the group comes back; works for a group the restored database lacks | The flag stays after the person joins again or leaves; an administrator clears it |
| (b) Replay the membership | The state of before | Nothing to clear | Brings back every grant of the group, against R-HA-054 |
| (c) Name the lost joins in the restore's report | No change of data | Nothing to clear | The person reads `internal` content until somebody acts |

**Choice:** (a). The switch's entry names at most 20,000 memberships, who joined last first, so that it stays below the 1 MiB an entry
holds. The readers of the membership entries accept 30,000 memberships, more than an entry holds; they refused an entry with more than
1,000, although one SCIM request can remove more. A join that was undone before the restore point but lies in the replay margin marks the
person as well.

**Applied in the spec:** R-AUTH-044, R-AUTH-041; [ha-and-helm.md](ha-and-helm.md) R-HA-054.

### Q-AUTH-72710 · A disabled or external account younger than the backup is created disabled by the replay

Status: **Decided by the development agent** on 2027-01-01 (package SRF-LATEACCOUNT-1) — selected from the options below; it stands until
the owner objects. Code: [journal_younger.go](../../internal/auth/principal/journal_younger.go). Tests: `journal_younger_test.go` (unit),
`TestR_HA_054_AnAccountYoungerThanTheBackupComesBackDisabled` (integration area `backup`), `TestR_HA_054_AReplayKnowsTheConfigurationItRunsWith`
(`cmd/quader`).

Context: an account created after the restore point is in no backup, and the person's next sign-in creates one. A disable and the external
flag have to hold for that sign-in too.

| Option | For | Against |
|---|---|---|
| (a) The entry names the account's origin and login identities, and the replay creates the account disabled (chosen) | The sign-in meets an account and is refused; one place decides who signs in; it grants nothing, and a role declared for the name acts once an administrator enabled the account | An account that was enabled again after the disable comes back disabled, since enabling is not journaled |
| (b) As (a), but an account that was only marked external is active | The partner signs in at once | A replay would make an account that can sign in, also where just-in-time creation is off |
| (c) A list of refused identities beside the accounts | No account is made | A second place that decides who signs in |
| (d) A line in the replay's output | No new data in the journal | The sign-in is active until somebody reads it |

**Choice:** (a). A disable for dormancy creates nothing, since a sign-in lifts it (R-AUTH-021), and a deletion creates nothing, since
whoever was deleted may come back as somebody new (R-AUTH-016). SCIM's disable is in the entry as well: a person can sign in before the
identity provider writes its user again. The account is an administrator's to enable, as every account the replay creates; the provider
finds it by its name and updates it. A server whose local administrator is switched on does not start while a user holds that name, so the
replay takes the name from the configuration (`journal.Env.LocalAdministrator`) and creates nobody under it. A user created with the external flag gets
the event `user.external_changed` beside `user.created`, so that the journal knows it. Who was external only through a group is
not covered ([H-5180](../security/visibility.md#h-5180--a-person-who-was-external-only-through-a-group-comes-back-internal-when-their-account-is-younger-than-the-restore-point)).

**Applied in the spec:** R-AUTH-041, R-AUTH-044; [ha-and-helm.md](ha-and-helm.md) R-HA-054.

### Q-AUTH-88200 · A failed request to the provider says what was answered to the administrator and whose the fault is to the person

Status: **Decided by the development agent** on 2027-01-02 (package SRF-TOKENREFUSAL-1) — selected from the options below; it stands until
the owner objects. Code: [answer.go](../../internal/auth/oidc/answer.go), [page.go](../../internal/api/login/page.go),
[provider-answer.ts](../../web/src/app/features/audit/provider-answer.ts).

Context: R-AUTH-006 steps 6 and 8. Who looks after the provider's client reads the audit log, and need not read the container's log.

| Option | For | Against |
|---|---|---|
| (a) The event carries the endpoint, the status, the error code and, without a usable answer, the reason a connection test has; the page names whose the fault is and the request ID (chosen) | The cause is read where the failure is; the reasons have their words in both languages; what is recorded of the answer is bounded by its form and its length | The provider's own sentence stays unread |
| (b) The `error_description` too | The provider's own words | Free text of another server, which may repeat what was sent, in a log that is exported |
| (c) The status and the code on the error page as well | No look into the log | It tells a person who is not signed in about the configuration, and they cannot act on it |

**Choice:** (a). `invalid_client` of the token endpoint has a sentence of its own in the audit log, since it always means the same: the
client ID or the client secret in Quader does not match the provider's.

**Applied in the spec:** R-AUTH-006, R-AUTH-041; [api-and-ui.md](api-and-ui.md) R-UI-037;
[operations-and-observability.md](operations-and-observability.md) R-OPS-016.

### Q-AUTH-36550 · A credential refused without a lookup is no failed credential

Status: **Decided by the development agent** on 2026-12-29 (package SRF-THROTTLEREPEAT-1) — selected from the options below; it stands
until the owner objects.

Context: R-AUTH-038. It revises what [Q-AUTH-20](#q-auth-20--where-the-failed-credential-throttle-trips) counted. The throttle bounds the
lookups of tokens the replica does not hold. A value refused by its form, checksum, MAC, signature or own expiry, or because the endpoint or the route does
not take its kind, never reaches the table.

| Option | For | Against |
|---|---|---|
| (a) Not counted, as at a Bastion ([bastion.md](bastion.md#q-bas-603--a-credential-refused-by-its-form-is-no-failed-authentication) Q-BAS-603) (chosen) | Such a refusal costs no query and reaches no stored token (a MAC is checked against the server's key ring alone); the answer is 401 in throttled mode too, so the count only refused other people's tokens behind the same address | An address that sends only such values shows in `quader_auth_attempts_total` and not as throttled |
| (b) Counted | No code | Q-AUTH-20 gave no reason for it, and the scan token's rule in R-AUTH-038 argues the opposite |

**Choice:** (a). What a failed authentication is does not depend on which installation is asked, so the Bastion's answer holds here too.
The answers do not change, and the attempts counter names each refusal with its reason.

**Applied in the spec:** R-AUTH-023, R-AUTH-033, R-AUTH-038, R-AUTH-050; [endpoints.md](endpoints.md) R-EP-021;
[storage.md](storage.md) R-STOR-113; [formats/oci.md](formats/oci.md). Code: [validate.go](../../internal/auth/token/validate.go),
[stage.go](../../internal/auth/stage.go), [grant.go](../../internal/auth/grant.go), [link.go](../../internal/auth/link.go).
Tests: `TestR_AUTH_038_ACredentialRefusedWithoutALookupCountsNothing`, `TestR_AUTH_038_ARegistryTokenRefusedByItsMACCountsNothing`, unit.

### Q-AUTH-36551 · A rejected token is remembered for a minute, read once and counted once

Status: **Decided by the development agent** on 2026-12-29 (package SRF-THROTTLEREPEAT-1) — selected from the options below; it stands
until the owner objects.

Context: R-AUTH-023, R-AUTH-038. The replica remembered accepted tokens only, so each repeat of a rejected one was read and counted again.
The second request with the same wrong token tries nothing new.

| Option | For | Against |
|---|---|---|
| (a) Each replica remembers a rejection for the throttle's window (chosen) | The common incident is one stale token sent by many jobs: it costs one read and one count per replica and minute; the database is spared the reads the throttle exists to bound; many different tokens still trip it | A small new cache; a value made outside Quader that becomes valid within the minute needs a change message to be accepted before the minute ends |
| (b) Keep the difference to the Bastion ([bastion.md](bastion.md#q-bas-600--one-rejected-credential-is-one-failed-authentication-per-answer-period) Q-BAS-600) | No code | One stale token keeps refusing colleagues behind the same address |
| (c) Count once per token, read every time | Less to remember | The throttle no longer bounds the reads |
| (d) Share the memory through Valkey | One read and count for all replicas | A key family and a round trip on the request path, for one count per replica and minute |

**Choice:** (a). The memory is asked after the cache of accepted tokens and before the throttle, so a remembered rejection is 401 in
throttled mode too. It holds the hash and the type for one minute, at most 4,096 entries. Requests that arrive together share one query,
and only the query's own result counts. The Bastion's token passes the same code, in its own budget
([bastion.md](bastion.md#q-bas-65--the-recognition-admits-an-interface-route-on-its-own-proof-throttles-tokens-it-cannot-place-and-counts-the-bastion-in-the-read-class) Q-BAS-65).

Quader's own tokens are never valid after they were rejected: no operation extends an expiry. Three values are made outside Quader and can
be sent before they are stored: an Ollama key, and a Bastion or SCIM token the configuration declares. The transaction that stores one, or
makes an ended declared Bastion token valid again, records itself in the change area `auth`. The remembered rejection ends when a replica
applies that change: at once on the replica that registers an Ollama key, within `auth.revocation_bound` on every replica that follows the
change log. A declared token is stored by the migration run, not by a replica that serves requests. On a replica whose poll is stale the
rejection ends with its minute at the latest.

**Applied in the spec:** R-AUTH-023, R-AUTH-038; [bastion.md](bastion.md) Q-BAS-65, Q-BAS-600, Q-BAS-603, H-440. Code:
[rejections.go](../../internal/auth/token/rejections.go), [validate.go](../../internal/auth/token/validate.go),
[bastion.go](../../internal/auth/token/bastion.go), [recognize.go](../../internal/bastionmain/recognize.go).
Tests: [rejections_test.go](../../internal/auth/token/rejections_test.go), unit; `TestR_BAS_127_*` (`bastionreg`), `TestR_AUTH_049_*` and
the SCIM tests (`identity`), integration.

### Q-AUTH-45840 · The cleanup locks a technical token and looks at its secrets again

Status: **Decided by the development agent** on 2026-12-30 (package SRF-TOKENCLEANUPRACE-1) — selected from the options below; it
stands until the owner objects.

Context: `token-cleanup` deletes a technical token whose last secret row is gone. A statement judges "has no secret" on its snapshot, which
is older than the row lock it then takes, so a secret committed in between went with its token. Whoever read the technical token without a
lock before issuing a secret (the declared and the issued SCIM secret, the command line) could find it gone a statement later.

| Option | For | Against |
|---|---|---|
| (a) One transaction, two statements: lock the candidates, then delete those that still have no secret; whoever issues a secret for a token it looked up locks it at the look (chosen) | The second statement's snapshot is younger than the locks, so it sees every secret committed before them | A second statement per batch |
| (b) A new secret updates the row of its technical token, so that the cleanup's lock checks the condition anew | One statement stays | The check runs its look at the secrets on the old snapshot |
| (c) The foreign key of the secrets refuses the delete | The database decides | One such token fails the whole statement, and deleting an account, a project or a repository relies on the cascade |
| (d) The cleanup locks the account first, as every issue does | One order for all | The daily task and the users' transactions wait for each other |

**Choice:** (a), in batches of at most 1,000. The order of the locks is principal, technical token, secrets. The cleanup passes a locked
technical token by and holds no other lock when it locks, so it closes no cycle. Who meets it waits for its commit: a new secret is
answered `404`, as after the cleanup; the SCIM secrets and the command line create the technical token anew.

**Applied in the spec:** R-AUTH-043, R-AUTH-045. Code: `deleteEndedTechnical` of [tasks.go](../../internal/auth/token/tasks.go),
`lockedTechnical` of [technical.go](../../internal/auth/token/technical.go). Tests: `TestR_AUTH_045_ANewSecretSurvivesTheCleanup`,
`TestR_AUTH_039_TheDeclaredSecretSurvivesTheCleanup`, `TestR_AUTH_045_WhoMeetsTheCleanupWaitsForIt`,
`TestR_AUTH_043_TheEndedTechnicalTokensGoInBatches`.

### Q-AUTH-58710 · A connect starts only at the address its session was given

Status: **Decided by the development agent on 2027-01-01** (package SRF-READMEAUTH-1) — selected from the options below; it stands until
the owner objects. Built: `StartPath` and `StartKeyFits` of [start.go](../../internal/ci/account/start.go), `HandleConnectStart` of
[connect.go](../../internal/api/login/connect.go), `CiConnect` of [ci-connect.ts](../../web/src/app/shared/ci-connect.ts). Tests (unit):
`TestR_AUTH_047_AConnectStartsOnlyFromQuadersOwnPages`, `TestR_AUTH_047_AStartsKeyIsOfOneSessionAndOneConnection`,
`TestR_AUTH_047_ProviderTokensAreScrubbed`, `TestR_AGENT_006_AReadOfTheAssistantCarriesNoCookie` and those of `ci-connect.spec.ts`.

Context: the origin rule of [Q-AUTH-702](#q-auth-702--a-connect-starts-only-from-a-page-of-quaders-own-origin) says which site a request
comes from, not which part of a page. Pages of Quader show texts that other people wrote, and a connect is started by the buttons that
offer one, not by a text.

| Option | For | Against |
|---|---|---|
| (a) The start's address carries a key of the session and the connection, compared in constant time beside the origin rule (chosen) | The act is decided where it happens, whatever a page shows; no state, no migration, nothing a user notices | The address is good for one session; the pages read it again when **Connect** is pressed. One in the log of a proxy in front of Quader stays good while that session lives |
| (b) A rule for links to Quader's own addresses in every place that shows a text | No change of the start | Each such place, the next one too, needs the rule |
| (c) A `POST` with the CSRF token | The textbook form | As in Q-AUTH-702, option (b) |

**Choice:** (a). The key is the first 16 bytes of HMAC-SHA256 over `connect-start`, a zero byte and the connection's name, keyed with the
session cookie's value, in base64url. Two answers hold the address, each for the session that asks: `GET /api/v1/users/me/ci-providers`
(`startUrl`, `null` for any other credential) and `409 connect_required` of the picker's calls. The property is marked
`x-quader-secret`, and the request log holds the start's query redacted. **Applied in the spec:** R-AUTH-047,
[operations-and-observability.md](operations-and-observability.md) R-OPS-013,
[security/connected-accounts.md](../security/connected-accounts.md#who-can-start-a-connect).

## What this does not cover

### H-15 · Consent phishing of command-line browser login

Live on every installation: npm's web login (R-AUTH-034) and the device flow (R-AUTH-036) are built and on by default. npm's web login
shows no code that ties the browser to the terminal. Someone who
starts a login and sends the `loginUrl` to a victim receives the victim's PAT if the victim
approves. The approval page shows the requesting address and user agent and warns when the
address differs, and R-AUTH-036's device flow requires a typed user code. Both reduce the risk
but do not remove it; RFC 8628 §5.4 describes the same residual risk for device codes. Users
must still recognise a login they did not start.

Terraform's login (R-AUTH-036) is not open to it from afar: its code goes to the loopback of the machine the approving browser runs on,
not to whoever started the login. What is left of it there is H-3654.

### H-16 · IdP-side deactivation without SCIM

Live on installations without SCIM (`auth.scim.enabled: false`, the default) and, with SCIM, for the users the IdP does not
provision (the local administrator, and a user the IdP's provisioning scope leaves out). Where SCIM manages a user, an IdP
deactivation reaches Quader as `active: false` and ends its sessions and tokens within the revocation bound (R-AUTH-039); how soon
the IdP sends it is the IdP's provisioning cycle, not measured here.
Without SCIM (R-AUTH-039), disabling or removing a person at the IdP does not reach Quader:

- open sessions live until their idle or absolute timeout (at most 12 h by default);
- group memberships keep their last synced state;
- PATs keep working.

The PATs keep working until an administrator disables the user, dormancy (R-AUTH-021) disables it after 90 days
without a UI sign-in, or the token expires. Back-channel logout is deferred. Installations that need offboarding within
hours must use SCIM or disable users in Quader as part of their leaver process.

### H-17 · Without a declared security key the local administrator signs in with the password alone

Stage: the local sign-in (`POST /auth/local/login`, R-AUTH-014). Subject: the local administrator. Live on every installation that
enables the account and declares no key in `auth.break_glass.security_keys`; closed where one is declared (R-AUTH-048).

Without a declared key the password alone signs in, as the owner chose
([Q-AUTH-616](#q-auth-616--without-a-declared-security-key-the-password-alone-signs-in)): the settings status and the session's banner
say "password alone". It is protected by Secret handling, the cluster-wide lockout, short sessions, no token capability, audit
events recorded as warnings and the alert `QuaderLocalAdministratorSignedIn`, and it is meant to be disabled outside recovery.
Anyone who can read the Kubernetes Secret (for example everyone with `get secrets` in the namespace, where an operator generates the
password as plaintext) and reach the sign-in page while the account is enabled is administrator. With a key declared, nothing read
out of the cluster, the database or a backup signs in: the key's public material is no secret.

Independent of any key: whoever can `kubectl exec` into an `api` or `worker` pod is administrator over the API through
`quader admin service-account create --admin` and `quader admin token create` (R-AUTH-015), without the password and without a key.
That access already holds the database credentials; a second factor of the local administrator cannot close it.

### H-18 · Authentication strength at the IdP is not checked

Quader accepts any successful IdP authentication. It neither requests nor validates `acr` or
`amr`, and it does not force fresh credential entry. Whether a user passed MFA is entirely the
IdP's policy. An IdP that allows password-only login for the Quader client therefore yields
password-only access to Quader, including token minting.

Any site a signed-in user opens can also start a sign-in or a re-authentication, which is a plain navigation. Where the IdP answers
silently, the user's own browser gets a new session with a new sign-in time, and the old one ends, its connected CI accounts with it.
The site gains no request of its own: the guarded writes keep their CSRF check (R-AUTH-012). A check of the origin on
`purpose=reauth` alone would close nothing, since a plain start ends in a new session as well, and a refusal of every start from
another site would break the tile of an IdP's portal that links to it (SR-256, decided by the development agent on 2026-12-24).

*Not built, decided on 2026-12-02 by the development agent (decision #24):* the IdP decides the authentication strength of its Quader
client, as every enterprise IdP can, and a requirement of `acr` per provider would be a setting nobody asked for. The manual's provider
setup says to require the second factor for the Quader client at the IdP ([Sign-in and
identities](../manual/administer/sign-in-and-identity.md#connect-an-openid-connect-provider)).

### H-19 · Tokens are bearer credentials

Quader tokens are not sender-constrained. That would need DPoP or mutual-TLS binding
([RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.10.1), which package managers do not
support. A leaked PAT or SAT is usable from anywhere until it expires or is revoked. Scope
narrowing (R-AUTH-024), lifetime caps (R-AUTH-026), last-used data (R-AUTH-031) and open
revoke-by-value (R-AUTH-029) limit the damage; they do not prevent use.

### H-20 · Command-line login secrets in URLs outside Quader

Component: npm web login (R-AUTH-034). Subject: the poll secret in the `doneUrl` path. Live while
`auth.cli_login.npm_web_login` is on (the default). npm requires the secret as part of a URL, so it passes through
every reverse proxy, ingress controller and egress proxy between the client and Quader, and their
access logs are outside the redaction of R-AUTH-001. Address binding (R-AUTH-034, Q-AUTH-8)
stops a log reader who polls from outside the network that started the login: by default
outside its IPv4 `/24` or IPv6 `/56`, or outside an operator-listed range. It does not stop one
inside that network: behind the same NAT gateway, on a shared build host or terminal server, in
the same egress proxy farm, or a neighbour in the same `/24` or `/56` of an ISP or cloud address
block. Such a reader collects the PAT after the user approves; the refused-poll notice on the
approval page does not fire, because the reader's poll matches. With `poll_binding.mode: off` the
binding stops nobody. Behind an edge proxy with `server.trusted_proxies` empty, it stops nobody
who polls through the same proxy instance, because every poll then carries the proxy's address
(R-AUTH-034 rules, R-AUTH-040 warning). What makes it real: access logs that record request
paths and that people other than the user can read while the 10-minute flow is open, for
example through log streaming or shared dashboards.

### H-2721 · Distributed starts fill cli_login without a cap

Stage: npm's login start and the device authorization (R-AUTH-034, R-AUTH-036). Subject: the table `cli_login`. Live on every
installation, as both are on by default.

Each start writes one row without a credential; npm's needs no repository that exists. `auth.flow_starts` bounds one address at 30 a
minute (an IPv6 `/64` as one), and rows expire after `auth.cli_login.ttl` (10 minutes) and are deleted in batches of 1,000 by
session-cleanup (R-AUTH-043). Many addresses together can still keep tens of thousands of rows alive, which costs space and index
work, not the sign-in of others. A cap across addresses is not built, because a full cap would block every command-line login of the
installation.

### H-3117 · A signed token request can be replayed for five minutes

Stage: the token service, `GET /v2/_token` of every host that serves it (R-AUTH-050). Subject: an Ollama key's signed request. Live once a
user registers an Ollama key (built with package OL-P2); dormant on an installation where nobody has.

Whoever obtains a signed request (its URL and its `Authorization` header) within 300 seconds of its `ts` gets a registry token of the
scope it names, with the key's rights, because the nonce is not recorded (Q-AUTH-682). It gives no more than the response it was sent for:
a registry token of that scope, which lives 300 seconds. What makes it real: a proxy in front of Quader that terminates TLS and logs request
headers, read by someone other than the key's owner within the window.

### H-3654 · A Terraform login's code reaches whatever listens on the loopback of the approving browser's machine

Stage: the approval of a Terraform login (R-AUTH-036, Q-AUTH-690). Subject: a person who approves a login on a machine others share. Live
on every installation; the login is on wherever a host offers `login.v1`.

The approval sends the browser to `http://localhost:<port>/login` with the code. A second user of the same machine (a shared jump host,
a terminal server) can start a Terraform login of their own, listen on its port and send its approval page to the person; if the person
approves a login they did not start, the listener receives the code and exchanges it with its own verifier. PKCE does not help, since the
verifier is the starter's. The approval page names the host and the starting address and warns to approve only a login one started; on a
single-user machine a listener of the person's own programs is already inside their account. Accepted by the owner on 2026-12-15
("(a) So lassen").

### H-3655 · A Terraform login's token reads every Terraform repository of the person, not only the host's

Stage: the token a Terraform login mints (Q-AUTH-688). Subject: the person who approves it. Live on every installation where a host offers
`login.v1`.

The approval page names the host the client asked, but the token is not bound to it: it reads every Terraform repository its owner reads,
on every endpoint that accepts personal access tokens, until it expires (30 days by default). What makes it real: the client stores it in
plain text in `credentials.tfrc.json` of the person's home, where a backup or a copied home directory carries it. The person narrows it
only by the lifetime on the approval page and revokes it with their tokens. Accepted by the owner on 2026-12-15, by his rule that a
gap caused only by the client machine's shared account or reading administrator is not Quader's: "Wir kümmern uns nicht um Probleme die
entstehen weil Nutzer unsicher Infrastruktur aufbauen."
