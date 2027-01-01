# Endpoints

Several client listeners ("endpoints") on one binary: the default endpoint on `:8080` and any number of further
ones, each with its own port, hosts, certificates, surface and chain. Requirements: R-EP-001 to R-EP-006,
R-EP-008 and R-EP-009 of [spec/endpoints.md](../spec/endpoints.md) (M0), and R-EP-010 to R-EP-016 with the API side
of R-EP-017 (M1, WP1.9): the credential rules per endpoint, endpoint-bound tokens, exposure rules as the ceiling of the
decision point, the rate-limit class, and the endpoint and exposure-rule operations. M2 (WP2.9) adds the package formats
on an endpoint ([R-EP-018, R-EP-019](#package-formats-on-an-endpoint-r-ep-018-r-ep-019)): the exposure view in the request's
endpoint facts, npm's exposure adapter and the filter of its local documents, member names on endpoints with rules, and
the cache-fill refusal in the remote and the virtual engine. The endpoint screen (`web/src/app/features/endpoints`) and the filter of
npm's remote and virtual documents are built too (they call npm's own `filterDocument`; the contract has none, Q-ARCH-257). So are the stored versions in the dry
run (`StoredPackages`, Q-EP-61) and the replay of the journaled exposure changes (R-EP-020).
The security view is [security/endpoints-and-exposure.md](../security/endpoints-and-exposure.md).

## What to have in your head

- **The endpoint is the listener.** `httpserver.EndpointFrom(ctx)` returns the endpoint whose `net.Listener`
  accepted the connection. It is placed in the context by the recovery stage (step 1) of that listener's
  chain and by nothing else; no request header, `Host`, server name or path selects it (R-EP-002).
  `withEndpoint` is unexported. `internal/archtest` ([endpoint.go](../../internal/archtest/endpoint.go), typed over
  `go/packages`) fails when a package other than `internal/app` and `internal/httpserver` uses `httpserver.NewEndpoint`
  or `httpserver.Chain`, or makes an `Endpoint` value (literal, `new`, a variable of the value type), however it spells
  it: import alias, function value or a local type alias (R-EP-002; fixture
  [testdata/endpoint](../../internal/archtest/testdata/endpoint)).
- **Request data only picks among the endpoint's own hosts.** A host outside the set answers `421` with the
  problem code `misdirected_request` at step 5, after the in-flight limit and before authentication and routing.
- **One chain, one router, one TLS block per endpoint.** The default endpoint is not special code: it is the
  endpoint named `default`, with the listener `server.listen`, `server.tls` and `server.max_in_flight`.
- **The surface is applied when routes are registered.** A path of a family the endpoint does not serve falls
  through to the catch-all `404`, byte-identical to an unknown path.
- **The endpoint reaches the decision point in the subject.** The chain stores the listener's endpoint in the request
  context at step 1; `edge.SubjectFrom(r)` (`edge.SubjectOf(ctx)`) copies its name into `authz.Subject.Endpoint` and its
  `cache_fill` into `authz.Subject.CacheFill` (the populate check of R-AUTHZ-008, Q-AUTHZ-153), and every
  decision (`Decide`, `DecideOn`, `Readable`, `Exposed`, `PathsAllowed`, `Check`, and the audit event) reads the ceiling from
  the subject it is given. A decision on a detached context, a single-flight leader or a fan-out probe therefore keeps the
  ceiling, and a content route cannot forget it or pick another endpoint's. A subject without an endpoint (a job, a command)
  has no ceiling. Only `internal/authz` and `internal/api/edge` may build or edit a `Subject`; the architecture test
  `CheckSubjectConstruction` ([subject.go](../../internal/archtest/subject.go), fixture
  [testdata/subject](../../internal/archtest/testdata/subject)) names any other, and an exported
  function of `edge` that hands out a subject for an endpoint it is given: a question about another endpoint is answered inside `edge`
  (`Access.ReadableThrough`, `Access.ReadableAnonymouslyThrough`) (Q-EP-20, H-166).
- **Exposure is part of the grant index.** The rules are read in the index build's snapshot and compiled with it; a
  rule change notifies the change area `authz` and follows the bound, the stale wait and `Quader-Authz-Min-Epoch` of a
  policy change. No rule is read from Valkey, and a management `GET` reads the rules from PostgreSQL.

## Configuration

`server.endpoints` is one map key ([endpoints.go](../../internal/config/endpoints.go)); in the environment it is JSON
(`QUADER_SERVER_ENDPOINTS`). The JSON Schema names an entry's keys from `Endpoint`'s fields and their `doc` tags
([ADR-674](../decisions.md#adr-674--the-configurations-json-schema-names-the-keys-of-a-maps-entries)). `Endpoint` keeps "unset" apart from a legitimate zero (`*bool`, `*string`, `nil` lists),
because a further endpoint and the default endpoint have different defaults. `Server.ResolveEndpoints()` applies
them and returns `[]ResolvedEndpoint` (default first, the rest by name); the loader's `Finalize` writes the same
values back into the entries, so `quader admin config validate` prints them.

```yaml
server:
  listen: ":8080"                      # default: the default endpoint
  endpoints:                           # default: {}
    customers:                         # example: name, ^[a-z][a-z0-9-]{0,19}$, at most 16 further endpoints
      listen: ":8443"                  # example; required; a port of its own
      base_url: https://packages.example.com   # example; required; an origin
      ui_base_url: https://quader.example.com  # default: server.base_url; the origin its links to a page name; "" = none (Q-EP-112)
      hosts: []                        # default: only the host of base_url; example [pkgs.example.org]
      wildcard_host: ""                # default: none; example "*.registry.example.com"
      host_roots: {}                   # default; example {pkgs.example.org: web/docker-hub}: host to <projectKey>/<repoKey>; read per format (BoundRepository in internal/api/dispatch)
      trusted_proxies: []              # default: server.trusted_proxies
      pool: ""                         # default: served by the main web Deployment; example ep-customers
      max_in_flight: 1024              # default, per replica and endpoint
      tls:
        certificates: []               # default: the pair(s) of server.tls
        client_ca_file: ""             # default: no client certificates; set = require and verify (never inherited)
        client_dns_names: []           # default: every certificate of the CAs; example ["*.hosts.example.com"]; needs client_ca_file
        client_crl_file: ""            # default: no revocation list is read; needs client_ca_file
      surface: [packages]              # default for a further endpoint; ui is refused
      auth: {token_types: [sat], bound_tokens_only: true, anonymous: false, client_certificates: false}   # default for a further endpoint (R-EP-010); client_certificates needs tls.client_ca_file
      exposure: rules                  # default for a further endpoint: rules | all (R-EP-012)
      cache_fill: false                # default for a further endpoint; the remote and virtual engines contact no upstream (R-EP-019)
      rate_limit_class: external       # default for a further endpoint; "" = no class (R-EP-015)
      replica_header: never            # default for a further endpoint: authenticated | always | never
    default:                           # optional; hosts, wildcard_host, host_roots, surface, auth,
      hosts: [quader.example.com]       #   exposure, cache_fill, rate_limit_class, replica_header only
  endpoint_rate_limits:                # default: the class below
    external: {requests_per_second: 200, burst: 4000, key: principal}   # default: the request figures of Standard
```

`Server.validateEndpoints` reports every violation in one pass, each naming the key: a name outside the syntax, more
than 16 further endpoints, a key the default entry may not set (the message names the `server` key that owns it), a
missing `listen` or `base_url`, a `ui_base_url` that is neither empty nor an origin, two listeners on one port (among `server.listen`, `server.ops_listen` and every
`listen`; port `0` is exempt), a `base_url` that is not an origin, a host in two endpoints, an exact host that
another endpoint's wildcard matches, one wildcard host on two endpoints, a host equal to the host of
`server.content_base_url`, an empty or unknown `surface`, `ui` on a further endpoint (`surface_not_supported`), a
`rate_limit_class` without an entry, a malformed wildcard host (`*.<domain>` with at least two labels), a
`host_roots` key that is not an exact host of the endpoint or a value that is not a qualified name `<projectKey>/<repoKey>`
(`qname.ParseRepo`; a bare key or a pattern is refused), a `pool` outside the name syntax, an empty `auth.token_types` list (the
authentication stage reads an empty list as no restriction, so it is refused rather than accepted, Q-EP-23),
`auth.client_certificates: true` on the default endpoint, without `tls.client_ca_file` or beside `auth.anonymous: true`
(`validateClientCertificates`), and the TLS block rules of `server.tls` applied to the effective block.

The effective TLS block of a further endpoint is `server.tls` with the endpoint's `certificates` (if any) and, when
`client_ca_file` is set, `client_auth: require` and the endpoint's own `client_dns_names` and `client_crl_file`; `min_version` and `reload_interval` are `server.tls`'s.

## Packages and files

| File | Responsibility |
|---|---|
| [internal/config/endpoints.go](../../internal/config/endpoints.go) | `Endpoint`, `ResolvedEndpoint`, `ResolveEndpoints`, `validateEndpoints`, `fillEndpointDefaults` |
| [internal/httpserver/endpoint.go](../../internal/httpserver/endpoint.go) | `Endpoint` (the immutable snapshot), `NewEndpoint`, `EndpointFrom`, `RootRepository`, host set matching, response base URL, host-root lookup |
| [internal/httpserver/surface.go](../../internal/httpserver/surface.go) | `FamilyOf(pattern)`, `CheckSurface` |
| [internal/httpserver/router.go](../../internal/httpserver/router.go) | `NewEndpointRouter(e)`: registers only the routes of the surface; `Dropped()` |
| [internal/httpserver/clientaddr.go](../../internal/httpserver/clientaddr.go) | `ForEndpoint`: effective host, host check, response base URL, binding (`Resolver.resolveHost`) |
| [internal/httpserver/chain.go](../../internal/httpserver/chain.go) | `Chain.Endpoint`, `Chain.Events`; the 421 answer in `addrStage` |
| [internal/httpserver/routetable.go](../../internal/httpserver/routetable.go) | `CheckRouteTable`, now also reserving `/.well-known/`; `CheckRouter` adds the probe of `/v2/`, the uncleaned prefixes and the fallback |
| [internal/app/wire_endpoints.go](../../internal/app/wire_endpoints.go) | Which endpoints this process serves, per-endpoint TLS, chain and listener, `EndpointAddr` |
| [internal/app/m1_convert.go](../../internal/app/m1_convert.go) | `endpointRules`: the configured credential rules of an endpoint for the authentication stage (R-EP-010) |
| [internal/app/wire_exposure.go](../../internal/app/wire_exposure.go) | `exposureCeiling` (the modes for the decision point), `wireEndpoints` (rule service, inert-rule warning, rate-limit classes), `endpointStage` (stage 7 per endpoint), `credentialRefused` (metric and `token.rejected`), `endpointServices`, `Authorizer` |
| [internal/auth/auth.go](../../internal/auth/auth.go), [stage.go](../../internal/auth/stage.go) | `EndpointRules` with `Refused`, `Refusal`; the stage applies type, binding and anonymous rules and reports each refusal |
| [internal/authz/ceiling.go](../../internal/authz/ceiling.go) | `Ceiling` (evaluated on the request's index, for the endpoint of the subject), `ExposureFilter`, `Exposed`/`ExposedOn` |
| [internal/authz/exposure.go](../../internal/authz/exposure.go) | The rule model, compilation into the index, matching, the explanation of the dry run, the fingerprint, `ExposureCeiling` (the modes, and the format facts `catalog.Exposure` and `catalog.Versioning` it reads from the catalog), `ExposureCeiling.View` and `ExposureView` (what a format filters with, R-EP-018; a package, its versions and its tags decided on the package document's path, Q-AUTHZ-251, Q-AUTHZ-255) |
| [internal/api/dispatch/dispatcher.go](../../internal/api/dispatch/dispatcher.go) | `endpointFacts`: the name, `Rules`, `CacheFill`, the exposure fingerprint and the view of a format request, from the listener and the request's index |
| [internal/formats/npm/exposure.go](../../internal/formats/npm/exposure.go) | npm's exposure adapter (ranges, dimensions), the filter of rows and of documents, `viewOf`, the read-for-write refusal (R-NPM-048) |
| [internal/formats/addressed.go](../../internal/formats/addressed.go) | `addressedAnswer`: the error of a virtual route on an endpoint with rules, worded as the addressed repository's, and its line in the log; the headers no answer there carries |
| [internal/virtual/artifact.go](../../internal/virtual/artifact.go) | `Caller.asAddressed`: a member's refusal or failure as the addressed repository's on an endpoint with rules, worded by `errs.AsAddressed` ([member.go](../../internal/errs/member.go)); the refused member counted through `Options.FillRefused` |
| [internal/api/edge/subject.go](../../internal/api/edge/subject.go) | `SubjectFrom`, `SubjectOf`: the one conversion that builds an `authz.Subject`, with the listener's endpoint; `ActorFrom` |
| [internal/authz/exposure_service.go](../../internal/authz/exposure_service.go) | `ExposureService`: validation, create in the caller's transaction, replace, delete, get, list, counts, `Check` (a check that names a package and no versions asks the late-bound `StoredPackages`, set by `wirePackagesAPI`, outside its transaction; Q-EP-61); the `endpoint.exposure.*` events with their journal entries |
| [internal/audit/events_endpoints.go](../../internal/audit/events_endpoints.go) | The three event types; updated and deleted carry the revocation-journal flag |
| [internal/api/v1/endpoints_api.go](../../internal/api/v1/endpoints_api.go) | The nine operations of R-EP-016; `EndpointServices`; `configurationOf`, an endpoint's configuration with `uiBaseUrl` (Q-EP-114) and, for an instance administrator, `clientCertificates` (Q-EP-79180) |
| [internal/api/v1/endpoint_ratelimit.go](../../internal/api/v1/endpoint_ratelimit.go) | `NewEndpointRateLimit`, `EndpointLimiterName` (R-EP-015) |
| [internal/meta/postgres/queries/endpoints.sql](../../internal/meta/postgres/queries/endpoints.sql) | The build query of the index, the rule reads and writes, the counts, the serving-replica count |
| [internal/observability](../../internal/observability) | `WithEndpoint` (request log option), `WithEndpointNames` (metrics option), `MiddlewareFor` (span attribute), the `quader_endpoint_*` families, `EndpointCredentialsRefused` |

## Request path of an endpoint

The chain of [architecture.md](architecture.md#request-path-client-listener) is built once per endpoint. What differs:

| Step | Per endpoint |
|---|---|
| 1 recovery | places `*httpserver.Endpoint` in the context |
| 2/3 trace, log, metrics | `Tracer.MiddlewareFor(name)` adds `quader.endpoint`; `RequestLog(…, WithEndpoint(name))` sets the `endpoint` label and log field and counts `quader_http_requests_in_flight` per endpoint |
| 4 in-flight limit | `Endpoint.MaxInFlight()`: `server.max_in_flight` for `default`, `max_in_flight` otherwise; a busy endpoint answers `503 server_busy` while another is unaffected. Then the replica's memory guard, one for all endpoints ([architecture.md](architecture.md#stage-4-and-the-memory-guard)) |
| 5 address and host | the endpoint's `Resolver` (its `trusted_proxies`): client address as before, then the effective host, the host check, the response base URL, the host-root binding |
| 6 authentication | `ReplicaHeader` is the endpoint's; the stage applies the endpoint's credential rules (`endpointRules`, below) |
| 7 rate limit | `endpointStage`: the endpoint's name into the context for the decision point, then the endpoint's rate-limit class, then the management API's stage (CORS and the classes of R-API-016) |

**Effective host** (`Resolver.resolveHost`): the request's `Host` (`:authority`), lower-cased, without port. When the
TCP peer is a trusted proxy of the endpoint, a forwarded host that lies in the endpoint's host set replaces it; one
outside the set is ignored and counted in `quader_endpoint_forwarded_host_ignored_total`. Only the header family
that `server.forwarded_header` selects is read (R-ARCH-006 holds: there is no fallback to the other), which narrows
the "`Forwarded`, else `X-Forwarded-Host`" of the spec. An endpoint that checks hosts answers `421` for a host that is
not in its set, an IP literal, or no host. A further endpoint always checks; the default endpoint checks only when
`hosts` or `wildcard_host` is configured, and keeps R-OPS-005 otherwise (including the fallback of an unlisted host
to `server.base_url`). Forwarded hosts are not read on an endpoint that does not check.

**Response base URL** (`Endpoint.baseURLFor`): the host of `base_url` gives `base_url`; a host of an
`additional_base_urls` entry (default endpoint) gives that entry; another exact host or a wildcard match gives the
scheme and port of `base_url` on that host. `RequestInfo.BaseURL` carries it; no handler reads a host itself.
`Endpoint.AnswersAt` reports an origin as one of these; `App.ociRegistry` asks the same endpoints for the host of an `oci://`
address (formats/oci.md Q-OCI-13060), `App.endpointOrigins` asks every endpoint of the configuration for the formats'
`LinkBuilder.RepositoryAt` (spec Q-EP-3280).

**Web interface origin** (`RequestInfo.UIBaseURL`, `RequestInfo.Page`): the request's base URL on the default endpoint; on a further
endpoint `ui_base_url` through `WithUIBaseURL`, or `NoPageLinks` through `WithoutPageLinks` where it is `""` (`startEndpoint` in
[wire_endpoints.go](../../internal/app/wire_endpoints.go)). `Page` then answers `""`: each caller leaves its link out (spec Q-EP-112,
Q-EP-113). Where the default endpoint has no `ui`, `warnEndpoint` logs a warning at the start for each endpoint that names a page.

**Browser logins** (spec Q-AUTH-3980): `Endpoint.BrowserLoginRefusal` ([endpoint.go](../../internal/httpserver/endpoint.go)) is the one
place that says whether the endpoint offers npm's web login and the device grant, and why not: it names no page, takes no `pat` or only bound
tokens. `OffersCodeLogin` adds `api` in the configured surface for Terraform's login. The stage, the two login starts, the discovery
document and the Terraform setup (`codeLogin` of [clients_host.go](../../internal/api/v1/clients_host.go)) read these, so a new browser login
asks them too.

**Host-root binding** (R-EP-006): `RequestInfo.RootRepository` (`httpserver.RootRepository(ctx)`) is `host_roots[host]`, a
qualified name `<projectKey>/<repoKey>` (Q-EP-76); a wildcard host binds nothing, and `wildcard_root` is an unknown key. The
dispatcher reads it per format, `Dispatcher.BoundRepository(r, f)` ([bound.go](../../internal/api/dispatch/bound.go)), for a declared
bound path below `/.well-known/`; `/v2/` reads it with `Dispatcher.RegistryBinding(r)`, which names the registry root's format or one that
declares `BoundRegistry` (R-EP-022). For a repository of another format, a missing one or an unbound host the path keeps its unbound
meaning or answers the `404` problem (Q-EP-102).

## Credentials per endpoint (R-EP-010, R-EP-011)

`endpointRules(rt)` turns the resolved configuration into `auth.EndpointRules`: `AcceptsSession` only where the surface
holds `ui` (the default endpoint) and the role serves it, `SignIn` where the configured surface holds `ui`, `TokenTypes` from
`auth.token_types`, `BoundTokensOnly` and `Anonymous`, `BrowserLogin` and `CodeLogin` from the endpoint's offer (above). The stage
([identity.md](identity.md#request-path)) applies them in this order, each with the `401` of an unknown token or of a
missing credential:

| Rule | Where | Lookup |
|---|---|---|
| a type outside `token_types` (a PAT on `customers`) | `token.Check` gives the type from the prefix | none |
| a token whose scope names other endpoints, or an unbound one with `bound_tokens_only` | after the validation | one, or the cache |
| no credential and `anonymous: false` (a session cookie without `ui` counts as none), but for the sign-in's routes with `SignIn` and the start of a login the endpoint offers ([identity.md](identity.md#request-path)) | `noCredential` | none |

With `auth.client_certificates` (`EndpointRules.ClientCertificates`), a request with no token and no session whose connection carries a
chain the listener verified is the certificate subject (`byClientCertificate`, R-EP-010 item 5), before `noCredential`; a token on the same
request is decided as a token and a refused one never falls through. The subject, its rule and its records are
[clamav.md](clamav.md#the-client-certificates)'s.

Each refusal calls `EndpointRules.Refused`; `credentialRefused` counts it in
`quader_endpoint_credentials_refused_total{endpoint,reason}` (`token_type`, `token_binding`, `anonymous`) and records a
refused token as `token.rejected` with reason `endpoint_not_accepted` (asynchronous, deduplicated per token ID, or per
client address for a type refusal, which has no ID). Type and binding refusals do not count towards the failed-credential
throttle. The binding itself is the token scope's `endpoints` list of the identity area: it is validated against the
configured names at creation, kept on rotation, and narrowed by the derivation rule (`token.Scope.Within`).

## Exposure (R-EP-012 to R-EP-014)

```text
rule write ─► ExposureService (one transaction): validate ─► row ─► Changes.Notify("authz") ─► audit event (after the epoch)
index build ─► Source.Snapshot reads EndpointsExposureBuild in the same REPEATABLE READ snapshot ─► buildExposure
request ─► edge.SubjectFrom (Subject.Endpoint) ─► DecideOn / ReadableOn ─► ceilingRefuses (first) ─► the rest of R-AUTHZ-015
```

- **Mode.** `ExposureCeiling` holds the modes of the configured endpoints: `all` admits everything; `rules` admits a
  read that an enabled rule of the *addressed* repository admits (`Coordinate.Addressed`, else `Repository`, Q-EP-11) and
  refuses every other action as read-only. An endpoint name the configuration does not hold is treated as `rules` with no
  rule; a subject without an endpoint has no ceiling.
- **Before everything that depends on the repository.** `evaluate` runs the ceiling right after the anonymous gate and
  before the repository lookup and the virtual gate, for every action; a write is
  refused as read-only before a read is refused as hidden (Q-EP-21). So a missing repository and a hidden one give the same `404`, for every subject, `content:bypass` included.
- **Matching** (`compiledRule.evaluate`): package, path, version globs, range, pre-release and tag, in that order; an
  exclude wins inside a rule only. `compileRule` takes the format's name rule, path fold and versions dimension
  (`ruleFormat`); without the versions dimension `prereleases` compiles to true, so a rule refuses no version there (apk,
  ClamAV, Q-EP-117), in `evaluate` and the row compiler alike. A version list without the format's `catalog.Versioning`
  refuses every version (fail closed). Package patterns are folded with `catalog.Names`, like the grants and the token
  scopes. `itemOf` and `evaluate` decide a coordinate on:

  ```mermaid
  flowchart LR
    C[coordinate] --> P{package?}
    P -- yes --> I[the package: its path, version, tag]
    P -- "no, no path" --> A
    P -- "no, a path" --> R{"Documents (RPM, Q-EP-115) or<br/>RepositoryPaths names the path (Go relay, Q-EP-118)?"}
    R -- yes --> A[the repository: any enabled rule]
    R -- no --> N{package names?}
    N -- yes --> X[package_excluded, Q-EP-59]
    N -- no --> Q[the path: the paths dimension]
  ```
- **Raw paths** (R-EP-014). `/files/` and the items API hand the ceiling the package and the version the format gives a path
  (`files.Service.locate`, a listing through the `authz.Classifier` of `PathsAllowedOn`, the items operations' shared step
  through `files.Service.Classified`), so an npm tarball is decided by the rule's packages, versions, range and pre-release
  setting (`TestR_EP_014_FilesOnAnEndpointWithRules`). A path that names a digest is then asked of the format: `edge.ExposureOf`
  ([exposure.go](../../internal/api/edge/exposure.go)) gives the dispatcher and the files layer one view and fingerprint, and
  `formats.PathExposer` answers for a page of paths (Q-EP-119; [files.md](files.md#what-is-kept-from-a-caller)). For a format without
  one, a path that names no version is hidden where the rules cut versions (`hiddenPaths`, Q-EP-78360); a
  file whose path does not say the one version it is of (`PathInfo.VersionInRow`) goes by the version of its row (`Exposure.RowVersions`).
- **Formats.** What a rule may narrow is the format's `catalog.Exposure` ([catalog.go](../../internal/formats/catalog/catalog.go)),
  which `formats.Register` derives from the format's `Exposure()` adapter and `ExposureCeiling` reads from the catalog: generic
  repositories are exposable through `paths` alone; npm narrows packages, versions (node-semver ranges, R-NPM-048) and
  dist-tags; a format without an adapter, and a format the catalog does not know, is not exposable (`422` with the reason
  `not_for_kind` for a rule, the `404` of a missing resource for a read on an endpoint with rules, `403
  endpoint_read_only` for a write, Q-EP-57). A class in `catalog.Exposure.Whole` (RPM's remote) takes no rule that narrows:
  `validateWhole` of [exposure_service.go](../../internal/authz/exposure_service.go) refuses it at the save and at the journal's
  replay (Q-EP-115).
- **Listings.** `Readable` drops a repository without an enabled rule on the subject's endpoint and counts it in
  `quader_exposure_hidden_total{kind="item"}`; a refused `Decide` counts `kind="request"`. `quader_exposure_rules{endpoint}`
  is set from every installed index.
- **The fingerprint** (`ExposureCeiling.ExposureFingerprint`) is computed from the index without a query; it keys the
  rendition and the validator of a filtered document (below); the dry run computes the same value from the stored rows.
- **Deletion of a repository.** A repository in `lifecycle = 'deleting'` drops out of the build query at once; its rows go
  with the repository's row through the foreign key, and the delete hook of the repository service (`authz.ExposureHook`) records
  one `endpoint.exposure.deleted` per rule with the cause `repository_deleted` and its journal entry in the same transaction
  (Q-EP-25).

## Package formats on an endpoint (R-EP-018, R-EP-019)

```text
dispatcher ─► endpointFacts: Name, Rules, CacheFill, ExposureFingerprint ─┐ one index (rq.Index)
                             Exposure = Ceiling.View(index, endpoint, key) ┘
format handler ─► authorize (ceiling: versions, tarballs) ─► read rows ─► exposeRows(view) ─► render ─► rendition cache
                                                                         (key: endpoint + fingerprint; ETag the same inputs)
remote / virtual handler ─► merge or rewrite ─► the format's own filter (npm: filterDocument(view)) ─► compress
```

- **The view** (Q-EP-55). `formats.EndpointFacts.Exposure` is `authz.ExposureView`, read by the dispatcher with
  `ExposureCeiling.View` from the index the request decides on, the same index that gave `ExposureFingerprint`; nil in mode
  `all` and for a subject without an endpoint. `Package`, `Version` and `Tag` use the matching of the ceiling (the contract's
  `formats.ExposureView` has `Package` and `Version`; npm reads `Tag` through its own interface, Q-ARCH-257), so every
  version a filtered document lists is one the ceiling lets the same caller download. A member's request (`Request.Member`) carries the
  view in the member's names (`ForMember`, Q-OCI-29060), and for a repository the view does not know one that exposes nothing. That view's
  `TellsHolder` says whether a rule of the endpoint is on the member, so whether a document may be served that names it: Quader's own
  attestation ([Q-EP-53990](../spec/endpoints.md#q-ep-53990--quaders-receipt-of-a-members-file-is-served-through-a-virtual-repository-where-a-rule-is-on-the-member)). Only the
  decision point's own view is read in a member's names: a view stored on a request in a wrapper would be passed on as it is.
  An endpoint with rules whose ceiling cannot be read gets a view that exposes nothing, and npm's `viewOf` does the same for a request without one.
- **npm** ([npm.md](npm.md#exposure)): local documents are filtered on their rows before rendering, dist-tags and tag
  references on the filtered document, hidden versions and tarballs are the `404` of a missing one, `?write=true` is `403
  endpoint_read_only`; the rendition key and the ETag held the endpoint and the fingerprint before (Q-NPM-26), so a rule
  change misses every cached rendition and fails every earlier validator.
- **Member names** (Q-EP-56). `formats.ServeRoute` words the error of every virtual route on an endpoint with rules
  (`addressedAnswer` of [addressed.go](../../internal/formats/addressed.go)) and removes `Quader-Resolved-From`; a format does nothing for
  it. The virtual engine and the files service, whose answers do not all pass the boundary, ask the same function, `errs.AsAddressed`;
  the files service also lists a merged folder without `resolvedFrom`. No caller sets the mode: it is `Subject.ExposureRules`, which
  `edge.SubjectOf` fills from the listener's endpoint. An answer that names the repository of a read through a virtual one takes the name
  from `Subject.Shown`; what a version's documentation, scripts and contents were read from is named by `repoName`
  ([ansible_docs.go](../../internal/api/v1/ansible_docs.go)), which asks it. An operation that can name a member fails the sweep
  (`TestR_EP_018_NoReadOfTheAPINamesAVirtualRepositorysMember`) until it stands in its list.

  | The error | The answer | The log |
  |---|---|---|
  | `400`, `401`, `405`, `412`, `416`, `501`, `403 endpoint_read_only` | as the handler returned it | as everywhere |
  | `404` | the one `404` of a missing item | none, but for `not_cached_offline`: one line at `info` with the cause |
  | any other `errs.Error` | kind, code, `Retry-After`, headers and extension members stay, without those of `WithInstallationExtension`; the detail is worded anew | one line at `info` with the cause |
- **Cache state** (Q-EP-60). `formats.ServeRoute` removes `Cache-Status` from every answer of a format route on an endpoint
  with rules when the status line goes out, whoever set it.
- **Cache fill** (R-EP-019). `Subject.CacheFill` is false on an endpoint with `cache_fill: false`; the populate check
  (`MayPopulateOn`, `PopulateOn`, `MemberUsableOn`) refuses every subject there. The remote engine then serves what its cache
  holds, answers an uncached item `403 populate_not_permitted` and writes no negative entry; the virtual engine treats such a
  member as a miss. Each prevented contact is counted in `quader_endpoint_cache_fill_refused_total{endpoint}`: by the remote
  engine where it refuses a fill, and by the virtual engine for each remote member it does not ask for an artifact
  (`virtual.Options.FillRefused`, bound to `proxy.Engine.FillRefused`, Q-EP-58).

## Rate-limit class (R-EP-015)

One cluster limiter per class that an endpoint of the process names, `endpoint_<class>` with hyphens as underscores
(`EndpointLimiterName`, Q-EP-22), built with `LimiterSet.NewLimiter`: while Valkey cannot be used, the per-replica
share divides by `replicaCount` (replica_count.go; the one count of every limiter of the client listener), the live replicas of this replica's pool (web replicas with the same
`QUADER_POOL_NAME`, and replicas of the role `all`), refreshed every heartbeat. The bucket is
`<endpoint>\x00token:<id>` (or the principal, or `addr:<client>` for an anonymous request and for `key: address`), so two
endpoints of one class have separate budgets. Every answer of a limited endpoint carries `RateLimit-Policy` and
`RateLimit` with the class `endpoint:<class>`; the management API's classes add their members to the same fields. A
refusal is `429 rate_limited` with `Retry-After`, as problem+json; on a package protocol it takes the format's own error shape
(npm's, registered per format by `registerShape` in [dispatch/errors.go](../../internal/api/dispatch/errors.go)).

## Management API (R-EP-016, R-EP-017)

| Operation | Path | Access |
|---|---|---|
| `listEndpoints` | `GET /api/v1/endpoints` | `endpoints:read`; configured endpoints (default first), then inert names with `configuration: null` |
| `getEndpoint` | `GET /api/v1/endpoints/{endpoint}` | `endpoints:read`; 404 for a name neither configured nor holding rules |
| `listExposureRules` | `GET /api/v1/endpoints/{endpoint}/exposure-rules` | `endpoints:read`; filters `repository` (repeatable), `package`, `enabled`; sort `name`/`-name` |
| `createExposureRule` | `POST …/exposure-rules` | `endpoints:write`; optional `Idempotency-Key`; 201 with `Location`, `ETag`, `Quader-Authz-Epoch` |
| `getExposureRule` | `GET …/exposure-rules/{name}` | `endpoints:read`; `ETag` is the quoted `revision`, 304 |
| `replaceExposureRule` | `PUT …/exposure-rules/{name}` | `endpoints:write`; `If-Match` required (428, 412 with `currentEtag`) |
| `patchExposureRule` | `PATCH …/exposure-rules/{name}` | as PUT, a merge patch on the stored rule (Q-EP-18) |
| `deleteExposureRule` | `DELETE …/exposure-rules/{name}` | `endpoints:write`; `If-Match` honoured; 204 with `Quader-Authz-Epoch`; works on an inert endpoint |
| `checkExposure` | `POST …/check-exposure` | `endpoints:read` and `read` on the repository (decided in the handler, 404 like a missing repository) |

- `name` and `repository` are immutable (`422 validation_failed` with the pointer). An inert endpoint takes no create or
  replace (`409 endpoint_not_configured`); at most 1,000 rules per endpoint (`409 exposure_rule_limit_reached`, counted
  under a row lock of the endpoint's rules).
- The rule list reads the endpoint's rules (bounded by the limit) in one query and pages over `(name, id)` in the handler,
  because the `package` filter is a pattern match.
- `x-quader-recent-auth: true` is declared on the writes; the shared authorization step enforces it (Q-API-40).
- The idempotent create learns its epoch in the commit hook and hands it to the stored outcome through `Outcome.Finish`
  (`finishEpoch`), so the first answer and every replay carry `Quader-Authz-Epoch` (Q-API-44).
- `PATCH` computes the merge on the stored rule and writes conditional on that revision, also for `If-Match: *` (Q-EP-26).
- **The endpoint screen (rule editor and preview) uses these operations:** the list is `listEndpoints` (inert names flagged,
  `ruleCount`, `configuration` for the read-only panel); the rule table is `listExposureRules` with `enabled` from the
  representation and `patchExposureRule {"enabled": …}` for a toggle; the editor loads with `getExposureRule` (keep the
  `ETag`), saves with `replaceExposureRule` and `If-Match`, creates with `createExposureRule` (send an `Idempotency-Key`),
  and deletes with `deleteExposureRule`; the preview panel posts `checkExposure` with the unsaved rule as `rule` and the
  tester's input as `paths` (generic) or `package` and `versions` (formats with versions), debounced; the banner for mode
  `all` is the warning `endpoint_not_in_rules_mode` of the rule and of the check; the client address is the endpoint's
  `configuration.baseUrl` plus the format's `ProtocolBasePath` from `GET /api/v1/formats`.

## The Bastion stage (R-BAS-008)

Only the chain of the default endpoint carries the Bastion stage (`Chain.Bastion`, [wire_bastion.go](../../internal/app/wire_bastion.go)); a further endpoint
never recognizes a Bastion, so a `qdr_bst_` token there is an unknown token of a type the endpoint does not accept. The default endpoint's `auth.anonymous`
and the host set do not matter to the interface routes: the Bastion is admitted by its token alone, and the response base URL of its handshake is derived
as for any request (R-EP-003) from the forwarded host and `server.additional_base_urls`, which is how the Bastion learns whether the main installation
honours its host.

## Surface

`FamilyOf(pattern)` classifies a ServeMux pattern: `ui` (`GET /{$}`, `/ui/`, `/auth/`), `ci_exchange`
(`/api/v1/auth/oidc/token`, npm's `/-/npm/v1/oidc/…` at the host root or right below `/api/npm/<project>/<key>`, ovsx's `/api/vsx/<project>/<key>/api/-/trusted-publishing/token`), `scim` (`/api/v1/scim/…`), `api` (the rest of `/api/v1/…`), `packages` (`/api/<format>/…`, `/v2/`,
`/.well-known/`), `files` (`/files/`), anything else `other` (test fixtures; default endpoint only).
`NewEndpointRouter` drops patterns of a family outside the surface, and registers the fixed `GET /{$}` redirect
only with `ui`. The exchanges of npm and ovsx below a registry URL are the routes of two families: `servesExchangeBelowRegistry` keeps
them where the configured surface holds `ci_exchange` and the effective one `packages`, so the role `packages` answers them and
`api` does not ([surface.go](../../internal/httpserver/surface.go), Q-HA-72). `CheckSurface` is the independent proof: the composition root runs it with `CheckRouteTable` over
every endpoint's patterns, and the unit test fails on a `files` pattern registered on an endpoint without `files`.
`Document.CheckRoutes` (API routes against the OpenAPI document) runs only for endpoints that serve `api`, over the
registered and the dropped patterns (`checkAPIRoutes`): the ci_exchange and scim routes of a surface without them are not missing.
`CheckRouteTable` also fails a pattern of another family that can match a path of the API, of SCIM or of the exchange
(`/api/{format}/{projectKey}/{repoKey}/…` matches `/api/v1/…`; checked by trying the pattern in a ServeMux against probe paths).
The router answers a path of a family outside the surface with the plain 404 before it runs any handler, never a 405 with
`Allow`, so a handler need not ask (Q-ARCH-1570). The stages ask the same question per request (`Endpoint.ServesRequest`): the authentication stage through
`EndpointRules.Served`, the preflight and stage 7 through `familyServed` in [ratelimit.go](../../internal/api/v1/ratelimit.go), so an
unserved family carries no challenge, cookie rule, API header, CORS answer or rate-limit class that `/does-not-exist` lacks (Q-ARCH-306).
A wildcard host matches one DNS label (`config.WildcardLabel`), `hostOnly` returns "" for a byte outside printable
ASCII. The host of every origin is a DNS name or an IP address (`checkOrigin`, R-OPS-005), and a host-checking endpoint's `base_url` is
no IP address.

## Which process opens which listener

`servesEndpoint` ([wire_endpoints.go](../../internal/app/wire_endpoints.go)): role `all` opens every endpoint; a
`web` process opens the endpoints whose `pool` equals `QUADER_POOL_NAME` (empty for the main Deployment); a process
in a pool that no endpoint names serves the endpoints without a pool; a `worker` opens none. Every listener binds
before the replica reports ready (the bind happens in `startClient`, step 9); a listener that cannot bind stops
start-up and the error starts with `endpoint <name>`. Shutdown drains every client listener in parallel with the
same drain delay and deadline; `quader_endpoint_listener_up{endpoint}` is 1 from the bind and 0 at the start of the
shutdown.

## TLS

Each further endpoint gets its own `httpserver.ListenerTLS`, built by `startEndpointTLS` from the effective block
with the reloader label `listener="client:<name>"` (the default endpoint stays `client`). The certificate of a
handshake is chosen by `tlsfiles.Reloader.Certificate`: the pair whose names hold the SNI name exactly, else the
first pair a wildcard covers, else the first pair; a pair of another endpoint is never in the set. The `tls`
readiness check covers every endpoint listener. Rotation and the failed-rotation counter are those of
[tls.md](tls.md); the position of a pair in `tls.certificates` is the last path segment in the chart's mount
(`…/endpoints/<name>/<n>/tls.crt`), and `name` in the TLS series is that path. Which client certificates the listener admits:
[tls.md](tls.md#who-a-client-certificate-admits).

## Observability

| Signal | Content |
|---|---|
| `quader_http_requests_total`, `…_duration_seconds`, `…_in_flight` | label `endpoint`, bounded by the configured names (`WithEndpointNames`); a name outside folds into `_other`; ops series carry the empty value |
| `quader_endpoint_listener_up`, `…_misdirected_total`, `…_forwarded_host_ignored_total` | per `endpoint`, exported at 0 from the start |
| request log | `endpoint` (null on the ops listener) and `host` (the effective host, at most 255 bytes) |
| spans | `quader.endpoint` |
| `quader_endpoint_credentials_refused_total` | per `endpoint` and `reason` (`token_type`, `token_binding`, `anonymous`), exported at 0 |
| `quader_exposure_hidden_total` | per `endpoint` and `kind` (`request`, `item`); the decision point's registry, bounded by the configured names |
| `quader_exposure_rules` | enabled rules per configured endpoint in the installed grant index; aggregate with `max` |
| `quader_ratelimit_decisions_total`, `quader_ratelimit_fallback` | the limiter `endpoint_<class>` of each class (R-ARCH-034) |
| audit | the column `endpoint` of every event recorded during a request: `authz.denied` (reason `deny.exposure`, `deny.endpoint_read_only`), `token.rejected` (reason `endpoint_not_accepted`), `endpoint.exposure.*` |
| `quader_endpoint_cache_fill_refused_total` | per `endpoint`: upstream contacts the endpoint's `cache_fill: false` prevented (R-EP-019); registered by the remote engine ([metrics.go](../../internal/proxy/metrics.go)), counted there and by the virtual engine through `FillRefused` |

## Chart

See [helm-chart.md](helm-chart.md#endpoints).

## Tests

| Tier | Where | Proves |
|---|---|---|
| unit | [endpoint_test.go](../../internal/httpserver/endpoint_test.go), [endpoints_test.go](../../internal/config/endpoints_test.go) | identity table (every combination of listener, `Host`, forwarded host, peer), 421, wildcard, base URL, per-endpoint in-flight bulkhead, surface and route table per endpoint, `/.well-known/`, host roots, SNI, rotation, client CA |
| app | [endpoints_test.go](../../internal/app/endpoints_test.go) | two endpoints on one replica, log and metrics endpoint, pools and roles, bind failure names the endpoint, SNI and rotation on a running app |
| integration | [test/integration/server/endpoints_test.go](../../test/integration/server/endpoints_test.go) | the real binary on the TLS stack: both listeners, 421, forwarded hosts, log and metrics, surface bodies, host roots, SNI incl. wildcard, rotation within `reload_interval` + 1 s and a broken rotation |
| chart | [test/chart/endpoints_test.go](../../test/chart/endpoints_test.go) | Services, Ingresses, NetworkPolicies, pool, mounts, config block, validation failures, notes |
| architecture | [internal/archtest](../../internal/archtest) | only `internal/httpserver` sets the endpoint; only `internal/authz` and `internal/api/edge` build or edit a `Subject` (R-EP-013) |
| unit | [subject_test.go](../../internal/api/edge/subject_test.go), [decider_test.go](../../internal/authz/decider_test.go) | `edge.SubjectFrom` takes the listener's endpoint (`TestR_EP_013_TheSubjectCarriesTheListenersEndpoint`); a decision on a detached context, in a collapsed flight and in a fan-out keeps its ceiling (`TestR_EP_013_ADecisionOnADetachedContextKeepsTheCeiling`); the audit endpoint is the subject's |
| unit | [exposure_test.go](../../internal/authz/exposure_test.go) | rule matching (paths, exclude inside a rule, rules add up, disabled, repository level, the R-EP-012 version fixture on a test versioning), the reasons of the dry run, the fingerprint, the ceiling in `Decide` for every subject (administrator, local administrator, anonymous, missing and `requireAuthentication` repositories, virtual and addressed members, writes, an unconfigured endpoint), the context endpoint, mode `all` equal to default, `Readable`, the metrics, a rule change through the index, validation codes and journal entries, the cost of 1,000 rules (`TestR_EP_013_CeilingPerformance`: allocations and median per change, the p99 in the CPU time of the deciding thread with `QUADER_PERF_GATE=1` in `make test-performance`; `BenchmarkCeilingDecide` reports `-benchmem`; [Q-ARCH-250](../spec/architecture.md#q-arch-250--a-p99-bound-in-microseconds-is-a-nightly-gate-and-the-per-change-test-asserts-allocations-and-the-median), [Q-EP-65](../spec/endpoints.md#q-ep-65--the-tail-of-r-ep-013-is-measured-in-the-cpu-time-of-the-deciding-thread)) |
| unit | [endpoint_rules_test.go](../../internal/auth/endpoint_rules_test.go), [exposure_test.go](../../internal/app/exposure_test.go), [endpoints_auth_test.go](../../internal/config/endpoints_auth_test.go) | type refusal without a lookup, binding refusals after one, the refusal hook, the cookie without `ui`; the rules from the configuration; stage 7 keeps the request path and leaves the endpoint to the subject; an empty `token_types` stops start-up |
| unit | [endpoint_ratelimit_test.go](../../internal/api/v1/endpoint_ratelimit_test.go) | the limiter name, 429 with the class fields, separate budgets per token and endpoint, key `address`, the fallback share |
| unit, chart, integration | the client certificates of R-EP-010 item 5 and the passthrough of R-EP-008 | [clamav.md](clamav.md#tests) lists them (`TestR_CLAMAV_010_*`, the chart's `R-EP-008 Q-EP-96` case, the area `malware`) |
| integration | [test/integration/endpoints](../../test/integration/endpoints) | E1.14 with three in-process replicas behind a dispatcher, Valkey running and unreachable: a PAT refused while `api_token` is locked (no query), a bound SAT on `customers` and 401 on default, R-EP-005 with a credential, a rule created, narrowed and deleted through the API on every replica within the bound and at once with `Quader-Authz-Min-Epoch`, hidden equal to missing, the bound administrator, the audit events with their journal rows, 1,000 requests of one token; the convention suite (`RunContract`) on the rules, the endpoint list with an inert name, filters, validation, the dry run with a draft, an auditor, every answer validated against the document |
| unit | [exposure_test.go](../../internal/authz/exposure_test.go), [dispatcher_test.go](../../internal/api/dispatch/dispatcher_test.go), [exposure_test.go](../../internal/virtual/exposure_test.go), [fillrefused_test.go](../../internal/proxy/fillrefused_test.go) | the view on the R-EP-012 fixture against the ceiling's decisions and its fail-closed cases (`TestR_EP_018_ExposureView`); the facts carry the view and the fingerprint of one ceiling (`TestR_EP_018_TheEndpointFactsCarryTheView`); a member's failure names only the addressed repository (`TestR_EP_018_AFailureNamesOnlyTheAddressedRepository`); the members the virtual engine does not ask are counted for the endpoint and not for a subject's missing right (`TestR_EP_019_TheVirtualEngineCountsTheMembersItDoesNotAsk`, `TestR_EP_019_FillRefusedCountsTheEndpoint`) |
| integration | [formats_test.go](../../test/integration/endpoints/formats_test.go), [cachefill_test.go](../../test/integration/endpoints/cachefill_test.go) | R-EP-018 with a test format without the adapter (`opaque`): 404 on `customers` byte-identical to a missing repository for a bound SAT and a bound administrator, 403 on a write, 422 with the reason `not_for_kind` for a rule; npm's rules accepted, its strict range check, the dry run on npm versions. R-EP-019 through the dispatcher, the Host's populate check and the remote engine with a counting upstream and a test format with a remote class (`relay`): no upstream request and `403 populate_not_permitted` on `customers`, counted; the fill through default; `customers` served from the cache; a fill on an endpoint with `cache_fill: true` |
| integration | [test/integration/npm/exposure_test.go](../../test/integration/npm/exposure_test.go) | R-NPM-048 on the R-EP-012 fixture (a local `npm-customers`): the versions and tags of the full and abbreviated document on `customers` and on default, every URL on the endpoint's host and no trace of the default endpoint's, the ETag per endpoint, hidden versions, tags, tarballs and packages byte-identical to missing ones, `latest` moved to a hidden version on default, the read of a write and the writes refused; a rule change answers a conditional request with the earlier ETag with `200` and the new list on each of three replicas, which shared the validator before |

The `/files/` routes belong to the files area; the integration tests register a stand-in route through `app.Options.Extra`
that decides exactly as the contract says (`edge.SubjectFrom`, `Decide`, `authz.NotFound` for a
missing file). Once the files area is merged, the same assertions run against its route.

## Extension checklists

**A new route family.** Add the constant to `config.Surfaces`, the case to `FamilyOf`, the row to the table in
[spec/endpoints.md](../spec/endpoints.md) R-EP-005, and the family to `values.schema.json` (`surface` enum).

**A new token type an endpoint can accept.** Add it to `tokenTypes` of [endpoints.go](../../internal/config/endpoints.go) and to both
`tokenTypes` enums of `values.schema.json`; `TestR_EP_010_TheChartNamesEveryTokenTypeAnEndpointAccepts` compares them.

**A new per-endpoint setting.** Add the key to `config.Endpoint` (a pointer when zero is a valid value), its default to
`resolveEndpoint`, its check to `validateEndpoints`, its field to `httpserver.Endpoint`/`NewEndpoint`, the chart key to
`quader.endpoint` and `quader.endpointsConfig` (and `values.schema.json`), and regenerate the schema with `go generate
./internal/config/...`.

**A format that needs a host root.** Declare the path in `catalog.Facts.BoundPaths` and give the format a GET route of that template
([formats.md](formats.md#a-path-at-the-root-of-a-bound-host)); the dispatcher mounts it, reads the binding for the format and hands the
path to `CheckRouter` as its host-root list (the fourth parameter; the second and third are the registry's patterns and uncleaned
prefixes below `/v2/`, which only `registry.Enforcer.Mount` produces, and each list exempts only below its own prefix).

**A content route (files, a format).** Take the subject with `edge.SubjectFrom(r)` and decide with it, so the endpoint's
ceiling applies without the route naming it; never build or edit a `Subject` (the architecture test refuses it). Take the
request's index once (`edge.Begin`, [access.go](../../internal/api/edge/access.go)) and decide with the holder. Put the
addressed repository into `Coordinate.Addressed` when deciding a member of a virtual repository, the version into
`Coordinate.Version`; answer a missing item with `authz.NotFound()`; list with `Readable`.

**A format that can be served under exposure rules.**
1. Return an `ExposureAdapter` from `Exposure()` ([exposure.go](../../internal/formats/exposure.go)): `Dimensions`, `ValidateRange`
   and `InRange`; which version is a pre-release is the view adapter's `Prerelease`, so a format whose rules narrow versions has a view
   adapter, and `CatalogEntry` composes the `catalog.Versioning` of both (Q-API-433); the filter of a merged or rewritten document is the format's own function
   over `rq.Endpoint.Exposure`, not a method of the adapter (Q-ARCH-257). A format that asks the view about a version in another form than
   its `Descriptor.VersionCanon` declares that form in `ExposureDimensions.VersionCanon` (Cargo), or a rule cannot name such a version
   (`catalog.Entry.RuleVersions`, Q-EP-69). `formats.Register` puts the facts into the
   catalog, which `NewExposureCeiling` and `ExposureServiceOptions.Ceiling` read (`exposureCeiling` in
   [wire_exposure.go](../../internal/app/wire_exposure.go)). The adapter is the format's own value; a memo it keeps is a field
   of the format, never a package variable (archtest state rule).
2. Filter every document that lists versions, files or tags with `rq.Endpoint.Exposure` (nil: nothing to filter; an endpoint
   with `Rules` and no view exposes nothing), after the merge and the rewrite, before compression, and answer "nothing
   exposed" with the format's `404` of a missing resource.
3. Key every rendition and validator of a filtered document with `rq.Endpoint.Name` and `rq.Endpoint.ExposureFingerprint`.
4. Decide a hidden version before any lookup, refuse a read that prepares a write with `403 endpoint_read_only`, and name no
   member in a header or a body where `rq.Endpoint.Rules` is set.
5. Give the kit's `Exposure` fixture the local documents and the version they hide (`Documents`, `Hidden`), and one `Merge` case a
   hidden version (`MergeCase.Hidden`, the further documents of the same merge in `MergeCase.Documents`, a `Seed` for a read that walks
   its members): kit check 35 serves them, and the `Delivery` fixture's remote documents, on an endpoint with a rule; a remote document
   that names `Delivery.Refused` where it names no version (a page's bounds) goes into `Exposure.Remote`. Every document
   that lists versions goes into one of these fixtures; one that does not is H-295.
6. A layout that stores content under a digest implements `formats.PathExposer`, or `/files/` and the items operations serve what the
   protocol hides (Q-EP-119). For any other layout the core hides a stored file whose path names no version (Q-EP-78360): `Classify` names
   the version of every file that is of one, whole and as its path writes it, or says `VersionInRow` where the path holds no version and the
   stored row names it; a format whose file names leave a part of the version out answers for its stored paths itself (`PathExposer`). The format gets its rows in
   [exposed_files_test.go](../../internal/formats/all/exposed_files_test.go), which fails without them.
   Test it on the R-EP-012 fixture in its integration area ([npm's](../../test/integration/npm/exposure_test.go) is the model).
   Still open for every format: listing a package's stored versions in the dry run (R-EP-016).
