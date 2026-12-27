# SCIM provisioning

Status: built: the server (W-ID-C), the section of the authentication settings and the user page (W-ID-D).

This page describes what the identity provider can do to Quader's users and groups through SCIM 2.0
([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-039), the credential it does it with and where that
credential lives, and what an administrator keeps. The protocol code is [internal/scim](../../internal/scim/service.go); the writes are
[principal/scim.go](../../internal/auth/principal/scim.go); the connector's token is [token/scim.go](../../internal/auth/token/scim.go)
and [migrate_scim.go](../../internal/app/migrate_scim.go).

```
  identity provider (Entra ID, Okta)            Quader replica (api)
  ┌──────────────────────────┐  HTTPS          ┌──────────────────────────────────────────────────┐
  │ provisioning job         │ ──────────────▶ │ /api/v1/scim/v2/…                               │
  │ bearer: connector token  │                 │  stage: token → principal "scim" (service acct.) │
  └──────────────────────────┘                 │  SCIM handler: admits the connector alone        │
                                               │  principal.Manager, caller source "scim"         │
                                               └──────────────────────────────────────────────────┘
  migration Job (quader migrate)
  reads auth.scim.token_file once, stores the hash, creates and marks the connector
```

## The identity provider as a writer of identities

The identity provider is trusted to say who exists, who is active and who belongs to its groups. Under the owner's decision of
2026-12-06 ([Q-AUTHZ-380](../spec/authorization.md#q-authz-380--the-identity-provider-reaches-every-user-but-the-local-administrator-through-scim))
it reaches:

| What | Through SCIM | Not through SCIM |
|---|---|---|
| Users of origin `scim`, `jit`, `admin` | create, rename, e-mail address, display name, `externalId`, disable, enable (its own or the dormancy's disable), delete; a `jit` or `admin` user is adopted at the first write | the `external` flag (R-AUTH-044); an enable of a user an administrator disabled |
| Role holders | the same as every user: an administrator is disabled or deleted as anyone else; there is no last-administrator rule | — |
| The local administrator and system users | nothing: a `404` on every route | — |
| Groups of origin `scim` | create, rename, `externalId`, members (source `scim`), delete; also a group an administrator bound to a role | the binding itself, which stays an administrator's act |
| Groups of other origins | nothing: never listed, never adopted, a name collision is `409 uniqueness` | — |

A disable through SCIM ends the user's sessions and revokes its tokens in the transaction, and every replica refuses them within the
revocation bound (`auth.revocation_bound`, 2 s by default). A delete, a rename and a membership change reach the grant index the same
way as an administrator's ([permissions.md](permissions.md)).

An administrator keeps disable and delete of a SCIM user: taking access away is never blocked. Its name, e-mail address, display
name and identity links answer `409 managed_by_scim`, so the next SCIM write does not silently overwrite a local change; an enable
answers it too unless an administrator disabled the user, so an enable never gives back what the identity provider took, and an
administrator's own disable, which SCIM never lifts, stays reversible
([Q-AUTH-663](../spec/identity-and-authentication.md#q-auth-663--an-administrator-disables-and-deletes-a-scim-user-and-enables-only-what-an-administrator-disabled)).

## Where the identity provider reaches it

The SCIM routes are the route family `scim` of an endpoint ([endpoints.md](../spec/endpoints.md) R-EP-005,
[Q-EP-18010](../spec/endpoints.md#q-ep-18010--scim-is-a-route-family-of-its-own)). A cloud provider (Entra ID, Okta) calls from its own
network, so an endpoint has to be reachable from there.

| Configuration | Reachable from the provider's network |
|---|---|
| An endpoint of its own with `surface: [scim]` | The SCIM routes; every other path answers the `404` of an unknown one |
| The default endpoint as it is | Every family: the UI, the management API, the packages and SCIM |

- An endpoint of its own accepts service-account tokens that are bound to no endpoint, since the connector's token is one. Another
  service account's token passes the authentication there and is refused by SCIM with `403`.
- `endpoints.default.surface` without `scim` takes the routes off the internal address.
- The NetworkPolicy of the endpoint (`endpoints.<name>.networkPolicy.from`) and the edge can narrow the sources to the provider's ranges;
  Quader keeps no such list.

## The connector and its token

The identity provider authenticates with a service-account token (`qdr_sat_`) of the SCIM connector: the service account `scim` that
`quader migrate` creates and marks (`service_account.scim_connector`) while `auth.scim.enabled`. The SCIM routes admit a token of this
account alone, as a bearer token; a session cookie and every other credential answer `401`, another principal's token `403`. On every
other route the token reads public content and nothing else, for two reasons
([Q-AUTH-1360](../spec/identity-and-authentication.md#q-auth-1360--a-token-of-the-scim-connector-carries-the-empty-scope-and-no-policy-names-the-connector)):

| Rule | What it stops | Where |
|---|---|---|
| Every token of the account carries the empty scope; a request that names one is `422 invalid_scope` | Repositories of the level internal, and any grant the account might get | `scopeForAccount`, `connectorScope` of [scim.go](../../internal/auth/token/scim.go) |
| The account joins no group, holds no role and stands in no permission policy: `409 managed_by_config`, and the schema refuses the row (SQLSTATE `AI012`) | A grant that would look effective | [00215](../../internal/meta/postgres/migrations/00215_scim_connector.sql), [00358](../../internal/meta/postgres/migrations/00358_scim_connector_policies.sql) |
| An existing account `scim` with a role, a group, a policy entry or a technical token is not made the connector: `quader migrate` stops and says what to remove | An older token of the account that would pass the SCIM routes | `EnsureSCIMConnectorTx` of [scim.go](../../internal/auth/principal/scim.go) |

A connector token issued before this rule keeps the scope it was stored with until it is issued or declared again; a rotation keeps it
too. So a leaked connector token reaches no protected repository, policy, CI mapping or other token, but it reaches every identity SCIM
may change ([H-2730](#h-2730--a-leaked-scim-token-can-make-an-account-a-role-holder)).

Where the token lives:

- **Declared** (`scim.token.existingSecret` of the chart, rendered into `auth.scim.token_file`): an existing Secret of the release
  namespace, projected into the migration Job alone, read once by `quader migrate`, which stores the SHA-256 of the value as the
  connector's one live token, without an expiry. No replica mounts it. A new value in the Secret replaces it at the next rollout, a
  removed declaration revokes it, and a value Quader revoked or that expired is never stored again (the run stops). The API refuses to
  revoke, rotate or issue beside it (`409 managed_by_config`).
- **Issued** on the settings page (`POST /api/v1/settings/auth/scim/token`, `settings:write`, a recent sign-in): shown once, with the
  lifetime of the service-account maximum; a second issue revokes the first. The answer is `Cache-Control: no-store`, and the page keeps
  the value in the section's memory only until **I have copied it** or the page goes: no storage, draft or address holds it (R-UI-043).
- The same value sits in the identity provider's provisioning configuration; that copy is outside Quader.

The token is stored, checked, cached and revoked as every token ([tokens-and-credentials.md](tokens-and-credentials.md)); a revocation by
value revokes a leaked declared token as well, and the next rollout then needs a new value.

## Linking a SCIM user to its sign-in

SCIM creates a user with a pending link of `auth.scim.login_provider`.

| `link_by` | The first sign-in claims the link by | Behind a public issuer |
|---|---|---|
| `username` (the default) | the mapped username equal to the user's name ([H-2881](login-and-sessions.md#h-2881--at-a-private-issuer-whoever-the-provider-gives-the-name-claims-the-pending-account)) | the start-up refuses it (Q-AUTH-668) |
| `external_id_claim` | the configured claim (Entra ID's `oid`) equal to the `externalId`; a username claims no SCIM user's link | allowed |

## What this does not cover

- [H-16](../spec/identity-and-authentication.md#h-16--idp-side-deactivation-without-scim): without SCIM, or for a user SCIM does not
  provision, a deactivation at the identity provider does not reach Quader.

### H-2730 · A leaked SCIM token can make an account a role holder

Stage: the SCIM routes ([service.go](../../internal/scim/service.go)) and the group writes of
[principal/scim.go](../../internal/auth/principal/scim.go). Subject: every group of origin `scim` an administrator bound to a role, and
every user. Dormant on an installation without SCIM (`auth.scim.enabled: false`, the default) or without a role bound to a SCIM group;
live once an administrator binds a role to a SCIM group. Who can use it: whoever holds the connector's token (read from the Secret, from
the identity provider's configuration, or from a log that recorded the header) or administers the identity provider. They add any user to
the role-bound group, and that user holds the role; with `link_by: username` at an issuer whose users choose their names but that is
marked private against Q-AUTH-669 (Dex with a GitHub connector and `public_issuer: false`) they can also create a user with a pending link
that an account of their choosing claims at its first sign-in. Under
the owner's decision this is the trust given to the identity provider, as a mapped group of OIDC group sync is (R-AUTH-008). What
limits it: the token reaches nothing but identities; every write is an audit event with `source: scim` and the connector as actor;
`quader_scim_requests_total` counts the requests; revoking the token by value ends it within the revocation bound.
