# VS Code extensions: trusted publishing

Status: built (2026-12-21, package VSX-TRUST; the token out of the URL 2026-12-22, package VSX-TOKENURL). ovsx 1.5.0 publishes to a
local VS Code extension repository, or through a virtual one, from a CI job without a stored token: the job's ID token becomes a token
for one extension in one repository. The requirement is
[R-VSX-027](../spec/formats/vsx.md#r-vsx-027--a-local-repository-takes-ovsx-publish); the exchange it runs is the CI exchange of
[ci-federation.md](ci-federation.md#the-exchange-an-anonymous-endpoint), whose mappings decide what a job gets; npm's exchange, the
other entry into it, is on [npm.md](npm.md#trusted-publishing).

## The route and what it trusts

```
 CI job (ovsx --trusted-publishing)                family ci_exchange, role packages
 ──────────────────────────────────  POST /api/vsx/<p>/<k>/api/-/trusted-publishing/token
 GitHub: ID token for                ─▶ address limiter → body ≤ 64 KiB, JSON (400, 413)
   OVSX_OIDC_AUDIENCE                   → name by Open VSX's rule (400) → ID token present (401)
 GitLab: OVSX_ID_TOKEN (id_tokens)      → CI exchange: issuer, signature, audience, claims,
                                          replay, subject limiter, mappings (401, 429, 403)
                                        → may a publish of <ns>.<ext> to <p>/<k> land? (403)
                                        → qdr_cit_: read+deploy of <ns>.<ext> where it lands
```

- **Who may call it.** Anyone: the route is anonymous, the ID token in its body is its input, not a credential of the authentication
  stage ([stage.go](../../internal/auth/stage.go) `isExchangeRoute`). The CI exchange's limiter per client address runs before the body
  is read ([trusted_publishing.go](../../internal/formats/vsx/trusted_publishing.go)); the body is bounded at 64 KiB.
- **One trust path.** The handler checks the request's shape and hands the ID token, the extension and the repository of its path to
  `formats.TrustedPublishing`, which the composition root implements once over the CI exchange for npm and ovsx alike
  ([wire_trusted_publishing.go](../../internal/app/wire_trusted_publishing.go)): the same issuers, audience check, replay rules,
  limiters, mappings, token service and audit as `POST /api/v1/auth/oidc/token`.

## What the token can do

| Repository of the path | The token's grants | Issued when the job's grants allow |
|---|---|---|
| A local VS Code extension repository | `read`, `deploy` of the extension there | `deploy` of the extension there |
| A virtual one with a local deploy target | `read`, `deploy` of the extension in the deploy target; `read` of it through the virtual | its gate's `read` and `deploy` in the target (R-AUTHZ-009 rule 5) |
| Anything else: no such repository, a disabled one, another format's, a remote, a virtual without a deploy target | none: `403 scope_not_granted` | never |

- The scope holds the extension's name as a literal pattern (`claims.EscapeGlob`) and is a ceiling under the mapping's frozen grants at
  every use: the token publishes that extension where both allow and nothing else. The question at issue is asked of the job's grant
  index as a publish of the token would be decided (`CIScope.PublishesPackageIn` in [ci_scope.go](../../internal/authz/ci_scope.go),
  `bindPackageIn` in [exchange_scope.go](../../internal/ci/exchange_scope.go)).
- It lives `ci.token.default_ttl` (15 minutes), cut by every term of R-CI-016: the owning mapping's `max_ttl_seconds`, the issuer's,
  `ci.token.max_ttl` and the ID token's remaining lifetime. It is revoked as every CI token is.

## What it tells an anonymous caller

- The route looks up no repository. A key that names no repository answers the same `403` as one the job's mappings do not grant, so the
  exchange tells a caller nothing about which repositories exist
  ([Q-VSX-105](../spec/formats/vsx.md#q-vsx-105--ovsxs-exchange-is-the-ci-exchange-bound-to-the-extension-in-the-repository-of-its-path)).
- `api/version` names no audience: it is one constant answer, the same bytes for every repository name and every caller, so it tells
  nobody which repositories exist ([Q-VSX-110](../spec/formats/vsx.md#q-vsx-110--apiversion-is-one-constant-answer-for-every-repository-and-every-caller)).
  The job names the audience in `OVSX_OIDC_AUDIENCE` or GitLab's `id_tokens`, as the setup writes it
  ([Q-VSX-111](../spec/formats/vsx.md#q-vsx-111--the-setup-names-the-audience-and-apiversion-names-none)).
- The message of a refusal names the exchange's reason unless `ci.exchange.expose_reason` is false
  ([H-420](ci-federation.md#h-420--the-reason-of-a-refusal-tells-an-anonymous-caller-which-issuers-quader-trusts)).

## The token stays out of the URL

ovsx reads `api/version` without a credential and puts its token, the exchanged one included, into the URL of its publish unless the
answer names 1.3.0 or later [V-doc] `registry.ts`. The constant answer names 1.5.0 for every repository, so ovsx sends the token as
`Authorization: Bearer` alone. A request below `/api/vsx/` that still carries `?token=` is refused with `401 credentials_required` before
any credential is read; the token is not looked up, and the request log redacts it
([Q-VSX-112](../spec/formats/vsx.md#q-vsx-112--a-token-in-the-query-of-a-vs-code-extension-request-is-refused)).

```
 ovsx ── GET api/version (no credential) ──▶ {"version":"1.5.0"}   same bytes for every name
 ovsx ── POST api/-/publish, Bearer qdr_… ──▶ decided by the header
 ovsx ── POST api/-/publish?token=qdr_… ───▶ 401 credentials_required, no token lookup
```

## What is recorded

`ci.exchange.succeeded` with `package` `{"format": "vsx", "name", "repository"}`, the mapping and the issuer, in the transaction of the
token row; a refusal as `ci.exchange.denied` with its reason; the publish under the job's CI identity. Neither an answer nor a log line
holds the ID token; only the `201` holds the issued token, with `Cache-Control: no-store`.

## Switching it off

`ci.exchange.enabled: false` answers `404` on the route and removes the pipeline's snippets from the setup; an endpoint whose surface leaves out `ci_exchange` does not register the route. There is no setting of the format's own
([Q-VSX-107](../spec/formats/vsx.md#q-vsx-107--no-setting-of-the-formats-own-for-trusted-publishing)).

## What this does not cover

The gaps of the spec page whose mechanism this page describes ([formats/vsx.md](../spec/formats/vsx.md#what-this-does-not-cover)), and
those of the exchange it rests on ([ci-federation.md](ci-federation.md#what-this-does-not-cover)):

- [H-4684](../spec/formats/vsx.md#h-4684--ovsx-puts-its-token-into-the-url-where-it-cannot-read-apiversion): ovsx puts its token into
  the URL where it cannot read `api/version`; live, Quader refuses that request, a proxy in front of it may have logged it.
- [H-4685](../spec/formats/vsx.md#h-4685--behind-a-bastion-and-on-a-closed-endpoint-ovsx-still-puts-its-token-into-the-url): behind a
  Bastion and on an endpoint without anonymous requests ovsx still puts its token into the URL; live, the request is decided by its
  header.
- [H-4678](../spec/formats/vsx.md#h-4678--ovsxs-hint-after-a-refused-exchange-names-a-page-quader-does-not-have): ovsx's hint after a
  refused exchange names a page Quader does not have; live, a usability gap without a security effect.
- [H-4448](../spec/formats/vsx.md#h-4448--open-vsxs-publish-checks-are-not-a-locals): Open VSX's own publish checks are not run on what
  the token publishes.
- [H-25](../spec/ci-federation.md#h-25--bearer-tokens-without-sender-constraint) and
  [H-26](../spec/ci-federation.md#h-26--ci-tokens-outlive-the-job): the ID token and the CI token are bearer tokens, and a CI token
  outlives the job.
