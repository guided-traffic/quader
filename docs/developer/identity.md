# Identity: principals, tokens, the authentication stage

Work package WP1.2 (area `identity`) of milestone M1. The requirements are R-AUTH-016 to R-AUTH-032, R-AUTH-033,
R-AUTH-037, R-AUTH-038, R-AUTH-040 to R-AUTH-043 in [identity-and-authentication.md](../spec/identity-and-authentication.md);
the decisions of this area are Q-AUTH-18 to Q-AUTH-22 and Q-AUTH-41 to Q-AUTH-48 on that page. The security view is
[security/tokens-and-credentials.md](../security/tokens-and-credentials.md). The management API operations are described in
[the section below](#management-api); every handler is a thin call of the functions of this page.

## What to hold in your head

- **PostgreSQL decides, Valkey accelerates.** A token, a principal, a membership and a setting live in PostgreSQL. A replica
  caches them in memory (five caches, below). Valkey carries change messages (early eviction), the throttle counters and the
  throttle-exemption markers, and nothing that decides who a caller is (Q-AUTH-9).
- **Revocation is bounded at `auth.revocation_bound` (2 s) in every failure mode.** The poll of the change log is the
  guarantee; the freshness gate makes a replica that cannot poll stop answering from its caches.
- **Secrets exist once.** A token value is returned by the call that creates it. The database holds its SHA-256. No event,
  payload or log line holds the value.
- **Groups are resolved at request time.** The stage reads them from the principal cache for each request; a token carries no
  group list.

## Packages

| Package | Responsibility |
|---|---|
| [internal/auth](../../internal/auth) | The stage (`Stage`, implements `Authenticator`), the failure limiter interface and its per-replica implementation |
| [internal/auth/principal](../../internal/auth/principal) | The principal table: read side with cache (`PGStore`), write side (`Manager`), the login seam (`PGProvisioner`), the change payloads (`Change`), the freshness gate (`Gate`, `Flights`), the identity metrics (`Metrics`) |
| [internal/auth/token](../../internal/auth/token) | Token format, scopes, lifetime policy, `Service` (create, rotate, revoke, list, validate with cache), `SettingsStore` (runtime settings), the two scheduled tasks |
| [internal/auth/clilogin](../../internal/auth/clilogin) | The command-line login (R-AUTH-034 to R-AUTH-036): `Service` over the `cli_login` row (npm's start and poll with the address `Binding`, the switch of the legacy login, whose password `hostLogins.Legacy` hands to the authentication stage and then to `Dispatcher.LoginRepository`, the logout, the device grant's authorization and poll, Terraform's authorization code grant in `code.go` (`StartCode`, `ExchangeCode`, `CheckRedirect`), `Record`, `Verify`, `Approve`, `Deny`), the user code, the metrics. Its callers: npm's identity routes through `Host.Logins` (`hostLogins` in [wire_clilogin.go](../../internal/app/wire_clilogin.go), ADR-334), the poll route of [api/login/cli.go](../../internal/api/login/cli.go), the device, authorization code and approval operations of [cli_login_api.go](../../internal/api/v1/cli_login_api.go); Terraform's discovery document asks `CodeLogin` whether to announce `login.v1` |
| [internal/auth/downloadgrant](../../internal/auth/downloadgrant/grant.go) | The download grant (R-EP-021, a route's own life R-EP-023): `Signer` with `Mint` and `Verify` (two MACs: one over host, path, expiry and token ID, checked without a lookup; one over the same and the token's stored hash, `Grant.Binds`, Q-EP-11780; keys by HKDF from the key ring, info `quader download-grant v1`), `Present` |
| [internal/auth/registrytoken](../../internal/auth/registrytoken) | The registry token of the OCI token service (R-OCI-005): form, HKDF keys from the key ring, scope grammar, grant, challenge text, metrics; see [oci.md](oci.md#registry-tokens-and-the-token-service) |
| [internal/auth/ollamakey](../../internal/auth/ollamakey/ollamakey.go) | The Ollama key (R-AUTH-049, R-AUTH-050): `ParsePublicKey` (an `ssh-ed25519` line only), `Key.Hash` and `Fingerprint`, `VerifyRequest` (the value, `ts` within 300 s, the signature over `SignedData`), without state or a database; the stage's `byOllamaKey` looks the key up as a token of the type `olk` |
| [internal/avatar](../../internal/avatar) | The pictures of users, projects and repositories (R-API-055): `Processor.Process` turns an upload into two PNGs, the source and the icon, `Store` keeps them in the blob store and `avatars` |
| [internal/audit/events_identity.go](../../internal/audit/events_identity.go) | The identity event types with their data schemas and journal flags |
| [internal/audit/events_bastion.go](../../internal/audit/events_bastion.go) | `bastion.created`, `bastion.updated`, `bastion.disabled`, `bastion.enabled`, `bastion.deleted`; the disable (with its way) and the deletion carry the journal entry (Q-BAS-145, R-BAS-133), `bastion.updated` an optional one for removed networks (R-BAS-017); `bastion.handover.enabled` and `bastion.handover.disabled`, the switch-off journaled (R-BAS-071) |
| [internal/bastionmain](../../internal/bastionmain) | The Bastion registrations (`registrations.go`: `Registrations`, the service behind `/api/v1/bastions` and `quader admin bastion`) and the `TokenAuthenticator` over the token service (`authenticator.go`); see [bastion.md](bastion.md) |
| [internal/scim](../../internal/scim/service.go) | SCIM 2.0 provisioning (R-AUTH-039): `Service.Serve` (the admission of the connector's bearer token, the dispatch of the fifteen operations), the documents and their reading (`protocol.go`, `discovery.go`), the filter and PATCH grammars (`filter.go`, `patch.go`), `WriteError` (the SCIM error shape, registered for the chain's refusals below `/api/v1/scim/v2/`); the writes are `Manager.SCIM*` of [principal/scim.go](../../internal/auth/principal/scim.go) with `Caller.SCIM`, the connector's token `IssueSCIM` and `ApplyDeclaredSCIMTx` of [token/scim.go](../../internal/auth/token/scim.go), the declaration [migrate_scim.go](../../internal/app/migrate_scim.go); see [scim-provisioning.md](../security/scim-provisioning.md) |
| [internal/cluster/kv/valkey_tokseen.go](../../internal/cluster/kv/valkey_tokseen.go) | `TokenSeen`: the throttle-exemption marker (key family `tokseen`) |
| [internal/meta/postgres/queries/identity.sql](../../internal/meta/postgres/queries/identity.sql) | Every identity query; parameters are plain Go types because the packages above import no driver |
| [internal/app/wire_identity.go](../../internal/app/wire_identity.go) | The composition: `wireIdentity`, `registerIdentityJobs`, `publicRoute`, `apiKeyRoute` (the dispatcher's answer to "is this an API-key route", Q-AUTH-186); [wire_grants.go](../../internal/app/wire_grants.go) builds the grant `Signer` from the key ring and `server.download_grant_ttl`, the grant host and `downloadGrantRoute` |

### internal/auth

| File | Responsibility |
|---|---|
| `auth.go` | The contract: `Authenticator`, `Result`, `Credential` (with `Registry`, the grant of a registry token), `EndpointRules` (with `PublicRoute`, `APIKeyRoute`, `HubTokenSpellingRoute` and `DownloadGrantRoute`), `HeaderAPIKey` |
| `grant.go` | `byGrant`: a download grant in the query after `Authorization` and before the session cookie (R-EP-021); the token or Ollama key (R-EP-023) by its ID through `token.Service.CheckID`, decided as its own request; every refusal `401 invalid_grant` |
| `stage.go` | `Stage.Authenticate`: credential selection and precedence (the API key first on the routes that declare it), endpoint rules, anonymous, challenges (the registry's below `/v2/`), error mapping; `byRegistryToken` (a `Bearer qdr_rgt_` below `/v2/`, R-OCI-005); `AuthenticateTokenRequest` with `Presented`, `PresentedFrom`, `PresentedForm` for the OCI token service, whose route `/v2/_token` the chain does not authenticate (Q-OCI-51); `byOllamaKey`, Ollama's signed token request (R-AUTH-050), verified over the configured origin `Options.SignedOrigin` answers |
| `limiter.go` | `FailureLimiter` (the narrow limiter interface), `LocalLimiter`, the per-request throttle |
| `standing.go` | `JobStanding`: what the subject a job carries (`authz.JobSubject`) holds now, for every batch of the delete job (Q-AUTHZ-260): the principal's status, kind, name and groups from `principal.Store` (a changed kind is refused), the token by ID (`TokenStanding`, `token.Service.Standing`) or the session by ID (`SessionStanding`, `session.Standing`); a principal that is not active and a withdrawn credential are the 401 a request would get (Q-AUTHZ-261, Q-AUTHZ-262), a purged token or session has a reason of its own (Q-STOR-194); `Reauthenticate` asks the principal and the credential again for a write whose body arrived and returns the subject with the groups and the external status of now (`authz.Reauthenticator`, `authz.Subject.Renewed`, the commit-time re-check of `/files/` and the format hosts, Q-AUTH-612) |

### internal/auth/principal

| File | Responsibility |
|---|---|
| `principal.go` | The contract: `Store`, `Principal`, `Kind`, `Status`, `LoginClaims`, `Provisioner` |
| `store.go` | `PGStore`: `ByID`, `ByName`, `Groups` over the cache `auth_principals` |
| `manager.go`, `groups.go`, `serviceaccounts.go` | `Manager`: users, groups and memberships, service accounts (R-AUTH-016, R-AUTH-018, R-AUTH-020); `Caller.RoleHolders` and `Caller.NewLogins` are the `roles:write` checks the API sets, each with a refusal of its own; `AuthzHook` (optional, `authz.PrincipalHook` in the wiring) is told of every deleted or renamed principal in the same transaction (R-AUTHZ-028); a duplicate create is `409 already_exists` |
| `serviceaccounts.go`, `projectaccounts.go` | The service accounts of the instance and of a project (Q-AUTHZ-169, Q-AUTHZ-209); `checkProjectAccounts` holds a project to 1,000, its repositories' included (Q-AUTH-2030, also called by `repoaccounts.go`). A project's account is stored as `<projectKey>/<name>` in `principal.name` (the trigger `service_account_project` of 00019 keeps the prefix and `service_account.project_id` together, SQLSTATE `AI003`), so `UNIQUE (kind, name)` keeps both rules and the same name lives in every project and once instance-wide. The methods without `Project` in the name (`CreateServiceAccount`, `GetServiceAccount`, …) address instance-wide accounts: `loadAccountOf` refuses a name with a `/` and an account of another place, so the account of a project answers 404 there. The `…Project…` methods take a `qname.Object` (`ParseObject`, `ServiceAccount.Object`); `createServiceAccount` locks the project `FOR SHARE` (404 `not_found` for none), refuses `Admin` (422 `role_not_allowed`) and writes `project` into the `serviceaccount.*` events. `deleteAccount` revokes the account's tokens, notifies the change areas and only then deletes the principal row, whose token rows go with it by cascade. `ServiceAccountByRef` reads what follows `sa:` (`<name>` or `<project>/<name>`). `ListProjectServiceAccounts(project, query, after, limit)` matches `query` against the name within the project |
| `groups.go` (projects) | `refuseProjectAccount` in `changeMembers`: a project service account is no group member (422 `project_account_not_groupable`); `postgres.IsState(err, "AI002")` maps the trigger's refusal to the same answer (Q-AUTH-191) |
| `guards.go` | `guardRoleHolder` (a principal that holds a system role, or a group that carries one, is changed only with `roles:write`, Q-AUTHZ-69; the local administrator counts, Q-AUTHZ-465, and `manager.go` refuses its every change before, `ErrBreakGlass`, Q-AUTH-695), `guardNewLogin` (a user with a linked identity gets another login only with `roles:write`, Q-AUTHZ-550) and `guardDeclaredBinding` (a principal a configuration binding names is not deleted, Q-AUTHZ-170). Nothing keeps the last administrator (Q-AUTHZ-360) |
| `provisioner.go` | `PGProvisioner.SignIn`: just-in-time user, identity link, rename, group sync (R-AUTH-007, R-AUTH-008); an identity that resolves to the local administrator is `ErrBreakGlass` before any write (Q-AUTH-696); `IdentityGroupsByName` leaves out a group with `sync_detached`, and `createOIDCGroup` answers an empty ID for a detached group of the name, so the login goes on without it (Q-AUTH-206) |
| `pending.go` | `claimPendingLink`: a first login completes the pending link of its name only where `pendingClaimable` lets it, the name at a private issuer, a verified address equal to the stored one at a public issuer (`SameAddress`: the domain without the case of its ASCII letters, the rest exact; Q-AUTH-667, Q-AUTH-900); a link it may not claim fails the sign-in with `ErrPendingLinkUnverified` (Q-AUTH-671). `patchIdentity` in `manager.go` links a patched identity by its subject |
| `claimstate.go` | The state of the group claim per identity (R-AUTH-008, Q-AUTH-400, Q-AUTH-403): `recordClaimState` reads `last_claims -> 'groupClaimMissing'` under the row's lock (`IdentityLockGroupClaim`) with the transaction's `now()`; `claimChange` is the table of R-AUTH-008 (which sign-in records `user.groups.claim_missing` with the outcome `warning` or `user.groups.claim_returned`, and which `since` it stores); `parseClaimMissing` (in `manager.go`) takes a stored state only with a reason and a time. The same lock and transaction carry the results of the group rules that are no group name (Q-AUTH-422): `skippedOf` makes the stored form of `LoginClaims.SkippedGroups` (sorted, each once, NUL and bytes that are no UTF-8 as U+FFFD, cut to 128 characters, at most 20 with the count of all), `skippedChange` compares it with `last_claims -> 'groupsSkipped'` and gives `user.groups.result_skipped` with the outcome `warning` when the set changed to another that is not empty; a sign-in that skips nothing drops the member |
| `change.go` | The payload of the change area `auth` and its notify helpers |
| `token_events.go` | `RevokeAllTokensTx` (revoke every unrevoked token of a principal) and `RecordTokensRevoked`: the one place that builds `token.revoked` with its journal entry `{tokenId, reason}`, for the token service's revocations and for the disables and deletions of `Manager`; the events go through `audit.RecordAllTx`, so a principal's thousands of tokens cost a fixed number of statements (Q-AUTH-198) |
| `journal_replay.go` | The replay handlers of the identity events (R-HA-054): disable a user, a service account or a Bastion registration, delete a group, remove memberships, clear a group's auto-join flag (`autoJoinOrder`, the update rule), delete the pending links a `user.updated` removed (`replayUserUpdated`, Q-AUTH-205) and detach a group a `group.updated` renamed (`replayRenameDetach`, Q-AUTH-206: `sync_detached`, the `oidc:*` memberships deleted, the name never written). The entries are `userUpdatedEntry` and `groupUpdatedEntry`, read strictly (`readUserUpdated`, `readGroupUpdated`) |
| `journal_external.go` | The replay of the membership events and of a group's switch "Members are external": it removes what was removed and gives whom a group had made external their own flag (`markJoined`, Q-AUTH-27980) |
| `journal_younger.go` | The account of a user the restored database lacks, for a disable by an administrator or SCIM and for the external flag: the part of the entries that names it (`entryAccountOf`, read strictly by `valid`) and `createDisabledUser` (Q-AUTH-72710) |
| `gate.go` | `Gate` (freshness), `Flights` (shared lookups while the gate is closed), `Metrics` |
| `ids.go`, `errors.go`, `db.go` | UUIDv7 and name rules; the refusals; the `DB` and `Notifier` interfaces |

### internal/auth/token

| File | Responsibility |
|---|---|
| `token.go` | The contract: `Type`, `Scope`, `Info`, `Validator`, the `Err*` values |
| `format.go` | Generate, `Check` (syntax step), `Hash`, `Hint` (R-AUTH-022) |
| `scope.go` | aliases of the scope type (`Scope`, `ScopeGrant`, `Patterns`, `ScopeOptions`) and forwards (`ParseScope`, `DefaultScope`, `ParseStoredScope`, for a scope read from the database alone); a scope a request carries is read by `Service.ParseScope` (service.go), with the service's own options, also before the token exists (Q-AUTHZ-467); the type, `Parse` (validation, limits), `Marshal` and `Within` (the derivation rule) live in the leaf [internal/auth/scope](../../internal/auth/scope/scope.go), which the stage, `caller.Credential` and `authz.Subject` use as well. `scope.Options` (`ScopeOptions`) carries the cross-area checks (actions, system items, endpoints and the three pattern dimensions); `app.TokenScopeOptions` fills them from `authz.Actions()`, `authz.Capabilities()` and the authz validators (Q-AUTH-151). The `repositories` dimension is `authz.ValidateSelector`, which reads a selector in the instance context (`<projectGlob>/<keyGlob>[:<format>]` or `@any…`): a bare key is `422 invalid_scope` (R-AUTH-024, Q-AUTHZ-216) |
| `lifetime.go` | `resolveLifetime` (R-AUTH-026) |
| `service.go` | `Service`: `Create`, `Get`, `List` (`ListFilter.Line` narrows it to one token and its line: the tokens derived from it or from its rotation predecessors), the record types; `CreateRequest.Delegated` (an Owner of the project, without an administrator capability, issues the token of a project service account: no `system` item, `admin: false`, 422 `invalid_scope`; not self-rotatable, 422 `validation_failed` at `/selfRotatable`, Q-AUTH-192; both in `checkDelegated`; never non-expiring, capped at the SAT maximum, Q-AUTH-190); `token.created` and `token.revoked` carry the owner's `project`; `insert` with `lineageCheck` (locks the parent and the rotated token with their `derived_from` chains and decides on what it finds then) |
| `rotate.go`, `revoke.go` | `Rotate` (the successor keeps the lineage, Q-AUTH-89), `Revoke`, `RevokeByValue`, `RevokeAll` (with the command-line logins the owner approved, Q-AUTH-701); `revokeTree` locks the tree before the cascade; `DescendsFrom` (whether a token's `derived_from` chain leads to another or to one of its rotation predecessors, the line of a narrowed token in the token API, Q-AUTH-199) |
| `validate.go` | `Service.Check`/`Validate`: the validation path (`checkHash`: the cache `auth_tokens`, the remembered rejections, the throttle, the lookup), `token.rejected`; the type `bst` is refused here as unknown before the cache and the table (R-BAS-005); `CheckSecretHash`, the same path from the cache on for a registry token's binding (R-OCI-005) and an Ollama key (`olk`, R-AUTH-050); `CheckID`, the token of a download grant by its ID and then by its hash (Q-EP-106) |
| `rejections.go` | The cache `auth_token_rejections` (Q-AUTH-36551): hash and type of a token a lookup rejected, for `rejectionWindow`, at most `maxRejections`; `lookup`, the one query that requests with the same token share, whose result is remembered, counted and logged once (a change of the area `auth` during it leaves it counted and not remembered); `notifyValid`, which a transaction calls that stores a secret made outside Quader (an Ollama key, a declared Bastion or SCIM token) |
| `standing.go` | `Service.Standing`: a token by its ID from PostgreSQL, never the cache, for a job the token queued (Q-AUTHZ-261): `ErrRevoked`, `ErrUnknown`, or the facts with the scope and a CI token's bundle parsed strictly; an expired token answers its facts |
| `bastion.go` | The Bastion token (type `bst`, R-BAS-004): `CreateBastion`/`CreateBastionTx` (the lifetime rule of `auth.tokens.bst`, the limit per registration under the owner lock), `RevokeBastionToken`, `RevokeAllOfBastionTx` (deleting a registration), `AuthenticateBastion` (the validation of the interface, through the cache `auth_tokens` and `BastionTokenBySecret`) |
| `settings.go` | `SettingsStore`: cache `auth_settings`, `Effective`, `Update` (R-AUTH-040); the journal entry of `settings.auth.changed` carries both runtime maxima before and after, `null` for the YAML value (Q-AUTH-207) |
| `journal_replay.go` | The replay of the token events; `replaySettings` replays `settings.auth.changed` part by part: each maximum (`maxOrder`, a total order with `null` the longest, so it never suspends), lowering by `IdentityLowerPATMax` and `IdentityLowerSATMax`, which also take a default above the new maximum down to it |
| `tasks.go` | `Cleanup` (`token-cleanup`), `NoticeExpiring` (`token-expiry-notice`). The technical tokens without a secret are locked by one statement and deleted by a second, which sees a secret committed before the lock ([Q-AUTH-45840](../spec/identity-and-authentication.md#q-auth-45840--the-cleanup-locks-a-technical-token-and-looks-at-its-secrets-again)) |

## Request path

```text
request ─► chain stage 6 ─► app.authenticate ─► auth.Stage.Authenticate(r, rules)
  exchange route (POST)            ─► anonymous, Authorization not read
  X-NuGet-ApiKey with a well-formed token (whole value or after the last ':'), Options.APIKeyHeader on,
    and rules.APIKeyRoute(r) true  ─► the same token path as Bearer, method api_key   (any other value: ignored)
  Authorization present            ─► Bearer | Basic(any:token) ─► hf_qdr<type><rest> and rules.HubTokenSpellingRoute(r)?
                                      ─► token.FromHubSpelling: the token it spells (ADR-368)
                                      ─► token.Check (syntax, endpoint type rule, no DB)
                                      ─► token.Service.Check(raw, Request{Throttle, Source})
                                           cache hit (gate open)          ─► Info
                                           remembered rejection?          ─► ErrUnknown|Revoked|Expired, not counted
                                           throttle Exceeded? marker?     ─► 429 or continue
                                           PostgreSQL join with the owner ─► Info | ErrUnknown|Revoked|Expired|Owner
                                      ─► endpoint binding rules, groups from principal.Store
  session cookie, path rule, not an API-key route ─► session.Validator (+ CSRF)   (nil: ignored)
  nothing                          ─► anonymous | 401 credentials_required
```

- A credential that is present and invalid is a 401 and never falls through, but at the start of Terraform's login (below).
  Unknown Bearer values (JWTs, passwords, the local administrator's password) are refused at the syntax step without a database query.
- Errors: `invalid_token` for malformed, unknown, revoked, expired and wrongly bound tokens (the response does not say
  which), `principal_disabled` for a disabled owner, `credentials_required` without a credential, `session_expired`,
  `rate_limited` (429 with `Retry-After`) when the address is throttled, 503 when PostgreSQL does not answer.
- The challenge is `Bearer realm="quader"` (plus `error="invalid_token"` after a rejected token) under `/api/v1/`,
  `Basic realm="quader"` for a package client on `/files/` and `/api/<format>/`, and `Bearer realm="quader"` everywhere else
  and for a browser (Q-AUTH-173). The decision point's 401 to a caller without a credential takes the same challenge where it is
  written: `httpserver.PackageChallenge`, in `Problem` and in the format dispatcher (Q-AUTH-235).
- The session cookie is accepted on `/api/v1/` for every method, on `/files/` for GET, HEAD, PUT and DELETE, on
  `/api/<format>/` for GET and HEAD, and ignored elsewhere and on `/api/v1/auth/login-options`, so an ended session's cookie
  cannot keep the sign-in screen from loading (Q-AUTH-177).
- A refused session cookie is `401 session_expired` on every route that reads it. On `GET`/`HEAD /api/v1/auth/whoami?forgetEnded=true`
  only, which the UI sends once the person chose to go on without a session (`SessionStore.goOnWithoutSession`), the answer also
  clears both cookies with `session.ClearingCookies` (the lines of the sign-out) and `Cache-Control: no-store`:
  `endedSessionAnswer` adds them to the error through `errs.WithCookies`, and `errs.Write` writes one `Set-Cookie` per cookie.
  The load's `whoami` and a 503 of the validator clear nothing (Q-AUTH-410 to Q-AUTH-414,
  [login-and-sessions.md](../security/login-and-sessions.md)).
- Every path rule above reads the path of `rulePath`: the request path where the process serves the request's family
  (`EndpointRules.Served`), and `""` where it does not, so a request of an unserved family gets the challenge, the cookie
  rule and the anonymous verdict of `/does-not-exist` (Q-ARCH-302, Q-ARCH-306). On `api`, an ended session's cookie on
  `/files/x` is ignored as on an unknown path instead of answering `session_expired`.
- npm's start, poll, legacy login and logout (`ownCredential`) carry their credential in the body or the path: `loginStep` reads no
  other and yields the anonymous result (Q-AUTH-8170).
- Terraform's discovery document at a host's root (`replacingLogin`): `Authenticate` turns a 401 of the header into `noCredential` where
  `EndpointRules.CodeLogin` holds, after the throttle, the metric and the audit event took the refusal; a 429 and a 503 stand
  (Q-AUTH-13850). `credentialStage` ([wire_identity.go](../../internal/app/wire_identity.go)) sets `CodeLogin` to false for a Bastion's
  forward. A later client that sends the token its login replaces is one more line there.
- An operation that declares `x-quader-credentials: ignored` in the API document reads none (`EndpointRules.CredentialsIgnored`):
  `getStatusBadge` and `authorizeCode`.
- Anonymous: the endpoint allows it (`EndpointRules.Anonymous`, the operator's ceiling of public content, R-AUTH-037), and
  the method is safe if the path is under `/api/v1/`. There is no runtime switch: what the anonymous subject reads is decided by
  the visibility levels in the decision point. What passes besides (`noCredential`):

  | Endpoint | The sign-in (`alwaysOpen`) | The start of a browser login (`loginStart`) | Operations declared public (`EndpointRules.PublicRoute`, Q-AUTH-19) | Everything else |
  |---|---|---|---|---|
  | `Anonymous` | anonymous | anonymous; the handler refuses a login the endpoint does not offer | anonymous | anonymous, but an unsafe method under `/api/v1/` |
  | not `Anonymous`, `SignIn` (its configured surface holds `ui`) | anonymous (Q-AUTH-1290) | as offered, below | 401 | 401 |
  | not `Anonymous`, no `ui` (a further endpoint by default) | the same 401 (R-EP-010) | as offered, below | 401 | 401 |

  The sign-in is `GET`/`HEAD` of `/`, `/ui/…`, the legal pages, the banner, the theme and the time format; `/auth/…`, the login options,
  `POST /api/v1/tokens/revoke`, the CI exchange, npm's legacy login and its logout. A login's start is open on a closed endpoint that offers the login
  (Q-AUTH-3980): npm's start and the device endpoints with `EndpointRules.BrowserLogin`; Terraform's discovery and the two code endpoints
  with `CodeLogin`, which also needs `api` in the surface. A route joins with the sign-in that needs it and a test of that sign-in, never
  because it is declared public.
- An opened route of a format reads nothing for the anonymous subject on such an endpoint: `Host.Authorize`
  ([host.go](../../internal/formathost/host.go)) asks `edge.ClosedToAnonymous` before the decision point and answers
  `authz.Unauthenticated`.
- The NuGet API key (R-AUTH-033, Q-AUTH-186, Q-AUTH-187): `X-NuGet-ApiKey` is read only while `auth.clients.nuget_api_key_header` is on
  (`Options.APIKeyHeader`) and only on a request for which `EndpointRules.APIKeyRoute` answers true. The composition root wires it to
  `Dispatcher.APIKeyRoute` ([dispatcher.go](../../internal/api/dispatch/dispatcher.go)), which runs the dispatcher's own steps up to
  `Format.Match` and reports `Route.APIKey`; the shell profile has no dispatcher and so no API-key route. The stage asks at most once per request
  (`routeAnswer`), and only for a token-shaped header value or a session cookie the path rule would accept. The value is a token as a whole or after
  its last `:`; anything else (`az`) is ignored and `Authorization` applies; a token there is validated like a Bearer token, and a rejected one is a
  401 that never falls back. On an API-key route the session cookie is never a credential. The metric label is `nuget_apikey`, the principal's method
  `api_key`. The integration test is [test/integration/apikey](../../test/integration/apikey/apikey_test.go), on a test format with NuGet-shaped routes.
- The Hub spelling (R-AUTH-022, ADR-368): a `Bearer` token or Basic password `hf_qdr<type><rest>` is mapped back to `qdr_<type>_<rest>` by
  `fromHubSpelling` ([stage.go](../../internal/auth/stage.go)) only when `token.FromHubSpelling` accepts it and `EndpointRules.HubTokenSpellingRoute`,
  wired to `Dispatcher.HubTokenSpellingRoute`, says the route declares `Route.HubTokenSpelling` (every route of the Hugging Face format). The
  route is asked only for a value with the prefix `hf_qdr`; everywhere else the value fails `token.Check`. The method stays `bearer` or `basic`.
- A route's authorization scheme (R-AUTH-001, ADR-693): `EndpointRules.SchemeRoute`, wired by `schemeRoute` of
  [wire_identity.go](../../internal/app/wire_identity.go) to `Dispatcher.AuthSchemeRoute`, names the form the matched route declares in
  `Route.AuthScheme`. `credentialHeader` asks it at most once (`schemeAnswer`), only for the scheme `Token` (Galaxy, method `galaxy_token`) or a
  value without a space (the bare token of Cargo and RubyGems, method `bare_token`, ADR-740); the bare value goes through `token.Check` in `byToken` before any lookup.
  Everywhere else both forms are `unsupported_scheme` without a lookup (Q-AUTH-693).
- Not built: the GitLab job-token extension point (M4).
- Last use (R-AUTH-031, Q-AUTH-178): the stage calls `Service.NoteUse` through its explicit `auth.Options.Uses` (Q-AUTH-183) once the whole
  authentication succeeded, after the endpoint binding and the owner's groups, cache hit or not; `Check` notes nothing
  ([lastused.go](../../internal/auth/token/lastused.go)). The buffer is a map from token ID to the latest time and address, under
  a mutex; `FlushLastUsed` waits for a flush that is writing (`flushslot.Slot`), takes the map and writes one statement (`IdentityTouchTokensLastUsed`, a row another transaction holds is skipped,
  Q-ARCH-1329; a row changes only when it is `auth.tokens.last_used_granularity` behind). A failed batch is dropped and counted
  (`quader_auth_lastused_flush_failures_total`). `lastUsedComponent` in [wire_identity.go](../../internal/app/wire_identity.go) runs
  the 60 s loop (`RunLastUsed`, whose flush runs under `context.WithoutCancel`) and is a `Flusher`: its `Flush` ends the loop, waits for the batch in
  flight and then writes what is left, before the pools close. The statement caps the time at `now()` (Q-AUTH-180). The integration tests
  are `TestR_AUTH_031_LastUsedIsRecordedInBatches` and `TestR_AUTH_031_AFlushNeverWaitsForARowAnotherTransactionHolds` in [test/integration/identity/lastused_test.go](../../test/integration/identity/lastused_test.go).

## Caches and revocation propagation

| Cache | Key | Holds | Registered by |
|---|---|---|---|
| `auth_tokens` | SHA-256 of the token | `token.Info` with the owner's status; live tokens only | `token.NewService` |
| `auth_principals` | `i:<id>` and `n:<kind>:<name>` | principal and its groups | `principal.NewStore` |
| `auth_settings` | one key | the row of `auth_settings` | `token.NewSettingsStore` |
| `auth_sessions` | – | the login area's | login |
| `auth_token_rejections` | SHA-256 of the token and its type | that a lookup rejected it (unknown, revoked, expired); one minute, at most 4,096 | `token.NewService` |

The first four use `SafetyTTL = auth.tokens.cache_ttl` and the area `auth`. A write that ends, narrows or alters a credential,
a principal or a setting calls `Notify` on its transaction (`principal.NotifyTokens`, `NotifyPrincipals`,
`NotifySettings`), and so does one that makes a secret from outside Quader valid (`notifyValid`); the poll of
the change log applies it on every replica, Valkey only evicts earlier.

| Payload `t` | Written by | `auth_tokens` | `auth_principals` | `auth_settings` |
|---|---|---|---|---|
| `token` (`k`: ID and hash pairs) | revoke, rotate | evicts the hashes | – | – |
| `principal` (`ids`) | disable, enable, delete, rename, revoke all | flush | evicts the IDs and all name keys | – |
| `membership` (`ids`) | membership change, group sync | – | evicts the IDs | – |
| `group` (`ids`) | group rename or delete | – | flush | – |
| `settings` | settings update | – | – | flush |
| `session` | login area | – | – | – |
| `all`, or any other kind | – | flush | flush | flush |

`auth_token_rejections` evicts the hashes a `token` payload names, for every type, and flushes on `all` and on an unknown kind; the other
kinds do not touch it.

The payload is under 1 KiB: more than 12 IDs or 6 tokens become `all`. Never a token value: the hash is the database's
lookup key and does not allow authentication.

**The freshness gate** (`principal.Gate`, wired to `cluster.Changes.FreshWithin(auth.revocation_bound)`): while the last
completed poll started more than the bound ago, `Open()` is false, every lookup reads PostgreSQL and no acceptance is cached (a remembered
rejection still answers);
concurrent lookups of one key share a query only if it started less than the bound before (`Flights`; the query runs on its own and each
caller waits under its own context, Q-AUTH-208). A lookup that PostgreSQL does not answer is 503. `quader_auth_cache_bypassed_total{reason="changes_stale"}` counts them.

**The fill rule** is the cache package's (`Load` reads the applied epoch before the query and caches only if it is
unchanged), so a fill that raced a revocation serves one request and is not cached.

## Brute-force protection (R-AUTH-038)

- `auth.FailureLimiter` is the interface the stage codes against (`Exceeded(ctx, bucket)`, `Count(ctx, bucket)`); it is the
  count-only form of R-ARCH-034, so `*kv.Limiter` of the API area fits without an adapter. The bucket is the client
  address from `httpserver.RequestInfo.Client`; addresses in `auth.rate_limit.exempt_cidrs` are never throttled.
- The throttle is consulted only for a credential that is neither in the replica's cache nor among its remembered rejections.
  In throttled mode a credential with
  a `tokseen` marker (`kv.TokenSeen`, validated from PostgreSQL on any replica within
  `auth.rate_limit.recent_token_window`) is still validated; any other gets 429. The marker only lets the lookup run.
- A rejection counts when a lookup made it: a token found unknown, revoked or expired, once per replica and minute but for the two cases of R-AUTH-038 (`countRejection` of
  [rejections.go](../../internal/auth/token/rejections.go)), a grant's ID or a link no row holds, a session cookie that names no session.
  The stage itself counts nothing: a credential refused by its form, MAC, signature, own expiry or endpoint is only an attempt in the
  metric (Q-AUTH-36550). A new kind of credential follows the same rule. A disabled owner and a storage failure are not counted.
  `NewAddressThrottle` builds every throttle's bucket (an IPv6 address as its `/64`, Q-AUTH-704); `Stage.throttle`
  is the stage's one call of it. The throttle trips at the budget, not above it (Q-AUTH-20): 300 failures per minute mean 300
  validations.
- `auth.LocalLimiter` is a per-replica implementation with the sliding-window arithmetic and the share
  `burst ÷ live replicas`; the unit and integration tests build their stages on it, and the app does not wire it. A replica with
  a client listener gets the cluster limiter `auth.credential_failures` as `limitsArea.failures` (`wireLimits` in
  [wire_api.go](../../internal/app/wire_api.go)), which counts in its own memory with that share while Valkey is unavailable, and
  `wireAuth` hands it to the stage. A process without a client listener has no authentication stage.
- Not here: the local administrator lockout (login), and the device-code limiter. The flow-start limit of the unauthenticated
  login routes is `limitsArea.flowStarts`, registered next to the failure limiter and used by the login
  ([login.md](login.md#seams-to-the-other-areas)) and the revocation by value; both callers pass the bucket through
  `auth.AddressBucket`, which maps an IPv6 address to its `/64` (Q-AUTH-90).

## The Bastion's token in the stage (R-BAS-008)

The stage never sees a Bastion token: `token.Service.Check` answers a `qdr_bst_` value as an unknown token, and a Bastion request is recognized
before the stage runs ([bastion.md](bastion.md#package-2-the-main-installations-interface)). Three things there touch the stage: `auth.Credential.ExpiresAt`
(and `caller.Credential.ExpiresAt`) carry the validated token's expiry for the marking and the check; `auth.NewAddressThrottle(limiter, addr, exempt, scope)`
builds the throttle of one address, with a bucket prefix for a kind of credential that counts apart (the Bastion token, `bastionmain.ThrottleScope`; the
same token tried on an ordinary route, `bastionmain.ElsewhereScope`);
and the check of the Bastion interface calls the same stage function as a direct request does, from a request of its own with the caller's address
(`httpserver.WithClient`), so the rules of this page apply to the caller of a Bastion unchanged.

## Tests

| Tier | Where | What |
|---|---|---|
| Unit | `internal/auth/stage_test.go` | precedence, no fall-through, challenges, session path rules, anonymous rules, exchange routes, endpoint rules, the Basic switch, failure codes; E1.8 for Bearer and Basic against a shared fake limiter and against per-replica shares |
| Unit | `internal/auth/token/*_test.go` | the format test vector, scope validation, the derivation rule, lifetime table, the closed gate with an unreachable database (503), throttle consultation, cache eviction by payload kind; `rejections_test.go`: a rejected token read and counted once a window, also in parallel, and what ends or never enters the memory |
| Unit | `internal/auth/principal/principal_test.go` | name rules, UUIDv7, payload helpers, shared lookups; a Bastion is no group member (`TestR_BAS_004_ABastionIsNoGroupMember`) |
| Unit | `internal/auth/bastion_token_test.go`, `internal/bastionmain/authenticator_test.go` | `TestR_BAS_005_ABastionTokenIsNoCredentialOnAnyOtherRoute` (Bearer, Basic and API key on the npm, raw-file and management routes with the real token service: 401 `invalid_token`, no read of the token table), the mapping of the authenticator's verdicts |
| Integration, HTTP | `test/integration/bastionreg/` | `TestR_BAS_004_*` and `TestR_BAS_005_*`: registrations, tokens, limits, capabilities, the refusals (`principal_not_allowed`), the events and their journal entries, the authenticator across two replicas, the admin commands (builds the binary) |
| Integration | `test/integration/identity/` | two or three in-process replicas against the shared stack, each with Valkey running or stopped: E1.2 (database text scan finds no token value; revocation within 2 s), the provisioner and group sync, concurrent first logins, memberships, disable/enable/delete, service accounts, creation limits under concurrency, derivation, rotation, revocation by value, settings and the anonymous switch across replicas, throttle markers, the scheduled tasks |
| Unit | `internal/auth/clilogin/clilogin_test.go`, `internal/auth/clilogin/code_test.go`, `internal/config/cli_login_test.go`, `internal/formats/npm/login_test.go` | Terraform's redirect, challenge and verifier checks; the address binding table (IPv4 `/24`, IPv6 `/56`, exact, ranges, off, mapped addresses), the start-up checks of the ranges, the user code, the pace of the device polls and its OAuth errors, the approver's lifetime, an address without a registry that is not approved, the npm identity routes over a fake `CommandLineLogins` |
| Integration, HTTP | `test/integration/login/cli_login_test.go` | two replicas of the full stack with Valkey: npm's web login (pending, approval, refused polls from another network with one event, two simultaneous polls minting one token, deny, a narrowed approval), the legacy login and the logout (401 within 2 s), the device grant through `golang.org/x/oauth2` (`authorization_pending` then `slow_down` across replicas, six wrong user codes, one token); Terraform's authorization code grant through `golang.org/x/oauth2` (S256, the approval's redirect, one token, a spent code, the refused requests); an approved login ended by each withdrawal of the approver's credentials (Q-AUTH-701), about 1 s; about 25 s |
| Integration, HTTP | `test/integration/identity/api_*_test.go` | the same replicas serving the real handlers ([test/integration/idapi](../../test/integration/idapi): the production chain, the real stage and decision point), every answer validated against the document: `TestAPIOperations` reaches every identity operation and asserts `Uncovered` is empty; E1.2 over HTTP with Valkey running and stopped; concurrent idempotent creates on three replicas; E1.8 for Bearer and Basic across three replicas (cluster limiter, and the per-replica share without Valkey); the flow-start budget of the revocation by value; `audit_event` rows for token creation and revocation (E1.5) |

Run the integration area from the checkout root with the stack up (see [build-and-test.md](build-and-test.md)):
`set -a; . /Users/hfi/repos/quader/.dev/integration/env; set +a; go test -count=1 -tags integration ./test/integration/identity/...`

## Journaled narrowings (F-72)

Three identity changes that a restore would undo are journaled and replayed (R-AUTH-041, R-HA-054). The replay of each only removes or
narrows, and every entry is read strictly: a missing key, a wrong type or a list over 1000 entries is `skipped`.

| Change | Entry | Replay |
|---|---|---|
| A pending identity link removed (`PATCH /api/v1/users/{username}` with `identities`) | `user.updated`: `{principalId, name, pendingLinksRemoved}` on every update, the list empty when none was removed; `IdentityReplaceIdentities` returns the removed providers (`RETURNING provider_id`) | `IdentityDeletePendingLinks` deletes the pending links (`subject IS NULL`) of those providers; a linked identity is never removed; the local administrator is malformed. No cache holds pending links (the login reads `user_identity` in its transaction), so no change area is told |
| A group renamed | `group.updated` gains `renamedFrom` when the update renamed | `sync_detached = true`, the `oidc:*` memberships deleted, `ChangeGroup` notified (flushes the principal cache); the name is never written. Already in effect when the restored name equals the entry's `name` or the group is detached |
| A token lifetime maximum | `settings.auth.changed` gains `tokens.pat.maxTTLSeconds` and `tokens.sat.maxTTLSeconds`, `{before, after}` each, all keys required, a value 60 s to 100 years (`config.MaxTokenLifetime`, the `max=876000h` of the two `max_ttl` keys and the settings API) or `null`; the parts are read independently | each maximum is lowered to the smaller value; `null` and a longer value change nothing; the change raises `auth_settings.revision` and tells the settings area |

The column `user_group.sync_detached` (migration 00052) is exported with its table: the backup classifies by table (`tables_m1.go`, class
`data`), so no registration changes. Only the replay sets it; `UpdateGroup` takes `false` only and refuses `true` with 422 `invalid_value`
at `/syncDetached`. A rename never changes it.

Tests: `TestR_AUTH_041_UserUpdatedEntriesAreReadStrictly`, `TestR_AUTH_041_GroupUpdatedEntriesAreReadStrictly`,
`TestR_AUTH_041_SettingsEntriesAreReadStrictly`, `TestR_AUTH_026_TheMaximumOrderTreatsNullAsTheLongest` (unit);
`TestR_AUTH_016_ARemovedPendingLinkIsJournaledInItsTransaction`, `TestR_AUTH_018_ARenameCarriesTheFormerNameInItsEntry`,
`TestR_AUTH_040_ASettingsChangeCarriesTheMaximaInItsEntry`, `TestR_AUTH_008_ADetachedGroupIsNeitherFilledNorCreated`,
`TestR_AUTH_018_SyncDetachedIsClearedOnlyToFalse` in [test/integration/identity/journal_identity_test.go](../../test/integration/identity/journal_identity_test.go)
(the writers); `TestR_AUTH_016_ARemovedPendingLinkStaysRemovedAfterARestore`, `TestR_AUTH_018_AGroupRenamedAfterTheRestorePointIsDetached`,
`TestR_AUTH_026_ALoweredMaximumStaysLoweredAfterARestore` in [test/integration/backup/journal_identity_narrowing_test.go](../../test/integration/backup/journal_identity_narrowing_test.go)
(the replay against a restored copy, with hand-written entries and a second pass).

## Wiring and what other areas connect

`wireIdentity` is the step of the area `identity` ([steps.go](../../internal/app/steps.go)) and returns the `identityArea`
([areas.go](../../internal/app/areas.go)): `metrics`, `principals`, `manager`, `provisioner`, `tokens` and `settings`. The
authentication stage is the auth area's (`wireAuth`, `authArea.stage`). What it takes from, and gives to, the other areas:

| Point | File | Connected to |
|---|---|---|
| Audit recorder | `wire_api.go` `auditRecorder` | `infra.rec`, the audit area's recorder of step 4 ([audit.md](audit.md#the-source-of-an-event)), `audit.Nop{}` on a process without PostgreSQL |
| `sessionsArea.store` (`session.Validator`) | `wire_login.go` `wireSessions` | login: `wireSessions` runs after `wireIdentity` and before `wireAuth`; a role without the sessions area (`packages`, `worker`) has no store, and `wireAuth` keeps the nil store a nil interface |
| `limitsArea.failures`, `limitsArea.flowStarts`, `limitsArea.flowCallbacks`, `limitsArea.tokenRevocations` | `wire_api.go` `wireLimits` | `kv.LimiterSet.NewLimiter("auth.credential_failures", …)`, `"auth.flow_starts"`, `"auth.flow_callbacks"` and `"auth.token_revocations"` |
| `BreakGlassName` | `wire_identity.go` | `auth.break_glass.username`, the reserved username of the provisioner and the manager |
| `Provisioner` | `identityArea.provisioner` | login: `wireLogin` hands it to the OIDC service, whose callback calls `SignIn` |
| `principal.Metrics` | `wire_identity.go` `identityArea.metrics` | one instance per replica; the session store and the login count into the same families |
| `principal.AdminBinder` | `authz.Service.BindAdmin` | only `quader admin service-account create --admin` ([admin_identity.go](../../cmd/quader/admin_identity.go)); the running manager has none, no API operation binds a role on creation (Q-AUTH-47) |
| `v1.AuthServices` | `App.authServices` ([wire_identity.go](../../internal/app/wire_identity.go)) | the manager, the token service, the settings store, the session store, the login and the limiter `auth.flow_starts` that `startClient` passes to every endpoint's `v1.Options.Auth`; a component the replica lacks stays nil and its operations answer 503 |

## Management API

The handlers are in [internal/api/v1](../../internal/api/v1): `users_api.go`, `groups_api.go` (groups and service accounts),
`tokens_api.go`, `sessions_api.go` (login options, `whoami`, sessions), `authsettings_api.go`, `preferences_api.go`; the services they
need are `v1.AuthServices` ([auth_services.go](../../internal/api/v1/auth_services.go)) and the helpers of merge patches
([auth_patch.go](../../internal/api/v1/auth_patch.go)). The document is `api/openapi.yaml` between the `identity` and `login` markers.

| operationId | Method and path | `x-quader-permission` |
|---|---|---|
| `listUsers` | `GET /api/v1/users` | `identities:read` |
| `createUser` | `POST /api/v1/users` | `identities:write`, idempotent |
| `getCurrentUser` | `GET /api/v1/users/me` | authenticated (a user or the local administrator) |
| `getUser` | `GET /api/v1/users/{username}` | `identities:read` |
| `updateUser` | `PATCH /api/v1/users/{username}` | `identities:write` |
| `deleteUser` | `DELETE /api/v1/users/{username}` | `identities:write` |
| `disableUser`, `enableUser` | `POST /api/v1/users/{username}/disable`, `/enable` | `identities:write` |
| `patchUserGroups` | `PATCH /api/v1/users/{username}/groups` | `identities:write` |
| `unlockBreakGlass` | `POST /api/v1/users/{username}/unlock` | role `admin` |
| `listGroups`, `getGroup` | `GET /api/v1/groups`, `/groups/{name}` | `identities:read` |
| `createGroup` | `POST /api/v1/groups` | `identities:write`, idempotent |
| `updateGroup`, `deleteGroup` | `PATCH`, `DELETE /api/v1/groups/{name}` | `identities:write` |
| `listGroupMembers` | `GET /api/v1/groups/{name}/members` | `identities:read` |
| `patchGroupMembers` | `PATCH /api/v1/groups/{name}/members` | `identities:write` |
| `listServiceAccounts`, `getServiceAccount` | `GET /api/v1/service-accounts`, `/service-accounts/{name}` | `identities:read` |
| `createServiceAccount` | `POST /api/v1/service-accounts` | `identities:write`, idempotent |
| `updateServiceAccount`, `deleteServiceAccount` | `PATCH`, `DELETE /api/v1/service-accounts/{name}` | `identities:write` |
| `disableServiceAccount`, `enableServiceAccount` | `POST /api/v1/service-accounts/{name}/disable`, `/enable` | `identities:write` |

### The routes of a project's service accounts (R-AUTHZ-026, Q-AUTHZ-209)

The accounts of a project live under `/api/v1/projects/{projectKey}/service-accounts[/{name}[/disable|/enable|/tokens|/technical-tokens]]`, which admit an Owner of
the project ([projects.md](projects.md)) besides the holders of `identities:read` and `identities:write`; the routes under `/api/v1/service-accounts/{name}`
address instance-wide accounts only. A project the caller is no member of answers 404 as a missing one does; a member that is not an Owner gets 403.
The handlers pass `qname.Object{Project, Name}` to the `…Project…` methods of the manager and the token service:

| Operation | Manager or token call |
|---|---|
| `createProjectServiceAccount` | `Manager.CreateProjectServiceAccountTx(ctx, tx, caller, project, NewServiceAccount{Name, Description})` |
| `listProjectServiceAccounts`, `getProjectServiceAccount` | `ListProjectServiceAccounts(ctx, project, q, after, limit)`, `GetProjectServiceAccount(ctx, obj)` |
| `updateProjectServiceAccount`, `disableProjectServiceAccount`, `enableProjectServiceAccount`, `deleteProjectServiceAccount` | `UpdateProjectServiceAccount`, `DisableProjectServiceAccount`, `EnableProjectServiceAccount`, `DeleteProjectServiceAccount`, each with the `qname.Object` |
| `revokeProjectServiceAccountTokens` | `token.Service.RevokeAll(ctx, caller, account.ID, reason)` |
| `listTokens` with `owner=sa:<project>/<name>` or `sa:<project>/<repository>/<name>` | `Manager.ServiceAccountByRef` for the owner filter |

### A repository's service accounts and the technical tokens (R-AUTH-045, R-AUTH-046, R-AUTHZ-039)

A repository's accounts live under `/api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts[/{name}[/disable|/enable]]`
([repository_accounts_api.go](../../internal/api/v1/repository_accounts_api.go)); the principal name is
`<projectKey>/<repoKey>/<name>` (`principal.RepositoryAccount`, `ParseRepositoryAccount`), the actions on the repository are stored in
`service_account_repository_grant` and read by the grant index ([permissions.md](../security/permissions.md#account-grants)). The
manager's calls are `CreateRepositoryServiceAccountTx`, `ListRepositoryServiceAccounts`, `GetRepositoryServiceAccount`,
`UpdateRepositoryServiceAccount` (a `RepositoryAccountChange` of description and actions, journaled as `serviceaccount.updated` with
`actions`), `Disable…`, `Enable…` and `DeleteRepositoryServiceAccount`; each answers 404 for a repository that is not active. Two hooks
keep the accounts with their repository: the repository hook `repositoryAccountsHook` ([wire_identity.go](../../internal/app/wire_identity.go))
calls `EndRepositoryAccountsTx` in the transaction that removes the repository row, and the project move calls
`principal.MoveRepositoryAccountsTx` in its transaction ([move.go](../../internal/project/move.go)).

Every SAT is a secret of a technical token ([technical.go](../../internal/auth/token/technical.go)). The routes
`…/service-accounts/{name}/technical-tokens[/{tokenName}[/secrets]]` exist at the instance, a project and a repository; one set of
handlers serves the three ([technical_tokens_api.go](../../internal/api/v1/technical_tokens_api.go), `accountRoute` names the level):

| Operation (`…ServiceAccountTechnicalToken…` at the instance, `…Project…`, `…Repository…`) | Token service call |
|---|---|
| `list…TechnicalTokens`, `get…TechnicalToken` (ETag, `If-None-Match`) | `ListTechnical(ctx, accountID)`, `GetTechnical(ctx, accountID, name)` |
| `create…TechnicalToken` | `CreateTechnicalTx(ctx, tx, account, TechnicalCreate{Request, Name, Description})`: the row and its first secret in the idempotency transaction; `409 already_exists`, `409 technical_token_limit_reached` |
| `create…TechnicalTokenSecret` | `NewSecretTx(ctx, tx, account, name, request)`: `409 technical_token_active` while a secret is live |
| `update…TechnicalToken` (`If-Match` required) | `UpdateTechnical(ctx, caller, account, name, description, expected)`: 412 on a stale revision |
| `delete…TechnicalToken` (`tokens:revoke`, or an Owner) | `DeleteTechnical(ctx, caller, account, name)`: revokes every live secret, deletes the row |

The command `quader admin token create --name` calls `IssueTechnical`: a new technical token of that name, or a new secret of it. With `--replace` it first revokes the live secrets of that technical token (`revokeLiveSecrets`, Q-AUTH-421); without it a live secret makes the command refuse with a message that names the flag.

`technicalIssuer` decides who may issue: an administrator, an Owner of the account's project (the request is then `Delegated`, never
non-expiring, `admin: false`), or a token of the account itself under the derivation rule; anyone else 403. An external user is none of
them: `refuseExternalIssuer` ([external_issue.go](../../internal/api/v1/external_issue.go)) answers it `403 external_cannot_issue` first,
and the rotation of a service account's token and every CI mapping write ask it too (Q-AUTHZ-428). `token.Service.Create`
and `CreateTx` refuse a SAT without a technical token (`notTechnical`), so a secret is never issued outside these calls. The
stage hands the technical token's ID on as `Credential.TechnicalTokenID` ([principal.go](../../internal/httpserver/caller/principal.go)),
the subject of the download budgets of package 2 ([usage-and-limits.md](usage-and-limits.md)).

`CreateTechnicalTx` and `NewSecretTx` pass the request through `scopeForAccount` ([scim.go](../../internal/auth/token/scim.go)): a secret
of the SCIM connector's account gets the empty scope, and a request that names one is `422 invalid_scope` (Q-AUTH-1360). A new path that
makes a secret of a service account calls it too.

Every secret records its issuer (`api_token.issuer_id`, `issuer_was_external`, migration
[00224](../../internal/meta/postgres/migrations/00224_credential_issuer.sql), Q-AUTHZ-430, Q-AUTHZ-431): `insertTx` of
[service.go](../../internal/auth/token/service.go) and the SCIM tokens of [scim.go](../../internal/auth/token/scim.go) take it from
`IssuerOf` of [token/issuer.go](../../internal/auth/token/issuer.go), the caller when it is a user, else the issuer of the token it
presents, so a rotation and a derivation keep the user at the root. `Info.Issuer` carries it from the row. The stage, `Standing`,
`Reauthenticate` and the explanation of a token ask `tokenExternal` of [auth/issuer.go](../../internal/auth/issuer.go): the subject is
external when its owner is, when its issuer is now (the principal cache, as for the owner), when the cache no longer knows the issuer,
or when the issuer was deleted while external. The trigger `principal_issuer_gone` sets `issuer_was_external` (and a mapping's
`writer_was_external`) before the deletion clears the reference. `TestR_AUTHZ_030_ATechnicalTokenReadsAsExternalWhileItsIssuerIs` of
[issuer_test.go](../../internal/auth/issuer_test.go) holds it at the unit tier, the last step of
`TestR_AUTHZ_026_OwnerServiceAccountsAndTokens` of [projects_test.go](../../test/integration/identity/projects_test.go) against the
database.

| `createToken` | `POST /api/v1/tokens` | authenticated (handler: a user with a recent session, or a PAT under the derivation rule), idempotent |
| `listTokens` | `GET /api/v1/tokens` | authenticated (own tokens, through a narrowed token only its line, `ListFilter.Line`; all with `tokens:read`) |
| `getToken` | `GET /api/v1/tokens/{id}` | authenticated (404 for a token the caller may not see; a narrowed token sees only its line, `inLine` in `visible`) |
| `getCurrentToken`, `revokeCurrentToken`, `rotateCurrentToken` | `GET`, `DELETE /api/v1/tokens/current`, `POST /api/v1/tokens/current/rotate` | authenticated (404 `not_a_token` for a session) |
| `revokeToken` | `DELETE /api/v1/tokens/{id}` | authenticated (owner, through a narrowed token only its line, 404 otherwise; `tokens:revoke`; an Owner of the account's project) |
| `rotateToken` | `POST /api/v1/tokens/{id}/rotate` | authenticated (owner of a PAT; administrator or the account itself for a SAT; a narrowed token only its line, 404 for a token it does not see and 403 for one it sees through `tokens:read`), idempotent |
| `revokeTokenByValue` | `POST /api/v1/tokens/revoke` | public, counted in `auth.token_revocations` |
| `createOllamaKey`, `listOllamaKeys`, `revokeOllamaKey` | `POST`, `GET /api/v1/ollama-keys`, `DELETE /api/v1/ollama-keys/{id}` | authenticated (a user's own keys, type `olk`: a recent session or a PAT under the derivation rule creates, the line of a narrowed token lists and revokes; `tokens:revoke` revokes any), idempotent create |
| `revokeOwnTokens` | `DELETE /api/v1/users/me/tokens` | authenticated (a user), `x-quader-owner-rights` (a session or an inheriting token) |
| `revokeUserTokens`, `revokeServiceAccountTokens` | `DELETE /api/v1/users/{username}/tokens`, `/service-accounts/{name}/tokens` | `tokens:revoke` |
| `createServiceAccountTechnicalToken`, `createServiceAccountTechnicalTokenSecret` | `POST /api/v1/service-accounts/{name}/technical-tokens`, `…/technical-tokens/{tokenName}/secrets` | authenticated (an administrator, or a token of the account), recent authentication for a session, idempotent |
| `getAuthSettings`, `updateAuthSettings` | `GET`, `PATCH /api/v1/settings/auth` | `settings:read`, `settings:write` |

How the pieces fit:

- **Idempotent creates are one transaction with the idempotency row.** `Idempotency.Do` hands the operation a transaction; the handler passes
  calls the `Tx` form of the manager or the token service inside it: `Manager.CreateUserTx`, `CreateGroupTx`,
  `CreateServiceAccountTx`, `Service.CreateTx` and `RotateTx` (`…Tx(ctx, tx, …)`, Q-AUTH-46, Q-AUTH-174). The methods without `Tx` open
  their own transaction and call the same body; a `Tx` form writes, records its change and its audit event, and reads the record it
  returns on `tx`, so a later write of the same transaction sees the principal rows of the earlier one and a rollback takes all of
  them away. Only the creates and rotations the API makes idempotent have a `Tx` form. A token create sets `Outcome.SecretID`: the stored outcome has no body, and a replay is
  `409 token_already_issued` with the token ID.
- **The caller's rights that depend on the data are decided in the handler.** The authorization step has checked the declaration; the
  handlers add the rules of the specification that need the record: the owner of a token, the derivation rule (`presenting` builds the
  parent `token.Info` from the token row), no impersonation, and `404` for what the caller may not see. A capability check is never
  repeated here, and neither is the recent sign-in of a session: the operations that mint a credential declare
  `x-quader-recent-auth: true` and the shared step enforces it (R-AUTH-011, [http-api.md](http-api.md), Q-API-40). Nor is the scope of the
  presenting token on the operations of the caller's own account: they declare `x-quader-owner-rights: required` and the shared step refuses
  a token whose scope does not inherit (Q-API-214). The token operations keep one rule of that kind in the handler, because it needs the
  record: a narrowed token sees, revokes and rotates by ownership only itself and the tokens derived from it (`inLine` in `visible`, so
  any other token of the owner is a 404; `ListFilter.Line` for the list; `token.Service.DescendsFrom`; a rotation outside the line of a
  token seen through `tokens:read` is 403 in `rotationParent`, Q-AUTH-199).
- **Every management `GET` reads PostgreSQL.** The handlers call `Manager.Get*`, `Tokens.Get`, `Settings.Read` and the preference query,
  which read the database, never the replica's cache of the authentication stage (R-API-052).
- **Merge patches** of users, groups and service accounts are decoded into structs of `json.RawMessage` members (`userPatchBody` and the
  like), so an absent member, a `null` and a value are told apart; the read-only members of the record are listed in the struct and
  ignored, so a body obtained by `GET` can be sent back (R-API-013). Every one of those patches, and the settings and
  preferences patches, require `If-Match` (Q-AUTH-50, Q-API-26, [http-api.md](http-api.md)).
- **Revisions of the identity resources** (Q-AUTH-50, migration `00013_identity_revisions`). `principal.revision` is the ETag of a
  user, a group and a service account, `auth_settings.revision` the one of the settings; both are registered revision columns.
  Triggers bump a principal's revision when a member of its representation changes (name, status, e-mail, display name,
  disabled reason, description, auto-join, an identity link), only when the value differs, so a sign-in that changes nothing and
  the login counters leave it alone; membership deltas do not move it. `Manager.UpdateUser`, `UpdateGroup` and
  `UpdateServiceAccount` take the revision the caller loaded (`UserPatch.Expected`, `GroupPatch.Expected`, a parameter) or
  `errs.AnyRevision`, and compare it under the lock of the principal row (`checkRevision`); the zero value matches nothing, so
  a caller that forgets it gets a 412. `SettingsStore.Update` writes with `SettingsPatch.Expected` in the `UPDATE` itself
  (`revision = $expected OR $expected < 0`) and reads the current revision for the 412 when no row came back. All of them answer
  `errs.Stale`. The `GET`s answer the `ETag` and honour `If-None-Match`; the bodies carry no revision member (Q-API-43).
- **The convention suite runs on all three** (`apitest.RunContract` at the end of `TestAPIOperations`, E1.6): cursor paging, `ETag`
  and 304, `If-Match` 428/412/200/`*`, merge patch and idempotent creates on users, groups and service accounts, every request
  answered by another of three replicas.
- **Token representations list `unknownEndpoints`** (R-EP-011, Q-EP-24): `toToken` asks `AuthServices.EndpointConfigured`, which the
  composition root fills with the predicate of the scope check.

Extension checklist, **a new identity operation**: add the path and schemas between the markers of `api/openapi.yaml` (the permission, the
`429`, the problem responses, `x-quader-reserved-names` for a literal next to a key), run `make generate`, write the handler on `*Server`
with `s.identityReady`, call the domain function, answer with `failIdentity`, add it to `identityOperations` in
[api_test.go](../../test/integration/identity/api_test.go) so that `Uncovered` fails until a test reaches it.

## Avatars of users, projects and repositories (R-API-055)

A user, a project and a repository each have at most one picture. The server keeps two new images of an upload's pixels: the source (the
whole picture) and the icon (the square of the cut, 256 x 256). The security view is [user-avatars](../security/user-avatars.md); this is
where the code is, for all three kinds.

| File | Responsibility |
|---|---|
| [internal/avatar/process.go](../../internal/avatar/process.go) | The constants of the bounds, the refusals (`Err…`) and `Processor`: `Process` (an upload) and `Recut` (a stored source), both through `load`: sniff, header size, JPEG marker walk (`walkJPEG`), memory estimate (`decodeCost`), slot, charge to the memory guard (`workmem.Charge`, Q-ARCH-1080), decode under a deadline (`ctxReader`; past it `ErrBusy`, Q-API-7100; the tests decode without the deadline), turn; then `encode` |
| [internal/avatar/cut.go](../../internal/avatar/cut.go) | `Cut` (zoom, x, y): `Refused` names what is out of range, `Place` gives the square and the cut that is stored. The browser computes the same formula; [cut-cases.json](../../internal/avatar/testdata/cut-cases.json) holds both to it |
| [internal/avatar/orient.go](../../internal/avatar/orient.go) | The EXIF orientation reader and `upright`, which turns the whole picture |
| [internal/avatar/store.go](../../internal/avatar/store.go) | `Store`, for an `Owner` of a `Kind`: `Record`, `Put`, `Recut` (412 when the picture changed meanwhile), `Remove`, `HasIcon`, `OpenIcon`, `OpenSource`, `RepositoryIcons`; the event of each change |
| [internal/api/v1/avatar_api.go](../../internal/api/v1/avatar_api.go) | The 19 handlers over five shared ones (`readPicture`, `setPicture`, `updatePicture`, `removePicture`, `readSource`) and `readIcon`; an `ownerFunc` finds and admits the owner (`ownAvatar`, `projectPicture`, `repositoryPicture`); `avatarErr` maps refusals to problems; `AvatarService` is the seam |
| [internal/app/wire_avatar.go](../../internal/app/wire_avatar.go) | `avatarService`: one `Store` per replica, so the decoding slots are the replica's |
| [avatars.sql](../../internal/meta/postgres/queries/avatars.sql), [tables_avatar.go](../../internal/meta/postgres/tables_avatar.go) | The statements, each naming the owner and the part; the export class of `avatars` (`data`); the table is in [database.md](database.md#pictures-of-users-projects-and-repositories-00352) |
| [internal/avatar/worstcase_test.go](../../internal/avatar/worstcase_test.go), [worstcase_bench_unix_test.go](../../internal/avatar/worstcase_bench_unix_test.go) | The slowest pictures the checks accept, built in code; the test that they are accepted, the timing test (both skipped under `-race`; `QUADER_PERF_GATE=1` holds the least CPU time of seven runs to one second) and `BenchmarkProcessWorstCase` |

- **The records.** `principal.User.AvatarSHA256` is filled for a batch of users by `fillAvatars` in one statement; a project's digest comes
  with its row, a page of repositories asks `RepositoryIcons` once. A change of a user's icon bumps `principal.revision` (Q-API-210), of a
  repository's its ETag alone (Q-API-623).
- **The blobs.** `Put` commits both blobs and both rows in one link transaction (R-STOR-005). Every path writes and locks the source's row
  before the icon's, so two writers never wait for each other in opposite orders.
- **A new kind of owner** is a nullable column with its index in `avatars`, a `Kind` with its events, an `ownerFunc` that calls the owner's
  own access check, and its routes.
- **Adding a format** means a decoder in `config` and `decode`, a line in `decoderCost`, a fixture, a test per refusal of
  [process_test.go](../../internal/avatar/process_test.go), and a change of R-API-055; do not add a format whose decoder reads
  a stream the header does not bound.
- **A new format, a changed bound or another encoder** needs a slowest-case input in `worstCases` and a reading of the benchmark in the
  cgroup of a pod: `docker run --rm --cpus=1 -v "$PWD":/src -v "$HOME/go/pkg/mod":/go/pkg/mod -w /src -e GOTOOLCHAIN=local golang:1.27.5 go test -run xxx -bench ProcessWorstCase -benchtime 3x -count 5 ./internal/avatar/`
  (take the least CPU time, which is the image's cost, not the median). Building the inputs takes 9 s, so `make test-performance` runs them.
- **Tests.** Unit: `go test ./internal/avatar/` (fixtures in `testdata/`, made with a WebP encoder outside the repository; the
  animated ones are two-frame files). Integration: [avatar_test.go](../../test/integration/api/avatar_test.go) for a user,
  [picture_test.go](../../test/integration/api/picture_test.go) for a project and a repository. The refusal of a token limited to part of
  its owner's rights is the shared step's (`x-quader-owner-rights`, Q-API-214); its tests are in
  [owner_rights_test.go](../../internal/api/v1/owner_rights_test.go).

## Bastion registrations and tokens (R-BAS-004, R-BAS-005)

A Bastion registration is a principal of the kind `bastion` plus a row of the table `bastion`; its tokens are `api_token` rows of the type
`bst`. The API is `listBastions`, `createBastion`, `getBastion`, `updateBastion`, `deleteBastion`, `createBastionToken` and
`revokeBastionToken` in [bastion_registrations_api.go](../../internal/api/v1/bastion_registrations_api.go), and `acknowledgeBastionSign` in
[bastion_signs_api.go](../../internal/api/v1/bastion_signs_api.go); the rules are
`bastionmain.Registrations`, which the handlers and `quader admin bastion` call. What differs from a service account:

- **The token API does not see a `bst` token** (`IdentityListTokens` and `IdentityTokenRow` exclude it): it is issued, listed and
  revoked through its registration. `token.Service.Check` refuses the type as unknown before the cache and the table.
- **Validation** is `token.Service.AuthenticateBastion` through the same `auth_tokens` cache, freshness gate and change area as every token;
  `bastionmain.Authenticator` maps its verdicts to `ErrTokenInvalid` and notes the use for `lastUsedAt`. Disabling a registration
  notifies `ChangePrincipal` (the cache flushes) and revokes nothing; deleting one revokes every token with its journal entry first
  (`principal.RevokeAllTokensTx`).
- **A registration holds nothing.** `authz.ParseRef` parses `bastion:<name>`; the policy writes, role bindings, owner records, group
  members and project members refuse it with `principal.BastionNotAllowed` (422 `principal_not_allowed`); the database guards are
  the second line.
- **Events**: the five `bastion.*` events and `token.created` / `token.revoked` with `resource_type` `bastion` (the token as the resource,
  the registration in `details.bastion`). `Update` records `bastion.updated` for a description, `bastion.disabled` (journaled,
  `registrationEntry` with the way) for a disable and `bastion.enabled` for an enable, both from `setDisable` of
  [bastionmain/state.go](../../internal/bastionmain/state.go) (R-BAS-133: the disable is the registration's member `disabled`, the
  principal's status and the tokens are not touched); `Delete` journals `bastion.deleted` as well. The replay of both is `replayDisable`
  in the same file, in the journal's domain `bastion` (Q-BAS-145, Q-BAS-516). A `handover` of the
  patch records `bastion.handover.enabled` or `bastion.handover.disabled` (journaled, the same entry), replayed by `replayHandoverOff` in
  [bastionmain/handover.go](../../internal/bastionmain/handover.go) (R-BAS-071). A change of `egress` that removes networks journals
  `bastion.updated` with `egressEntry`, replayed by `replayEgressRemoved` in
  [bastionmain/egress_journal.go](../../internal/bastionmain/egress_journal.go) (R-BAS-017).
- **Wiring**: the `package 1` block of [wire_bastion.go](../../internal/app/wire_bastion.go) builds `bastionRegistrations` (passed as
  `v1.Options.Bastions`) and `bastionAuthenticator`, which the recognition stage of the interface consumes.

## Bootstrap commands

`quader admin service-account create`, `token create|revoke` and `user disable` (R-AUTH-015) are
[cmd/quader/admin_identity.go](../../cmd/quader/admin_identity.go). They build the manager and the token service over the
command's own connection, with empty caches and an `audit.Writer` of their own, and call the same domain functions as the API
with the actor `admin-cli`. `service-account create --admin` binds the role in the creating transaction through
`authz.Service.BindAdmin`, which notifies the area `authz` and records `role.bound`. `token create` prints only the secret on
standard output (default lifetime 15 minutes, the SAT maximum applies; `--scope-file` is validated by
`app.TokenScopeOptions`); `token revoke --value-stdin` reads the value from standard input and revokes with reason `leaked`.
The integration test is [admin_test.go](../../test/integration/login/admin_test.go).

`quader admin bastion create <name>`, `bastion disable <name> [--hard]`, `bastion enable <name>` (R-BAS-133),
`bastion token create <name> [--ttl <duration>]` and `bastion token revoke <name> <id>`
([admin_bastion.go](../../cmd/quader/admin_bastion.go), R-BAS-004) use the same `identityParts`, with `bastionmain.Registrations` on top;
`token create` prints only the secret. The integration test is [cli_test.go](../../test/integration/bastionreg/cli_test.go).

## Extension checklists

**A new token creation path** (npm web login, device login, CI exchange): call `token.Service.Create` with `Via` set to
the `created_via` value, the path's `TTLRequest.Default` and the caller; add the value to the CHECK of
`api_token.created_via` only if it is missing; add a test in `test/integration/identity/tokens_test.go`.

**A new change of a credential or principal**: write it in a transaction that calls one of the `principal.Notify*` helpers
(or a new payload kind: add the constant in `change.go`, the reaction in `PGStore.onChange`, `Service.onChange` and
`SettingsStore`, and the table above); record the audit event with `RecordTx` in the same transaction; add a revocation test
across two replicas with Valkey stopped.

**A new identity event**: register it in `internal/audit/events_identity.go` with its schema (every array has `maxItems`),
mark it `JournalRevocation` if it removes access (and then always pass `Event.Journal`), and list it in R-AUTH-041.

**A new scope field**: extend `wireScope` and `Scope` in `scope.go`, validate in `validateScope`, extend `Within`, and
update R-AUTH-024.

## Contract additions

Additive changes to the shared contracts (no consumer breaks): `auth.EndpointRules.PublicRoute`; `auth.EndpointRules.APIKeyRoute`,
`auth.Options.APIKeyHeader`, `auth.HeaderAPIKey` and `dispatch.Dispatcher.APIKeyRoute` (Q-AUTH-186);
`principal.LoginClaims` gained `Issuer`, `EmailVerified`, `GroupSync`, `ClaimState`, `KeepOnMissing`, `CreateGroups`, `JIT`,
`SyncUsername`, `Source` (Q-AUTH-21); the codes `non_expiring_restricted`, `token_limit_reached`,
`derivation_exceeds_parent`, `description_required`, `not_a_token`, `username_invalid` in `internal/errs/codes.go`.
