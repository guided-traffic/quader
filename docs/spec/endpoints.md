# Endpoints

Status: built. The M0 parts are implemented: listeners and identification by listener, the host set with `421`, the
surface per listener, TLS per endpoint, the chart rendering, and the metrics, logs and spans that carry the endpoint. The M1
parts are implemented: the credential rules per endpoint, endpoint-bound tokens, exposure rules as the ceiling of the
decision point, the rate-limit class, the management API of R-EP-016 and the screen of R-EP-017.
Metadata filtering and the cache-fill policy (R-EP-018, R-EP-019) are implemented with npm. The client certificate as a credential (R-EP-010
item 5, `auth.client_certificates`) and the chart's `ingress.tlsPassthrough` (R-EP-008, Q-EP-96) are implemented for the ClamAV
installations ([formats/clamav.md](formats/clamav.md) R-CLAMAV-010). The journal replay of R-EP-020 is
implemented: the handler and the comparator in `internal/authz/journal_replay_exposure.go`, run by the replayer of the revocation
journal.

This page specifies endpoints: the named network entry points through which clients reach Quader,
and what each of them may serve. It covers:

- the endpoint model and its configuration: one client listener per endpoint, an optional web pool,
  hosts (exact names and at most one wildcard), a base URL for URL generation, and TLS certificates
  chosen by SNI, wildcard certificates included;
- how the endpoint of a request is identified (by the listener, never by `Host`), the host
  allowlist with `421 Misdirected Request`, and forwarded hosts;
- the route families an endpoint serves (its surface), the credentials it accepts, and tokens bound
  to endpoints;
- host-root binding of a host to one repository, the mechanism for clients that cannot use a path
  (Docker Engine mirrors, Terraform discovery), reserved in the MVP and used by later formats, and
  the rule that path-based routing stays the default;
- exposure rules: which repositories, packages and versions an endpoint makes retrievable, stored
  in PostgreSQL and applied as a hard ceiling in the one authorization decision point, with their
  API and screen;
- package metadata on an endpoint: filtered documents, URLs on the endpoint's base URL, cache keys,
  and cache fill from upstreams;
- rate limits, observability, chart rendering, and what a restore does to exposure changes.

The default endpoint is the client listener on port 8080 that every other page describes (INV-6).
An installation that configures no further endpoint behaves exactly as those pages specify; every
rule on this page that changes behaviour names the setting that switches it on.

| Topic | Owner |
|---|---|
| Listener mechanics, the middleware chain, client address, TLS reloader, format contract | [architecture.md](architecture.md) R-ARCH-005, R-ARCH-006, R-ARCH-008, R-ARCH-035 |
| Base URL rules of the default endpoint, metric and log conventions, audit storage, configuration loading | [operations-and-observability.md](operations-and-observability.md) R-OPS-005, R-OPS-007, R-OPS-010, R-OPS-015, R-OPS-028 |
| Credential stage, token scope structure, token creation | [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-001, R-AUTH-024, R-AUTH-027 |
| Decision point, grants, scope ceiling, denial responses, the pattern syntax | [authorization.md](authorization.md) R-AUTHZ-005, R-AUTHZ-013, R-AUTHZ-015, R-AUTHZ-016; [storage.md](storage.md) Q-STOR-9 |
| Virtual resolution, cache fill, URL rewriting, merged-metadata cache | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-019, R-REPO-020, R-REPO-025, R-REPO-043 |
| Filtering of npm and NuGet documents | [formats/npm.md](formats/npm.md) R-NPM-048, [formats/nuget.md](formats/nuget.md) R-NUGET-034 |
| Chart resources, TLS wiring, NetworkPolicies, pools, the local profile | [ha-and-helm.md](ha-and-helm.md) R-HA-028, R-HA-037, R-HA-042, R-HA-051, R-HA-062, R-HA-063 |
| Revocation journal | [ha-and-helm.md](ha-and-helm.md) R-HA-054, [authorization.md](authorization.md) R-AUTHZ-031 |
| Management API conventions, UI shell and route map | [api-and-ui.md](api-and-ui.md) |

Covers: this page draws on [ha-and-deployment.md](../features/ha-and-deployment.md) (HA-021,
HA-025, HA-027, HA-038 to HA-040), [operations-and-monitoring.md](../features/operations-and-monitoring.md)
(OPS-012, OPS-019, OPS-051, OPS-052), [artifacts.md](../features/artifacts.md) (ART-043),
[identity-and-access.md](../features/identity-and-access.md) (IAM-032),
[access-tokens.md](../features/access-tokens.md) (TOK-007),
[beyond-baseline.md](../features/beyond-baseline.md) (BEYOND-030) and
[formats/docker.md](../features/formats/docker.md) (PKG-DOCKER-007). Exposure rules per endpoint
have no catalog entry; those requirements are `quader-only`.

<details>
<summary>Facts this page relies on, and how they were verified (2026-10-29)</summary>

| Fact | Verified by |
|---|---|
| `421 Misdirected Request` tells a client that the server is not configured to answer for the request's target and that it may retry on a new connection; HTTP/2 lets a client reuse one connection for several hosts that its certificate covers. | [RFC 9110 §15.5.20](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.20), [RFC 9113 §9.1.1](https://www.rfc-editor.org/rfc/rfc9113#section-9.1.1) |
| A wildcard name `*.example.com` in a certificate matches exactly one left-most label, never the bare domain and never two labels. | [RFC 6125 §6.4.3](https://www.rfc-editor.org/rfc/rfc6125#section-6.4.3) |
| A Kubernetes Ingress rule may carry a wildcard host `*.example.com` that matches one DNS label; an HTTPRoute hostname may carry a leading wildcard label. | [Ingress](https://kubernetes.io/docs/concepts/services-networking/ingress/#hostname-wildcards), [HTTPRoute hostnames](https://gateway-api.sigs.k8s.io/reference/spec/#gateway.networking.k8s.io/v1.HTTPRouteSpec) |
| Go's `tls.Config.GetCertificate` is called per handshake with the client's SNI value, so a listener can choose among several certificates without a restart. | `go doc crypto/tls.Config` with go1.27.3 |
| The spec already reserves `/v2/` for OCI with the repository key as first segment (Q-HA-4), lists subdomain routing as an OCI option (R-HA-041), and plans a second origin for content (R-ARCH-029). | [ha-and-helm.md](ha-and-helm.md), [architecture.md](architecture.md) |

Not verified on this page, and this is the gap: the client behaviour in the table of
[Host roots and wildcard hosts](#host-roots-and-wildcard-hosts) for formats other than npm and
NuGet (Docker Engine refusing a mirror URL with a path, containerd's `override_path`, Terraform's
discovery at the host root, path support of the other clients) comes from the owner request's
analysis and the clients' documentation it cites; each format page re-checks it before it relies on
it. Name resolution of `*.localhost` on developer machines is not assumed: the local profile's tests
pass `--resolve`.

</details>

## Terms

| Term | Meaning on this page |
|---|---|
| Endpoint | A named client entry point: one listener with its hosts, base URL, certificates, surface, accepted credentials, exposure mode, cache-fill policy and rate-limit class (R-EP-001). |
| Default endpoint | The endpoint `default`: the listener `server.listen` with `server.base_url`. It exists in every installation. |
| Further endpoint | Every endpoint other than `default`. |
| Effective host | The host a request is checked and answered for: its own `Host` or `:authority`, or a forwarded host within the endpoint's host set (R-EP-003). |
| Response base URL | The origin every absolute URL of one response is built from (R-EP-003). |
| Surface | The route families an endpoint serves (R-EP-005). |
| Exposure mode | `all`: no ceiling. `rules`: deny by default; only what an exposure rule admits is retrievable (R-EP-012). |
| Exposure rule | A row that admits content of one repository on one endpoint, narrowed by package, path, version and tag patterns (R-EP-012). |
| Addressed repository | The repository a client names in its request URL, or the one a host-root binding names, whatever members resolution consults afterwards. |
| Exposure fingerprint | SHA-256 over the endpoint's mode and the ID, revision and `enabled` flag of every rule of that endpoint for the addressed repository; empty where the listener's endpoint does not restrict (mode `all`, the built-in `scan`), so every such endpoint shares one rendition (R-EP-018). |
| Host-root binding | A host of an endpoint whose root belongs to one repository (R-EP-006). |
| Host label | The label a wildcard host matched (`docker-all` in `docker-all.registry.example.com`). It names no repository ([Q-EP-76](#q-ep-76--a-host-root-binds-a-repository-by-project-and-key-and-the-label-binding-goes)). |

```text
      internal clients, browsers, CI jobs                        customers
               │ https://quader.example.com                         │ https://packages.example.com
     ┌─────────▼──────────┐                              ┌─────────▼──────────┐
     │ Ingress <fullname> │  ingress class A             │ Ingress            │  ingress class B, own hosts,
     │                    │                              │ <fullname>-ep-     │  own TLS Secret, wildcard
     └─────────┬──────────┘                              │ customers          │  host optional
               │ Service <fullname>:8080                 └─────────┬──────────┘
               │                                                   │ Service <fullname>-ep-customers:8443
     ┌─────────▼──────────────────────┐                  ┌─────────▼──────────────────────┐
     │ web pods, listener :8080       │                  │ pool pods (optional), :8443    │
     │ endpoint default               │                  │ endpoint customers             │
     │ surface: ui api ci_exchange    │                  │ surface: packages              │
     │          scim packages files   │                  │ credentials: bound SAT tokens  │
     │ exposure: all, cache fill: on  │                  │ exposure: rules, cache fill:   │
     └─────────┬──────────────────────┘                  │ off, rate-limit class external │
               │                                         └─────────┬──────────────────────┘
               └────────────── one decision point (R-AUTHZ-015) ───┘
                  effective = grants ∩ token scope ∩ exposure(endpoint of the listener)
```

## Endpoint model

### R-EP-001 · Endpoints and their configuration
Priority: **MVP** · Covers: HA-021

An endpoint is named and configured in the file (INV-15, Q-EP-2). Changing an endpoint is a
configuration change and therefore a rolling restart (R-OPS-028); exposure rules, which change at
runtime, live in PostgreSQL (R-EP-012).

- **Names** match `^[a-z][a-z0-9-]{0,19}$`. The name is a metric label value, a token binding, the
  key of exposure rules and part of chart object names (R-EP-008). `default` names the default
  endpoint. `scan` is reserved for the scan listener of `packages` (R-EP-002,
  [architecture.md](architecture.md) R-ARCH-037): an entry `server.endpoints.scan` stops startup with an error that names the
  key. At most 16 further endpoints may be configured, so the `endpoint` label stays bounded.
- **The default endpoint always exists.** Its listener is `server.listen`, its base URL
  `server.base_url` with `server.additional_base_urls` (R-OPS-005), its in-flight limit
  `server.max_in_flight` and its certificate pair `server.tls` (R-ARCH-035). The entry
  `server.endpoints.default` is optional and may set only `hosts`, `wildcard_host`, `host_roots`,
  `surface`, `auth`, `exposure`, `cache_fill`, `rate_limit_class` and `replica_header`. Any other key there stops startup with an error that names the `server` key
  that owns the value.
- **A further endpoint** MUST set `listen` and `base_url`. Every other key has the default shown
  below, which differs from the default endpoint's where a further endpoint is meant for an
  audience outside the organization (Q-EP-5, Q-EP-10).
- **Startup validation.** Each of these stops startup with an error that names the keys, and every
  violation is reported in one pass (R-OPS-028):
  - two listeners on the same port, among `server.listen`, `server.ops_listen` and every endpoint's
    `listen`;
  - a `base_url` that breaks the origin rule of R-OPS-005 (a scheme, a host and an optional port,
    nothing else); a further endpoint with an `http` base URL on a host other than a loopback name
    starts with a warning;
  - a host in the host sets of two endpoints, an exact host of one endpoint that the wildcard host
    of another matches, or two endpoints with the same wildcard host (R-EP-003);
  - an endpoint host equal to the host of `server.content_base_url`
    ([architecture.md](architecture.md) R-ARCH-029);
  - a `surface` that is empty, names an unknown family, or lists `ui` on a further endpoint
    (R-EP-005);
  - a `rate_limit_class` that names no entry of `server.endpoint_rate_limits` (R-EP-015);
  - an empty `auth.token_types` list (R-EP-010,
    [Q-EP-23](#q-ep-23--an-empty-list-of-accepted-token-types));
  - `auth.client_certificates: true` on the default endpoint, on a further endpoint without `tls.client_ca_file`, or with
    `auth.anonymous: true` (R-EP-010, [formats/clamav.md](formats/clamav.md) R-CLAMAV-010);
  - `tls.client_dns_names` or `tls.client_crl_file` without `tls.client_ca_file`, more than 20 patterns, or an invalid one (R-ARCH-035);
  - an invalid wildcard host or host-root binding (R-EP-003, R-EP-006);
  - a `pool` that does not match the endpoint name syntax.

```yaml
server:
  listen: ":8080"                         # default (proposed): the default endpoint's listener (INV-6)
  endpoints: {}                           # default (proposed): only the default endpoint
  # endpoints:
  #   customers:                          # example: endpoint name
  #     listen: ":8443"                   # example; required; a port of its own
  #     base_url: https://packages.example.com   # example; required; an origin (R-OPS-005)
  #     ui_base_url: https://quader.example.com  # default (proposed): server.base_url; "" names no page (R-EP-005, Q-EP-112)
  #     hosts: []                         # default (proposed): only the host of base_url (R-EP-003); example [packages.example.com, pkgs.example.org]
  #     wildcard_host: ""                 # default (proposed): none; example "*.packages.example.com" (R-EP-003)
  #     host_roots: {}                    # default (proposed); example {mirror.example.com: web/docker-hub} (R-EP-006)
  #     trusted_proxies: []               # default (proposed): [] = server.trusted_proxies; example ["10.43.0.0/16"] (R-EP-003)
  #     pool: ""                          # default (proposed): "" = served by the main web Deployment; example ep-customers (R-EP-002)
  #     max_in_flight: 1024               # default (proposed), per replica (R-EP-002)
  #     tls:
  #       certificates: []                # default (proposed): [] = the pair of server.tls (R-EP-004)
  #       # - {cert_file: /var/run/secrets/quader/endpoints/customers/0/tls.crt, key_file: /var/run/secrets/quader/endpoints/customers/0/tls.key}   # example
  #       client_ca_file: ""              # default (proposed): no client certificates (R-EP-004)
  #       client_dns_names: []            # default: every certificate of the CAs; example ["*.hosts.example.com"] (R-EP-004)
  #       client_crl_file: ""             # default: no revocation list is read; example /var/run/secrets/quader/endpoints/customers/client-crl/ca.crl (R-EP-004)
  #     surface: [packages]               # default (proposed) for a further endpoint (R-EP-005)
  #     auth:
  #       token_types: [sat]              # default (proposed) for a further endpoint (R-EP-010)
  #       bound_tokens_only: true         # default (proposed) for a further endpoint (R-EP-010, R-EP-011)
  #       anonymous: false                # default (proposed) for a further endpoint (R-EP-010)
  #       client_certificates: false      # default (proposed): a verified client certificate is no credential; true needs tls.client_ca_file (R-EP-010)
  #     exposure: rules                   # default (proposed) for a further endpoint: rules | all (R-EP-012)
  #     cache_fill: false                 # default (proposed) for a further endpoint (R-EP-019)
  #     rate_limit_class: external        # default (proposed) for a further endpoint (R-EP-015)
  #     replica_header: never             # default (proposed) for a further endpoint: authenticated | always | never (R-EP-009)
  #   default:                            # optional; only the keys below
  #     hosts: []                         # default (proposed): no host check, R-OPS-005 unchanged
  #     wildcard_host: ""                 # default (proposed)
  #     host_roots: {}                    # default (proposed)
  #     surface: [ui, api, ci_exchange, scim, packages, files]   # default (proposed)
  #     auth: {token_types: [pat, sat, cit, lnk, olk], bound_tokens_only: false, anonymous: true}   # default (proposed); anonymous: true lets the visibility levels decide (R-AUTH-037) and makes `public` available (R-AUTHZ-033); false: nothing is read or written without a credential, people still sign in
  #     exposure: all                     # default (proposed)
  #     cache_fill: true                  # default (proposed)
  #     rate_limit_class: ""              # default (proposed): no endpoint class
  #     replica_header: authenticated     # default (proposed): the value of server.replica_header (R-OPS-002)
  endpoint_rate_limits:                   # R-EP-015
    external: {requests_per_second: 200, burst: 4000, key: principal}   # default (proposed): the request figures of the profile Standard (Q-EP-6670)
```

The keys belong to the section `server` and are owned by this page
([operations-and-observability.md](operations-and-observability.md) R-OPS-028). Lists and maps
arrive through the environment as JSON (`QUADER_SERVER_ENDPOINTS`), like every other list. The JSON Schema names every key of an
entry with its type and description and refuses an unknown one, as the loader does
([ADR-674](../decisions.md#adr-674--the-configurations-json-schema-names-the-keys-of-a-maps-entries)).

Acceptance criteria:

- With the `customers` example set, `quader admin config validate` prints `server.endpoints` as one row whose value is the
  map as one JSON value, with its source; the defaults of a further endpoint are in that value
  ([Q-EP-16](#q-ep-16--rendering-of-the-endpoint-map-and-of-the-pool-values)).
- `listen: ":8080"` for `customers` stops startup and names `server.endpoints.customers.listen` and
  `server.listen`. `server.endpoints.default.listen` stops startup and names `server.listen`.
- A host listed by `customers` and by `partners`, or `packages.example.com` listed by `customers`
  while `partners` has `wildcard_host: "*.example.com"`, stops startup and names both endpoints.
- `server.endpoints.Customers`, a 17th further endpoint, and `rate_limit_class: nope` each stop
  startup with an error that names the key.

### R-EP-002 · Endpoint identity comes from the listener
Priority: **MVP** · Covers: quader-only

- **One listener per endpoint.** Every endpoint has its own `net.Listener` and `http.Server`, its own
  ServeMux built from its surface (R-EP-005) through the one registration wrapper of R-ARCH-005,
  and its own instance of the middleware chain, constructed with the endpoint bound. Middleware
  step 1 places the endpoint in the request context (`endpoint.From(ctx)`: an immutable snapshot of
  name, hosts, surface, credential rules, exposure mode, cache-fill policy and rate-limit class).
  Nothing else sets or changes it.
- **Never from request data.** The endpoint is the one whose listener accepted the TCP connection.
  It MUST NOT be derived from `Host`, `:authority`, the TLS server name, `Forwarded`,
  `X-Forwarded-*`, a path prefix or any other part of the request (Q-EP-1). Request data only
  selects among the endpoint's own hosts (R-EP-003). A client that reaches a listener therefore
  gets that endpoint's surface, credential rules and exposure, whatever headers it sends.
- **Connection reuse.** An HTTP/2 client may send a request for another host on a connection it
  holds. The endpoint stays the connection's, and the host check answers `421` (R-EP-003), so the
  client opens a new connection to the right endpoint.
- **Which process opens which listener.** A process of a client-serving role (`api`, `packages`, or `web`, which
  serves both) opens the client listeners of the endpoints of its pool whose surface holds at least one family of its
  role ([architecture.md](architecture.md) Q-ARCH-298), each with only those families: the endpoints whose `pool`
  equals the process's pool name, read from the reserved variable `QUADER_POOL_NAME`
  ([operations-and-observability.md](operations-and-observability.md) R-OPS-028), which is empty for a role's main
  Deployment. A process in a pool that no endpoint names (a path pool of [ha-and-helm.md](ha-and-helm.md) R-HA-062)
  serves the endpoints without a pool, like the main Deployment of its role. A `worker` process opens no client listener.
  The development role `all` opens every listener. Every process opens the ops listener as before. The rule is `servesEndpoint` in
  [internal/app/wire_endpoints.go](../../internal/app/wire_endpoints.go): an `api` process opens no endpoint whose surface is
  `packages` alone, a `packages` process none whose surface holds `api`, `ci_exchange` and `scim` alone. On the endpoint `customers` with
  the surface `[packages, files, api]` both main Deployments open `:8443`, each with its own families only (`api` serves `api`,
  `packages` serves `packages` and `files`). The development roles `web` and `all`, which the chart never renders, serve every family.
- **The scan listener** ([architecture.md](architecture.md) R-ARCH-037, ADR-212). A `packages` process, and `all`
  and `web`, opens one more listener on `server.scan_listen` when it is set (the chart sets `:8082` on the main `packages` Deployment while
  the image scanning or the malware scanning is on, never on a pool). Its endpoint is the reserved `scan`: built in, never configured, with the surface
  `[packages]`, no host check (no `421`), no rate-limit class of R-EP-015, its own in-flight bound of 64, no exposure rules, the cache-fill
  policy `false`, and the credential rules of R-EP-010 below. It serves `server.tls.certificates` and requires a client certificate that
  chains to `server.internal_tls.ca_file` (R-ARCH-038). It is bound before readiness and drained like every listener; the route-table test
  runs over its ServeMux too. Its series carry `endpoint="scan"`.
- **Lifecycle.** A client-serving process binds every listener it opens before it reports ready; a
  listener that cannot bind stops startup and names the endpoint. Shutdown drains every client
  listener with the same readiness flip, drain delay and in-flight completion
  ([architecture.md](architecture.md) R-ARCH-024).
- **A bulkhead per endpoint.** The in-flight limit of R-ARCH-005 step 4 counts per endpoint:
  `server.max_in_flight` for the default endpoint, `max_in_flight` for each further endpoint. Load
  on one endpoint cannot use up the slots of another on the same replica.
- Handlers, formats and the core read the endpoint only from the request context. Background jobs
  have no endpoint; a job that builds a URL uses the default endpoint's base URL.
- The route-table test of R-ARCH-005 runs over the ServeMux of every endpoint.

Acceptance criteria:

- Endpoints `default` (`:8080`) and `customers` (`:8443`, base URL `https://packages.example.com`).
  `curl --resolve packages.example.com:8080:127.0.0.1 https://packages.example.com:8080/api/v1/system/ping`
  is logged with `"endpoint":"default"`, never with `customers`.
  `curl --resolve quader.example.com:8443:127.0.0.1 https://quader.example.com:8443/api/npm/web/npm-all/`
  answers `421` from `customers`.
- A table test sends every combination of listener, `Host`, server name and forwarded host of a
  fixture to the server and asserts that the endpoint in the request context is always the
  listener's. R-ARCH-006's source check (no `Host` or forwarded header read outside
  `internal/httpserver`) still passes, and an architecture test fails when a package other than
  `internal/httpserver` constructs an endpoint snapshot.
- A process with `QUADER_POOL_NAME=ep-customers` and `customers` assigned to that pool listens on
  `:8443` and `:8081` only; `ss -ltn` in its pod shows no `:8080`. A main `packages` pod shows `:8080`
  and `:8081` only. With `customers` on `surface: [packages]` and no pool, a main `api` pod shows no `:8443`; with
  `surface: [packages, files, api]`, both main Deployments show `:8443`, and on the `api` pod
  `GET https://packages.example.com:8443/api/npm/web/npm-customers/` answers the `404` problem while
  `GET /api/v1/repositories` there reaches the handler.
- With `max_in_flight: 1` on `customers` and one slow request holding it, a second request on
  `customers` answers `503` `server_busy`, while a request on `:8080` answers `200`.

### R-EP-003 · Hosts of an endpoint: allowlist, 421 and the response base URL
Priority: **MVP** · Covers: OPS-051, OPS-052, HA-025

- **Host set.** An endpoint's host set is the host of its `base_url`, every entry of `hosts` (DNS
  names, compared lower-cased, without a port) and its `wildcard_host`. The default endpoint's set
  also holds the hosts of `server.additional_base_urls`.
- **Wildcard host (Q-EP-6).** At most one per endpoint, in the form `*.<domain>` where `<domain>`
  has at least two labels. It matches a host with exactly one more left-most label, as a wildcard
  certificate does: `*.registry.example.com` matches `docker-all.registry.example.com`, not
  `registry.example.com` and not `a.b.registry.example.com`. A wildcard host widens the host set
  only; it binds no repository ([Q-EP-76](#q-ep-76--a-host-root-binds-a-repository-by-project-and-key-and-the-label-binding-goes)).
- **Effective host.** The request's `:authority` or `Host`, lower-cased and without its port. When
  the TCP peer lies in the endpoint's trusted proxies (`trusted_proxies`, else
  `server.trusted_proxies`) and the request carries a forwarded host in the one header family that
  `server.forwarded_header` selects (`host=` of `Forwarded`, [RFC 7239](https://www.rfc-editor.org/rfc/rfc7239), or
  `X-Forwarded-Host`; [Q-EP-15](#q-ep-15--which-forwarded-host-counts-on-an-endpoint)), the forwarded
  host is the effective host if it lies in the endpoint's host set. The other family is never read,
  not even as a fallback. A forwarded host outside the set is ignored for the check and for URL
  generation, and counted in `quader_endpoint_forwarded_host_ignored_total{endpoint}`.
- **Host check.** A further endpoint always checks; the default endpoint checks only when its
  `hosts` or `wildcard_host` is configured. A checking endpoint answers a request whose effective
  host is not in its host set, an empty host or an IP literal with `421 Misdirected Request`
  ([RFC 9110 §15.5.20](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.20)) and the problem
  code `misdirected_request`. The check runs at middleware step 5 of R-ARCH-005, after the
  in-flight limit and before authentication, rate limits and routing. Its answer does not depend
  on the path, so it reveals nothing about content.
- **Default endpoint without configured hosts.** No check: R-OPS-005 applies unchanged, including
  its fallback of an unlisted host to `server.base_url`.
- **Response base URL.** For a request on endpoint E with effective host h in E's set:
  - h is the host of E's `base_url`: that base URL;
  - h is the host of a `server.additional_base_urls` entry (default endpoint): that entry;
  - h is another exact host of E, or matches E's wildcard host: `<scheme of E's base_url>://h`,
    with the port of E's `base_url` when it has one.

  For the default endpoint without configured hosts the rule of R-OPS-005 applies. Middleware
  step 5 places the response base URL in the request context once, and `LinkBuilder`
  ([architecture.md](architecture.md) R-ARCH-009) builds every absolute URL of the response from
  it. No handler reads a host itself (R-ARCH-006).
- **URLs that leave the request** stay on the default endpoint: the OIDC redirect and post-logout
  URIs (R-AUTH-003), links in mail, and the webhook `source` (R-OPS-036) are built from
  `server.base_url`. No response on one endpoint contains an absolute URL on another endpoint's
  host.

Acceptance criteria:

- `customers` with base URL `https://packages.example.com` and `hosts: [pkgs.example.org]`:
  - `GET https://pkgs.example.org:8443/api/npm/web/npm-customers/@acme%2fsdk` answers a document whose
    tarball URLs start with `https://pkgs.example.org/api/npm/web/npm-customers/`;
  - `Host: quader.example.com` answers `421` with code `misdirected_request`, and so do
    `Host: 10.0.0.5` and an HTTP/1.0 request without `Host`;
  - `Host: evil.example` with `X-Forwarded-Host: packages.example.com` from a peer outside the
    trusted proxies answers `421`; the same from a trusted proxy answers `200` with URLs on
    `packages.example.com`;
  - `Host: packages.example.com` with `X-Forwarded-Host: evil.example` from a trusted proxy answers
    `200` with URLs on `packages.example.com`, and the ignored-host counter increments.
- With `wildcard_host: "*.registry.example.com"`, `docker-all.registry.example.com` passes the
  check; `registry.example.com` (not in the set) and
  `a.b.registry.example.com` answer `421`.
- Without `server.endpoints.default`, R-OPS-005's acceptance criteria pass unchanged. With
  `server.endpoints.default.hosts: [quader.example.com]`, a request on `:8080` with
  `Host: packages.example.com` answers `421`.

### R-EP-004 · TLS on endpoint listeners: certificates by SNI, wildcard certificates, reload
Priority: **MVP** · Covers: quader-only

Every endpoint listener uses the TLS machinery of [architecture.md](architecture.md) R-ARCH-035
(INV-20); this requirement adds the certificate set.

- **When TLS is served.** An endpoint listener serves TLS when it has a certificate: the pairs of
  its `tls.certificates`, or, when that list is empty, the pair of `server.tls`. Without either it
  serves plain HTTP, which is the installation choice H-38 records.
- **Selection by SNI.** `tls.Config.GetCertificate` chooses among the endpoint's own pairs only:
  the pair whose DNS names cover the TLS server name, an exact name before a wildcard name, and
  the first pair of the list when the client sends no server name or no pair covers it. A pair of
  another endpoint is never served on this listener. A wildcard name in a certificate covers one
  label, by the rule of R-EP-003.
- **The server name selects a certificate, never the endpoint**, and it need not equal the
  effective host: an edge that re-encrypts to Quader sends the Service name as server name
  ([ha-and-helm.md](ha-and-helm.md) R-HA-063), while `Host` carries the public name.
- **Reload.** Every pair is checked by the reloader of R-ARCH-035 every `server.tls.reload_interval`
  and swapped atomically for new handshakes; a pair that does not load keeps the previous one in
  service. The families `quader_tls_reload_errors_total` and `quader_tls_certificate_expiry_timestamp_seconds`
  carry `kind="listener"`, `listener="client:customers"` and `name`, the configured file of the pair (its path
  names the position in `tls.certificates`; [Q-EP-14](#q-ep-14--labels-of-the-tls-series-and-of-the-ops-series)).
  A broken pair at start holds the first readiness and does not stop the process; the listener serves once
  the pair loads (R-ARCH-035).
- **Client certificates.** `tls.client_ca_file` of a further endpoint, when set, requires and
  verifies a client certificate on that listener ([architecture.md](architecture.md) Q-ARCH-32).
  A further endpoint does not inherit `server.tls.client_ca_file`, because its clients are usually
  not the proxy that the default endpoint pins. The bundle is a CA file of the reloader (R-ARCH-035): a changed bundle admits
  and refuses from the next handshake, without a restart. With `auth.client_certificates: true` the verified certificate is
  also a credential (R-EP-010); without it the certificate only opens the connection, as for an edge proxy that presents one.
  `tls.client_dns_names` admits only certificates with a matching DNS name, and `tls.client_crl_file` refuses what the CAs revoked
  (R-ARCH-035); neither is inherited from `server.tls`.
- TLS 1.2 is the minimum, TLS 1.3 is preferred, and HTTP/2 is negotiated with ALPN, as on the
  default endpoint.

Acceptance criteria:

- `customers` with the pairs `packages.example.com` (position 0) and `*.packages.example.com`
  (position 1): `openssl s_client -connect :8443 -servername packages.example.com` receives pair 0,
  `-servername a.packages.example.com` receives pair 1, and `-servername other.example` and a
  handshake without a server name receive pair 0. The same names on `:8080` receive the pair of
  `server.tls`.
- Rotating pair 1 under E0.13's k6 load: k6 records only `200`, the new certificate is served within
  `server.tls.reload_interval` + 1 s, and the process start time does not change.
- A rotated pair 1 whose key does not match keeps the old pair in service and increments
  `quader_tls_reload_errors_total{kind="listener",listener="client:customers",name="/var/run/secrets/quader/endpoints/customers/1/tls.crt"}`
  (the name is the certificate path; example).
- With `tls.client_ca_file` set on `customers` only, a handshake on `:8443` without a client
  certificate fails before any HTTP request is read, and `:8080` is unaffected.
- With `tls.client_dns_names` and `tls.client_crl_file` on `customers`, a certificate without a matching name and a revoked one fail the
  handshake, and `quader_tls_client_certificates_refused_total{listener="client:customers"}` counts each under its reason.

### R-EP-005 · Surface per endpoint
Priority: **MVP** · Covers: ART-043

An endpoint serves only the route families of its `surface`:

| Family | Routes ([architecture.md](architecture.md) R-ARCH-005) | Default endpoint | Further endpoint |
|---|---|---|---|
| `ui` | `/ui/…`, `/docs/…` (the documentation site, R-API-054), `GET /{$}`, `/auth/…` (browser sign-in, session, logout, and the connect of an account at a CI provider, `/auth/connect/{provider}/start` and `/callback`, [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-047) | on | not allowed (Q-EP-13) |
| `api` | `/api/v1/…` except the CI exchange and SCIM | on | off by default |
| `scim` | `/api/v1/scim/v2/…`, the identity provider's user sync ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-039) | on | off by default |
| `ci_exchange` | `POST /api/v1/auth/oidc/token`; npm's trusted-publishing exchange at its two places, `/-/npm/v1/oidc/…` at the host root and `/api/npm/<projectKey>/<repoKey>/-/npm/v1/oidc/…` ([formats/npm.md](formats/npm.md) R-NPM-022); ovsx's below every VS Code extension repository ([formats/vsx.md](formats/vsx.md) R-VSX-027) | on | off by default |
| `packages` | `/api/<format>/<projectKey>/<repoKey>/…` other than the exchange routes, the format host-root routes other than the exchange (`/v2/`, the registry root of the OCI format), and host-root bindings (R-EP-006) | on | on by default |
| `files` | `/files/…` | on | off by default |

- Each endpoint's ServeMux registers only the routes of its families. A path of a family the
  endpoint does not serve falls through to the `404` problem of R-ARCH-005, byte-identical to an
  unknown path apart from `X-Request-Id`. It never answers `403` or `405`, so one endpoint does not
  reveal what another serves.
- A path has one family, that of its route. One that only holds an exchange's text, `/files/web/generic-local/a/-/npm/v1/oidc/x`
  say, is no exchange: it is limited, signed in and served as any other path of its family. The router asks the question the
  stages ask before it runs any handler ([Q-ARCH-1570](architecture.md#q-arch-1570--npms-exchange-is-recognised-at-its-two-places-and-the-router-runs-no-handler-for-an-unserved-family)).
  Built: `npmExchange` of [surface.go](../../internal/httpserver/surface.go), [router.go](../../internal/httpserver/router.go).
- **`ui` belongs to the default endpoint.** The OIDC redirect URIs, the post-logout URI and the
  `__Host-` cookies are bound to `server.base_url` (R-AUTH-003, Q-AUTH-2), so a sign-in started on
  another host could not complete there. A further endpoint that lists `ui` stops startup with
  `surface_not_supported`. Session cookies are not evaluated on any endpoint without `ui`
  (R-EP-010). Every link Quader hands a client or a person to a screen is built by `qname.Page` on the request's
  `UIBaseURL` (a format's through `LinkBuilder.Page`, everything else through `RequestInfo.Page`): on a further endpoint
  its `ui_base_url`, `server.base_url` by default, never its own base URL, and no link at all where `ui_base_url` is empty
  ([Q-EP-112](#q-ep-112--a-further-endpoints-ui_base_url-names-the-web-interface-its-links-name-or-none),
  [Q-EP-113](#q-ep-113--an-endpoint-that-names-no-page-answers-without-the-link-and-offers-no-browser-login)) ([ADR-642](../decisions.md#adr-642--a-protocol-answer-links-a-screen-of-the-web-interface-through-the-host-on-the-origin-that-serves-it),
  [Q-EP-111](#q-ep-111--every-link-to-a-screen-is-built-on-the-web-interfaces-origin-below-ui); the subtest
  `R-EP-005 the web interface is at …` of `TestBaseURL` in [addr_test.go](../../internal/httpserver/addr_test.go), unit, microseconds).
- **An upload on the screen is offered only where it arrives.** The browser publishes to the origin of the page, so a page on an endpoint
  that serves no `packages` (or `files`, by the format's publish route), or that is read only (`exposure: rules`), offers no upload of any
  format. One sentence stands in its place and names the hosts that take the publish, for a signed-in reader only
  ([Q-EP-25990](#q-ep-25990--an-upload-is-offered-only-on-a-host-that-takes-it-and-the-page-names-the-host-that-does)).
- **A client's address names a host that serves it.** On an endpoint that does not serve `packages`, the client setup, the guides and
  Cargo's publish line name the host of the installation that does, and the page says so; for a format whose address is `/files/…` the
  family is `files`. A visitor who is not signed in is told no other host, and neither is a caller on an endpoint with exposure rules.
  Where the host named accepts no personal access token bound to no endpoint (`token_types` without `pat`, or `bound_tokens_only`), the
  page offers no token there and says that an administrator issues one for that host (`host.personalTokens`)
  ([Q-EP-64020](#q-ep-64020--where-the-pages-host-serves-no-packages-the-client-setup-names-the-first-endpoint-that-does)).
  Every other address an answer gives a client follows the same choice, each by its own family: the addresses of a repository, the download
  address of a file, the link to a file (on a host that takes links), the address ClamAV installations update from, the base URL of a
  format's clients, and in a CI snippet the exchange, the registry and the management API, each on a host that also takes a CI token. An
  address no host can be named for is left out or `null`; a CI snippet answers `409 ci_host_unknown` instead
  ([Q-EP-65420](#q-ep-65420--every-address-an-answer-gives-a-client-names-a-host-that-serves-it-by-the-rule-of-the-client-setup)).
- **`api` on a further endpoint** serves the management API to token callers. Its content
  operations are subject to the endpoint's exposure (R-EP-014); its capability operations need the
  capability as everywhere. Startup logs a warning that names the endpoint when `api` or
  `ci_exchange` is enabled on an endpoint with `exposure: rules`. It also logs one when a further endpoint's links name a page and
  the default endpoint's `surface` has no `ui`: no such link opens.
- **`scim` on a further endpoint** serves the identity provider's user sync, with `surface: [scim]` and nothing else of Quader
  ([Q-EP-18010](#q-ep-18010--scim-is-a-route-family-of-its-own)). The SCIM connector's token is a service-account token bound to no
  endpoint, so startup and the chart refuse a further endpoint that lists `scim` and accepts no `sat`, or bound tokens only: they name
  `auth.token_types` or `auth.bound_tokens_only`. The locations of the SCIM answers name the endpoint the request came through
  (R-EP-003), and the settings page names the address of the first further endpoint that serves `scim`.
- The npm exchange routes belong to `ci_exchange`, not to `packages`, so an endpoint can serve npm
  packages without accepting identity-provider tokens on any route.
- **The role narrows the surface** (phase 6a, built; [architecture.md](architecture.md) R-ARCH-001,
  Q-ARCH-298). A process registers on each endpoint the families of its surface that its role serves: `api` the families
  `ui`, `api`, `ci_exchange` and `scim`, `packages` the families `packages` and `files`, `web` and `all` every family. One route
  needs two: npm's exchange below a registry URL is registered where the configured surface holds `ci_exchange` and the role
  serves `packages`, because it lies in the `/api` prefix the edge sends to `packages` ([ha-and-helm.md](ha-and-helm.md)
  Q-HA-72); the host-root exchange stays with `api`. A path of a
  family of the surface that the process's role does not serve answers the same `404` as a family outside the surface, and
  without a credential the same answer as an unknown path, also on the routes that are open without one where they are served
  (Q-ARCH-302). The effective surface is what the endpoint serves on the process: `httpserver.NewEndpoint` with
  `ForRoleFamilies`, while the configured surface stays the one the configuration view shows. The edge sends each family to
  the role that serves it ([ha-and-helm.md](ha-and-helm.md) R-HA-037); the route-table test runs per role and endpoint.

Acceptance criteria:

- On `customers` with the default surface, `GET /ui/`, `GET /`, `GET /auth/oidc/corp/start`,
  `GET /api/v1/repositories`, `POST /api/v1/auth/oidc/token` and `GET /files/web/generic-local/x`
  answer the same `404` problem body as `GET /does-not-exist`; `GET /api/npm/web/npm-customers/`
  answers `200`.
- On an endpoint with `surface: [scim]`, `GET /api/v1/scim/v2/Users` is served and a path of every other family answers the `404` of an
  unknown path; on one with `surface: [api]` the SCIM path does (`TestR_EP_005_AnEndpointServesSCIMAlone`).
- On a `packages` process in mode `enforce`, `PUT /files/web/generic-local/a/-/npm/v1/oidc/x` beyond the burst of
  `api_package_write` answers `429`, and a `GET` of it is charged to the download limits
  (`TestR_EP_005_APathThatHoldsTheExchangesTextIsLimitedAsWhatItIs`).
- `surface: [ui, packages]` on `customers` stops startup and names
  `server.endpoints.customers.surface`.
- The route-table test lists, per endpoint, exactly the registered patterns of its families, and
  fails on a fixture that registers a `files` pattern on an endpoint without `files`. Run per role, it lists on the
  default endpoint of a `packages` process no pattern of `ui`, `api`, `ci_exchange` or `scim` but npm's exchange below a registry URL,
  and on an `api` process no pattern of `packages` or `files` and not that exchange.

## Host roots and wildcard hosts

This section is normative for every format page.

- **Path-based is the default.** A format serves its protocol below `/api/<format>/<projectKey>/<repoKey>/` on
  every endpoint (INV-6). A format page MAY use a host root, through a host-root route
  ([architecture.md](architecture.md) R-ARCH-005) or a host-root binding (R-EP-006), only where a
  client fixes the path at the host root and cannot be configured with a path. One host, one
  certificate and one edge route then serve every repository of every format.
- **No wildcard host is required.** npm and NuGet clients take a registry URL with a path. A
  wildcard host widens an endpoint's host set (R-EP-003); it binds no repository, so no format
  needs one (Q-EP-76).
- **Where host roots are unavoidable** (from the owner request's analysis; each format page
  re-checks the client behaviour before relying on it):

| Client or protocol | Registry URL with a path possible | Needs | Mechanism |
|---|---|---|---|
| npm, pnpm, Yarn; NuGet; PyPI; Maven and Gradle; Cargo (sparse index); Go module proxy; Helm (index and OCI path mode); Ansible Galaxy; Composer; Conan; Debian and RPM; RubyGems; pub; Swift; Conda; Bazel | yes | nothing | `/api/<format>/<projectKey>/<repoKey>/` |
| OCI clients (docker, Podman, containerd, CRI-O, ORAS) with image names that carry the project and repository keys (`quader.example.com/web/docker-all/alpine:3`) | the API root is fixed at `/v2/` | the host-root prefix `/v2/`, reserved since the MVP ([ha-and-helm.md](ha-and-helm.md) Q-HA-4) | host-root route |
| containerd (`hosts.toml` with a path and `override_path`), Podman and CRI-O (a mirror location with a path) as pull-through mirrors | yes: their requests and token requests are answered (`TestR_OCI_029_AVirtualRepositoryIsAMirrorOfItsMembers`, integration), and Podman pulls through one (`TestOCIVirtual`, set `oci`); no containerd or CRI-O binary does in a test ([H-3923](#h-3923--a-pull-through-mirror-with-a-path-is-shown-by-its-requests-for-containerd-and-cri-o-not-by-the-clients)) | nothing beyond `/v2/` | host-root route |
| Docker Engine `registry-mirrors` | no: the mirror URL may not carry a path, and pulls arrive as `/v2/library/<name>/…` without a repository segment | a host whose `/v2/` belongs to one repository | host-root binding (R-EP-007) |
| Terraform and OpenTofu registry protocol | no: service discovery reads `/.well-known/terraform.json` at the host root | one host per Terraform registry, the main host included; several Terraform registries need several hosts | host-root binding (R-EP-007) |
| Terraform and OpenTofu provider network mirror | yes: the mirror's URL is configured with a path | nothing | `/api/terraform/<projectKey>/<repoKey>/mirror/v1/` |
| Ollama | no: the host is part of a model's name (`<host>/<namespace>/<model>:<tag>`), which has no room for a project and a repository, and the API's root is fixed at `/v2/` | one host per Ollama repository; a virtual repository serves a team | host-root binding of `/v2/` by a format that declares it (R-EP-022) |
| OCI subdomain mode (`docker-all.registry.example.com/alpine:3`, image names without the repository segment) | optional | a wildcard host whose one label would have to name a project and a repository | not offered ([Q-EP-76](#q-ep-76--a-host-root-binds-a-repository-by-project-and-key-and-the-label-binding-goes)); the bound host of the Docker Engine row serves one repository per host |

- **Bindings belong to hosts, not to repositories.** A repository may be bound on several hosts
  and reached by path on every endpoint at the same time; a binding never moves a repository off
  `/api/<format>/<projectKey>/<repoKey>/`.
- **npm and NuGet never use a binding.** npm's host-root exchange (R-NPM-022, P1) is a host-root
  route of the `ci_exchange` family on every endpoint that serves it.

### R-EP-006 · Host-root binding: the reserved mechanism
Priority: **MVP** · Covers: quader-only

Status: **Built** (the binding in the MVP; the declared bound paths, the dispatch per format and their route-table check in package TF-1
of the Terraform registry). R-EP-007 lists its consumers; Terraform's discovery document is its format's (package TF-3).

```mermaid
flowchart LR
    R["GET /.well-known/x.json<br/>on host h"] --> B{"host_roots[h]<br/>a repository of the<br/>format that declares the path?"}
    B -- yes --> F["the format's route of that template,<br/>repository fixed: coarse check,<br/>lifecycle, handler"]
    B -- "no: unbound, missing,<br/>another format" --> N["404 problem"]
```

- **Configuration.** `host_roots` maps exact hosts of the endpoint's host set to repositories, each
  named by its qualified name `<projectKey>/<repoKey>` (an instance context of
  [authorization.md](authorization.md) R-AUTHZ-004, without patterns or classes). A wildcard host binds
  no repository: a host label cannot name a project and a key
  ([Q-EP-76](#q-ep-76--a-host-root-binds-a-repository-by-project-and-key-and-the-label-binding-goes)). At
  startup, a `host_roots` key that is not an exact host of the endpoint, or a value that is not a
  qualified name (a bare key, a pattern, a project or repository key outside its syntax, INV-5)
  stops startup and names the key. Whether the repository exists is decided per request, because
  repositories live in PostgreSQL: a binding to a repository that does not exist, or whose format
  serves no bound-host route, behaves as no binding (the dispatcher reads it per request, [Q-EP-80](#q-ep-80--a-bindings-repository-is-read-per-request-by-one-function-of-the-dispatcher)); a repository moved to another project
  ([repositories-and-proxy.md](repositories-and-proxy.md#r-repo-060--move-a-repository-to-another-project))
  is no longer bound until the value names its new address.
- **Request context.** Middleware step 5 places the binding of the effective host in the request
  context (`endpoint.RootRepository(ctx)`), next to the response base URL.
- **Dispatch.** A format that needs host roots has literal bound-host patterns relative to the host root: `/v2/` is derived for the
  registry root, and a path below `/.well-known/` is declared (`catalog.Facts.BoundPaths`, `/.well-known/terraform.json`). The core
  registers them on every endpoint with `packages` in its surface. A request on a bound host whose path matches one of them goes to the
  bound repository's format with the repository fixed, and authorization, exposure and the download limits run on that repository
  exactly as for `/api/<format>/<projectKey>/<repoKey>/`; a declared path reaches the format's GET route whose template is the path,
  which also answers by path ([Q-EP-102](#q-ep-102--a-declared-bound-path-is-a-route-of-its-format-and-every-other-binding-answers-404)).
  A pattern serves only the format that declares it: on a host bound to a repository of another format, and on an unbound host, the
  same path keeps its unbound meaning (`/v2/<projectKey>/<repoKey>/…`, Q-HA-4) or answers the `404` problem
  ([Q-EP-101](#q-ep-101--a-format-declares-its-bound-host-paths-and-a-binding-serves-only-its-repositorys-format)).
- **Reserved prefix.** INV-6 reserves `/.well-known/` at the host root for discovery documents that
  clients fetch there ([RFC 8615](https://www.rfc-editor.org/rfc/rfc8615)), the first being
  Terraform's on a bound host. Only the declared bound paths use it, and every other path below it answers the `404` problem. The
  route-table check of R-ARCH-005 admits there exactly the paths the dispatcher mounted (`Dispatcher.BoundPaths`) and fails any other
  pattern, as it does under `/v2/`.

Acceptance criteria:

- `host_roots: {mirror.example.com: web/docker-hub}` with no OCI format: `GET /v2/` and
  `GET /.well-known/terraform.json` on `mirror.example.com` answer the `404` problem; a unit test of
  middleware step 5 finds `web/docker-hub` as the binding for `mirror.example.com` and none for
  `registry.example.com`.
- A `host_roots` key outside the endpoint's hosts, and a value `docker-hub` (a bare key) or
  `web/docker-*` (a pattern), each stop startup and name the key.
- The route-table test fails on a fixture plug-in that registers `GET /.well-known/x`, on every
  endpoint, and passes once the fixture is removed.
- A test format that declares `/.well-known/x.json`: bound to its repository the path reaches the format's route with the repository
  fixed and the coarse check on it (an anonymous caller of a repository that is not public gets `401`); bound to a repository of
  another format, to a missing one, or unbound it answers the `404` problem; `/v2/` on its bound host keeps path mode; the route-table
  check passes the declared path and fails an undeclared one below `/.well-known/`
  (`TestR_EP_006_ABoundPathReachesTheBoundRepositoryOfItsFormatOnly`, `TestR_EP_006_TheRouteTableAdmitsTheDeclaredBoundPathsAndNoOther`,
  unit, `internal/api/dispatch`). `Register` refuses a bound path outside `/.well-known/`, twice, of two formats or of the registry
  root's format (`TestR_EP_006_RegisterHoldsTheBoundPathsToTheirRules`), and one no GET route has as its template
  (`TestR_EP_006_ADeclaredBoundPathIsTheTemplateOfAGetRoute`).

### R-EP-007 · Single-repository hosts for Docker Engine mirrors and Terraform discovery
Priority: **P1** · Covers: HA-027, PKG-DOCKER-007

The format pages own the protocols; this requirement fixes that they reach host roots through
R-EP-006 and through nothing else.

- **Docker Engine mirror (OCI format, F4; [formats/oci.md](formats/oci.md) R-OCI-029).** On a host bound to an OCI repository R, `/v2/…` is the
  distribution API of R, with the image name taken as sent: `GET /v2/library/alpine/manifests/3`
  reads `library/alpine` in R. A Docker Engine configured with
  `registry-mirrors: ["https://mirror.example.com"]` pulls through R. The token challenge's realm
  is built from the response base URL of that host.
- **OCI subdomain mode: not offered.** A repository is addressed by its project and its key
  (INV-6), and one host label of a wildcard host cannot carry both; the label binding is gone
  ([Q-EP-76](#q-ep-76--a-host-root-binds-a-repository-by-project-and-key-and-the-label-binding-goes)).
  An image name without the repository segment is served through a bound host per repository (the
  Docker Engine mirror above). The OCI format page decides again when it wants a subdomain mode
  (the revisit condition of Q-EP-76; [ha-and-helm.md](ha-and-helm.md) R-HA-041).
- **Terraform discovery ([formats/terraform.md](formats/terraform.md) R-TF-002).** On a host bound to a Terraform repository,
  `GET /.well-known/terraform.json` answers the discovery document, whose `modules.v1` and
  `providers.v1` are paths below `/api/terraform/<projectKey>/<repoKey>/` on the same host. Each Terraform registry
  needs a bound host of its own; the main host may be one (the default endpoint's `host_roots`,
  [formats/terraform.md](formats/terraform.md) Q-TF-3), and `/v2/` there keeps its meaning. The provider network mirror is
  configured with a path and needs no binding.
- No format derives a repository from a host by any other means.

Acceptance criteria (when the formats exist):

- A Docker Engine with `registry-mirrors` set to a host bound to the remote `web/docker-hub` pulls
  `alpine:3`, and the counting upstream records one manifest request.
- With `wildcard_host: "*.registry.example.com"` and no `host_roots` entry for it,
  `docker pull docker-all.registry.example.com/alpine:3` binds no repository: `GET /v2/library/alpine/manifests/3`
  there answers `404` `NAME_UNKNOWN` (the unbound path has no repository segment).
- `terraform init` of a module `tf.example.com/acme/net/aws` resolves through the discovery
  document of the host bound to `web/terraform`.

### R-EP-022 · The `/v2/` of a host bound to a repository of a format that declares it
Priority: **P2** · Covers: quader-only

Built (2026-12-12, package OL-P1 of the Ollama plan): the fact and its rules in [bound.go](../../internal/formats/catalog/bound.go) and
`checkBoundRegistry` of [formats.go](../../internal/formats/formats.go), `Dispatcher.RegistryBinding` and the match in
[registry_target.go](../../internal/api/dispatch/registry_target.go), the fixture `testformat.Registry`
([registry.go](../../internal/formats/formattest/testformat/registry.go)); the links in `protocolBase` of
[formathost/host.go](../../internal/formathost/host.go) (package OL-2). The Ollama format declares it ([formats/ollama.md](formats/ollama.md)
R-OLL-001, whose client writes `<host>/<namespace>/<model>` and calls `/v2/<namespace>/<model>/…`).

```mermaid
flowchart LR
  R["request below /v2/ on host h<br/>(not /v2/, _catalog, _token)"] --> B{"host_roots[h] names a repository<br/>whose format declares BoundRegistry?"}
  B -- yes --> F["that format's route of v2/&lt;rest&gt;,<br/>repository fixed"]
  B -- "no: unbound, missing,<br/>another format" --> O["the registry root's format<br/>(OCI path mode, R-OCI-001)"]
```

- **The fact** ([Q-EP-108](#q-ep-108--a-format-other-than-the-registry-roots-may-serve-v2-on-a-host-bound-to-its-repository)). A format
  other than the registry root's may declare `catalog.Facts.BoundRegistry`: on a host bound to one of its repositories, `/v2/` is its own.
  `BoundPrefixes` then derives `/v2/` for it as for the registry root. `Register` refuses it on the registry root's format, whose `/v2/` is
  its own everywhere, and on a format without a GET route below `v2/` of its protocol base path.
- **The match.** A request below `/v2/` other than the core routes (`/v2/`, `/v2/_catalog`, `/v2/_token`, R-OCI-003) whose host is bound
  to a repository of a format that declares `BoundRegistry` reaches that format's route of `v2/<rest>` with the repository fixed, and runs
  the request path of a route below `/api/<format>/`: the coarse check, the lifecycle, exposure and the download limits on that
  repository, as R-EP-006 has it for a bound path. Every other request below `/v2/` keeps its meaning: the registry root's format, by path
  or on a host bound to one of its repositories. The binding is read once per request through `RegistryBinding`, which names the format.
- **The core routes on such a host.** `/v2/` answers the version check as everywhere, `/v2/_catalog` an empty catalog, and `/v2/_token`
  is the token service, whose scopes name the bound repository's names ([formats/oci.md](formats/oci.md) R-OCI-043).
- **Links.** A link the format writes on such a host names `/v2/<rest>` there, without the project and the key, as the registry root's
  links do on its bound host (R-OCI-029): a client continues at a `Location` with the registry token that only `/v2/` takes. By path the
  links keep both.
- **The route table** keeps the one pattern of the registry root below `/v2/` (R-ARCH-005, R-OCI-005): the dispatcher matches the bound
  format behind it, so the enforcement point of the registry tokens stays in front of every handler below `/v2/`.
- **A Bastion** whose host is bound to such a repository serves `/v2/` there as the repository: its handshake names the binding and
  its format, and it passes the signed token request of R-AUTH-050 and a route's download grant to the main installation (R-BAS-057,
  [bastion.md](bastion.md) Q-BAS-563).

Acceptance criteria:

- Unit (`internal/api/dispatch`, a fixture format that declares `BoundRegistry`): on a host bound to its repository,
  `GET /v2/ns/m/manifests/1` reaches its route with the repository fixed, and an anonymous caller of a private repository gets `401`;
  `/v2/` and `/v2/_token` there stay the core's; on an unbound host and on a host bound to an OCI repository the path keeps its OCI
  meaning (`TestR_EP_022_TheV2OfABoundHostIsItsRepositorysFormats`).
- Unit (`internal/formathost`): the fixture format's links on its bound host are `/v2/…`, by path `/api/<format>/<project>/<key>/v2/…`
  (`TestR_EP_022_LinksOfABoundRegistryFormatOnItsHostAreItsV2`).
- Unit (`internal/formats/catalog`, `internal/formats`): `Register` refuses `BoundRegistry` on the registry root's format, `Validate` on a
  format without a GET route below `v2/` (`TestR_EP_022_RegisterHoldsBoundRegistryToItsRules` in each).

## Deployment and observability

### R-EP-008 · Chart rendering of endpoints
Priority: **MVP** · Covers: HA-038, HA-039, HA-040

The chart renders each entry of `endpoints` into `quader.yaml` and into the Kubernetes objects that
carry its traffic. The default endpoint keeps the objects of [ha-and-helm.md](ha-and-helm.md)
R-HA-037 and R-HA-038 (the role Services `<fullname>-api` and `<fullname>-packages`, `ingress.*`, `gateway.*`).

**The role of an endpoint's pods** (phase 6a, built in the chart; Q-EP-70, Q-EP-71). An endpoint is served by the
roles whose families its surface holds: `packages` for `packages` and `files`, `api` for `api`, `ci_exchange` and `scim` (`ui` is
never on a further endpoint). Without a pool, the endpoint's port opens on the main Deployment of each of those roles; with
`pool.enabled`, on a pool of each of them. An endpoint whose surface holds families of both roles is split by path at its
edge like the default endpoint (R-HA-037's table, restricted to its families), onto a Service per role.

```yaml
endpoints: {}                             # default (proposed): only the default endpoint; example:
#  default:                               # optional; only the keys the default endpoint may set (R-EP-001)
#    hosts: []                            # default (proposed): with further endpoints, the hosts of config.server.base_url and additional_base_urls
#  customers:
#    port: 8443                           # example; required; container port and Service port
#    baseUrl: https://packages.example.com   # example; required
#    hosts: []                            # default (proposed); example [pkgs.example.org]
#    wildcardHost: ""                     # default (proposed); example "*.packages.example.com"
#    hostRoots: {}                        # default (proposed); example {mirror.example.com: web/docker-hub}
#    surface: [packages]                  # default (proposed)
#    auth: {tokenTypes: [sat], boundTokensOnly: true, anonymous: false, clientCertificates: false}   # default (proposed); clientCertificates: true needs tls.clientCaSecret (R-EP-010)
#    exposure: rules                      # default (proposed)
#    cacheFill: false                     # default (proposed)
#    rateLimitClass: external             # default (proposed)
#    replicaHeader: never                 # default (proposed)
#    maxInFlight: 1024                    # default (proposed)
#    trustedProxies: []                   # default (proposed): config.server.trusted_proxies
#    tls:
#      existingSecret: ""                 # default (proposed): "" = the pair of the kind of the pods that serve it (R-HA-063)
#      extraSecrets: []                   # default (proposed); example [quader-packages-wildcard-tls]: further pairs, chosen by SNI
#      clientCaSecret: ""                 # default (proposed): no client certificates
#      clientDnsNames: []                 # default: every certificate of the CAs; example ["*.hosts.example.com"]
#      clientCrlSecret: ""                # default: no revocation list is read; example quader-customer-crl, or the Secret of clientCaSecret (key ca.crl)
#    pool:
#      enabled: false                     # default (proposed): served by the main Deployments of the roles its surface holds (Q-EP-3, Q-EP-70)
#      replicaCount: 2                    # default (proposed) when enabled; every key of the role's values may be overridden here, merged key by key over the values of each pool's role (api or packages; web before phase 6a) ([Q-EP-16](#q-ep-16--rendering-of-the-endpoint-map-and-of-the-pool-values))
#    service:
#      type: ClusterIP                    # default (proposed): ClusterIP | LoadBalancer | NodePort
#      annotations: {}                    # default (proposed)
#      loadBalancerSourceRanges: []       # default (proposed)
#    ingress:
#      enabled: false                     # default (proposed)
#      className: ""                      # default (proposed): cluster default IngressClass; example traefik-external
#      annotations: {}                    # default (proposed); controller settings of R-HA-039
#      tls: []                            # default (proposed); example [{secretName: packages-tls, hosts: [packages.example.com, "*.packages.example.com"]}]
#      tlsPassthrough: false              # default (proposed): the controller ends TLS; true passes the client's TLS through to quader (Q-EP-96)
#    gateway:
#      enabled: false                     # default (proposed)
#      parentRefs: []                     # default (proposed); example [{name: external, namespace: gateway-system, sectionName: https}]
#    networkPolicy:
#      from: []                           # default (proposed): empty = from anywhere; the rule for <port> in the policy of every Deployment that opens it (R-HA-042); example [{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: ingress-external}}}]
```

| Kind | Name | Rendered when |
|---|---|---|
| Configuration | `server.endpoints.<name>` in `quader.yaml`; chart-managed ([ha-and-helm.md](ha-and-helm.md) R-HA-030) | per entry |
| Service | `<fullname>-ep-<name>`, one port `<port>` with `appProtocol: https` under `tls.enabled`, `sessionAffinity: None`, selecting the pods of the role that serves the surface's `packages` and `files` families, or of `api` when the surface holds neither; and `<fullname>-api-ep-<name>` the same way for the `api` pods when the surface holds families of both roles (Q-EP-71) | per further endpoint |
| Deployment, PodDisruptionBudget, HorizontalPodAutoscaler | `<fullname>-packages-ep-<name>` with `--role packages` and `<fullname>-api-ep-<name>` with `--role api`, one per role the surface holds, each with `QUADER_POOL_NAME=ep-<name>` and pod label `quader/pool: ep-<name>`; the rendered `pool` of the endpoint is `ep-<name>` (before phase 6a: one `<fullname>-web-ep-<name>` with `--role web`) | `pool.enabled` |
| Ingress | `<fullname>-ep-<name>`: `ingressClassName`, one rule per host of the endpoint (the base URL's host, every exact host, the wildcard host) with the paths of [ha-and-helm.md](ha-and-helm.md) R-HA-037's table whose families the surface holds, each `pathType: Prefix` to the Service of its role on `<port>` (path `/` to the one Service when the surface lies within one role), over TLS as R-HA-063 wires it, with the endpoint's own `ingress.backendTLS` keys overriding the global block key by key ([Q-EP-17](#q-ep-17--backend-tls-of-a-further-endpoints-ingress)), and the `tls` entries | `ingress.enabled` |
| HTTPRoute, BackendTLSPolicy | `<fullname>-ep-<name>`: `parentRefs`, `hostnames` with the same hosts (a wildcard as a leading `*.` label), the same path rules as `PathPrefix` matches; a BackendTLSPolicy per Service it names | `gateway.enabled` |
| NetworkPolicy | none of its own: the rule for `<port>`, from `networkPolicy.from` only, is part of the policy of every Deployment that opens the port ([ha-and-helm.md](ha-and-helm.md) R-HA-042, Q-HA-76; before phase 6a a policy `<fullname>-ep-<name>`) | `networkPolicy.enabled` |
| Secret mounts | `tls.existingSecret` and each of `extraSecrets` at `/var/run/secrets/quader/endpoints/<name>/<n>/` (keys `tls.crt`, `tls.key`), rendered as `tls.certificates`; `clientCaSecret` (`ca.crt`) as `tls.client_ca_file` and `clientCrlSecret` (`ca.crl`, at `…/<name>/client-crl/`) as `tls.client_crl_file`, each mounted as a volume of its own (no `subPath`), so a changed Secret reaches the reloader | per entry that names them |

- **Pods and ports.** The pods that serve an endpoint (the main Deployments of the roles its surface holds, or the
  endpoint's pools) get its container port; no other pod listens on it (R-EP-002). An endpoint pool follows
  the rules of a pool of its role in R-HA-062: at least two replicas with `highAvailability.enforce`,
  spreading, a disruption budget, the drain rule of R-HA-059, its ingress policy, and a share of the connection budget
  of R-HA-016; a surface with families of both roles therefore costs two pools. Endpoint pools are MVP; the path pools of
  R-HA-062 come with phase 6a, and their names may not start with `ep-`.
- **Default endpoint hosts.** When at least one further endpoint is configured, the chart renders
  `server.endpoints.default.hosts` from the hosts of `config.server.base_url` and
  `config.server.additional_base_urls`, unless `endpoints.default.hosts` is set. Traffic that an
  edge sends to port 8080 for a customer host then answers `421` instead of reaching the default
  endpoint (H-59).
- **One edge per audience.** `ingress.className` and `gateway.parentRefs` let a further endpoint use
  another ingress controller or Gateway than the default endpoint, so external traffic can enter
  through its own load balancer.
- **TLS passthrough** ([Q-EP-96](#q-ep-96--an-endpoints-ingress-passes-tls-through-by-one-key-that-the-chart-renders-per-controller)).
  With `ingress.tlsPassthrough: true` the endpoint's Ingress leaves TLS to Quader, so a client certificate reaches the endpoint's
  listener ([formats/clamav.md](formats/clamav.md) R-CLAMAV-010). The Ingress then has one rule per host with the path `/` to the
  endpoint's Service, no `tls` entries and no backend-TLS settings of R-HA-063 (on the Ingress and on its Service); per
  `ingress.backendTLS.controller` (the endpoint's own key first): `haproxy` renders `haproxy-ingress.github.io/ssl-passthrough: "true"`
  (a key of the host in HAProxy Ingress, which then proxies the host in TCP mode); `ingress-nginx` renders
  `nginx.ingress.kubernetes.io/ssl-passthrough: "true"`, which works only where the controller runs with `--enable-ssl-passthrough`
  (NOTES.txt says so); `traefik` is refused, because Traefik passes TLS through only with its own TCP route (the operator writes one, or
  uses `service.type: LoadBalancer`); `manual` renders nothing, and the operator sets the controller's key in `ingress.annotations`. The
  endpoint's pair (`tls.existingSecret`) is what the clients see: it must hold the endpoint's public hosts and chain to a CA the clients
  trust. Without passthrough an endpoint with `clientCaSecret` behind HAProxy Ingress keeps the rule below, that the controller presents a
  certificate of its own.
- **Validation** ([ha-and-helm.md](ha-and-helm.md) R-HA-029): rendering fails and names the value
  for a `port` equal to 8080, 8081 or another endpoint's port; an invalid name or a name for which
  `<fullname>-api-ep-<name>` (a surface with families of both roles) or, with a pool, `<fullname>-packages-ep-<name>`
  exceeds 63 characters; a missing `baseUrl`; a host in two endpoints;
  `config.server.endpoints` set inside `config`; `extraSecrets`, `clientCaSecret`, `clientDnsNames` or `clientCrlSecret` with
  `tls.enabled: false`; `clientDnsNames` or `clientCrlSecret` without `clientCaSecret`; an endpoint pool below two replicas with `highAvailability.enforce`;
  `auth.clientCertificates: true` without `tls.clientCaSecret`, or on the entry `default`; and `ingress.tlsPassthrough: true` with
  `tls.enabled: false`, without `tls.existingSecret`, with `ingress.tls` entries, with a surface that holds families of both roles (no
  path inspection), or with the controller `traefik`. With `tlsPassthrough` the rule that `clientCaSecret` needs
  `ingress.backendTLS.clientCertSecret` for `haproxy` does not apply.
- **NOTES.txt** lists each endpoint with its Service and hosts, and warns when an endpoint with
  `exposure: rules` has no pool or an empty `networkPolicy.from`.
- **Local profile** ([ha-and-helm.md](ha-and-helm.md) R-HA-051): `values-dev.yaml` renders an
  endpoint `customers` on port 8443 with base URL `https://packages.quader.localhost:<port>`, its own
  Traefik route and a certificate from the dev CA.

Acceptance criteria:

- `helm template` with the `customers` example, `ingress.enabled: true`,
  `className: traefik-external` and `tls: [{secretName: packages-tls, hosts: [packages.example.com,
  "*.packages.example.com"]}]` renders: Service `quader-ep-customers` with port 8443 selecting the
  main `packages` pods; Ingress `quader-ep-customers` with that class, rules for `packages.example.com`
  and `*.packages.example.com`, each with path `/` to `quader-ep-customers:8443`, and the TLS entry;
  the policy `quader-packages` with a rule admitting 8443 only from `networkPolicy.from`; no container port 8443 and no
  rule for it on the `api` pods; and `quader.yaml` with `server.endpoints.customers` and
  `server.endpoints.default.hosts: [quader.example.com]`.
- With `surface: [packages, files, api]`: Services `quader-ep-customers` (packages pods) and `quader-api-ep-customers`
  (api pods), both on 8443; the Ingress rules per host `/` and `/api/v1` to `quader-api-ep-customers`, `/api`, `/files`,
  `/v2` and `/.well-known` to `quader-ep-customers`; the 8443 rule in both `quader-packages` and `quader-api`.
- With `pool.enabled: true`: Deployment `quader-packages-ep-customers` with `--role packages` and
  `QUADER_POOL_NAME=ep-customers`, its disruption budget and its policy (8443 and 8081, no 8080), and the Service
  selecting only its pods; the main `packages` pods carry no container port 8443; no `api` pool, because the default
  surface holds no `api` family.
- `--set endpoints.customers.port=8080` and `--set config.server.endpoints.x.listen=:9000` each fail
  and name the value.
- The `clamav` example of [formats/clamav.md](formats/clamav.md) R-CLAMAV-010 renders: the Ingress `quader-ep-clamav` with
  `haproxy-ingress.github.io/ssl-passthrough: "true"`, one rule for `clamav.quader.example.com` with the path `/` to `quader-ep-clamav:8444`,
  no `tls` entry and none of the `secure-*` keys on the Ingress or the Service; `quader.yaml` with
  `server.endpoints.clamav.auth.client_certificates: true` and `tls.client_ca_file` naming the mounted `ca.crt`. With
  `ingress.backendTLS.controller: ingress-nginx` the annotation is `nginx.ingress.kubernetes.io/ssl-passthrough: "true"`; with
  `traefik`, without `existingSecret`, with `clientCertificates: true` and no `clientCaSecret`, and with `surface: [packages, api]`
  rendering fails and names the value.

### R-EP-009 · Endpoint observability
Priority: **MVP** · Covers: OPS-012, OPS-019

- **Metric label.** `endpoint` takes the configured endpoint names and `default`, bounded by
  configuration to 17 values ([operations-and-observability.md](operations-and-observability.md)
  R-OPS-007). The client-listener series of `quader_http_requests_total`,
  `quader_http_request_duration_seconds` and `quader_http_requests_in_flight` carry it (R-OPS-008);
  ops-listener series do not.
- **Families of this page:**

| Family | Type | Labels | Meaning |
|---|---|---|---|
| `quader_endpoint_listener_up` | gauge | `endpoint` | 1 while this replica's listener of the endpoint accepts connections |
| `quader_endpoint_misdirected_total` | counter | `endpoint` | `421` answers (R-EP-003) |
| `quader_endpoint_forwarded_host_ignored_total` | counter | `endpoint` | Forwarded hosts outside the endpoint's host set (R-EP-003) |
| `quader_endpoint_credentials_refused_total` | counter | `endpoint`, `reason` (`token_type`, `token_binding`, `anonymous`) | Credentials the endpoint does not accept (R-EP-010) |
| `quader_endpoint_cache_fill_refused_total` | counter | `endpoint` | Upstream contacts the endpoint's cache-fill policy prevented (R-EP-019) |
| `quader_exposure_hidden_total` | counter | `endpoint`, `kind` (`request`, `item`) | Requests answered `404` or `403` by exposure, and items removed from documents and listings (R-EP-013, R-EP-018) |
| `quader_exposure_rules` | gauge | `endpoint` | Enabled rules per endpoint, read from PostgreSQL; aggregate with `max` (R-OPS-007) |

  The TLS families of R-ARCH-035 carry `endpoint` and `certificate` (R-EP-004).
- **Request log** ([operations-and-observability.md](operations-and-observability.md) R-OPS-010):
  the fields `endpoint` (the name) and `host` (the effective host, at most 255 bytes) are set on
  every client-listener record.
- **Audit** (R-OPS-015): every event recorded during a request carries `endpoint`; events of jobs
  carry `null`. A read refused by exposure is `authz.denied` with reason `deny.exposure`, a refused
  write reason `deny.endpoint_read_only`; a refused credential is the `token.rejected` event of
  R-OPS-016 and R-AUTH-041 with reason `endpoint_not_accepted`.
- **Traces** (R-OPS-018): every server span carries `quader.endpoint`.
- **Identification headers** (R-OPS-002): `replica_header` applies per endpoint, `never` by default
  on further endpoints, so pod names do not leave the organization.

Acceptance criteria:

- After one request on each endpoint, `quader_http_requests_total` has series with
  `endpoint="default"` and `endpoint="customers"`, the ops-listener series have no `endpoint`, and
  R-OPS-007's label test accepts the label.
- A `421` on `customers` increments `quader_endpoint_misdirected_total{endpoint="customers"}` and is
  logged with `"endpoint":"customers"` and `"status":421`.
- The audit event of a read refused by exposure on `customers` has `endpoint = 'customers'` and
  reason `deny.exposure`. An authenticated response on `customers` carries no `X-Quader-Replica`.

## Credentials

### R-EP-010 · Accepted credentials per endpoint
Priority: **MVP** · Covers: quader-only

The authentication stage ([identity-and-authentication.md](identity-and-authentication.md)
R-AUTH-001) applies the endpoint's rules after it selects the credential, and before every database
lookup that a rule makes unnecessary:

1. **Session cookie.** Evaluated only on an endpoint whose surface holds `ui`, which is the default
   endpoint, and only by a process whose role serves `ui` (`api`, and `web` and `all`). Elsewhere it is ignored as if
   absent: browsers do not isolate cookies by port, so a further endpoint on the default endpoint's host name would
   otherwise receive the session, and a `packages` process has no session store at all
   ([architecture.md](architecture.md) R-ARCH-001, Q-ARCH-300). The UI's own downloads and uploads therefore go to `api` through the
   session-only content routes of [api-and-ui.md](api-and-ui.md) R-API-025 (Q-UI-106), never to `/files/` or a package
   URL.
2. **Token type.** The prefix gives the type (R-AUTH-022). A type outside `auth.token_types` is
   rejected with `401` `invalid_token`, without a database lookup. This covers the NuGet API key. `lnk`, a link to a stored file, is
   read from the path of the link route only and answered there with the route's one refusal, not `401` ([storage.md](storage.md)
   R-STOR-113). `olk`, an Ollama key, has no prefix and is read from the signed request of the token service only, its type checked
   after the signature and before the lookup ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-050). The default
   endpoint's default list holds both, a further endpoint's (`[sat]`) neither.
3. **Binding.** A token whose scope binds it to endpoints (R-EP-011) is rejected with `401`
   `invalid_token` on every endpoint it does not name. With `auth.bound_tokens_only: true`, an
   unbound token is rejected the same way.
4. **Anonymous.** With `auth.anonymous: false`, a request without a credential gets `401` with the challenge of R-AUTH-002. Two things stay
   open (the list "Always unauthenticated" of R-AUTH-037), no operation declared public among them: the routes of the sign-in where the
   configured surface holds `ui`, the default endpoint
   ([Q-AUTH-1290](identity-and-authentication.md#q-auth-1290--a-closed-endpoint-keeps-its-sign-in-open)), and the start of a browser login
   on an endpoint that offers it (Q-EP-113). A further endpoint offers none by default, and `401` then holds for every route. With `true`, such a request
   is the anonymous subject and reads what a `public` level admits ([authorization.md](authorization.md) R-AUTHZ-003), within
   the endpoint's exposure. The default endpoint's value is also the operator's ceiling of `public` content: while it is `false`
   no level can be set to `public` (R-AUTH-037, [Q-EP-86](#q-ep-86--an-endpoints-anonymous-flag-is-the-door-the-levels-are-the-content-and-internal-is-not-bound-to-an-endpoint)).
5. **Client certificate.** With `auth.client_certificates: true` (a further endpoint with `tls.client_ca_file` only), a request that
   carries none of the credentials of R-AUTH-001 items 1 to 3 is the certificate subject: the leaf of the chain the listener verified,
   with its subject, issuer and serial ([formats/clamav.md](formats/clamav.md) R-CLAMAV-010). It is decided by the fixed rule of
   [authorization.md](authorization.md) R-AUTHZ-002, which admits `read` of the repositories that admit certificate readers only
   (`upstream/clamav` while its clients are switched on), within the endpoint's exposure. A token on the same request is the
   credential, and a refused token never falls through to the certificate. Since the listener requires a verified certificate, no
   request on the endpoint is anonymous. On every endpoint without the key a client certificate is no credential.

- A rejection never falls through to a lower-ranked credential or to anonymous (R-AUTH-001). Its
  answer is the `401` `invalid_token` of an unknown token, so it does not tell that the token is
  valid on another endpoint; the audit event and `quader_endpoint_credentials_refused_total` name
  the reason.
- Type and binding refusals do not count towards the failed-credential throttle of R-AUTH-038: the
  token is known, and the type refusal happens before any lookup.
- The endpoint never adds a principal and never changes a principal set (R-AUTHZ-002).
- Defaults: the default endpoint accepts sessions, PATs, SATs and CI tokens, unbound, and admits requests without a credential
  for the levels to decide, so R-AUTH-001 is unchanged there; no endpoint takes a client certificate as a credential. A further endpoint accepts only
  service-account tokens bound to it, and no anonymous request (Q-EP-10).
- **The endpoint `scan`** (R-EP-002) accepts exactly one credential, a scan token ([formats/oci.md](formats/oci.md) R-OCI-037), whose
  endpoint claim is `scan`. Every other credential, a session cookie, a Quader token of any type, a client's registry token and a request
  without a credential, is refused with `401` `invalid_token` (`credentials_required` for none) and no challenge, before any lookup; it has
  no `auth` settings an operator could change. A scan token is refused on every other endpoint by its endpoint claim, so it works nowhere
  else. Refusals here do not count towards the failed-credential throttle of R-AUTH-038 (identity-and-authentication.md R-AUTH-038).
  The malware scanning ([malware-scanning.md](malware-scanning.md) R-MAL-006, [Q-EP-95](#q-ep-95--the-endpoint-scan-admits-a-blob-token-and-on-the-database-routes-a-certificate-name))
  adds a scan token of the kind `blob`, accepted on `/scan/v1/blobs/` only and for the digest of the path, and the database routes
  `/scan/v1/malware-database…`, which take no token and admit a client whose certificate carries the malware scanner's name
  ([ha-and-helm.md](ha-and-helm.md) R-HA-063 to R-HA-066; the name is `malware.scan_listener.client_name`,
  [malware-scanning.md](malware-scanning.md) Q-MAL-61); every other request on them, a token on the database routes included, is refused
  like any other credential here. The image scanning adds, specified, the database routes `/scan/v1/trivy-database…` in the same way: no
  token, the image scanner's name (`vulnerabilities.images.registry.client_name`), and every other request refused
  ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-049, Q-VULN-206).

Acceptance criteria:

- On `customers` with the defaults: a PAT gets `401` `invalid_token` and the token table records no
  query (query counter); an unbound SAT gets `401` after one lookup; a SAT bound to `customers`
  reaches authorization; the same bound SAT gets `401` on `default`.
- `curl -b '__Host-qdr_session=<valid session>' https://packages.example.com:8443/api/npm/web/npm-customers/@acme%2fsdk`
  answers `401` `credentials_required`, because the cookie is ignored and anonymous requests are
  off. On the default endpoint, the same cookie on `GET https://quader.example.com/api/npm/web/npm-local/@acme%2fsdk` (a
  `packages` pod) is ignored as well, and the request is decided as one without a credential.
- With project `web` and the artifacts of `web/npm-customers` `public` and an exposure rule of `customers` on it: an anonymous
  `npm view @acme/sdk` succeeds on `default` and gets `E401` on `customers`, whose `auth.anonymous` is `false`.
- With `auth.anonymous: false` on `default` as well, `GET /ui/`, `GET /auth/oidc/corp/start` and `GET /api/v1/auth/login-options` are
  served on `default` without a credential, while `/does-not-exist`, `/api/v1/system/ping`, `/api/v1/projects` and a package path answer
  one identical `401`; `customers` answers all of them with it (`TestEndpointRefusesAnonymousByDefault`,
  [endpoints_test.go](../../internal/app/endpoints_test.go), in process, 0.5 s).
- Each case increments `quader_endpoint_credentials_refused_total` with its reason.
- The cases of the certificate subject are [formats/clamav.md](formats/clamav.md) R-CLAMAV-010's.

### R-EP-011 · Endpoint-bound tokens
Priority: **MVP** · Covers: TOK-007

- The token scope ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-024)
  gains the field `endpoints`: a list of at most 16 endpoint names. Absent or empty, the token is
  unbound. Non-empty, the token is valid only on the endpoints it names (R-EP-010).
- `endpoints` is a binding, not a resource type: it grants nothing and changes nothing but where
  the token is accepted. The closed list of resource types of R-AUTHZ-013 is unchanged.
- **Creation.** Every name must be a configured endpoint that accepts the token's type
  (`auth.token_types`, R-EP-010); otherwise `422` `invalid_scope` names it. A personal token bound
  to a further endpoint, which accepts service-account tokens only by default (Q-EP-10), is refused
  because it would work nowhere: its type is refused on that endpoint and its binding on every
  other. The rule is the token service's, in `prepareCreate`, so it holds for the API, for
  `quader admin token create` and for any other caller alike, and it comes after the
  authorization of the operation: a caller who may not create the token gets the `403`, never
  the `400` that would name an endpoint or its token types (Q-AUTH-182). Scopes stay immutable,
  and rotation keeps the binding (R-AUTH-030) if the endpoint still accepts the token's type;
  otherwise the rotation is refused with `422` `invalid_scope` naming the endpoint, and the old
  token is untouched (Q-AUTH-182).
- **Derivation rule** (R-AUTH-027). A token created under the derivation rule from a bound token
  must be bound to a non-empty subset of its endpoints; otherwise `403`
  `derivation_exceeds_parent`. An unbound token may create a bound or an unbound one.
- **CI tokens** are unbound in the MVP: the exchange (R-CI-007) takes no binding, so an endpoint
  with `bound_tokens_only: true` refuses them.
- **An endpoint removed from the configuration** leaves its bound tokens unchanged; they are valid
  on no endpoint that no longer exists, and token listings show the names under
  `"unknownEndpoints"`.

```json
{
  "name": "package-downloads",
  "description": "Acme Corp, package downloads",
  "ttlSeconds": 31536000,
  "scope": {"inherit": true, "endpoints": ["customers"]}
}
```

*(example request of `POST /api/v1/projects/web/service-accounts/customer-acme/technical-tokens`, R-AUTH-045)*

Acceptance criteria:

- The request above answers `201` and the token reads back with `"endpoints": ["customers"]`; the
  same request with `"endpoints": ["nope"]` answers `422` `invalid_scope`.
- A token created under the derivation rule from that token without `endpoints` answers `403`
  `derivation_exceeds_parent`.
- The bound token reads `@acme/sdk` through `customers` and gets `401` on `default`.

### R-EP-021 · Download grant: a token's short-lived URL for a client that sends no credential
Priority: **P2** · Covers: quader-only

Built (2026-12-10, package TF-2): the form in [downloadgrant](../../internal/auth/downloadgrant/grant.go), the stage's source in
[grant.go](../../internal/auth/grant.go) with `token.Service.CheckID`, `formats.Route.DownloadGrant` and its check in `Register`,
`Host.DownloadGrants()` ([formathost/grants.go](../../internal/formathost/grants.go)), `Dispatcher.DownloadGrantRoute` and the scrubber's
fixed rule (ADR-340). No format declares it yet; the Terraform format's file routes will (R-TF-005, R-TF-007).

Some clients send their credential to a registry's API and never to the URLs its answers name: Terraform and OpenTofu fetch a module
archive, a provider zip, its `SHA256SUMS` and its signature without one ([formats/terraform.md](formats/terraform.md) R-TF-009). On
such a URL the answer to a request authenticated by a token puts a grant in the query, bound to that token
([Q-EP-100](#q-ep-100--a-url-a-client-fetches-without-its-credential-carries-a-grant-bound-to-the-token)).

- **Form.** `qdr_exp=<unix seconds>&qdr_tid=<token ID>&qdr_sig=v1.<key ID>.<base64url of two MACs>`, appended to the URL's query.
  Each MAC is the first 16 bytes of an HMAC-SHA-256. The first covers the URL's host, its escaped path, `qdr_exp` and `qdr_tid`; the
  second covers the same and the SHA-256 of the token's secret as its row holds it, so the key ring alone mints no grant
  ([Q-EP-11780](#q-ep-11780--a-grant-carries-two-macs-one-checked-without-a-lookup-one-over-the-tokens-stored-hash)). Their key is derived with HKDF-SHA-256 from the
  stored-secret key `<key ID>` of [architecture.md](architecture.md) R-ARCH-021 with the info `quader download-grant v1`; the content
  origin's grant of R-ARCH-029 uses another info, so neither grant is the other's. `qdr_exp` is the time of signing plus
  `server.download_grant_ttl` (# default `300s`, at most `3600s`) and never later than the token's own expiry. The host is the host
  name of the request's response base URL (R-EP-003), in lower case and without a port
  ([Q-EP-105](#q-ep-105--a-grant-is-bound-to-the-host-name-of-the-response-base-url)).
- **Where.** A format declares on a route that its URLs take a grant (`Route.DownloadGrant`), only for `GET` and `HEAD` of the kinds
  `Download` and `Computed` and not in the format of the registry root (`Register` refuses any other). The format calls
  `Host.DownloadGrants().URL(rq, url)`, which mints the grant for a request authenticated by a PAT, a SAT or a CI token through
  `Authorization` or the API-key header; an anonymous request, a session, a client certificate, a registry token and a request a grant
  authenticated get the URL without one ([Q-EP-107](#q-ep-107--a-request-a-grant-or-a-registry-token-authenticated-gets-no-grant)).
- **At use.** A request without `Authorization` whose query carries a parameter of a grant: on a declaring route the authentication
  stage checks the first MAC and `qdr_exp` without a lookup, then reads the token `qdr_tid` by its ID, checks the second MAC against its
  hash, and checks the token as R-AUTH-001 checks a presented token ([Q-EP-106](#q-ep-106--the-token-of-a-grant-is-read-by-its-id-and-checked-by-its-secrets-hash)): it exists, is
  neither revoked nor expired, its owner is active, and the endpoint accepts its type and binding (R-EP-010). The request is decided as
  that token's own request: its scope, its owner's groups now, the endpoint's exposure. A permission removed or a token revoked after
  the signing takes effect within the bound of R-AUTH-023. With `Authorization` on the request, the header decides and the grant is
  ignored; a grant ranks above the session cookie.
- **Refusals.** A malformed grant, a wrong MAC, an unknown key ID, a passed `qdr_exp`, a token that is no longer valid, a token the
  endpoint does not accept, and a grant on a route that declares none answer `401` `invalid_grant` and never fall through to anonymous.
  A refusal of the grant itself needs no lookup and counts nothing; a refusal of its token counts as a failed credential of the client
  address, as the token validation counts it (identity-and-authentication.md R-AUTH-038); a throttled address answers `429` and a database outage
  `503`, as for a token.
- **Logs.** `qdr_sig` is redacted wherever a path with its query is logged, traced or audited, whatever `log.request.redact_query_params`
  holds (R-OPS-013, Q-OPS-480); `qdr_tid` and `qdr_exp` stay. The audit actor, the request log and `quader_auth_attempts_total` of a
  request by grant name the token with the method `grant`.
- A grant is not a token: it cannot be listed, exchanged or revoked by itself; it ends with its expiry or with its token.
- **The upload grant**
  ([ADR-486](../decisions.md#adr-486--the-urls-a-hugging-face-client-calls-without-its-credential-take-an-upload-grant-or-a-xet-token),
  built by FC-13). The same form under keys of its own (the info `quader upload-grant v1`), for the `PUT` and `POST` of a route that
  declares `Route.UploadGrant` (only one of the kind `Upload`, outside the registry root, never beside `DownloadGrant`): Hugging Face's LFS
  objects, their parts and their completion ([formats/huggingface.md](formats/huggingface.md) R-HF-028). `Host.UploadGrants().URL` mints it
  for the same requests as the download grant, alive for the rest of `storage.uploads.session_max_age`, at most 24 h, and never past the
  token's expiry, and returns that expiry for the answer's `expires_in`. The stage verifies it only on such a route
  (`Dispatcher.UploadGrantRoute`), with the upload grant's keys alone: a download grant there and an upload grant on a download route are
  `401` `invalid_grant`, whose detail names the upload grant. Everything else above holds for it. Tests: `TestR_HF_028_*` in
  [downloadgrant](../../internal/auth/downloadgrant/grant_test.go), [internal/auth](../../internal/auth/grant_test.go),
  [dispatch](../../internal/api/dispatch/grant_test.go) and [formats](../../internal/formats/formats_test.go).

Acceptance criteria:

- A grant minted for a token on `GET /api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.2.0/archive.tar.gz` admits the request;
  the same grant on another path, another host, after `qdr_exp`, with another `qdr_tid` or an unknown key ID is refused with
  `invalid_grant`; a grant whose token was revoked after the minting is refused, and so is one signed with the ring's key for a token
  whose stored hash the signer did not know (unit, `internal/auth`, milliseconds).
- A grant on a route that declares none is refused; `Authorization` wins over a grant; an anonymous request receives no grant (unit).
- The scrubber redacts `qdr_sig` and keeps `qdr_tid` (unit, `internal/observability`).
- Tests: `TestR_EP_021_*` in [downloadgrant](../../internal/auth/downloadgrant/grant_test.go), [internal/auth](../../internal/auth/grant_test.go),
  [formathost](../../internal/formathost/grants_test.go), [dispatch](../../internal/api/dispatch/grant_test.go),
  [formats](../../internal/formats/formats_test.go), [token](../../internal/auth/token/validate_test.go),
  [observability](../../internal/observability/redact_grant_test.go); against the token table in the integration area `identity`
  ([downloadgrant_test.go](../../test/integration/identity/downloadgrant_test.go)).
- The first consumer's case: [formats/terraform.md](formats/terraform.md) R-TF-005 (integration area `terraformlocal`).

### R-EP-023 · A grant for a registry token's request, with a route's own life
Priority: **P2** · Covers: quader-only

Built (2026-12-12, package OL-P3 of the Ollama plan): the two fields and their rules in [route.go](../../internal/formats/route.go) and
`checkDownloadGrant` of [formats.go](../../internal/formats/formats.go), the minting in
[formathost/grants.go](../../internal/formathost/grants.go), the route's life in `Signer.Mint`
([downloadgrant](../../internal/auth/downloadgrant/grant.go)), an Ollama key's grant in [grant.go](../../internal/auth/grant.go) and the
stage's match below the bound `/v2/` in `Dispatcher.DownloadGrantRoute`. The fixture `testformat.Registry` declares both on its blob, and
the Ollama format's blob does (package OL-2). Needed by [formats/ollama.md](formats/ollama.md) R-OLL-007: Ollama authenticates a blob's `GET` with a registry token
and reads the blob's parts from the answer's `Location` without a credential, for as long as the download runs.

- **A registry token's request** ([Q-EP-109](#q-ep-109--a-registry-tokens-request-gets-a-grant-on-a-route-that-declares-it-bound-to-the-credential-it-narrows)).
  On a route that declares `Route.RegistryTokenGrant` beside `DownloadGrant`, `Host.DownloadGrants().URL` mints the grant for a request
  a registry token authenticated (R-OCI-005), bound to the Quader credential the token narrows: `qdr_tid` is that credential's ID, an
  Ollama key's (R-AUTH-049) or a token's. The grant's path is the request's own, which the registry token's grant admitted; a URL of
  another path is the format's error. The MAC binds the grant to that path, and at use the credential is decided on that path as
  R-EP-021 has it. An anonymous registry token and a scan token get no grant. Every other route keeps Q-EP-107.
- **A route's own life** ([Q-EP-110](#q-ep-110--a-route-may-give-its-grants-a-life-of-up-to-24-hours)). `Route.DownloadGrantTTL` sets
  the life of the grants a route's answers mint, at most 24 hours and never later than the credential's own expiry (for a registry
  token, the credential it narrows, not the token's minutes); without it `server.download_grant_ttl` applies.
- **Not in the registry root's format.** `Register` refuses both fields there, as it refuses `DownloadGrant` (R-EP-021), a life above 24
  hours, either field on a route that declares no grant, and `RegistryTokenGrant` where no registry token arrives: on a route outside
  `v2/` or of a format that does not declare `BoundRegistry` (R-EP-022).
- Everything else of R-EP-021 holds: the form, the refusals, the logs' redaction of `qdr_sig`, and a grant that cannot be listed or
  revoked by itself and ends with its credential.

Acceptance criteria:

- Unit (`internal/formathost`, `internal/auth`): on a route that declares both, a request authenticated by a registry token gets a grant
  whose `qdr_tid` is the credential the token names and whose `qdr_exp` is the route's life, capped by the credential's expiry; on a route
  without `RegistryTokenGrant` it gets none; the grant admits its path until its `qdr_exp` and not after the credential's revocation
  (`TestR_EP_023_ARegistryTokensRequestGetsAGrantOfItsRoutesLife`).
- Unit (`internal/formats`): `Register` refuses a life above 24 hours, either field on a route without `DownloadGrant`, either field in
  the registry root's format, and `RegistryTokenGrant` where no registry token arrives (`TestR_EP_023_RegisterHoldsARoutesOwnGrantToItsRules`).
- Unit (`internal/api/dispatch`): the stage's question is answered below the bound `/v2/` as the dispatcher serves it
  (`TestR_EP_023_TheStagesGrantMatchCoversTheBoundV2`).

## Exposure rules

### R-EP-012 · Exposure rules: model, validation and storage
Priority: **MVP** · Covers: quader-only

- **Mode.** An endpoint with `exposure: all` has no ceiling. An endpoint with `exposure: rules`
  exposes nothing until a rule admits it (deny by default). Rules of an endpoint in mode `all` are
  stored and have no effect.
- **A rule** belongs to one endpoint and one repository, named by its qualified name
  `<projectKey>/<repoKey>` and stored by ID (Q-EP-8), and narrows by these dimensions. The name is an
  instance context of [authorization.md](authorization.md) R-AUTHZ-004 that admits exactly one
  repository: a bare key, a pattern or a class answers `422` `invalid_pattern`. Because the rule holds
  the ID, it follows a repository moved to another project
  ([repositories-and-proxy.md](repositories-and-proxy.md#r-repo-060--move-a-repository-to-another-project))
  and reads back with its new address.

| Dimension | Syntax | Default |
|---|---|---|
| `packages` | include and exclude name globs of R-AUTHZ-005 (the one matcher of [storage.md](storage.md) Q-STOR-9), with the format's case rule | unrestricted |
| `paths` | include and exclude path patterns of R-AUTHZ-005 | unrestricted |
| `versions` | include and exclude name globs over the normalized version (Q-STOR-9), and `range`: one version range in the format's native syntax (npm: `>=2.0.0 <4`; NuGet: `[2.0,4.0)`), validated by the format (R-EP-018). A literal entry not in the form the format asks about, its canonical form unless it declares another (NuGet `2.1` for `2.1.0`; Cargo's keeps the build metadata, [Q-CARGO-13020](formats/cargo.md#q-cargo-13020--a-rule-names-a-version-with-its-build-metadata)) and an upper-case pattern of a format whose canonical form is lower case answer `422 invalid_pattern` (Q-EP-69) | unrestricted, no range |
| `prereleases` | `true` exposes pre-release versions (a SemVer pre-release identifier; NuGet's pre-release label). A format without the versions dimension takes only `false`, which refuses no version there ([Q-EP-117](#q-ep-117--a-rule-of-a-format-without-the-versions-dimension-refuses-no-version)) | `false` |
| `distTags` | include and exclude globs over tag names, for formats with tags (npm) | every tag |
| `enabled` | `false` makes the rule admit nothing | `true` |

- **Matching.** An item is exposed on endpoint E when at least one enabled rule of E for the
  addressed repository admits it. A rule admits it when the package, path and version dimensions
  all match: an empty include list leaves a dimension unrestricted, an exclude match removes the
  item, the version lies in `range` when one is set, and a pre-release only with `prereleases`.
  Exclude wins inside a rule and nowhere else, so rules add up like grants (R-AUTHZ-001).
  - A coordinate without a version (a package document, a dist-tag document) is admitted when a
    rule admits its package; its versions are then filtered inside the document (R-EP-018).
  - On a format with package names the `paths` dimension meets the path the coordinate carries: a protocol request's
    canonical path, and for a package, its versions and its tags in the format's document view and in check-exposure the
    path of the package's document (npm `<name>`, NuGet `<id>/index.json`). A version is judged on that path, as its
    package, and by the `versions` dimension; a path pattern the format places inside a package is refused at the save
    with 422 `invalid_pattern` ([authorization.md](authorization.md) Q-AUTHZ-255). An item that names a package and no
    path fails a rule with path patterns ([authorization.md](authorization.md) Q-AUTHZ-250, Q-AUTHZ-251). On a format whose
    packages have no path (the ClamAV definitions) a path pattern that restricts is refused the same way, with the repository named
    on the entry; the editor offers no paths for such a repository and says why ([authorization.md](authorization.md) Q-AUTHZ-343).
  - A repository-level coordinate (a service index, a search, the registry root) is admitted when
    E has an enabled rule for the repository; listed items are filtered per item.
  - A path without a package is decided as the repository's, admitted by an enabled rule of E for the repository, where the format
    says so: it cuts every such document to the endpoint's view (`ExposureDimensions.Documents`: RPM, whose roots' metadata list every
    package, and apk, whose directories' indexes do ([formats/alpine.md](formats/alpine.md) Q-APK-74), [Q-EP-115](#q-ep-115--a-format-declares-the-classes-an-endpoint-exposes-whole-and-the-documents-it-cuts)), or the path
    names nothing the repository holds (`ExposureDimensions.RepositoryPaths`: Go's relayed `supported`, `latest` and tiles of the
    checksum database, [Q-EP-118](#q-ep-118--a-path-that-names-nothing-the-repository-holds-is-decided-on-the-repository)). On any other
    format with package names such a path fails every rule. The grants decide a cut document on its path and a path that names nothing
    the repository holds on the repository ([authorization.md](authorization.md) Q-AUTHZ-460).
  - A version of a format without the versions dimension (the ClamAV definitions) is admitted with its package: such a rule
    narrows by package and path alone ([Q-EP-117](#q-ep-117--a-rule-of-a-format-without-the-versions-dimension-refuses-no-version)).
  - A tag is visible when a rule that admits its package admits the tag name and the version the
    tag points to is exposed; npm re-points `latest` ([formats/npm.md](formats/npm.md) R-NPM-048).
- **Example rule** *(example)*:

```json
{
  "name": "acme-sdk",
  "description": "SDK releases for customers",
  "repository": "web/npm-customers",
  "enabled": true,
  "packages": {"include": ["@acme/sdk", "@acme/sdk-*"], "exclude": ["@acme/sdk-internal"]},
  "paths": {"include": [], "exclude": []},
  "versions": {"include": [], "exclude": ["2.0.1"], "range": ">=2.0.0"},
  "prereleases": false,
  "distTags": {"include": ["latest", "lts"], "exclude": []}
}
```

- **Data model.**

```sql
CREATE TABLE endpoint_exposure_rule (
  id           uuid        PRIMARY KEY,                       -- UUIDv7
  endpoint     text        NOT NULL CHECK (endpoint ~ '^[a-z][a-z0-9-]{0,19}$'),
  name         text        NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9._-]{0,63}$'),
  description  text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
  repo_id      bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  enabled      boolean     NOT NULL DEFAULT true,
  packages     jsonb       NOT NULL DEFAULT '{"include": [], "exclude": []}',
  paths        jsonb       NOT NULL DEFAULT '{"include": [], "exclude": []}',
  versions     jsonb       NOT NULL DEFAULT '{"include": [], "exclude": [], "range": null}',
  prereleases  boolean     NOT NULL DEFAULT false,
  dist_tags    jsonb       NOT NULL DEFAULT '{"include": [], "exclude": []}',
  revision     bigint      NOT NULL DEFAULT 1,                -- ETag (R-API-012)
  created_at   timestamptz NOT NULL DEFAULT now(),
  created_by   uuid        REFERENCES principal (id) ON DELETE SET NULL,
  updated_at   timestamptz NOT NULL DEFAULT now(),
  updated_by   uuid        REFERENCES principal (id) ON DELETE SET NULL,
  UNIQUE (endpoint, name)
);
CREATE INDEX endpoint_exposure_rule_repo ON endpoint_exposure_rule (repo_id);
```

  - Export class `data` ([backup-and-restore.md](backup-and-restore.md) R-BAK-004). `revision` is a
    client-visible ETag and is registered with `meta.RegisterRevisionColumn`, so a restore raises it
    (R-BAK-022).
  - Every write records itself in the change area `authz` ([architecture.md](architecture.md)
    R-ARCH-018), and the compiled grant index of R-AUTHZ-028 holds the rules. A rule change
    therefore follows the same propagation bound, the same fail-closed wait on a stale index and the
    same `Quader-Authz-Min-Epoch` header as a policy change (R-AUTHZ-032). No rule is read from
    Valkey.
  - Deleting a repository deletes its rules through the foreign key, audited as
    `endpoint.exposure.deleted` with cause `repository_deleted`; a repository created later under
    the same address is not exposed. A rule is created under a share of the repository's row, so the
    deletion waits for it and records it, or the rule finds the repository gone (422).
  - Rules whose endpoint is not configured stay stored and inert: the API reports them with
    `"inert": true`, and a replica logs a warning per such endpoint name with its rule count at
    startup (H-58).
- **Limits.** At most 1,000 rules per endpoint; pattern lists as R-AUTHZ-005 (each pattern 1 to
  1,024 characters, at most 256 per list); a range of at most 256 characters.
- **Validation** (`422 validation_failed`, each problem `invalid_value` with its reason): `unknown` (no such repository);
  `pattern` (also a repository named without its project); `version_range` (the
  format refuses the range); `not_for_kind` (a non-empty `versions` or `distTags` for a
  format without versions or tags, or a non-empty `packages` for a format without package names; on a
  repository of a class its format exposes whole, as RPM's and apk's remotes (`ExposureDimensions.Whole`, Q-EP-115), each of
  `packages`, `versions` and `distTags` that narrows and a path pattern that restricts, with the format's reason);
  `not_for_kind` at `/repository` (a format without exposure support, R-EP-018); `pattern` also for a path pattern with
  an upper-case letter on a repository of a format with lower-case paths (NuGet, [authorization.md](authorization.md)
  Q-AUTHZ-253; the paths of such a repository are compared in lower case, Q-AUTHZ-254). Saved with a warning:
  `path_patterns_on_package_format`, as for policies (R-AUTHZ-005), and `endpoint_not_in_rules_mode`
  when the endpoint's mode is `all`.

Acceptance criteria:

- Fixture: `web/npm-customers` (virtual over `npm-internal` of project `web`) holds `@acme/sdk` 1.9.0, 2.0.0, 2.0.1,
  2.1.0-rc.1 and 2.1.0, `@acme/sdk-internal` 1.0.0 and `@acme/billing` 3.0.0, with the example rule
  on `customers`. Exposed: `@acme/sdk` 2.0.0 and 2.1.0. Hidden: 1.9.0 (range), 2.0.1 (exclude),
  2.1.0-rc.1 (pre-release), `@acme/sdk-internal` (package exclude) and `@acme/billing` (no rule).
- A rule with `"range": ">=2.0.0 <"` answers `422` with the reason `version_range`; a rule with
  `distTags.include` on a NuGet repository answers `422` with the reason `not_for_kind`.
- Deleting `web/npm-customers` removes its rules; a re-created `web/npm-customers` exposes nothing. A rule
  whose `repository` is `npm-customers` (no project) answers `422` with the reason `pattern`.
- A rule written through replica A takes effect on replica B within the bound of R-AUTHZ-028, also
  with Valkey stopped, and at once for a request that sends the returned epoch in
  `Quader-Authz-Min-Epoch`.

### R-EP-013 · Exposure as a ceiling in the decision point
Priority: **MVP** · Covers: IAM-032

- **The formula.** On endpoint E, the effective right is the principal's grants ∩ the token scope
  (∩ the CI caps and the triggering-user bound) ∩ the exposure of E. Exposure only narrows: an
  exposed item still needs a grant. It binds every subject, administrators and `content:bypass`
  included (Q-EP-12), and the anonymous principal.
- **Placement** ([authorization.md](authorization.md) R-AUTHZ-015). `Allowed` checks the ceiling
  first, before `content:bypass`, for the endpoint the subject carries (`Subject.Endpoint`, set by
  the one conversion from the listener's endpoint, Q-EP-20) and against the addressed repository of
  the coordinate, which `WithRepo` does not change (Q-EP-11). The addressed repository says which rules apply; the names they are
  matched against are those of the repository decided, and a virtual repository admits, before a member is chosen, what one of its
  members could admit ([formats/oci.md](formats/oci.md#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides) Q-OCI-29060):

```go
func Allowed(sub Subject, idx *Index, a Action, c Coordinate) bool {
    if !idx.Exposure(sub.Endpoint).Admits(a, c.Addressed, c) {    // R-EP-013: every subject
        return false
    }
    if sub.Capabilities().Has(ContentBypass) {
        return true
    }
    // … unchanged (R-AUTHZ-015)
}
```

  The virtual gate, member selection (`MemberUsable`), the populate check and the commit-time
  re-check therefore all see the ceiling. The decision point applies it to every action of a
  coordinate right after the anonymous gate and before the repository lookup, a write's read-only
  refusal before a read's hidden one
  ([Q-EP-21](#q-ep-21--where-the-ceiling-sits-in-the-evaluation-order)), for the endpoint the
  request arrived on, which the subject carries from the listener ([Q-EP-20](#q-ep-20--how-the-endpoint-of-a-request-reaches-the-decision-point)):
  the coordinate has no endpoint, so a decision cannot be made under another endpoint's ceiling, and
  a subject without an endpoint (a job, a command) has none.
- **Reads only** (Q-EP-9). On an endpoint with `exposure: rules`, `Admits` refuses every action
  other than `read`. The populate check asks it for the read alone (R-EP-019).
- **Beside it, a Bastion's distribution** ([authorization.md](authorization.md) R-AUTHZ-043). A
  request that came through a Bastion carries its registration (`Subject.Bastion`), whose
  distribution is a second ceiling of the same kind, applied in the same place and bound to every
  subject: the addressed repository and the coordinate's repository must be distributed there, and
  only `read` passes. A Bastion uses the default endpoint, so on an endpoint in mode `all` the
  distribution is the only ceiling of such a request.
- **Answers** ([authorization.md](authorization.md) R-AUTHZ-016):
  - a read-type request that exposure does not admit answers `404`, byte-identical to the `404` for
    a missing resource on the same endpoint; exposure is decided before the existence lookup, so
    neither the body nor the work done depends on existence (Q-EP-4);
  - a write-type request on an endpoint with `exposure: rules` answers `403` `endpoint_read_only`,
    whether or not its target exists;
  - a request without a credential that the endpoint requires gets `401` first, as R-AUTHZ-016
    orders it;
  - `hideExistence: false` (R-AUTHZ-017, P1) never applies to exposure: a refused read stays `404`.
- `reasonFor` of R-AUTHZ-015 returns `deny.exposure` and `deny.endpoint_read_only`. The decision
  explanation (R-AUTHZ-024, Q-AUTHZ-400), asked with an endpoint, names the endpoint, the rule that exposes the item or the
  reason that hides it, as the exposure check of the endpoint names them; asked without one, it applies no exposure and says so.
- **Performance.** With 1,000 rules on an endpoint, the 1 ms p99 target of R-AUTHZ-015 holds for
  one `Decide` call including the ceiling. Matching a rule allocates nothing
  ([Q-EP-64](#q-ep-64--pattern-matching-in-the-decision-path-allocates-nothing-and-a-literal-lead-refuses-before-any-state-is-built)):
  one `Decide` makes 42 allocations, none per rule, and takes about 20 µs (rules whose patterns start
  with a literal) to 140 µs (rules whose patterns start with a wildcard) on one core of the
  development machine. `TestR_EP_013_CeilingPerformance` asserts the allocations (at most 100) per change and
  the median when the race detector is off, and the p99, in the CPU time of the deciding thread
  ([Q-EP-65](#q-ep-65--the-tail-of-r-ep-013-is-measured-in-the-cpu-time-of-the-deciding-thread)),
  only with `QUADER_PERF_GATE=1`, which `make test-performance` sets in the nightly run
  ([Q-ARCH-250](architecture.md#q-arch-250--a-p99-bound-in-microseconds-is-a-nightly-gate-and-the-per-change-test-asserts-allocations-and-the-median)).
- **The format contract's kit decides the same way.** Its in-memory host takes an endpoint's rules as an administrator writes them
  and decides every target of a request on them with the decision point's own code (`authz.RepositoryExposure`,
  [architecture.md](architecture.md#q-arch-1359--the-kit-decides-an-endpoints-exposure-with-the-decision-points-own-code) Q-ARCH-1359):
  a path without a package of a format with package names is hidden unless the format cuts its documents or declares the path the
  repository's (Q-EP-115, Q-EP-118), and a version of a format without the versions dimension is admitted with its package (Q-EP-117).
  A kit therefore cannot pass a read the server hides, nor hide one it serves.
  `TestR_EP_013_ARepositorysExposureDecidesAsTheDecisionPoint` compares both on the same rules (unit, milliseconds, no data).

Acceptance criteria (fixture of R-EP-012):

- On `customers`, with a SAT bound to `customers` whose service account holds `admin`
  (`{"inherit": true, "admin": true, "endpoints": ["customers"]}`): `npm view @acme/sdk@2.1.0`
  succeeds; `npm view @acme/sdk@1.9.0` and `npm view @acme/billing` get `E404`. Through `default`,
  an unbound administrator token sees every version.
- `GET …/@acme/sdk/-/sdk-1.9.0.tgz` (hidden) and `GET …/@acme/sdk/-/sdk-9.9.9.tgz` (missing) on
  `customers` answer byte-identical bodies apart from `X-Request-Id`, and the item lookup counter
  records no lookup for either.
- `npm publish` on `customers` with a bound token whose service account holds `deploy` answers
  `E403` with `endpoint_read_only`.
- A bound SAT of a service account without a grant on `web/npm-customers` gets `E404` for
  `@acme/sdk@2.1.0`: exposure never grants.
- Every row of R-AUTHZ-015's worked trace, repeated on an endpoint with `exposure: all`, gives the
  same result as on `default`.

### R-EP-014 · Exposure on raw files, listings and the management API
Priority: **MVP** · Covers: quader-only

- **Raw files.** On an endpoint with `files`, `/files/<projectKey>/<repoKey>/<path>` passes the ceiling with the
  coordinate the format plug-in gives the file: package name and version for npm and NuGet
  repositories, the path alone for generic ones. A folder listing (R-STOR-017, P1) lists only
  exposed entries, and a folder without an exposed entry answers `404`. A path of a format with
  package names that the format places in no package (an npm scope folder such as `@acme/`) is
  not exposed: no rule can say which versions of what it would show
  ([Q-EP-59](#q-ep-59--raw-paths-of-a-format-with-package-names-on-an-endpoint-with-rules)). A file whose
  path names a digest and no version (an image's manifest or layer) is exposed as the format's protocol exposes the
  digest ([Q-EP-119](#q-ep-119--a-file-stored-under-a-digest-is-exposed-as-the-format-exposes-the-digest)). A stored
  file whose path names a package and no version is not exposed where the format's rules cut versions, unless it is a file of the one
  version its stored row names, which decides it
  ([Q-EP-78360](#q-ep-78360--a-stored-file-whose-path-names-no-version-is-not-exposed)).
  The items operations of the management API decide their paths the same way.
- **Generic repositories** are exposed through `paths`; a rule with a non-empty `packages`,
  `versions` or `distTags` for one answers `422` with the reason `not_for_kind`.
- **Management API.** On an endpoint with `api`, every listing, search result, count and item read
  that R-AUTHZ-016 filters per item is filtered by exposure as well: the repository list shows only
  repositories with an enabled rule, and the packages, items and search operations (R-API-022,
  R-API-025, R-API-028, R-API-029) list only exposed packages, versions and files. Counts and totals
  are computed after the filter. A holder of `repositories:read-config`, who lists and reads every
  repository without a read grant, is bound the same way (Q-EP-12): the list shows the exposed
  repositories only, and reading another one answers the `404` of a missing one. The decision explanation (R-AUTHZ-024) describes a
  repository without an enabled rule as a missing one, and answers a package or a path no rule exposes with the exposure alone, for
  every caller ([Q-AUTHZ-472](authorization.md#q-authz-472--the-endpoint-an-explanation-is-asked-on-decides-whether-the-repository-exists)). Capability operations (users, policies, settings) are not content;
  they need their capability, and the endpoint's credential rules decide who can present one
  (R-EP-010).

Acceptance criteria:

- `web/generic-local` with a rule `paths.include: ["releases/**"]` on `customers` (surface
  `[packages, files]`): `GET /files/web/generic-local/releases/1.0/app.zip` answers `200`, and
  `GET /files/web/generic-local/internal/x.bin` answers a `404` byte-identical to a missing file.
- With `api` added to `customers`, `GET /api/v1/repositories` lists only `web/npm-customers` and
  `web/generic-local`, and `GET /api/v1/packages?repository=web/npm-customers` lists `@acme/sdk` with the
  versions 2.0.0 and 2.1.0 only.
- A rule with `packages.include` on `web/generic-local` answers `422` with the reason `not_for_kind`.
- With `files` on `customers` and the rule `acme-sdk` of R-EP-012, `GET
  /files/web/npm-customers/@acme/sdk/-/sdk-1.9.0.tgz` answers a `404` byte-identical to a missing file
  (apart from the request's instance and ID), `…/sdk-2.1.0.tgz` answers `200`, and the listing of
  `/files/web/npm-customers/@acme/sdk/-/` holds `sdk-2.0.0.tgz` and `sdk-2.1.0.tgz` only
  (`TestR_EP_014_FilesOnAnEndpointWithRules`).
- With `files` and `api` on an endpoint whose rule on an OCI repository exposes `app:1.0` and not `app:2.0`, the manifest and the layer
  only `2.0` reaches answer the `404` of a missing file at `/files/`, as an item and with their properties, and no listing or search names
  them; those of `1.0` answer `200` (`TestR_EP_018_FormatsOnAnEndpointWithRules`; `TestR_EP_014_EveryRoadHidesWhatIsKept`).

### R-EP-015 · Rate-limit class per endpoint
Priority: **MVP** · Covers: BEYOND-030

- `server.endpoint_rate_limits` defines classes: `requests_per_second`, `burst` and `key`, which is
  `principal` (the token ID, or the client address for an anonymous request or a link) or `address` (the client
  address of R-ARCH-006). An address is the prefix of an anonymous subject ([usage-and-limits.md](usage-and-limits.md)
  R-LIM-002): an IPv4 address, an IPv6 client's `/64`. An endpoint's `rate_limit_class` names one; empty means none. The default is
  one class, `external`, with the request figures of the profile Standard
  ([Q-EP-6670](#q-ep-6670--a-further-endpoints-class-has-the-request-figures-of-standard-by-default-and-follows-the-token-services-caller)).
- The endpoint limiter runs at middleware step 7 of R-ARCH-005 for every request on the endpoint,
  package protocols included, before the classes of R-API-016 and R-AUTH-038, which still apply.
  A request it admits and the stage after it refuses (a class of R-API-016; on a protocol path a request figure or the block of the
  download limits) is given back to the class, so the class counts the requests stage 7 lets on and a client that retries after a
  429 of stage 7 does not fill its endpoint budget ([usage-and-limits.md](usage-and-limits.md#q-lim-110--an-upstream-request-step-9a-refuses-is-counted-nowhere-and-a-request-stage-7-refuses-is-given-back-to-the-endpoints-class)
  Q-LIM-110, `TestR_EP_015_ARequestStage7RefusesIsGivenBackToTheEndpointsClass`).
- The registry's token service (`/v2/_token`) authenticates its caller after this step. The class takes a token request from the
  address's bucket and, once the credential holds, moves it to the caller's: one from the caller's bucket, the address's unit given
  back, whether the caller's bucket has room or not. A full one answers the class's `429` before a name is looked up or a token is
  issued. A token request the caller's block or request figures refuse is given back to the class too. Without a credential, with a
  failed one and with the key `address` the request stays the address's (Q-EP-6670).
- On a protocol path the download limits of [usage-and-limits.md](usage-and-limits.md) apply as well: a request must fit the
  endpoint's class **and** its subject's budget and the remote's ceiling; neither replaces the other (R-LIM-005). The endpoint's class
  keys on the token ID, the limits on the subject (a user with all its tokens), so the two count different things.
- Each class is a limiter of [architecture.md](architecture.md) R-ARCH-034 named
  `endpoint_<class>`, with scope `cluster`; a hyphen of the class name is an underscore in the
  limiter name ([Q-EP-22](#q-ep-22--limiter-name-and-fallback-share-of-an-endpoint-class)). The
  bucket key includes the endpoint name, so two endpoints that share a class have separate budgets.
  While Valkey is unavailable, the per-replica share divides by the live replicas that serve the
  endpoint (the replica registry's `pool`, R-OPS-003): the web replicas of the replica's own pool
  and the replicas of the role `all`, at least 1.
- An exhausted bucket answers `429` `rate_limited` with `Retry-After` and the `RateLimit-Policy` and
  `RateLimit` fields of R-API-016 with the class name `endpoint:<class>`; on package protocols the
  body is the format's error shape (R-ARCH-023).

Acceptance criteria:

- With a class `external` of 50 requests a second and a burst of 200, a loop of 400 `npm view` with one bound token on `customers`
  receives `429` answers after the burst, each with `Retry-After`; a second bound token is not slowed
  down, and the first token's requests to another endpoint that accepts it are not either.
- In the `scatter` profile, which sets the class to the same numbers, 1,000 requests with one token on `customers` within 2 s are admitted at
  most 300 times, also with Valkey stopped, and `quader_ratelimit_fallback{limiter="endpoint_external"}`
  is 1 on every replica that serves `customers` while Valkey is stopped.
- Token requests of two tokens from one address are counted in two buckets and none stays in the address's; one past its token's bucket
  answers `429` with `Retry-After` and issues nothing (`TestR_EP_015_ATokenRequestIsChargedToTheCallerItAuthenticated`).
- The default class equals the request figures of Standard (`TestR_EP_015_TheDefaultClassIsTheRequestFiguresOfStandard`).

### R-EP-016 · Endpoint and exposure management API
Priority: **MVP** · Covers: quader-only

| Method | Path | Purpose | Permission |
|---|---|---|---|
| GET | `/api/v1/endpoints` | The configured endpoints (name, port, base URL, the web interface its page links name or none ([Q-EP-114](#q-ep-114--the-list-of-endpoints-names-the-web-interface-an-endpoints-links-name)), hosts, wildcard host, host-root bindings, pool, surface, credential rules, exposure mode, cache-fill policy, rate-limit class, and for an instance administrator the client certificates it admits ([Q-EP-79180](#q-ep-79180--an-endpoints-details-name-the-client-certificates-it-admits-to-an-administrator))) with their rule counts, plus the names of inert endpoints that still have rules | `endpoints:read` |
| GET | `/api/v1/endpoints/{endpoint}` | One endpoint | `endpoints:read` |
| GET | `/api/v1/endpoints/{endpoint}/exposure-rules` | Rules; filters `repository` (a qualified name `<projectKey>/<repoKey>`), `project` (the rules of the project's repositories), `package` (rules whose patterns admit the name) and `enabled`; cursor paging (R-API-010) | `endpoints:read`; `createdBy` and `updatedBy` only for an internal account ([Q-API-15270](api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)) |
| POST | `/api/v1/endpoints/{endpoint}/exposure-rules` | Create a rule | `endpoints:write`; recent authentication (R-API-007) |
| GET | `/api/v1/endpoints/{endpoint}/exposure-rules/{name}` | Read, with `ETag` | `endpoints:read` |
| PUT | `/api/v1/endpoints/{endpoint}/exposure-rules/{name}` | Replace; `If-Match` required (`428` without it); `name` and `repository` are immutable | `endpoints:write`; recent authentication |
| PATCH | `/api/v1/endpoints/{endpoint}/exposure-rules/{name}` | JSON merge patch on the stored rule, with the rules of PUT ([Q-EP-18](#q-ep-18--writing-an-exposure-rule-put-merge-patch-and-the-immutable-repository)) | `endpoints:write`; recent authentication |
| DELETE | `/api/v1/endpoints/{endpoint}/exposure-rules/{name}` | Delete | `endpoints:write`; recent authentication |
| POST | `/api/v1/endpoints/{endpoint}/check-exposure` | Dry run for one repository (its qualified name) and package, or for paths of a generic repository: exposed or not, the admitting rule or the reason, the exposed and hidden versions and paths and the visible tags; an optional draft `rule` is evaluated in place of the stored rule of its name ([Q-EP-19](#q-ep-19--what-check-exposure-checks-paths-and-the-editors-draft)) | `endpoints:read` and `read` on the repository |

- Endpoints themselves are file configuration (INV-15) and have no write operation. `{endpoint}` is
  a configured endpoint or an inert name that still has rules, whose rules can be read and deleted.
- Every successful write answers `Quader-Authz-Epoch` (R-API-052, R-AUTHZ-032).
- The writes of one endpoint's rules run one after the other. One that waits too long answers 503 `change_in_progress` with `Retry-After`
  and stores nothing ([Q-ARCH-48850](architecture.md#q-arch-48850--a-change-that-waits-too-long-for-another-one-says-so-in-one-of-two-codes)).
- `check-exposure` transfers no content and contacts no upstream; for a remote repository it reports
  the cached versions only. A request that names a package of a format with versions and no
  `versions` (absent or empty) judges the versions the repository stores of the package, and for a
  format with tags answers its tags with their visibility (`distTags`; Q-EP-61). It lists only what
  the caller may read: a package the caller may not read answers as one the repository does not
  hold, and a version, or a tag that points to one, the caller may not read is left out (Q-EP-62).
  The newest 1,000 versions and the first 1,000 tags are judged (Q-EP-63). Reasons: `exposed`, `no_rule`, `rule_disabled`, `package_excluded`,
  `path_excluded`, `version_excluded`, `out_of_range`, `prerelease`, `tag_excluded`.
- **A virtual repository with a Docker Hub member** is judged as before a member is chosen (R-EP-013). Where its members differ on the
  name, a warning says which one the answer holds for ([formats/oci.md](formats/oci.md#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides) Q-OCI-29060):

  | Warning | The name is exposed |
  |---|---|
  | `official_image_only` | as the official image of the Docker Hub member, not in another member |
  | `official_image_hidden` | in another member, not as the official image: a rule excludes its other spelling |
- **Capabilities.** `endpoints:read` and `endpoints:write` join the capability table of
  [authorization.md](authorization.md) R-AUTHZ-010: `admin` and `security-admin` hold both,
  `auditor` and `repository-admin` hold `endpoints:read`. Exposure and grants are separate keys: a
  holder of `policies:write` alone cannot open content to an endpoint, and a holder of
  `endpoints:write` alone cannot give anyone a right.
- **Audit** (R-OPS-016): `endpoint.exposure.created`, `endpoint.exposure.updated` (with
  `details.changes` and the before and after states) and `endpoint.exposure.deleted`, transactional;
  the update and delete events carry the revocation-journal flag (R-EP-020).

```json
{"repository": "web/npm-customers", "package": "@acme/sdk", "versions": ["1.9.0", "2.1.0"]}
```

*(example request of `check-exposure`)*

```json
{
  "endpoint": "customers",
  "repository": "web/npm-customers",
  "package": "@acme/sdk",
  "packageExposed": true,
  "versions": [
    {"version": "1.9.0", "exposed": false, "reason": "out_of_range"},
    {"version": "2.1.0", "exposed": true, "rule": "acme-sdk"}
  ],
  "distTags": [{"tag": "latest", "version": "2.1.0", "visible": true}],
  "exposureFingerprint": "sha256:5b1e…"
}
```

*(example response)*

Acceptance criteria:

- Create, read, replace and delete of the rule of R-EP-012 round-trip with ETags; a `PUT` without
  `If-Match` answers `428`; an `auditor` reads and gets `403` on `POST`.
- After a `DELETE` through replica A, `npm view @acme/sdk` on `customers` gets `E404` through every
  replica within the bound of R-AUTHZ-028.
- `check-exposure` without `versions` lists, for the fixture of R-EP-012, 1.9.0 as `out_of_range`,
  2.0.1 as `version_excluded`, 2.1.0-rc.1 as `prerelease`, and 2.0.0 and 2.1.0 as exposed.

### R-EP-017 · Endpoint administration screen
Priority: **MVP** · Covers: quader-only

- **Routes** ([api-and-ui.md](api-and-ui.md) R-UI-003): `/admin/endpoints` (the list: name, base URL,
  hosts, surface, exposure mode, rule count, pool; inert names flagged; the surface a list of identifiers that wraps between its items,
  [Q-UI-2348](api-and-ui.md#q-ui-2348--a-list-of-identifiers-in-a-cell-is-one-piece-per-item)), `/admin/endpoints/{endpoint}`
  (the configuration read-only, marked as coming from the configuration file, its links to the web interface among the details
  (Q-EP-114), for an instance administrator the client certificates it admits (Q-EP-79180), and the rule list in the shared data table:
  rule (name and description), repository, packages and paths, versions, pre-releases, enabled, and the row's copy button and
  menu with edit and delete; versions and pre-releases give their room below 64 rem of the list, and the rows stack where the columns do not fit (R-UI-174),
  [Q-UI-331](api-and-ui.md#q-ui-331--an-endpoints-rules-are-the-shared-data-table-and-a-rules-client-address-is-the-rows-copy-button)),
  `/admin/endpoints/{endpoint}/rules/new` and `/admin/endpoints/{endpoint}/rules/{name}`.
- **Rule editor.** One page like the policy editor ([api-and-ui.md](api-and-ui.md) R-UI-027, Q-UI-4):
  a repository picker of project and key (the rule stores the repository's qualified name), include and exclude lists with syntax help, the version range checked
  through the API, the pre-release switch, tag lists only for formats with tags, and `enabled`. For
  npm the range's help text says that a rule's range is evaluated with pre-releases included and the
  pre-release switch decides them, so it is wider for pre-releases than the same text in
  `npm install` (`>=2.0.0 <4` contains `2.1.0-beta`; [formats/npm.md](formats/npm.md) R-NPM-048,
  Q-NPM-16), and that a range is checked in npm's strict syntax. A
  preview panel fed by `check-exposure` (debounced 500 ms) shows, for a package typed into the
  tester, its exposed and hidden versions with their reasons. Saving shows a diff against the loaded
  revision and sends `PUT` with `If-Match`; recent authentication follows R-UI-042.
- For each repository a rule exposes, the screen offers its client address on that endpoint
  (`<base URL>/api/<format>/<projectKey>/<repoKey>/`) for handing to the consumers: the row's copy button, whose name and
  tooltip carry the address, and **Copy client address** in the row's menu; where the endpoint's surface does not serve the
  format's route family, a warning glyph named "This endpoint does not serve this address." stands in its place.
- The rule editor says each warning once: the mode `all` in the banner at the top of the page, whether the endpoint's
  configuration, the stored rule or the preview reports it; the preview's verdict names the rule that decided after a space and
  the reason only where the package is hidden.
- A banner warns when the endpoint's mode is `all`, because its rules have no effect there.
- The navigation entry appears for holders of `endpoints:read` (R-UI-005). English and German
  (R-UI-045), accessibility as R-UI-044.

Acceptance criteria:

- Creating the rule of R-EP-012 through the editor stores the same document as creating it through
  the API, and the preview for `@acme/sdk` lists the versions and reasons that `check-exposure`
  returns.
- The automated accessibility check reports no serious violation on the three screens.

## Package metadata and remote repositories

### R-EP-018 · Package metadata on an endpoint: filtering, URLs and cache keys
Priority: **MVP** · Covers: quader-only

- **Format contract** ([architecture.md](architecture.md) R-ARCH-008). A format that can be served on
  an endpoint with `exposure: rules` implements `Exposure() ExposureAdapter`:

```go
type ExposureAdapter interface {
    // ValidateRange checks one version range in the format's native syntax (R-EP-012).
    ValidateRange(expr string) error
    // Prerelease says whether a normalized version is a pre-release; ok is false for a string
    // that is no version of the format.
    Prerelease(version string) (pre, ok bool)
    // InRange says whether a normalized version lies in a validated range.
    InRange(version, expr string) bool
    // Dimensions says what rules may narrow: packages, versions, tags; the classes exposed
    // whole (Whole), whether the format cuts its documents without a package (Documents),
    // which paths without a package name nothing the repository holds (RepositoryPaths) and the
    // form in which a rule names a version where it is not the canonical one (VersionCanon).
    Dimensions() ExposureDimensions
}

// ExposureView answers from the compiled rules of one endpoint and one addressed repository.
// It is the shared half; the decision point's value also answers
// Tag(name, tag, version string) bool, which a format whose Dimensions include tags reads
// through an interface of its own (Q-ARCH-257).
type ExposureView interface {
    Package(name string) bool
    Version(name, version string) bool
}
```

  What an endpoint hides from a document (every version, file and tag the view does not expose,
  and the fields that refer to them) is the format's own filter over the view in the request's
  endpoint facts; no core code calls a filter, so the adapter has none (Q-ARCH-257).

  The first three methods are `catalog.Versioning`. `formats.Register` puts them, with
  `Dimensions`, into the format catalog, which the decision point reads when it compiles rules
  (R-EP-012): there is no second copy of a format's exposure facts and no bridge between the
  contract and `authz`. generic returns a paths-only adapter (`Dimensions` empty, `ValidateRange`
  refusing), so its repositories are exposed through paths alone
  (R-EP-014).

  The view is the request's, never the format's: the dispatcher reads it with the exposure
  fingerprint from the index the request decides on, so a document is filtered by the rules its
  validator names, and hands it to the format in the request's endpoint facts
  (`formats.EndpointFacts.Exposure`, nil where the endpoint does not restrict; an endpoint with
  rules whose view cannot be read exposes nothing). Whether the endpoint restricts is its listener's
  mode, so the built-in `scan` (R-EP-002), which no configured mode names, hands no view and the
  scanner's pull of a digest is not hidden. It answers with the matching of the ceiling
  (`authz.ExposureView`): `Package` and `Version` as `Admits` would, and `Tag` true when a rule that
  admits the package admits the tag name and the version is exposed
  ([Q-EP-55](#q-ep-55--where-a-format-gets-the-exposure-view-of-a-request)). The request made for a member of a virtual repository
  carries the same rules read in the member's names (`Request.Member`, `ExposureView.ForMember`).

  A format without the adapter is not exposable: on an endpoint with `exposure: rules` every read
  route answers the `404` of a missing resource and every write the `403` `endpoint_read_only` of
  R-EP-013, the order of Q-EP-21
  ([Q-EP-57](#q-ep-57--a-write-to-a-format-that-cannot-be-exposed)), and rules for its repositories
  are refused with `422` and the reason `not_for_kind` at `/repository` (fail closed). npm, NuGet, OCI, Go, Maven, Cargo, RPM, apk, RubyGems, Composer, pub, Conan, CRAN and Hex implement it
  ([formats/npm.md](formats/npm.md) R-NPM-048, [formats/nuget.md](formats/nuget.md) R-NUGET-034,
  [formats/oci.md](formats/oci.md) R-OCI-057: tags by a range over the tag order, digests by what an exposed tag reaches;
  [formats/go.md](formats/go.md) R-GO-021: module paths, versions and a range of Go's comparisons;
  [formats/maven.md](formats/maven.md) R-MVN-024: `groupId:artifactId`, versions and Maven's ranges;
  [formats/cargo.md](formats/cargo.md) R-CARGO-025: crate names, versions and Cargo's requirements;
  [formats/rpm.md](formats/rpm.md) R-RPM-029: package names, `<EVR>`s and a range of rpm's comparisons, a root's metadata cut and
  signed with the repository's key at the request, a remote exposed whole;
  [formats/alpine.md](formats/alpine.md) R-APK-025: package names, versions and a range of apk's order, a directory's indexes cut and
  signed with the repository's keys at the request, a remote exposed whole;
  [formats/rubygems.md](formats/rubygems.md) R-GEMS-026: gem names, versions and RubyGems' requirements;
  [formats/composer.md](formats/composer.md) R-COMPOSER-027: package names, normalized versions and Composer's constraints, both
  documents, the archives and the advisories' names;
  [formats/pub.md](formats/pub.md) R-PUB-022: package names, versions and pub's constraints, the listing with `latest` over what is
  left, the archives and the advisories;
  [formats/conan.md](formats/conan.md) R-CONAN-028: recipe names, versions and a range of Conan's on the version part, the search, the
  revision lists, `latest` and every file of a version;
  [formats/cran.md](formats/cran.md) R-CRAN-026: package names, versions and R's conditions without the name, every index with a name's
  newest admitted version as its entry, `Meta/archive.rds`, `Archive/` and every file;
  [formats/hex.md](formats/hex.md) R-HEX-025: package names, versions and Elixir's requirements by the order alone, the signed registry,
  every tarball and documentation and the package's information);
  a later format page states its filter before its repositories can be exposed.
- **What is filtered.** Every document that lists versions, files or tags: package documents,
  version lists, registrations, single-version and tag documents, search and autocomplete results.
  Counts (`totalHits`, `count`) count exposed items only. Every version a filtered document lists is
  downloadable by the same caller on the same endpoint, and a version no document lists is refused
  as an artifact (R-EP-013). The same holds for what a virtual repository's merge lists of a remote
  member the caller may not fill (on an endpoint with `cache_fill: false`, or by the member's
  `cacheFillAction`, R-AUTHZ-008): only what the member has cached. The format contract marks such a
  part `Restricted`, and check 5 of the conformance kit holds every format with a virtual adapter to it
  ([Q-EP-97](#q-ep-97--the-conformance-kit-holds-every-formats-merge-to-restricted)): OCI lists the
  tags whose manifest the member stored (R-OCI-027), and Debian,
  whose index is one signed document, serves such a caller a cached-only index
  ([formats/debian.md](formats/debian.md) Q-DEB-148). RPM, whose virtual's metadata are signed too, cuts them at the
  request for such a caller to the packages the member caches ([formats/rpm.md](formats/rpm.md) Q-RPM-96, Q-RPM-98). apk's virtual
  merge lists of such a member, on every endpoint, only the packages it stored ([formats/alpine.md](formats/alpine.md) Q-APK-49).
- **Order.** Filtering runs on every response, after the merge of a virtual repository and after
  the rewrite of a remote document, and before compression. Stored upstream documents stay
  unchanged. Check 35 of the conformance kit serves the local, remote and virtual documents its fixtures name, of a format whose
  rules narrow versions, on an endpoint whose rule hides one version, decided as the decision point decides it (R-EP-013), and holds
  the answer to naming it nowhere ([architecture.md](architecture.md) Q-ARCH-1304, Q-ARCH-1306, Q-ARCH-1359; a version list no fixture
  names is H-295).
- **URLs.** Every URL in a served document is built at serve time from the response base URL of the
  request's endpoint and host (R-EP-003, [repositories-and-proxy.md](repositories-and-proxy.md)
  R-REPO-043).
- **Only the addressed repository is named.** On an endpoint with `exposure: rules`, responses carry
  no `Quader-Resolved-From` (R-REPO-019), and no problem body names a repository other than the
  addressed one. The format boundary words every error of a virtual repository's route: kind, code,
  `Retry-After`, headers and the extension members that name nothing of the installation (`advisory`) stay, the detail names
  the addressed repository and the code's title, and a missing item is the one `404`. A refusal of the request itself (`400`,
  `401`, `405`, `412`, `416`, `501`, `403 endpoint_read_only`) keeps its sentence. The replica logs what it replaced in one line
  at level `info`, with the cause's own text; of a `404` only one whose code says why a member lacks the item (`not_cached_offline`)
  ([Q-EP-56](#q-ep-56--how-a-members-failure-is-reported-on-an-endpoint-with-rules)).
The files address holds to the same: a member's refusal or failure is worded as the addressed repository's, and an entry of a
  merged folder carries no `resolvedFrom`. npm's search links every hit's page in the addressed repository's project and orders hits
  of equal score by name ([formats/npm.md](formats/npm.md) Q-NPM-116, Q-NPM-100).
  The management API holds to the same: an operation on content names the addressed repository to every caller, administrators included,
  in its members, its URLs and its problems. The members of a virtual repository are its configuration (R-REPO-010) and are shown to its
  readers by the operations on the configuration alone
  ([Q-EP-44200](#q-ep-44200--the-management-api-names-the-addressed-repository-by-the-subject-and-one-test-holds-every-operation-to-it)).
  A document Quader signed names its holder and cannot be worded: Quader's attestation is served through a virtual repository only where a
  rule of the endpoint is on the member that holds the file ([signatures.md](signatures.md) R-SIG-054,
  [Q-EP-53990](#q-ep-53990--quaders-receipt-of-a-members-file-is-served-through-a-virtual-repository-where-a-rule-is-on-the-member)).
  A path, an id or a URL of an answer that must tell a virtual repository's members apart carries the member's tag (`formats.MemberTag`),
  never its key, on every endpoint: RPM's and Debian's member paths, Ansible's role ids, Terraform's
  `qdr_member` and the names of NuGet's vulnerability pages
  ([Q-EP-44290](#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id)).
- **No cache state.** On an endpoint with `exposure: rules` no answer of a format route carries
  `Cache-Status` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-047), whoever set it:
  the format, the remote or the virtual engine, or the headers of an error
  ([Q-EP-60](#q-ep-60--no-cache-status-on-an-endpoint-with-rules)).
- **Cache keys and validators.**
  - The keys of the rendition cache ([architecture.md](architecture.md) R-ARCH-018) and of the
    merged-metadata cache (R-REPO-020) include the endpoint name, because the endpoint's cache-fill
    policy changes what members contribute (R-EP-019). A cached filtered document is keyed
    additionally by the exposure fingerprint.
  - The `ETag` of every rendered, merged or filtered document moves at least with everything the caller is shown, so a `304` never
    confirms a copy that lists a version hidden since. It takes one of two forms
    ([Q-EP-34700](#q-ep-34700--a-validator-follows-what-the-caller-is-shown-or-the-state-of-its-source-by-where-the-document-is-made)):

    | Form | It moves with | Where |
    |---|---|---|
    | Made from the document's key: the endpoint, the exposure fingerprint, the caller's read set, the state of the source | every change of the source, also one the caller is not shown (H-60) | where a `304` is answered before the document is made, or the document is sent while it is written: npm (R-NPM-013), CRAN, RubyGems, a remote Ansible or Conda repository; a virtual Conda one for a caller with a read set |
    | Made from the bytes served, or from the key without the source's revision together with them | what the document shows | where the document is made before the answer in any case: Go, Maven (R-MVN-002), PyPI, Cargo, Hex, pub, Conan, Composer, Open VSX, Terraform, a local or a virtual Ansible repository, OCI's tags list (its `Link`: H-60), RPM's metadata (R-RPM-029), apk's indexes (R-APK-025), Helm's index (Q-HELM-44), NuGet on an endpoint with rules (Q-NUGET-87), a local Conda repository's indexes for a caller who reads some of its names, a remote's or a virtual one's shard index and a CRAN list made for one request |

    A document of the second form states no time the caller's view does not have: its date is that of the newest entry shown, or for apk's
    and Composer's the one its bytes were given. Where no such time is at hand it states none and no `Last-Modified` is sent: a virtual Conda
    repository's index and a CRAN list made for one request. RPM's `repomd.xml` keeps the revision of the published tree (H-60).
  - The exposure fingerprint is computed from the compiled index without a query.
  - Caches of unfiltered bytes keyed by content or by upstream request (the metadata bytes by digest
    of R-REPO-025, the forwarded NuGet search responses of R-NUGET-016) stay shared, because
    filtering and rewriting run on every use.
- Nothing of this is cached in Valkey ([architecture.md](architecture.md) Q-ARCH-16).

Acceptance criteria (fixture of R-EP-012):

- `npm view @acme/sdk versions` on `customers` prints `[ '2.0.0', '2.1.0' ]`, and through `default`
  every version.
- The package document's `ETag` on `customers` differs from the one on `default`. After a rule
  update that hides 2.0.0, a conditional request with the earlier `ETag` answers `200` with a
  document without 2.0.0, on every replica.
- A test format without the adapter answers `404` on every read route on `customers` (and `403`
  `endpoint_read_only` on a write, Q-EP-57), and a rule for its repository answers `422` with the
  reason `not_for_kind`.
- No response body or header captured on `customers` during the e2e run contains `quader.example.com`
  or the key of a member of `web/npm-customers`.

The Ansible Galaxy format has no exposure adapter (Q-ANS-25): its repositories are served on an endpoint without exposure rules.

### R-EP-019 · Cache-fill policy per endpoint
Priority: **MVP** · Covers: quader-only

- With `cache_fill: false` (the default of a further endpoint), no request on the endpoint makes
  Quader contact an upstream (Q-EP-5). Every subject fails the cache-fill check there
  ([authorization.md](authorization.md) R-AUTHZ-008, the `MemberUsable` step of R-AUTHZ-015), so a
  request is served exactly as for a caller who may read but not populate: what the cache holds,
  expired metadata served stale without a refresh, an uncached exposed artifact on a remote
  repository `403` `populate_not_permitted`, and through a virtual repository a miss
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-025 step 9, R-REPO-019). npm's
  rule for cached tarballs whose document is stale applies as for such a caller
  ([formats/npm.md](formats/npm.md) R-NPM-025). The setting travels in the subject with the
  endpoint's name (`Subject.CacheFill`, set by the one conversion from the listener's endpoint), so
  a collapsed fetch or a fanned-out member decision keeps it ([authorization.md](authorization.md)
  Q-AUTHZ-153).
- Forwarded search (R-NUGET-016) is not forwarded on such an endpoint; the remote answers with its
  cache-only search.
- With `cache_fill: true`, the subject's populate check decides, as on the default endpoint: on an
  endpoint with exposure rules too, for what the rules expose, also where `cacheFillAction` is
  `deploy` ([authorization.md](authorization.md) Q-AUTHZ-15390).
- A refused upstream contact increments `quader_endpoint_cache_fill_refused_total{endpoint}` and
  writes no negative entry (R-REPO-025 step 9). The remote engine counts the fills it refuses; the
  virtual engine counts each remote member it does not ask for an artifact because the endpoint
  does not fill caches, since that member is never handed to the remote engine
  ([Q-EP-58](#q-ep-58--who-counts-a-refused-upstream-contact-of-a-virtual-repository)).

Acceptance criteria:

- `web/npm-customers` gains the remote member `npmjs` (of project `web`), and a rule exposes `left-pad`. With
  `left-pad@1.3.0` not cached, `npm view left-pad@1.3.0` on `customers` gets `E404`, and the counting
  upstream records no request. After an internal `npm install left-pad@1.3.0` through `default`, the
  same command on `customers` succeeds.
- With `cache_fill: true` on `customers` and a bound token whose service account may populate
  `npmjs`, the first command fetches from the upstream.
- With `cacheFillAction: deploy` on `npmjs` too, a bound token that holds `deploy` there fetches an
  exposed, uncached version on `customers`; one with `read` alone gets `403`
  `populate_not_permitted`.

## Restores

### R-EP-020 · Exposure changes in the revocation journal
Priority: **MVP** · Covers: quader-only

A database restore to time *t* undoes the exposure narrowings made after *t*, which would show
consumers versions hidden since ([ha-and-helm.md](ha-and-helm.md) H-37). The journal of R-HA-054
re-applies them.

| Audit event, flagged `journal: revocation` | Entry carries | Replay |
|---|---|---|
| `endpoint.exposure.deleted` | Rule ID, endpoint, name, repository ID | Delete the rule |
| `endpoint.exposure.updated` | Rule ID, endpoint, name, repository ID; the state before and after the change: `enabled`, `packages`, `paths`, `versions`, `prereleases`, `distTags` | Update rule of R-HA-054 with the comparator below |

- **Comparator.** `narrows(current, after)` answers true only when all of the following hold, and
  false otherwise:
  1. endpoint and repository ID are equal;
  2. `after.enabled` implies `current.enabled`, and `after.prereleases` implies
     `current.prereleases`;
  3. in each of `packages`, `paths`, the version globs and `distTags`, the exclude list of `after`
     holds every exclude pattern of `current`, and when the include list of `current` is non-empty,
     the include list of `after` is non-empty and a subset of it; patterns are compared as the
     matcher compares them, without glob containment (as R-AUTHZ-031): package patterns folded
     with the format's name rule, paths, version globs and tag names as written;
  4. the ranges are equal as text, or `current` has none. A range is never compared by what it
     contains, so a moved bound is no narrowing the comparator proves
     ([Q-EP-79](#q-ep-79--the-exposure-comparator-proves-no-range-or-glob-containment-and-the-two-criteria-that-assumed-it-are-restated)).
- **Subject.** Replay finds the rule by endpoint and name, which never change, and acts only when
  the restored rule has the entry's rule ID and repository ID; otherwise the entry is `subject
  unknown`. A deletion whose rule the restored database does not hold is `already in effect`, and
  so is an update whose after-state the rule already has or is already within, so a resumed replay
  reports the entries it applied that way ([ha-and-helm.md](ha-and-helm.md) Q-HA-35020). A disabled rule
  counts by its lists and its range: an update that would suspend a rule that is disabled already is `already in effect`, with a
  note when they are not within the after-state ([ha-and-helm.md](ha-and-helm.md) Q-HA-77310)
  ([Q-EP-77](#q-ep-77--how-replay-identifies-an-exposure-rule-and-what-a-missing-foreign-or-already-narrowed-rule-reports)).
- **Unreadable states.** A journaled before- or after-state that is not exactly the state the
  rule service writes (an unknown or missing member, another type), or an after-state the API
  would refuse for the rule's repository (R-EP-012 validation), proves no narrowing: the update
  rule suspends the rule
  ([Q-EP-78](#q-ep-78--a-journaled-exposure-state-that-does-not-read-or-that-the-api-would-refuse-suspends-the-rule)).
- **Suspension** sets `enabled: false`. A disabled rule exposes nothing, and an administrator
  re-enables it from the after-state that the replay prints. Replay notifies the change area
  `authz`; like every replayed change it writes no audit event of its own, the replay's lines and
  `system.restore.journal_replayed` are the record ([authorization.md](authorization.md) Q-AUTHZ-232).
- Rules created after *t* are lost with the restore, which fails closed. Endpoint modes are file
  configuration and are not restored, so they are not journaled.

Acceptance criteria:

- A Quader backup is taken; then `acme-sdk` is narrowed by adding `2.0.0` to `versions.exclude` and
  a rule `beta` is deleted. `quader backup restore` of that backup into an empty installation
  reports both entries `applied`; afterwards `npm view @acme/sdk@2.0.0` on `customers` gets `E404`
  on every replica, and `beta` does not exist. A narrowing of the range itself (`">=2.0.0"` to
  `">=2.1.0"`) is reported `suspended`, and the rule reads back with `"enabled": false` (Q-EP-79).
- A journaled update that widens `packages.include` from `["@acme/sdk"]` to
  `["@acme/sdk", "@acme/*"]` is reported `skipped`; one that replaces `@acme/sdk` by `@acme/sdk-*`
  is reported `suspended`, and the rule reads back with `"enabled": false`. A replacement by the
  wider `@acme/*` is `suspended` as well, because patterns are not compared by glob containment.

## Worked example: a customer endpoint

The owner's case: internal npm and NuGet packages offered to customers through an external endpoint
that lists only what is released to them.

1. **Configuration.** The chart values of R-EP-008 with `customers` on port 8443, base URL
   `https://packages.example.com`, its own IngressClass `traefik-external`, a TLS Secret, and a pool.
   The rendered `quader.yaml` carries `server.endpoints.customers` and
   `server.endpoints.default.hosts: [quader.example.com]`.
2. **Repositories.** Virtual repositories `npm-customers` and `nuget-customers` of project `web` over
   the project's internal local repositories; no remote member, so customers resolve public
   dependencies from the public registries.
3. **Exposure.** The rule `acme-sdk` of R-EP-012 on `customers`, and a NuGet rule exposing
   `Acme.Sdk` from 2.0.0, without pre-releases.
4. **Principal.** A service account `customer-acme` of project `web` (`sa:web/customer-acme`) with a
   policy of the project that grants `read` on `npm-customers`, `nuget-customers` and their members,
   and the bound token of R-EP-011, which an Owner of `web` issues.
5. **Customer configuration** *(example)*:

```ini
# .npmrc: only the @acme scope points at Quader
@acme:registry=https://packages.example.com/api/npm/web/npm-customers/
//packages.example.com/api/npm/web/npm-customers/:_authToken=${ACME_QUADER_TOKEN}
```

```xml
<!-- nuget.config -->
<packageSources>
  <add key="acme" value="https://packages.example.com/api/nuget/web/nuget-customers/v3/index.json" />
</packageSources>
<packageSourceCredentials>
  <acme>
    <add key="Username" value="acme" />
    <add key="ClearTextPassword" value="%ACME_QUADER_TOKEN%" />
  </acme>
</packageSourceCredentials>
```

| # | Request | Steps | Result |
|---|---|---|---|
| 1 | `npm view @acme/sdk versions` with the customer token | endpoint `customers` from the listener; host in the set; SAT bound to `customers`; grant `read`; rule `acme-sdk`; document filtered | `[ '2.0.0', '2.1.0' ]`, tarball URLs on `packages.example.com` |
| 2 | `npm install @acme/sdk@1.9.0` | exposure: out of range | `E404`, as for a missing version |
| 3 | `npm view @acme/billing` | no rule | `E404` |
| 4 | The customer token against `https://quader.example.com/api/npm/web/npm-customers/` | default endpoint: the token is bound to `customers` | `E401` |
| 5 | An employee's PAT against `packages.example.com` | token type not accepted | `E401` |
| 6 | `npm publish` with the customer token | endpoint is read only | `E403` `endpoint_read_only` |
| 7 | `curl -H 'Host: quader.example.com'` to the customer Ingress address | effective host not in the set | `421` |
| 8 | `dotnet restore` of `Acme.Sdk 2.1.0` | as row 1 for NuGet (R-NUGET-034) | restored; the version list holds only exposed versions |

## Deferred

| Item | Note |
|---|---|
| Client setup snippets for a chosen endpoint | R-API-030 renders snippets for the default endpoint; an `endpoint` parameter that renders them on another endpoint's base URL is P1. Until then the endpoint screen shows the client address (R-EP-017). |
| Channel exposure | Exposing a version only while a named tag points to it would make versions disappear from lockfiles when the tag moves; not specified. |
| Writes through an endpoint with exposure rules | Read only in the MVP (Q-EP-9). |
| Sign-in and the UI on further endpoints | Default endpoint only (Q-EP-13). |
| Exposure rules in configuration documents | They join R-OPS-029 as an object kind when configuration as code ships (P1, M9). |
| A binding chosen at the CI exchange | CI tokens are unbound in the MVP (R-EP-011). |

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-EP-1 · How the endpoint of a request is identified

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The owner wants an external endpoint through which customers retrieve selected internal packages.
Whatever identifies the endpoint is the security boundary between what customers and what employees
can reach.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The listener the connection arrived on | Each endpoint has its own port; `Host` only selects among the endpoint's own hosts | No request header can choose the endpoint; the edge route and the NetworkPolicy of each port decide who reaches which endpoint; a customer who sends another `Host` gets `421`, not the internal surface | One port, Service, edge route and NetworkPolicy per endpoint |
| (b) The `Host` header on one listener | Virtual hosts | One port | `Host` is client data: any client that reaches the listener picks the endpoint, so the boundary would rest on every edge never passing a foreign host; HTTP/2 reuses connections across hosts |
| (c) The TLS server name | The endpoint per connection | Fixed before the first request | Absent with plain HTTP; an edge that re-encrypts sends the Service name (R-HA-063); client data as well |
| (d) A path prefix | `/ext/api/npm/…` | One host | Changes INV-6 for every format; host-root routes cannot carry the prefix |

**Choice:** (a) — the endpoint is the listener's, and request data only selects among its hosts.

**Rationale:** The exposure ceiling is only as strong as the identification it hangs on. A port is
selected by the network path, which Kubernetes Services, edge routes and NetworkPolicies control;
every header is selected by the client. The cost, one more Service and route per endpoint, is
rendered by the chart (R-EP-008). The development agent would revisit this if a supported platform
could give Quader only one port, and would then fall back to (b) with an edge that is the only path
to the listener and rewrites `Host`.

**Applied in the spec:** R-EP-002 and R-EP-003 state the rule; [architecture.md](architecture.md)
R-ARCH-005 serves several client listeners and R-ARCH-006 limits forwarded hosts to the endpoint's
set; cross-page: INV-6 in [README.md](README.md) now names one client listener per endpoint and
identification by listener; [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

### Q-EP-2 · Where endpoint configuration and exposure rules live

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Everything in the file | Endpoints and their rules in `quader.yaml` | One place; GitOps | Every change of what customers see is a rolling restart; replicas disagree during the rollout; no audit trail and no ETag per change |
| (b) Everything in PostgreSQL | Endpoints and rules through the API | Runtime changes | A listener must be known before the database is reachable; a port or certificate change needs a restart and new Kubernetes objects anyway, which the chart renders from values |
| (c) Network binding in the file, exposure rules in PostgreSQL | Listener, hosts, base URL, certificates, pool, surface and credential rules in the file; rules through API and UI, audited | Each value lives where its lifecycle is, by the rule of R-ARCH-020; rules change at runtime, identically on every replica, with the bounds of the grant index | Two places to look; rules can outlive their endpoint name (H-58) |

**Choice:** (c), with the rules compiled into the grant index of R-AUTHZ-028.

**Rationale:** Which ports and hosts exist is a deployment fact that the chart must render as
Services and edge routes, so it belongs with the chart values. Which versions a customer may see is
a release decision that changes daily and must be audited and identical on every replica within a
bound. Compiling the rules into the grant index gives them the propagation, staleness and epoch
rules that policies already have, without a second mechanism. The development agent would revisit
this if exposure rules had to be managed as code before configuration documents ship (P1), which
would add them to R-OPS-029 earlier.

**Applied in the spec:** R-EP-001, R-EP-012; cross-page: INV-15 in [README.md](README.md) now
places endpoints in the file and exposure rules in PostgreSQL.

### Q-EP-3 · Separate pool or shared pods for a further endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Always the main `web` pods | Every listener on every `web` pod | No extra pods | External load competes with internal load; every pod opens the internal listener |
| (b) Always a pool of its own | A Deployment per further endpoint | Bulkhead and no internal listener on external pods, by construction | At least two more pods per endpoint under the HA rule, also for an internal second endpoint |
| (c) An optional pool per endpoint, off by default, recommended for endpoints with exposure rules | `pool.enabled` in the chart; NOTES.txt warns | Each installation chooses; the in-flight bulkhead (R-EP-002) and the NetworkPolicy per port hold either way | A small installation may run an external endpoint on shared pods |

**Choice:** (c).

**Rationale:** A pool buys availability isolation and a smaller set of open listeners, but not
smaller credentials: its process holds what every `web` replica holds (H-57). That benefit does not
justify two more pods for every endpoint, for example an internal one for CI runners. The per-endpoint
in-flight limit and the per-port NetworkPolicy are on in both layouts. The development agent would
make the pool the default for endpoints with exposure rules once a reduced-privilege role for pools
exists, or once an installation shows internal requests starved by external load.

**Applied in the spec:** R-EP-002 (listeners per pool, the bulkhead), R-EP-008 (the pool values);
cross-page: [ha-and-helm.md](ha-and-helm.md) R-HA-062 makes endpoint pools MVP.

### Q-EP-4 · The answer for content an endpoint does not expose

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `404`, identical to a missing resource; writes `403` `endpoint_read_only` | The rule of R-AUTHZ-016 for refused reads | No existence oracle: a customer cannot list the names of internal packages by probing; clients treat it as "not there" | Troubleshooting needs `check-exposure` |
| (b) `403` `not_exposed` | A distinct status | Easy to diagnose | Reveals which names exist internally |
| (c) `404` with a distinct body | Same status, other text | Easier logs | The body is an oracle as well |

**Choice:** (a).

**Rationale:** The point of an external endpoint is that its audience learns nothing about what it
is not given, and R-AUTHZ-016 already hides refused reads the same way. Writes are refused with
`403` whatever exists, so the refusal reveals nothing either. Administrators see the reason through
`check-exposure` and the audit event. The development agent would revisit this only if a package
client turned out to need a distinct status, and none is known.

**Applied in the spec:** R-EP-013; cross-page: [authorization.md](authorization.md) R-AUTHZ-016
gains both rows.

### Q-EP-5 · Cache fill from upstreams on further endpoints

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As on the default endpoint | The subject's populate action decides (R-AUTHZ-008) | Customers always get the newest upstream metadata | Customers decide what Quader downloads, spend the upstream's rate limits, and can probe upstreams through Quader |
| (b) Off by default, `cache_fill` per endpoint | Further endpoints serve what the cache holds unless configured otherwise | No upstream contact from outside by default; an internal second endpoint can switch it on | Customers see upstream content only after internal traffic fetched it |
| (c) Never on further endpoints | No setting | Simplest | Blocks a second internal endpoint, for example for CI runners |

**Choice:** (b).

**Rationale:** Which third-party packages enter the organization is an internal decision, and an
external audience should not be able to make Quader fetch or refresh anything. The setting keeps (a)
available where an endpoint serves internal clients. The development agent would revisit the default
if the owner's customers depend on upstream packages that internal traffic never fetches.

**Applied in the spec:** R-EP-019; cross-page: [authorization.md](authorization.md) R-AUTHZ-015's
`MemberUsable` and [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-025 step 9.

### Q-EP-6 · How far wildcard hosts and host-root bindings go

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Superseded in part by [Q-EP-76](#q-ep-76--a-host-root-binds-a-repository-by-project-and-key-and-the-label-binding-goes): the wildcard label binds no repository, and a host-root binding names `<projectKey>/<repoKey>`.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

The owner suspected that some registries cannot work without a wildcard host. The analysis in
[Host roots and wildcard hosts](#host-roots-and-wildcard-hosts) shows that no MVP format needs one,
that Docker Engine mirrors and Terraform discovery need a host whose root belongs to one repository,
and that only the OCI subdomain mode needs a wildcard.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Exact hosts only, no bindings | Path-based everywhere | Smallest | Docker Engine mirrors and Terraform cannot be served later without a redesign |
| (b) Exact hosts, at most one single-label wildcard per endpoint, and host-root bindings of exact hosts or of the wildcard label; the mechanism in the MVP, its consumers P1 | R-EP-003, R-EP-006, R-EP-007 | Covers every known host-root case; matches what certificates can express (one label); nothing to move when OCI and Terraform arrive | A mechanism without a consumer until P1 |
| (c) Several wildcards or patterns per endpoint | Regular expressions over hosts | Most flexible | Ambiguous matches, overlaps between endpoints, certificates that cannot cover them |

**Choice:** (b).

**Rationale:** The listener, the host check and the certificate selection are built in M0 anyway,
and a binding is one more context value on the same step; adding it later would revisit the
middleware, the route-table test and INV-6. One single-label wildcard is what a wildcard certificate
covers, so a broader pattern would only produce hosts that cannot get a valid certificate. The
development agent would revisit this if a client needed a multi-label wildcard.

**Applied in the spec:** R-EP-003, R-EP-006, R-EP-007; cross-page: INV-6 in [README.md](README.md)
reserves `/.well-known/` and names host-root bindings; [ha-and-helm.md](ha-and-helm.md) R-HA-041 and
Q-HA-4 now point at endpoint bindings for the subdomain mode and the dedicated registry host.

### Q-EP-7 · Endpoints in the beta

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

The owner was asked whether multiple endpoints belong in the beta. Until he answers or objects at the
walkthrough, the choice below stands.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) MVP, split over M0 to M3 | Foundation (listeners, hosts, TLS, surface, bindings, chart) in M0; exposure rules, credentials, API and UI in M1; npm filtering and cache-fill policy in M2; NuGet filtering in M3; journal entries in M5 | Each part lands with the subsystem it changes: listeners with the server shell, the ceiling with the decision point, filtering with each format | 21 more MVP requirements |
| (b) P1 after the beta | Built in the platform lane | A smaller beta | The decision point, the middleware chain and both format renderers would be revisited after they shipped |
| (c) The M0 foundation in the beta, exposure after it | Listeners and chart now | The expensive retrofit of the server shell is avoided | The owner's use case, customers seeing selected packages, is not usable in the beta |

**Choice:** (a).

**Rationale:** The parts that are expensive to add later are the ones this choice builds first: a
second listener touches the server shell, the chart and the TLS reloader of M0, and the ceiling
touches the one decision point of M1, whose tests every later milestone runs. Filtering is per
format and costs least when each format is built. The development agent would move R-EP-010 to
R-EP-020, R-NPM-048 and R-NUGET-034 to P1 and keep only the M0 foundation, option (c), if the owner
says the beta does not need customer endpoints.

**Applied in the spec:** the priorities on this page; cross-page:
[coverage/roadmap.md](../coverage/roadmap.md) M0 to M3 and M5, and
[the roadmap](../coverage/roadmap.md).

### Q-EP-8 · How exposure rules select repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One repository per rule, named by key and stored by ID | As for anonymous grants (R-AUTHZ-003) | A repository created later is never exposed by accident; a re-created key is not exposed; version ranges have one syntax per rule, because a rule has one format | One rule per repository |
| (b) The selectors of R-AUTHZ-004 | Keys, key patterns and classes | Fewer rules | `npm-*` would expose every future npm repository to customers; mixed formats make a range ambiguous |

**Choice:** (a).

**Rationale:** An external audience is the case R-AUTHZ-003 already decided for anonymous access:
dynamic selectors are refused, because their failure mode is silent exposure. Customers are normally
offered a few virtual repositories, so the rule count stays small. The development agent would
revisit this if an installation needed rules over hundreds of repositories.

**Applied in the spec:** R-EP-012.

### Q-EP-9 · Writes through an endpoint with exposure rules

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read only | Every action other than `read` is refused with `403` `endpoint_read_only` | The owner asked for retrieval; ownership, shadowing checks and quotas were designed for internal principals | No partner upload through an external endpoint |
| (b) Actions per rule | A rule lists the actions it admits | Partner upload endpoints | Ownership domains, the shadowing check and quotas would need a review for external principals first |

**Choice:** (a).

**Rationale:** Retrieval is the request, and every write path carries checks whose threat model
assumes internal publishers. An endpoint with `exposure: all` still accepts writes, so an internal
second endpoint is not limited. The development agent would revisit this when the owner names a
partner upload case. The fill of a remote's cache is no write of the client (R-EP-019).

**Applied in the spec:** R-EP-013.

### Q-EP-10 · Credentials a further endpoint accepts by default

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The same as the default endpoint | Sessions, PATs, SATs, CI tokens, anonymous per R-AUTH-037 | No configuration | Every employee token works from outside; a leaked customer token works inside |
| (b) Service-account tokens bound to the endpoint; no anonymous; no session | R-EP-010 defaults | Customer tokens work only on their endpoint, internal tokens do not work there, and both are machine credentials with an owner | An administrator issues a bound token per customer |
| (c) Anonymous by default | A public mirror | Zero setup for public content | Wrong default for selected internal content |

**Choice:** (b).

**Rationale:** Binding in both directions makes a leaked token useful only where it was meant to be
used. Service accounts are the existing way to give a machine an identity with its own grants
(R-AUTH-020). A public endpoint stays possible by setting `anonymous: true` and granting `anonymous`
explicitly. The development agent would revisit this if customers had to sign in interactively,
which needs Q-EP-13 first.

**Applied in the spec:** R-EP-010, R-EP-011; cross-page:
[identity-and-authentication.md](identity-and-authentication.md) R-AUTH-001, R-AUTH-024, R-AUTH-027.

### Q-EP-11 · Exposure on virtual repositories: the addressed repository or its members

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decided on the addressed repository | A rule on `npm-customers` decides what is retrievable through it, whichever member holds it | The operator writes what customers see through the address they use; members stay decided by grants (R-AUTHZ-009) | A new member holding names that match a rule widens what the rule exposes, as far as grants allow (H-61) |
| (b) Decided on the addressed repository and on every member | Rules on both | A member change exposes nothing new | Twice the rules; a member without a rule silently hides content, which is hard to diagnose |

**Choice:** (a).

**Rationale:** Exposure answers "what may come out of this door", and the door is the address. The
widening in (a) needs two independent changes, a member and a matching grant, and rules that name
packages exactly avoid it. The development agent would revisit this if H-61 is observed, and would
then add an optional member list to a rule.

**Applied in the spec:** R-EP-012, R-EP-013 (`c.Addressed`).

### Q-EP-12 · Whether administrators pass the exposure ceiling

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No: exposure binds every subject, `content:bypass` included | The ceiling is checked before the bypass | The endpoint is a property of the network path, not of the person; an administrator credential used from outside cannot see more than the endpoint shows | An administrator checks content through the default endpoint |
| (b) `content:bypass` passes exposure | As for grants | Administrators see everything everywhere | A leaked administrator token turns the customer endpoint into the internal one |

**Choice:** (a).

**Rationale:** The ceiling describes what may leave through an entry point, so it must not depend on
who asks. Administrators keep every right on the default endpoint. The development agent sees no
case for revisiting this; an emergency is handled through the default endpoint.

**Applied in the spec:** R-EP-013; cross-page: INV-9 in [README.md](README.md) intersects with the
endpoint's exposure, and [authorization.md](authorization.md) R-AUTHZ-001 and R-AUTHZ-015 name the
ceiling.

### Q-EP-13 · Sign-in and the UI on further endpoints

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The default endpoint only | `ui` is refused on further endpoints, and session cookies are evaluated nowhere else | Redirect URIs, post-logout URI and `__Host-` cookies stay bound to `server.base_url` (R-AUTH-003, Q-AUTH-2) | No browser portal for customers |
| (b) Per-endpoint redirect URIs and sessions | An OIDC client registration and a session per endpoint | A customer portal | Every provider registration, the cookie rules and CSRF would have to be specified per endpoint |

**Choice:** (a).

**Rationale:** The owner's case is package retrieval by clients, which needs no browser. (b) would
reopen the login design for a use case nobody asked for. The development agent would revisit this
when a customer portal is requested.

**Applied in the spec:** R-EP-005, R-EP-010.

### Q-EP-14 · Labels of the TLS series and of the ops series

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-127](../decisions.md#adr-127--transport-encryption-on-every-connection-quaders-listeners-included).

Context: the TLS families name the material of every listener, the endpoint listeners included, and the request families already
carry an `endpoint` label.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `kind`, `listener`, `name`; the listener is `client:<endpoint>` for a further endpoint | one family set for every listener | bounded by the configuration; one set of alerts; the endpoint is named where its listener is | the endpoint is part of the listener label, not its own label |
| (b) one family set per endpoint | a family name carries the endpoint | a dashboard selects one endpoint by name | the family set multiplies with the endpoints; names are not bounded by one rule |
| (c) an `endpoint` label on each TLS family | the same label as the request families | one label for every endpoint-scoped series | a second label that repeats `listener` for the same listener |

**Choice:** (a). The ops listener's series carry `endpoint=""`, the empty value the request families use on the ops listener.

**Rationale:** The listener label is already bounded by the configuration (at most sixteen further endpoints), and one family
set keeps the expiry and failed-rotation alerts identical for every listener. The development agent would revisit this when an
alert must select one endpoint across kinds of material.

**Applied in the spec:** [R-OPS-007](operations-and-observability.md) (label set of `quader_tls_*`), [R-EP-004](#r-ep-004--tls-on-endpoint-listeners-certificates-by-sni-wildcard-certificates-reload),
[R-EP-009](#r-ep-009--endpoint-observability) (the empty `endpoint` value on the ops listener).

### Q-EP-15 · Which forwarded host counts on an endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only the header family `server.forwarded_header` selects; no fallback | `Forwarded` `host=` or `X-Forwarded-Host`, one of them | the client cannot choose the host the edge did not write; the rule is one line | an edge that can only send the other family needs its setting changed |
| (b) `Forwarded` first, then `X-Forwarded-Host` | the earlier wording of this page | works with either edge | a client can send both, and the fallback picks the one the client chose when the edge sent none |
| (c) The request's `Host` only | no forwarded host | no header to trust | an edge that terminates on another host cannot route to an endpoint |

**Choice:** (a).

**Rationale:** The forwarded-host and the forwarded-address rules have one trust rule (R-ARCH-006): read the one family the edge
writes, never the other. An audit finding showed the fallback let a client choose the address that the edge had not written; the
same reasoning applies to the host. The development agent would revisit this only if the edge could not write its own family, and
then changes the setting, not the rule.

**Applied in the spec:** [R-ARCH-006](architecture.md#r-arch-006--client-address-and-trusted-proxies) (one family for address,
scheme and host), [R-EP-003](#r-ep-003--hosts-of-an-endpoint-allowlist-421-and-the-response-base-url) (forwarded host only from
the configured family).

### Q-EP-16 · Rendering of the endpoint map and of the pool values

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `admin config validate` prints `server.endpoints` as one JSON row; a pool's values are merged key by key over the web values | one value per map, the merge per key | the table stays readable; a value a pool does not set is kept | a JSON cell is less readable than a row per endpoint |
| (b) One row per endpoint key | a flat listing | every key is greppable | the listing grows with the endpoints and loses the map's shape |
| (c) A pool's values replace the web values as a whole | the pool is a complete copy | simple to read | a key that is not repeated in the pool is silently lost |

**Choice:** (a). The chart's merge (`quader.mergeValues`) takes each key of the pool over the web values, recursively, and a key set
to `false`, `0` or empty wins.

**Rationale:** The effective view is for the operator's review, and a map is one value in the environment as well (JSON in
`QUADER_SERVER_ENDPOINTS`), so one row matches what the operator writes. A key-wise merge is the only choice that keeps every web
setting a pool does not state. The development agent would revisit this when the effective view gets a structured form.

**Applied in the spec:** [R-EP-001](#r-ep-001--endpoints-and-their-configuration) (the effective view),
[R-EP-008](#r-ep-008--chart-rendering-of-endpoints) (pool values).

### Q-EP-17 · Backend TLS of a further endpoint's Ingress

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each key of the endpoint's `ingress.backendTLS` overrides the global block for that endpoint | a per-key override | a customer endpoint changes only the CA or the server name it needs | a reader must merge two blocks in the head |
| (b) A complete block per endpoint | each endpoint states every key | nothing is inherited | the same controller setting is repeated per endpoint |
| (c) The global block only | one setting for every Ingress | simplest | an endpoint that needs another CA cannot be served |

**Choice:** (a).

**Rationale:** Most of the backend settings (the controller, the verification on) are the same for every endpoint, and a
customer endpoint usually differs in one key. The merge is the one of Q-EP-16. The development agent would revisit this when an
endpoint needs a different controller in the same release.

**Applied in the spec:** [R-EP-008](#r-ep-008--chart-rendering-of-endpoints) (the Ingress of a further endpoint),
[R-HA-063](ha-and-helm.md#r-ha-063--chart-tls-wiring) (the backend settings of the Ingress).

### Q-EP-18 · Writing an exposure rule: PUT, merge patch and the immutable repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-EP-016 lists `PUT` only. The API conventions offer merge patch on every keyed resource (R-API-013), their
contract suite tests it, and the rule table of R-EP-017 toggles `enabled` per row. The journal comparator of R-EP-020
treats a rule whose repository changed as one that does not narrow.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PUT` only; the repository may change | As the table says | One write form | A toggle sends the whole rule; a repository change turns a narrowing edit into a suspension at a restore; the convention suite does not apply |
| (b) `PUT` and `PATCH` (merge patch); `name` and `repository` immutable | Both forms, one validation | The table can toggle `enabled` with a one-member patch and `If-Match`; the rule keeps one format and one range syntax; the convention suite runs on it unchanged | One more operation |
| (c) `PATCH` only | Partial updates | Small bodies | The editor's save is a whole document; a `PUT` of a `GET` body is the R-API-003 round trip |

**Choice:** (b). A different `repository` answers `422 validation_failed` with the pointer `/repository`; to move a rule,
create one for the other repository and delete the old one.

**Rationale:** Exposure is a ceiling, so the cost of a mistaken write is content shown to an outside audience; one validation
for both forms and a fixed repository keep every write reviewable against the rule it replaces, and the journal entry
compares like with like. The development agent would revisit the immutable repository if operators move rules between
repositories often, and would then journal a move as a deletion and a creation.

**Applied in the spec:** R-EP-016 (the `PATCH` row; `name` and `repository` immutable on `PUT`); cross-page:
[api-and-ui.md](api-and-ui.md) R-API-007 lists the exposure-rule writes.

### Q-EP-19 · What check-exposure checks: paths and the editor's draft

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the dry run of R-EP-016 takes a repository, a package and versions. Generic repositories have no packages and no
versions; they are exposed through `paths` (R-EP-014). The preview of the rule editor (R-EP-017) shows the effect of the
rule being edited, before it is saved.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Stored rules, packages and versions only | As written | Smallest | Nothing to check for the only format of M1; the preview shows the saved state, not the edit |
| (b) `paths` for the path dimension, and an optional draft `rule` evaluated in place of the stored rule of its name (or in addition) | The check answers for paths too; the draft is validated like a write and stored nowhere | The preview shows what the edit will do, with the same matcher the decision point uses; generic repositories can be checked | A larger request body |
| (c) A separate preview operation for drafts | Two operations | The stored-rule check stays as written | Two operations with one matcher; the UI calls both |

**Choice:** (b). `paths` items answer `path`, `exposed`, `rule` and `reason`; a draft with another repository than the check's
answers `422`; the exposure fingerprint is that of the stored rules, unaffected by the draft. Without `versions`, a format
with versions lists the package's stored versions (built for npm, Q-EP-61).

**Rationale:** The editor exists to change what customers see, and a preview of the saved state does not show the change. One
operation keeps one matcher behind the answer and behind the ceiling. The development agent would revisit this if drafts made
the check slow enough to need its own limits.

**Applied in the spec:** R-EP-016 (the `check-exposure` row).

### Q-EP-20 · How the endpoint of a request reaches the decision point

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.
Decided as (c) in M1 and rewritten here in place when the context was replaced by the subject (WP2.0).

Context: the exposure ceiling of an endpoint binds every decision of a request (R-EP-013), `Readable` of a listing takes no
coordinate, and every content route would have to fill a field. A route that forgets it would decide without the ceiling:
exposure would fail open. M1 chose the request context (c). Work that decides inside goroutines and on contexts the request does
not own is coming: a collapsed fetch (R-ARCH-033), where the single-flight leader runs on a detached context for followers that
arrived on different endpoints, and a fan-out over the members of a virtual repository and the probes of the shadowing check
(R-REPO-048). The subject is passed explicitly to every decision; the context is not.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each caller sets `Coordinate.Endpoint` | As the pseudo-code first read | Explicit | Fails open where a caller forgets it; `Readable` needs a new parameter |
| (b) The subject carries the endpoint | `Subject.Endpoint`, set by the one conversion `edge.SubjectFrom` from the listener's endpoint; every decision reads `sub.Endpoint` | The ceiling travels with the decision, whatever the context; a decision on a detached context, a flight leader and a fan-out probe keep it; one conversion | A subject built by hand has none; this is closed by the architecture test, which names a `Subject` built or edited outside `internal/authz` and `internal/api/edge` |
| (c) The chain puts the endpoint into the request context; the decision point reads it there | `authz.WithEndpoint`, set at stage 7 | A caller can neither forget it nor pick another endpoint's | A decision on another context than the request's has no ceiling (H-166 as it stood) |

**Choice:** (b). `authz.Subject` has the field `Endpoint string`, the name of the endpoint whose listener accepted the request
(R-EP-002). The field is a name, not a copy of the endpoint's policy: the exposure mode and the cache-fill policy of the
endpoint stay in the configuration, the one source, and the decision point resolves them per name. `Coordinate.Endpoint`,
`WithEndpoint`, `EndpointOf` and the context key are deleted, and stage 7 no longer touches the decision point. The audit column
`endpoint` of a decision event is the subject's; the exposure-rule service records the endpoint of the acting subject, because the
audit recorder fills the column from nothing but the event (`audit.Source` has no endpoint). The architecture test
(`CheckSubjectConstruction`, R-EP-013) refuses a composite literal, `new`, a variable without a value and an assignment to a field
of `authz.Subject` outside `internal/authz` and `internal/api/edge`, through import aliases and type aliases alike, and
an exported function of `internal/api/edge` that takes an endpoint and returns a subject.

**Rationale:** the endpoint is a property of the listener and has to travel with the decision, not with the call stack, once a
decision can run on a context the request does not own. What (b) risked, a subject made up by a caller, is what the typed rule
closes at build time, as R-EP-002 closes the making of an endpoint. The development agent would revisit this if a job that decides
on behalf of a request must apply the request's ceiling after the request is gone: then the endpoint is recorded in the job's
payload and put on the job's subject (H-166 names the case), and if a subject is ever built by reflection or generics, which the
rule does not see.

**Applied in the spec:** R-EP-013 (the placement bullet and the pseudo-code read `sub.Endpoint`); cross-page: R-AUTHZ-015 (the
pseudo-code decides on `DecideOn(ctx, idx, sub, c)` and `Allowed` uses `sub.Endpoint`; the bullet on the coordinate); H-166 in
[../security/endpoints-and-exposure.md](../security/endpoints-and-exposure.md).

### Q-EP-21 · Where the ceiling sits in the evaluation order

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context (written before the visibility levels replaced `requireAuthentication`, Q-AUTHZ-263): R-EP-013 places the ceiling first
in `Allowed`. In R-AUTHZ-015, `Decide` looked the repository up and refused an
anonymous request for a repository with `requireAuthentication` before `Allowed` ran, so on an endpoint with anonymous access
and exposure rules a missing repository (`404`) and a repository that requires authentication (`401`) would answer
differently whatever the rules say.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) First in `Allowed` | As written | The pseudo-code unchanged | The repository's existence and settings show through the answer before exposure is decided |
| (b) First in `Decide`, after the anonymous gate and before the repository lookup, for every action; read-only before hidden | The ceiling sees the addressed repository by key | A missing, a hidden and a protected repository give the same `404` on every endpoint with rules; a write is `403 endpoint_read_only` whether or not its target exists | The ceiling runs once more per coordinate than in (a)'s virtual gate |

**Choice:** (b). The anonymous gate of R-AUTH-037 stays first, so a request without a credential that the endpoint requires is
`401` as R-AUTHZ-016 orders it.

**Rationale:** Q-EP-4 says exposure is decided before the existence lookup so that neither the body nor the work depends on
existence; the repository's own settings are part of what must not show. The development agent sees no case for revisiting
this; on an endpoint in mode `all` the order makes no difference.

**Applied in the spec:** R-EP-013 (placement before the repository lookup).

### Q-EP-22 · Limiter name and fallback share of an endpoint class

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a class name may hold a hyphen (`^[a-z][a-z0-9-]{0,19}$`), a limiter name may not (R-ARCH-034). The share of
R-ARCH-034 divides by the live replicas of the role; an endpoint is served by the replicas of its pool.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `endpoint_<class>` with hyphens as underscores; the share counts the web replicas of the replica's own pool and the replicas of role `all` | One limiter per class; a per-limiter share | Class names stay as configured; the share is the set that serves the replica's endpoints, which all replicas of one pool share | A web pool that no endpoint names is counted apart from the main Deployment it serves with (H-167) |
| (b) Refuse hyphens in class names | Validation | Literal names | Breaks configurations the M0 validation accepts |
| (c) One limiter per endpoint | `endpoint_<class>_<endpoint>` | Exact share per endpoint | The metric label the spec names no longer exists; the limiter set grows with the endpoints |

**Choice:** (a). The limiter takes its share from a count of its own (`LimiterSet.NewLimiterShared`,
[architecture.md](architecture.md) Q-ARCH-45).

**Rationale:** Every endpoint a replica serves has the same serving replicas, so one count per replica is exact in the layouts
the chart renders. The development agent would revisit this if pools that serve the no-pool endpoints were rendered on purpose.

**Applied in the spec:** R-EP-015 (the name and the share).

### Q-EP-23 · An empty list of accepted token types

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `auth.token_types: []` is valid YAML. The authentication stage reads an empty list of accepted types as no
restriction, which is right for a caller that sets no rules and wrong for an operator who meant "no token".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Empty accepts every type | As the stage reads it | No change | An operator's "accept nothing" silently accepts every token, PATs included |
| (b) Empty accepts no token | A sentinel in the rules | Literal | A new field in the stage's contract; an anonymous-only endpoint is possible with `anonymous: true` anyway, where tokens do no harm |
| (c) Startup refuses an empty list | Validation names the key | No silent reading either way; one line of validation | An endpoint cannot be set to accept no token at all |

**Choice:** (c).

**Rationale:** A credential setting that fails open is the case R-OPS-028's validation exists for, and no use case needs an
endpoint that refuses every token while serving packages. The development agent would revisit this when such an endpoint is
asked for, and would then add (b).

**Applied in the spec:** R-EP-001 (the startup validation list).

### Q-EP-24 · Token listings show the bound endpoints that are not configured

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-EP-011 says that an endpoint removed from the configuration leaves its bound tokens unchanged and that token listings show the names under `"unknownEndpoints"`; the token representation had no such member.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Listings only | The member is on list items | Where the spec says it | `GET /tokens/{id}` and `/tokens/current` differ from a list item |
| (b) The token representation (chosen) | `unknownEndpoints` is a required array member of `Token` (list, inspection, current) | One representation | A member on an answer that creates a token would be empty by construction |

**Choice:** (b), not on the answer that creates a token (`TokenCreated`: its endpoints were validated a moment ago). The member holds the names of `scope.endpoints` that no configured endpoint carries, `[]` for an unbound token and when every name is configured. The API server asks the configuration through `AuthServices.EndpointConfigured` (the predicate of the scope check, `TokenScopeOptions`); without one nothing is unknown.

**Rationale:** the member is derived from the configuration at read time, so adding the endpoint back removes the name from it. The development agent would revisit this if a listing must filter on it.

**Applied in the spec:** none.

### Q-EP-25 · A deleted repository records the exposure rules it takes with it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`endpoint_exposure_rule.repo_id` deletes with the repository row, so the rules vanished without `endpoint.exposure.deleted` (R-EP-012 asks the event with cause `repository_deleted`, H-164).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A trigger on the row | The database writes the audit row | Cannot be bypassed | The audit writer, its journal entry and the epoch are the application's |
| (b) A delete hook of the repository service (chosen) | `repository.Hooks.OnDelete` runs in the transaction that removes the row, just before it goes; `authz.ExposureHook` reads the rules of the repository under a row lock, notifies the change area `authz` and records one event per rule with `cause: repository_deleted`, the journal entry of R-EP-020 and the actor stored with the deletion job | The same transaction as the removal; the epoch and the journal are the ones of an API delete | Every path to the row must call the hook |
| (c) The job records after the fact | Read the rules, delete, then record | No hook | A crash between the two loses the events |

**Choice:** (b). Both ways to the row call it: the job (`finishDelete`) and the immediate removal of a virtual repository (`deleteNow`). `repository.MultiHooks` composes it with the settings hook; the composition root builds one `ExposureService` before the repository wiring for both. An error of the hook fails the transaction, so a deletion never happens without its events: the integration test makes the recorder fail and sees the repository and its rules stay until the retry succeeds.

**Rationale:** the rules stop exposing when the repository is marked `deleting` (the grant index leaves them out), so the event completes the trail and the revocation journal. The development agent would revisit this if a second kind of row refers to a repository by a cascading key and needs the same.

**Applied in the spec:** none; R-EP-012 reads unchanged. Closes H-164.

### Q-EP-26 · A rule patch is written conditional on the revision it was computed on

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`PATCH` of an exposure rule computed the merge on the stored rule and wrote it with the revision of `If-Match`; for `If-Match: *` the write had no revision condition, so a change between the read and the write was merged over silently. The policy `PATCH` already writes conditional on exactly the version it read (Q-AUTHZ-26).

**Choice:** the handler compares `If-Match` with the revision it read (412 with the current tag), merges, and writes with that revision, also for `*`. A concurrent change is a 412, never a lost update. `PUT` keeps the blind write of `*`, which is its meaning: the caller supplies the whole document.

**Rationale:** a merge is computed from what was read, so the write must be valid only against what was read. The development agent would revisit this if clients retry a 412 of a `*` patch automatically and the retry storm matters.

**Applied in the spec:** none.

### Q-EP-54 · The surface of the dev profile's endpoint `customers`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E0.16 introduced `customers` with `surface: [packages]`, which at the time was the only family with routes of its
own. E1.14 needs raw files under exposure (R-EP-014: `GET /files/generic-local/releases/1.0/app.zip` on `customers`) and the
listings of the management API under exposure (an administrator token bound to `customers` sees no more than the rules
expose), so the endpoint must serve the families `files` and `api`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `[packages, files, api]` on `customers` | The dev endpoint serves all three families a customer endpoint can | One endpoint carries E0.16 and E1.14; E0.16's checks (every path answers the one `401 credentials_required` without a credential) are unchanged | The dev endpoint is no longer the minimal package-only endpoint |
| (b) A third endpoint for E1.14 | A second further endpoint with its own host, certificates and Ingress | E0.16's endpoint stays minimal | Another certificate pair, Ingress and NetworkPolicy in the dev profile for a change of one list; the criteria name `customers` |
| (c) Switch the surface during the test | `helm upgrade` in the test | No change to the profile | Two rollouts per run for a value the endpoint can simply carry |

**Choice:** (a).

**Rationale:** The criteria name the endpoint `customers`; a surface is a value, not a mechanism. The revisit condition is an
E1.14 variant that needs an endpoint without `api`, which would be (b).

**Applied in the spec:** none; [deploy/dev/values-dev.yaml](../../deploy/dev/values-dev.yaml) and
[../developer/local-profile.md](../developer/local-profile.md#the-second-endpoint).

### Q-EP-55 · Where a format gets the exposure view of a request

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a format's filter takes an `ExposureView` (the contract's `FilterDocument` method of M2 was removed by Q-ARCH-257), and R-EP-018 says the view answers from the compiled rules of one endpoint and
one addressed repository. A format imports neither `authz` nor the index (R-ARCH-008), and the exposure fingerprint that keys the
rendition and the validator is already computed by the dispatcher from the request's index (`EndpointFacts.ExposureFingerprint`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The dispatcher puts the view into `EndpointFacts` | `Ceiling.View(index, endpoint, repoKey)` next to `ExposureFingerprint`, from the same index | The view and the fingerprint cannot disagree: a cached rendition and its ETag name exactly the rules it was filtered by; nothing to call, nothing to forget; no new `Host` method | One more field in the request facts |
| (b) A `Host.Exposure(rq)` method | The format asks the host when it filters | The host is where a format reaches the core | The host would read the index a second time per call; a format could filter with another request's facts; one more method on every Host implementation and the kit |
| (c) The format filters through `Host.Authorize` per version | Every version of a document becomes a decision | No new type | Thousands of decisions per document, each audited on refusal; tags and `latest` cannot be expressed as decisions |

**Choice:** (a). `authz.ExposureCeiling.View` returns nil in mode `all` and without an endpoint, and a view that exposes nothing for a
repository the index does not know, a format that is not exposable or an endpoint without rules for it; the dispatcher leaves the
interface nil for a nil view and gives an endpoint with rules a view that exposes nothing when its ceiling cannot be read.

**Rationale:** The one property that matters is that a filtered document and its validator come from one set of rules; (a) makes it
structural. The view uses the matching of the ceiling (`admitsItem`), so every version a document lists is one the ceiling lets the
same caller download. The development agent would revisit this if a format needs the view outside a request (a job that renders
filtered documents), which would need the endpoint on the job's subject first (H-166).

**Applied in the spec:** R-EP-018 (the view in the endpoint facts). Code: `authz.ExposureCeiling.View`, `authz.ExposureView`,
`formats.EndpointFacts.Exposure`, `dispatch.Dispatcher.endpointFacts`.

### Q-EP-56 · How a member's failure is reported on an endpoint with rules

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-EP-018 forbids a problem body that names a repository other than the addressed one. The remote engine's failures name
the remote repository ("The upstream of npm-remote did not answer in time."), and the virtual engine returns a member's transient
failure when no other member had the item (R-REPO-019 step 7) or a member's document (R-REPO-020).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep kind, code, `Retry-After` and headers; replace the detail | `<addressed key> could not answer the request: <code title>.`; the member's error stays the cause, logged and never rendered | The client and the operator keep everything they act on: the status, the code of the problem catalog, when to retry, `Cache-Status`; one rule in one place | The code still tells that something upstream failed (H-294) |
| (b) Collapse every member failure into one `502 upstream_failed` | One answer for every failure | Reveals the least | Loses `Retry-After` of a `503 upstream_assumed_offline` and the timeout status, so clients retry at the wrong pace |
| (c) Remove member keys from the detail by text replacement | Keep the detail, cut the names | Most detail kept | Misses a key that appears in another form (a URL, a host) and mangles words that contain a key; a string filter is not a boundary |

**Choice:** (a), applied by the virtual engine at the exit of `Artifact` and `Metadata` when the subject carries the mode (`Subject.ExposureRules`); a `NotFound` of a
member is the engine's one `404`, so a hidden and a missing item stay byte-identical (R-EP-013). On an endpoint without rules the error
is unchanged, because there the members are the caller's to see (R-REPO-019). The headers kept no longer include `Cache-Status`,
which the format boundary drops on an endpoint with rules (Q-EP-60).

**Rationale:** The boundary is the engine that combines members, so the rule is applied once, where every member error passes, and not
in each format. The development agent would revisit this if customers need to tell an upstream failure from a Quader failure on a
rules endpoint, which the code still does, or if the code itself becomes sensitive (then (b)).

**Amended 2026-12-30** (package SRF-FILESRULENAME-1): the wording is one function, `errs.AsAddressed`, which the engine, the walks of OCI,
Hex, Hugging Face and Ollama and the files address ask, for a member's refusal by its delivery rules as for its failure. The refusal is
recorded for the member as before.

**Amended 2026-12-30** (SRF-MEMBERNAMES-1): the rule is applied by `formats.ServeRoute`, as Q-EP-60's. Formats that walk their members
themselves had to ask for the wording one by one, and most did not. The engine and the files address, which does not pass the boundary,
keep their call; asked twice, the wording is the same. The wording keeps the extension members a caller of a Bastion reads
([bastion.md](bastion.md) R-BAS-114), and `403 endpoint_read_only` keeps its sentence: it is said of every write and names no
repository. A `4xx` is logged at debug level alone, so the boundary logs what it replaced at level `info`: the administrator reads there
what was answered, in the member's own words.

**Applied in the spec:** R-EP-018 ("Only the addressed repository is named"). Code: `AsAddressed` of
[member.go](../../internal/errs/member.go), `addressedAnswer` of [addressed.go](../../internal/formats/addressed.go),
`virtual.Caller.asAddressed`, `files.Caller.asAddressed`, `Subject.ExposureRules`. Tests: `TestR_EP_018_AVirtualRoutesErrorNamesNoMember`,
`TestR_EP_018_AGemsInfoNamesNoMemberOnAnEndpointWithRules`, `TestR_EP_018_TheFilesAddressNamesNoMemberOnAnEndpointWithRules`,
`TestR_EP_018_AMembersAnswerIsWordedAsTheAddressedRepositorys`.

### Q-EP-57 · A write to a format that cannot be exposed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-EP-018 said every route of a format without the exposure adapter answers `404` on an endpoint with rules; R-EP-013 says a
write on such an endpoint answers `403 endpoint_read_only` whether or not its target exists, and Q-EP-21 orders the read-only refusal
before the hidden one.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The order of Q-EP-21: writes `403 endpoint_read_only`, reads `404` | The ceiling answers before it looks at the repository's format | One rule for every write on the endpoint: the answer does not depend on the repository, so it reveals neither existence nor format | The literal "every route 404" of R-EP-018 becomes "every read route" |
| (b) `404` for every route of such a format | Writes look the repository up first | The literal text | A write's answer would depend on the repository's format, which tells a client that a key exists and what it holds; the ceiling would need the repository before the read-only rule |

**Choice:** (a).

**Rationale:** The read-only refusal is the one answer that tells nothing about the target, which is the reason Q-EP-21 put it first; (b)
would make the format of a repository observable through the endpoint. The development agent would revisit this if writes through an
endpoint with rules are ever allowed (Q-EP-9), when a format without the adapter would need its own write answer.

**Applied in the spec:** R-EP-018 (the format without the adapter, its acceptance criterion).

### Q-EP-58 · Who counts a refused upstream contact of a virtual repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-EP-019 counts every upstream contact the endpoint's policy prevents in `quader_endpoint_cache_fill_refused_total{endpoint}`.
The remote engine counts where its populate check refuses a fill. For an artifact through a virtual repository, the virtual engine does
not hand a remote member the caller may not fill to the remote engine at all (R-AUTHZ-009 rule 3), so that contact was never counted.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The virtual engine counts the members it skips because the endpoint does not fill, through the remote engine's counter | `virtual.Options.FillRefused`, bound to `proxy.Engine.FillRefused`; one family, one owner | Every prevented contact is counted once, through any path; a skip for the caller's missing populate right is not the endpoint's and is not counted | A second caller of the family |
| (b) The virtual engine asks the remote engine anyway and lets it refuse | No new seam | The engine would look the entry up and run the populate check per member, and record a `populate_not_permitted` decision for a member the caller never addressed |
| (c) Count only in the remote engine | Nothing to change | The metric under-reports exactly the case R-EP-019's acceptance criterion describes (a virtual repository with a remote member) |

**Choice:** (a). The count is made only when the subject's endpoint does not fill (`Endpoint != "" && !CacheFill`), the condition of
the remote engine.

**Rationale:** The metric answers "how often did this endpoint's policy keep Quader from an upstream"; (a) is the only option that
answers it for both paths without adding work or audit events. The development agent would revisit this if the virtual engine starts
to ask remote members for artifacts in another way (then the count moves with the call).

**Applied in the spec:** R-EP-019 (who counts). Code: `virtual.Options.FillRefused`, `proxy.Engine.FillRefused`,
[wire_virtual_engine.go](../../internal/app/wire_virtual_engine.go).

### Q-EP-59 · Raw paths of a format with package names on an endpoint with rules

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-EP-014 decides `/files/` on "the coordinate the format plug-in gives the file". The generic layer handed the ceiling
the path alone, so a rule without `packages.include` admitted every tarball of an npm repository on an endpoint with `files`,
hidden ranges, excluded versions and pre-releases included, and a listing of `<package>/-/` showed every version (the
test of R-EP-014 used a generic repository only).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format's coordinate, and no exposure without a package | `/files/` and the items API pass the ceiling with the package and the version the format gives each path, listings per entry ([authorization.md](authorization.md) Q-AUTHZ-160); a rule hides a path of a format with package names that carries no package | Version rules hold on every road; a path a classifier misses is hidden, not shown | An npm scope folder is not listed on such an endpoint, also when packages below it are exposed |
| (b) The format's coordinate only | As (a), a path without a package judged by the path dimensions | Scope folders stay listable | A rule without `packages.include` exposes any path the format cannot place |
| (c) No `/files/` for package formats on a rules endpoint | Hide every raw path of npm there | Simplest | R-EP-014 promises the raw view with the coordinate |

**Choice:** (a). `compiledRule.evaluate` answers `package_excluded` for an item with a path and without a package when the rule
belongs to a format with package names, so the ceiling, the view a document is filtered with and the explanation of
check-exposure agree. A repository-level coordinate (the root) still passes every pattern, and its entries are decided one by
one.

**Rationale:** the rules of a package format are written in packages and versions; a path that names neither cannot be judged
by them, and an endpoint with rules exists to show no more than they say. The development agent would revisit this if
customers browse npm repositories through `/files/` on such an endpoint, by letting the format classify a scope as a name prefix.

**Applied in the spec:** R-EP-014 ("Raw files"), R-EP-012. Code: `internal/authz/exposure.go` (`compiledRule.evaluate`),
`internal/files/` (the classified coordinate).

### Q-EP-60 · No `Cache-Status` on an endpoint with rules

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-REPO-047 puts `Cache-Status` on every answer of a remote or virtual repository. On an endpoint with rules the header
tells a consumer that the repository it was given proxies an upstream (`fwd=uri-miss`, `fwd-status`), and whether an item was
fetched lately by someone else (`hit; ttl=…`); a negative entry's `404` carried it while a hidden item's `404` did not, which
told the two apart. Q-EP-56 kept the header in a member's failure.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Drop it at the format boundary | `formats.ServeRoute` removes `Cache-Status` when the status line goes out, for a request on an endpoint with rules, whoever set it | One place for every format, every engine and the headers of errors; a later handler cannot forget it | The header is not available to a customer's debugging on that endpoint |
| (b) Drop it in each handler and engine | Where `Quader-Resolved-From` is dropped | Close to the code that sets it | Five places today (two npm handlers, a negative `404`, the virtual merge, the remote engine's artifact and error headers) and one more per format |
| (c) Keep it | — | Debugging | The topology of the addressed repository stays visible (H-294) |

**Choice:** (a). The answer of Q-EP-56 keeps the kind, the code and `Retry-After` of a member's failure; its `Cache-Status`
goes with this rule. On the default endpoint and every endpoint in mode `all` nothing changes.

**Rationale:** the boundary every answer of a format passes is the one place that cannot be bypassed by a new handler or a new
engine; the header is diagnostic and has no client that depends on it. The development agent would revisit this if a client
of a rules endpoint needs cache state, then with a value that names no upstream.

**Applied in the spec:** R-EP-018 ("No cache state"), [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-047.
Code: `internal/formats/serve.go` (`ServeRoute`, `trackWriter.scrub`).

### Q-EP-61 · A check without versions judges the stored versions and answers the tags

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-EP-016, the contract (`api/openapi.yaml`) and the label of the rule editor ("Versions to test (one per line, empty for
the stored ones)") say that a check without `versions` judges the versions the repository stores, and that `distTags` carries the
tags. `ExposureService.Check` judged only the versions sent, and `distTags` was always empty (found on 2026-11-01), because the
spec had written "no format of M1 has versions" and npm has since been built.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format's view adapter lists them (chosen) | `ViewAdapter.Stored(ports, query)` returns the versions and tags (first built as an optional `formats.StoredLister`; a method of the contract since Q-ARCH-253); `formathost.ViewAdapters` is the `authz.StoredPackages` of the rule service, and the check calls it after its transaction | The format reads its own tables through its own data port (R-ARCH-008); the check stays free of format SQL | A source on the rule service |
| (b) The check reads the generic `packages` and `package_versions` rows itself | One statement in the endpoints queries | No new interface | Dist-tags and tombstones are npm tables, so the check would carry npm SQL; remote repositories have no generic rows |
| (c) Change the contract and the label: only the versions sent are judged | Remove the sentence | No code | The editor's preview shows nothing without typing every version, which is what the preview is for |

**Choice:** (a). For npm a hosted repository lists its live, not tombstoned versions, newest first, with its dist-tags; a
remote repository lists the versions of its cached document (`listed`) and no tags, because the tags of that document are not
stored in a column; a virtual repository stores nothing of its own, so the answer carries the warning `stored_versions_not_listed`
and no versions. More than 1,000 versions are cut with `stored_versions_truncated`. An empty `versions` list means the same as an
absent one. A tag is visible when a rule admits its name for the package and the version it points to is exposed, the rule of
`ExposureView.Tag`; with mode `all` every tag is visible. `distTags` is also answered when versions are sent. The source is read
outside the transaction of the check, so the check holds one connection at a time.

**Rationale:** the contract and the label already promise it, the preview of the editor needs it, and the adapter is the place that
knows the format's tables. The development agent would revisit this when a virtual repository should answer for its members (a
merge of their versions and tags in the order of the resolution, R-REPO-048), or when a second format with versions is built.

**Applied in the spec:** R-EP-016 (the `check-exposure` row and bullet), Q-EP-19. Code: `internal/authz/exposure_service.go`
(`Check`, `StoredPackages`), `internal/formats/view.go` (`ViewAdapter.Stored`), `internal/formats/npm/view.go` (`Stored`),
`internal/formatdata/npm/view.go` (`ViewStored`), `internal/formathost/view.go` (the bridge; `internal/app/stored_packages.go` is gone, Q-ARCH-253).
Amended by Q-EP-66 (the read filter) and Q-EP-67 (what is listed).

### Q-EP-64 · Pattern matching in the decision path allocates nothing, and a literal lead refuses before any state is built

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: with 1,000 exposure rules, one `Decide` took 360 to 410 µs and made 16,042 allocations (194 KB), 16 per rule (benchmark `BenchmarkCeilingDecide`, `-benchmem`,
`-cpuprofile`: 44 % of the CPU in `repository.(*Pattern).Match`, of it `makeslice`, `strings.Split` and the garbage collector's stop-the-world). `Pattern.Match`
split the path, converted every segment to a `[]rune` and allocated a state vector per token and per segment. A decision with the ceiling evaluates every rule
of the endpoint for the repository (R-EP-013), so the cost is the matcher's cost times 1,000, and the garbage it makes is collected inside the 1 ms of R-AUTHZ-015.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Allocation-free matcher with a literal lead (chosen) | State vectors and runes on the stack up to 128 characters per segment and 32 segments, the heap beyond; a path segment is matched greedily with one retreat point; a pattern whose first segment starts with literal characters is refused at once when the input does not | 42 allocations per `Decide` (none per rule), 20 µs for literal-first rules and 140 to 200 µs for wildcard-first rules; same answers (below) | More code in the matcher |
| (b) Index the rules by first segment | A map from the literal first segment to the rules | Sub-linear in the rule count | A second structure to keep equal to the rules; wildcard-first rules still scan; the matcher's garbage remains |
| (c) Cache decisions per (rule set, path) | Memoise the verdict | Constant on a repeat | Unbounded keys (every path); stale across epochs; a cache in the decision path |
| (d) Cap the rule count lower | `MaxExposureRules` below 1,000 | Trivial | Changes the stated limit of R-EP-012 for a cost the matcher caused |

**Choice:** (a). Name patterns keep the state vector (their `*` stops at `/`, which a retreat point cannot honour); path segments contain no `/`, so
`*` is a plain run there. The answers are those of the former matcher: `pattern_alloc_test.go` holds a copy of it as the reference and compares `Match` and `MayContain` on
20,000 random patterns with 6 inputs each per subject (inputs beyond the stack sizes included) and in a fuzz target (`FuzzPatternMatch`, 20 to 30 s with no difference found
after each of four edits of the matcher); `testing.AllocsPerRun` asserts zero allocations for the shapes in use.

**Rationale:** The cause was the allocation per rule, not the algorithm: the segment automaton is linear in the input, and removing the allocations took the call from 360-410 µs to 140-200 µs
(wildcard-first) before the lead check, and to 20 µs (literal-first) with it. (b) and (c) add state for a gain that (a) already gives at the sizes the spec allows. The
development agent would revisit the choice when a rule limit above 1,000 is wanted (then (b)), or when pattern syntax gains a construct a retreat point cannot match (a character class: then
the segment match returns to the state vector, which stays in the file).

**Applied in the spec:** R-EP-013 ("Performance"). Code: `Pattern.Match`, `matchSegments`, `matchSegment`, `newPattern` in `internal/repository/pattern.go`; the tests in `internal/repository/pattern_alloc_test.go`.

### Q-EP-65 · The tail of R-EP-013 is measured in the CPU time of the deciding thread

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the p99 of R-AUTHZ-015 is a statement about a decision on one CPU core (`quader_authz_evaluation_seconds`), but a wall-clock sample of a call of 20 to 140 µs on a
shared machine also holds the time the scheduler gave the core to another process. Wall-clock p99 of the wildcard-first shape was 1 to 20 ms in five of eleven runs at a load average of 36 to 63
(median 140 µs in all of them); the same runs measured in the CPU time of the thread were 0.2 to 0.45 ms in six of six.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Wall clock | `time.Since` per call | Simple; what a caller sees | Includes the machine's other work; fails with no regression, as above |
| (b) Thread CPU time for the gated p99 (chosen) | `CLOCK_THREAD_CPUTIME_ID` around each call on a locked thread (Linux, macOS; wall clock elsewhere); the wall-clock p99 and maximum are logged | The gate fails when the code is slower, not when the machine is busy; matches the "one CPU core" of R-AUTHZ-015 | Excludes waits that a call really has (there are none in `Decide` on a compiled index); a platform without the clock measures wall time |
| (c) A dedicated runner | The nightly job on an idle runner | Real latency | Owner keeps the runners shared (Q-ARCH-220) |

**Choice:** (b), for the gated p99 and the per-change median. Both shapes of Q-ARCH-250 run with 1,000 rules and 2,000 samples.

**Rationale:** A decision on a compiled index takes no lock and does no I/O (R-AUTHZ-015), so its CPU time is its latency on a free core. The wall-clock tail stays in the log for whoever
needs it. The development agent would revisit the choice if `Decide` gains a wait (a lock, a fetch): then wall time is the honest measure.

**Applied in the spec:** R-EP-013 ("Performance"); [docs/developer/authorization.md](../developer/authorization.md). Code: `cputime.Thread` in [test/cputime](../../test/cputime), which the linear-growth tests share ([Q-ARCH-702](architecture.md#q-arch-702--a-test-waits-for-the-state-it-stands-for-and-does-not-depend-on-the-hosts-speed)).

### Q-EP-62 · A check lists the stored versions and tags only of packages the caller may read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the check needs `endpoints:read` and `read` on the repository, decided on a coordinate without a package, which matches the package
patterns of any grant (R-AUTHZ-005: a repository-level coordinate lists, and the listing is filtered per item). Q-EP-61 made the check list
the stored versions and tags, and it listed them unfiltered. A repository administrator (`endpoints:read`, no `content:bypass`) who may read
a repository only for `@platform/*` therefore learned every version and tag of `@finance/ledger`, which packages exist (the answer for a name
the repository does not hold was empty), and, on a remote repository, which upstream packages were cached; a token whose scope restricts
packages was no different.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A per-package and per-version read check on the listing (chosen) | `ExposureCheckInput.MayRead` decides `read` on the coordinate with the normalized package, and the version; a refused package answers like one the repository does not hold, a refused version and the tags that point to it are dropped | The rule of the package screens (`formats.ViewAdapter`, `visibleTags`); no oracle for the names the repository holds | One decision per version of a listing (at most 1,001) |
| (b) Require read on the package up front and answer 404 | The check refuses | Simple | A 404 for a package that exists and one that does not differ only if the check is answered for both the same way; and a rule editor would lose the preview of a package the author may not read, which is the point of the check |
| (c) List only for a caller who holds `content:bypass` | An administrator-only listing | Small | The repository administrators who write the rules could not preview them |

**Choice:** (a). The decision runs on the holder of the request, so the endpoint ceiling, the token scope and the grants apply. The refused
package keeps the `listed` state of the repository, so a virtual repository still says `stored_versions_not_listed` for every name, held or not.
Versions named in the request are judged as sent, because they reveal only the rules, which the caller may read with `endpoints:read`.

**Rationale:** the listing is the only part of the check that reads stored data, and it follows the rule that every listing of stored data follows.
The development agent would revisit this if per-version decisions became a cost, by deciding the package once and the versions only for a
format that restricts by version.

**Applied in the spec:** R-EP-016 (the `check-exposure` bullet). Code: `ExposureService.storedOf` and `ExposureCheckInput.MayRead` in
`internal/authz/exposure_service.go`, `CheckExposure` in `internal/api/v1/endpoints_api.go`. Test: the narrowed caller in
`test/integration/endpoints/formats_test.go`.

### Q-EP-63 · A check keeps the newest versions, bounds the tags and always judges what a tag points to

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-EP-61 cut a long list at 1,000 after reading all of it, from the oldest version (hosted rows by ID ascending, remote rows by version
as text), so the cut kept the wrong end, `latest` could point to a version outside the list, the tags were not bounded, and the order the
contract named ("the order they arrived") was not the one a remote repository returned.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Newest first, limited in the statement; the tags' targets are always judged; the tags are bounded (chosen) | `ORDER BY` newest first and `LIMIT MaxCheckStored+1` in both statements (hosted by row ID, remote by `published_at` with unknown times last); the check asks for one more than it judges to see a cut; it adds a tag's version to the list when the cut left it out; it keeps the first 1,000 tags by name | The versions that matter are the newest; the work is bounded in the database; a tag never points at an unjudged version | A very old version is only judged when named |
| (b) Keep reading all and cut in the check | As built | None | An unbounded read per check |
| (c) Refuse a package with more than 1,000 versions | `422` | Exact | The preview of a large package is the case it is for |

**Choice:** (a). The contract says "newest first" and the manual says so.

**Rationale:** a preview of a rule answers "what would a consumer see now", and the newest versions are what a consumer installs. The
development agent would revisit this when a rule needs a verdict for the oldest versions, then with a paged listing.

**Applied in the spec:** R-EP-016 (the `check-exposure` bullet), Q-EP-61. Code: `NPMViewStoredLocal` and `NPMViewStoredRemote`,
`ExposureService.Check`, `formats.ViewAdapter.Stored` (`StoredQuery.Limit`). Amended by Q-EP-66 and Q-EP-67.

### Q-EP-66 · A check reads the caller's unaudited read scope, decides no version the request named, and judges a cut before it filters

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `check-exposure` called `acc.Decide` (the audited decision) for every stored version and every tag target: up to 1,001 decisions per check, each one writing `read_allowed` with `authz.audit.reads: all` and, on an endpoint with rules, one `authz.denied` and one `exposureHidden` count per hidden version, also when the caller had named the versions. A nil `MayRead` admitted every version. The truncation warning was decided on the list after the read filter, so a list the filter had made short looked complete (found in the review of 2026-11-01).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The package screens' unaudited read scope; no decision for named versions; the cut is judged before the filter; a nil filter lists nothing (chosen) | `ReadScopeOn` once per check, `ReadScope.MayRead` per row (the decision of `DecideOn` without the audit event and the counters, `internal/authz/visible.go`); `EndpointServices.Scoper` carries it; `storedOf` reports whether the source returned more than `MaxCheckStored` rows, and the warning follows that | The check is the same kind of listing as the package screens and is treated as one; one scope per check; fail closed | None found |
| (b) Keep the audited decision, batch it | One event | Audit of every row | A thousand rows are not a thousand requests of the client |
| (c) Skip the filter | — | Simple | Leaks names and versions the caller may not read (Q-EP-62) |

**Choice:** (a). A caller that named the versions gets verdicts for exactly those (they are the caller's own strings) and only the tags are filtered, by the version each points to. Without a scoper the check answers "listed" with no versions and no tags. At most `MaxCheckStored` versions and tags are returned, and `stored_versions_truncated` is set when the source held more.

**Rationale:** the check is a dry run, not a read of a version. The development agent revisits this if an audit trail of dry runs is wanted: one event per check, not per row.

**Applied in the spec:** R-EP-016 (the `check-exposure` bullet), Q-EP-62. Code: `internal/api/v1/endpoints_api.go` (`checkReadFilter`, `EndpointServices.Scoper`), `internal/authz/exposure_service.go` (`storedOf`, `checkStored`). Tests: `TestR_EP_016_TheExposureCheckKeepsFromTheListingWhatTheReadScopeRefuses`, `TestR_EP_016_TheExposureCheckWritesNoDecisionPerListedVersion`, `TestR_EP_016_TheExposureCheckWithoutAReadScopeListsNothing` (api/v1), `TestR_EP_016_StoredOfShowsOnlyWhatTheCallerMayRead`, `TestR_EP_016_ATruncationIsJudgedBeforeTheReadFilter` (authz).

### Q-EP-67 · What `Stored` lists: what is served, newest first, tags only for a format with tags

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-EP-61 and Q-EP-63 said "the versions the repository serves, newest first" without saying what either word means, and the remote statement listed only `listed` versions although a repository with `serveRemovedVersions: true` serves the others by exact version (R-NPM-026).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) "Serves" is answerable by an exact-version request; "newest" is arrival, publish time or `Compare` (chosen) | Unlisted versions of a remote repository count when it serves removed versions; deprecated versions always count; a version the format withholds does not; hosted: arrival (row id) descending; remote: publish time descending, unknown times last, then version descending; a format with neither: `Compare` descending | The preview shows what a consumer can install | A remote repository's list depends on its setting |
| (b) Only listed versions | As built | Simple | The verdict is missing for a version a lockfile install still gets |
| (c) Always `Compare` descending | One order | Same across classes | Not "what arrived", which the manual says |

**Choice:** (a), in the doc comment of `formats.ViewAdapter.Stored` and in kit check 11. The tags are read only when `catalog.Exposure.Tags` is true (`StoredQuery.Tags`). `NPMViewStoredRemote` returns the listed versions and, with `serveRemovedVersions` (the default, Q-REPO-494), those the upstream no longer lists that the repository holds, as the served document lists them (formats/npm.md R-NPM-026).

**Rationale:** the verdict of a check should match the answer of the route. The development agent revisits this when a format has a third notion of newest.

**Applied in the spec:** R-EP-016, Q-EP-61, Q-EP-63. Code: `internal/formats/view.go`, `internal/formats/npm/view.go`, `internal/formatdata/npm/view.go`, `internal/meta/postgres/queries/npm_view.sql`. Tests: `TestR_EP_016_NPMAdapterListsStoredVersions`, `TestR_ARCH_010_Check11ViewAdapter`.

### Q-EP-68 · A NuGet endpoint with rules lists no publish resource and answers a write sent to the package URL with 403

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: an endpoint with rules takes no writes (R-EP-013). A NuGet client finds the URL to push to in the service index, so what the index lists decides what the client does before any request reaches the server. The spec's acceptance criterion said that a `dotnet nuget push` answers 403.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The index lists no `PackagePublish` and no `SymbolPackagePublish`; a write sent to the package URL answers 403 `endpoint_read_only` (chosen) | A client stops with "no PackagePublish resource"; `curl` and a hand-built URL get the 403 | The endpoint does not advertise what it refuses; the 403 protects the URL a person can guess | `dotnet nuget push` against `index.json` shows the client's message, not the server's |
| (b) List the resources and answer 403 | The client reaches the server and prints the 403 | The refusal is the server's own, with the code | A customer's tooling offers a function the endpoint never has; the symbol resource would need a filter that is not specified |
| (c) Answer 404 for writes | A write looks like a missing route | Reveals nothing | Hides the reason from the one who has a token with a grant; contradicts R-EP-013, which has 403 |

**Choice:** (a). The service index of the endpoint has its own validator (it names the endpoint and the fingerprint already).

**Rationale:** the read-only fact is stated twice, by what is advertised and by what is refused; neither depends on the other. The e2e test of the real client therefore pushes to the package URL to see the 403. The development agent revisits this if a client turns out to treat a missing `PackagePublish` as a retryable fault.

**Applied in the spec:** R-NUGET-034 (Service index, acceptance criteria). Code: [index.go](../../internal/formats/nuget/index.go) `handleIndex`, [exposure.go](../../internal/formats/nuget/exposure.go) `onRulesEndpoint`. Tests: `TestR_NUGET_034_ServiceIndexOfAnEndpointWithRulesListsNoPublish`, `TestR_NUGET_034_DocumentsOnAnEndpointWithRules` (integration, the writes).

### Q-EP-69 · Version names in a rule are compared letter by letter with the form the format asks about

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `compileRule` compiles the `versions` include and exclude lists as name globs without folding (the range is the format's, through `Versioning.InRange`). A format with several spellings of one version (NuGet: `2.1`, `2.1.0.0`, `2.1.0-Beta.1`) therefore matches a pattern only when it is written in the form the format passes. Measured on the NuGet fixture: an exclude list of `["2.0", "2.1.0.0", "2.1.0-BETA.1"]` hid none of 2.0.0, 2.1.0 and 2.1.0-beta.1; the canonical spellings hid them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Literal comparison with the form the format passes alone | The manual and the spec say which form that is | No new contract; npm and NuGet behave the same way | An exclude in another spelling exposes the version |
| (b) A format hook that folds a version pattern | `catalog.Versioning` gains an optional method; the engine folds patterns and versions with it | The administrator's spelling does not matter | A contract addition after the freeze of Q-ARCH-256 to 262; the folding of a glob is not the folding of a version (`2.*`) |
| (c) A refusal when an entry is not in the canonical form (chosen since 2026-11-29) | A literal entry whose canonical form (the format's `VersionCanon`, R-CUR-006) differs is refused `422 invalid_pattern` with that form named; a pattern with an upper-case letter is refused where the canonical form is lower case | The writer learns at once; no entry silently hides nothing | A glob in another spelling (`2.1.*` for `2.1.0.*`) stays the writer's |

**Choice:** (c), with (a)'s literal comparison kept. It was (a) until `VersionCanon` existed: (c) then needed a contract addition.

**Rationale:** the comparison stays one letter-by-letter match in the hot path; the refusal at the rule's write uses the canonical form every
format with the class remote already declares. A format that asks in another form declares it (`ExposureDimensions.VersionCanon`: Cargo,
[ADR-932](../decisions.md#adr-932--a-format-says-in-which-form-its-exposure-rules-name-a-version)). The range remains the way to name versions in any spelling.

**Applied in the spec:** R-EP-012 (validation). Code: [exposure_service.go](../../internal/authz/exposure_service.go) `versionSpellings`. Tests: `TestR_EP_012_AVersionEntryNotInTheCanonicalFormIsRefused`, `TestR_NUGET_034_VersionIncludesAndExcludesCompareTheCanonicalForm` (integration).

### Q-EP-70 · Which role an endpoint pool is

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: an endpoint pool is a pool of `web` today (R-EP-008, Q-EP-3). After the cut, a pool is a variant of one role
(ADR-155), and a further endpoint's surface may hold families of either role: the default surface is `[packages]`, and the dev
profile's `customers` serves `[packages, files, api]` (Q-EP-54).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) By surface: a pool of each role whose families the surface holds; `packages` for `packages` and `files`, `api` for `api` and `ci_exchange` (chosen) | A package-only endpoint gets a `packages` pool, an API-only one an `api` pool, a mixed one one of each | Each pool holds only its role's areas and secrets: an external package endpoint's pool holds no login secret (H-57); every surface that was valid stays valid | A mixed surface with a pool costs two pools, four pods under the HA rule |
| (b) Always `packages`, which then also serves the surface's `api` families | One pool per endpoint | One pool | `packages` would build the management API's areas on some pods: the role table would depend on configuration |
| (c) Refuse a pool for a surface that spans both roles | One pool, one role | Simple | Breaks a valid configuration on upgrade, and an operator who wants isolation for a mixed endpoint gets none |
| (d) The combined role `web` for a mixed surface | One pool | One pool | `web` exists only as the upgrade bridge (Q-ARCH-295); a pool of it holds every secret of `api` |

**Choice:** (a).

**Rationale:** the pool's purpose (Q-EP-3) is isolation of an audience; making it a pool of the role that serves the audience's
families keeps that isolation and adds the trust split on top. Mixed surfaces are rare and their cost is explicit. The
development agent would revisit this if mixed surfaces with pools turn out common, where (b) with a role of its own would be
weighed with the owner.

**Applied in the spec:** R-EP-008 (the role of an endpoint's pods, the Deployment row, the criteria);
[ha-and-helm.md](ha-and-helm.md) R-HA-062 (endpoint pools), R-HA-028.

### Q-EP-71 · How a further endpoint whose surface spans both roles is routed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: an endpoint has one port and, today, one Service `<fullname>-ep-<name>` and one edge route `/`. A surface such as
`[packages, files, api]` is served by two roles after the cut; a Service selecting both roles' pods would land half of the
requests on a role that answers them `404`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A Service per role on the endpoint's port, `<fullname>-ep-<name>` for the role of `packages` and `files` (or `api` when the surface holds neither) and `<fullname>-ep-<name>-api` beside it for a mixed surface; the endpoint's edge splits its hosts by the prefixes of R-HA-037 restricted to its families (chosen) | The default endpoint's mechanism, per endpoint | The common, package-only endpoint keeps its Service name and its route `/`; a mixed endpoint works as the default endpoint does | A mixed endpoint's edge carries the path rules, and its certificate is verified for two Services |
| (b) Two Services named by role for every endpoint (`-packages`, `-api`) | Uniform names | Symmetric | Renames the Service of every existing package-only endpoint, and with it the verification name of its edge |
| (c) Refuse a surface that spans both roles | One Service per endpoint | Simple | Breaks the dev profile's `customers` and any installation like it (Q-EP-54) |

**Choice:** (a). The edge verifies each Service under the name of the pair its pods serve: the kind's name
(`<fullname>-api.<namespace>.svc`, `<fullname>-packages.<namespace>.svc`) when the endpoint has no pair of its own, and the Service's own
name (`<fullname>-ep-<name>.<namespace>.svc`, `<fullname>-api-ep-<name>.<namespace>.svc`) when it has, which its pair must then carry
([ha-and-helm.md](ha-and-helm.md) Q-HA-348).

**Rationale:** (a) changes nothing for the default surface and reuses one routing table for every endpoint. The development
agent would revisit this if the endpoint's certificate cannot carry the verification name for two Services on an edge.

**Applied in the spec:** R-EP-008 (the Service, Ingress and HTTPRoute rows and the criteria), R-EP-002 (which pods open the
port); [ha-and-helm.md](ha-and-helm.md) R-HA-037 (further endpoints), R-HA-028.

### Q-EP-76 · A host root binds a repository by project and key, and the label binding goes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a repository is addressed inside its project, and its key is unique only within the project
([Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared)).
R-EP-006 bound hosts to repositories by key in two ways: `host_roots` maps an exact host to a repository key, and
`wildcard_root: label` binds every host that `wildcard_host` matches to the repository whose key equals the host label. A
repository key alone no longer names a repository. Nothing reads the binding today: no format uses a host root
(R-EP-006, [Q-EP-6](#q-ep-6--how-far-wildcard-hosts-and-host-root-bindings-go)), so `endpoint.RootRepository` has no
consumer, and its first consumers are P1 (R-EP-007). A host label is one DNS label, and a wildcard certificate covers one
label (RFC 6125 §6.4.3), so the label of a wildcard host has room for one name, not for a project and a key.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `host_roots` values are `<projectKey>/<repoKey>`; `wildcard_root` goes (chosen) | An exact host names its repository by the qualified name of every instance context ([authorization.md](authorization.md) R-AUTHZ-004); a wildcard host only widens the host set | One name for a repository in every instance context; the bindings the known clients need (a Docker Engine mirror, a Terraform registry) are exact hosts; removes a mechanism without a consumer | The OCI subdomain mode (`docker-all.registry.example.com`) is not offered; one exact host per bound repository |
| (b) The label carries both, `<repoKey>--<projectKey>` | `wildcard_root: label` splits the label at a separator | Keeps the subdomain mode across projects | `--` occurs in both key patterns (`^[a-z][a-z0-9-]{1,31}$`, `^[a-z0-9][a-z0-9._-]{1,63}$`), so the split is ambiguous unless the key rules forbid it; a repository key may hold `.` and `_`, which a host label cannot; a key of 64 characters with a project key exceeds the 63 octets of a label. It needs new key rules for a P1 mode |
| (c) `wildcard_root: {project: <projectKey>}` | The label is a repository key of one project the endpoint names | Keeps the subdomain mode within one project; one wildcard certificate per endpoint | Only keys that are valid labels (no `.` or `_`, at most 63 characters) can be bound; a mechanism without a consumer until the OCI format exists |
| (d) Two labels, `<repoKey>.<projectKey>.<domain>` | The project is a DNS level | Readable | A wildcard host matches one label (R-EP-003) and a certificate covers one, so every project needs its own wildcard host, DNS record and certificate; two wildcard hosts per endpoint break R-EP-003 |

**Choice:** (a). `host_roots: {mirror.example.com: web/docker-hub}`; a value that is not a qualified name stops startup,
whether the repository exists is decided per request, and a configuration that sets `wildcard_root` stops startup as an
unknown key.

**Rationale:** the qualified name is how every instance context names a repository now, and a binding is an instance
context: the endpoint belongs to the installation, not to a project. The only consumer of the label binding was the OCI
subdomain mode, a P1 format option; keeping a mechanism for it whose key rules no longer fit, without anything that reads
it, is cost without use. The development agent would revisit this when the OCI format (P1) is specified and its
subdomain mode is wanted: then (c) is the candidate, with the key restrictions it needs stated by the OCI format page.

**Applied in the spec:** R-EP-001 (the configuration: no `wildcard_root`, the `host_roots` example; the chart values of
R-EP-008), R-EP-003 (a wildcard host binds nothing), the section "Host roots and wildcard hosts" (the table and the
addresses), R-EP-006 (qualified values, startup checks, a moved repository), R-EP-007 (no OCI subdomain mode; title),
R-EP-012 (a rule names its repository by its qualified name), the terms; cross-page: [ha-and-helm.md](ha-and-helm.md)
R-HA-041 (edited with the other platform pages). With the addresses of Q-REPO-212, in routes, examples and acceptance
criteria: R-EP-002, R-EP-005, R-EP-010, R-EP-011, R-EP-013, R-EP-014, R-EP-016, R-EP-017, R-EP-018, R-EP-019 and the worked
example.

### Q-EP-77 · How replay identifies an exposure rule, and what a missing, foreign or already narrowed rule reports

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-158](../decisions.md#adr-158--a-journal-object-is-an-envelope-around-the-producers-entry-and-replay-is-a-registry-of-handlers).

Context: R-EP-020 names what an entry carries (rule ID, endpoint, name, repository ID) and R-HA-054 the outcomes, but not which of
the four finds the rule, nor what a deletion of a rule the restored database does not hold reports. R-BAK-024 asks a resumed replay
to report its applied entries as `already in effect` on the second pass; the update rule of R-HA-054 alone would report an update
applied twice as `applied` twice.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) By rule ID alone | A query by ID | The entry's primary key | A new query; the name and endpoint of the entry are not checked at all |
| (b) By endpoint and name, acting only when the restored rule has the entry's rule ID and repository ID (chosen) | The lock and read the API's writes use; a rule under the name with another ID or repository is `subject unknown`; no rule of the name is `already in effect` for a deletion and `subject unknown` for an update; an update whose after-state the rule already has (the comparator holds both ways) is `already in effect` | Endpoint, name and repository are immutable (Q-EP-18), so a genuine entry always meets its rule; a forged entry acts only on the rule it names completely; a resumed replay reads as R-BAK-024 asks | A rule deleted and re-created under its name after *t* is never touched by the old rule's entries, which is correct but shows as `subject unknown` |
| (c) By name alone | Like (b) without the ID check | Simplest | A rule re-created under the name would be narrowed or deleted by entries of its predecessor |

**Choice:** (b).
**Rationale:** The entry is a claim about the restored database; the immutable identity of a rule is its ID together with its endpoint,
name and repository, and acting only when all of them agree is what "identity by ID" of R-AUTHZ-031 means for a rule addressed by name.
A deletion of a rule that is not there leaves the state the entry recorded, which is what `already in effect` says; an update that is
already reflected changes nothing either. The CI handlers report an update whose after-state the object already has the same way
([ci-federation.md](ci-federation.md) R-CI-020). The development agent would revisit this if rules become movable between
repositories (Q-EP-18), which would make the repository ID a mutable field.
**Applied:** R-EP-020 ("Subject"); `internal/authz/journal_replay_exposure.go`.

### Q-EP-78 · A journaled exposure state that does not read, or that the API would refuse, suspends the rule

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-158](../decisions.md#adr-158--a-journal-object-is-an-envelope-around-the-producers-entry-and-replay-is-a-registry-of-handlers).

Context: a journal object was untrusted input when this was decided, and since [Q-HA-588](ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry) it is signed, which does not make it readable; an update entry of a rule that the restored database holds may still carry a
before- or after-state the comparator cannot read: a member it does not know, a missing member, another type, an invalid pattern or a
range the format refuses. Q-HA-142 reports an object that does not decode as `skipped`; this is an object that decodes and names its
rule.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `skipped`, as an unreadable object | Nothing changes | The rule keeps its restored state | A narrowing the journal recorded is lost whenever its state is damaged or forged: fails open |
| (b) Read leniently (unknown members ignored, missing ones defaulted) | The comparator sees what it can | Fewer suspensions | A default can look like a narrowing (a missing `prereleases` reads `false`), so the comparator would prove something the entry does not say |
| (c) An unreadable state is no state: the comparator proves nothing with it and the update rule suspends the rule (chosen) | A state reads only when it is exactly the state the rule service writes (`stateOfRule`), and an after-state only when the API would accept it for the rule's repository (R-EP-012 syntax and format checks) | The comparator's "false whenever it cannot tell" covers damaged input; nothing is stored that the API would refuse; a forged state can disable a rule but never widen one | A damaged genuine narrowing disables its rule until an administrator re-enables it |

**Choice:** (c).
**Rationale:** Replay must not keep exposure a narrowing removed, and suspending is the update rule's own answer when it cannot tell;
a forged entry gains nothing it could not gain with a well-formed after-state, which case 4 of R-HA-054 suspends anyway. The development
agent would revisit this if a later release changes the state's members, which would then be read by version rather than refused.
**Applied:** R-EP-020 ("Unreadable states"); `readExposureState` and `journalState` in `internal/authz/journal_replay_exposure.go`.

### Q-EP-79 · The exposure comparator proves no range or glob containment, and the two criteria that assumed it are restated

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-158](../decisions.md#adr-158--a-journal-object-is-an-envelope-around-the-producers-entry-and-replay-is-a-registry-of-handlers).

Context: rule 4 of R-EP-020 accepts a range only when it is equal or `current` has none, and rule 3 compares patterns without glob
containment. Two acceptance criteria assumed more: narrowing `acme-sdk` from `">=2.0.0"` to `">=2.1.0"` was to be `applied`, and
"widening `packages.include` from `@acme/sdk` to `@acme/*`" was to be `skipped`, which under rule 3 holds only when `@acme/*` is added
to the list, not when it replaces `@acme/sdk`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the comparator; restate the criteria (chosen) | The range narrowing ends `suspended` (the rule disabled, so `2.0.0` is hidden as wanted, and the rest of the rule too); the first criterion narrows by `versions.exclude`; the widening criterion adds `@acme/*` and states that a replacement by it is `suspended` | One comparator rule set for policies and exposure; nothing has to reason about a format's range algebra | A narrowed range costs a suspension after a restore |
| (b) Range containment through a format capability | `Versioning` gains `RangeContains(outer, inner)`; npm's `\|\|` unions and pre-release rules and NuGet's interval notation each implement it | The range criterion stays `applied` | A containment test per format whose error proves a widening a narrowing, which fails open; new contract surface for every format |
| (c) Glob containment for patterns | `@acme/*` is known to contain `@acme/sdk` | The literal widening criterion stays `skipped` | R-AUTHZ-031 excludes it for policies for the same reason; containment of two globs with brace sets and classes is where comparators go wrong |

**Choice:** (a).
**Rationale:** The comparator must answer false whenever it cannot tell, and a range or a glob can only be told apart reliably by text.
The criterion's purpose, a narrowing after the snapshot that the restore keeps, is met by a narrowing the comparator proves; a narrowed
range still fails closed. The development agent would revisit this when a format's range syntax gains a reference implementation that
can decide containment, then for that format only.
**Applied:** R-EP-020 (comparator rules 3 and 4, both acceptance criteria); `exposureNarrower` in
`internal/authz/journal_replay_exposure.go`; `TestR_EP_020_TheComparator`, `TestR_EP_020_ExposureEntriesReplayIntoTheRestoredDatabase`.

### Q-EP-80 · A binding's repository is read per request by one function of the dispatcher

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-EP-006 says a binding to a repository that does not exist, or whose format serves no bound-host route, behaves as no
binding, and that this is decided per request because repositories live in PostgreSQL. Middleware step 5 places the configured
binding in the request context without looking anything up. The OCI registry root has three readers of the binding: the match of
`/v2/` (which repository and which image a path means), the token service's scope grammar (a scope on a bound host names the image
alone) and the catalog.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One function of the dispatcher, `Dispatcher.BoundRepository(r)`, reads the binding from the context and asks the repository reader whether the repository exists and is of the format that declares the registry root; the three readers call it (chosen) | A binding counts only for a repository of the format, decided in one place | A token's scopes, the address of the request that uses it and the names of the catalog cannot name different repositories; the reader is an in-memory snapshot, so the lookup costs no statement | A failed lookup (not "not found") is an error the callers must carry: the match refuses, a handler answers it |
| (b) Validate the bindings at start-up | Stop or warn about a binding to a missing or foreign repository | No lookup per request | Repositories live in PostgreSQL and change at run time; R-EP-006 says per request |
| (c) Every reader checks on its own | Three lookups | No shared function | The readers can disagree, which is the defect the registry's enforcement point exists to prevent |

**Choice:** (a). A repository that is being deleted or is disabled stays bound: the request then answers that repository's own 404
and does not fall back to the unbound meaning of the path. A failed lookup refuses a registry token (the match is false) and answers
the request with the error.

**Rationale:** the binding decides which repository a registry token's grant is checked on, so it is read once and the same way by
everything that uses it. The development agent would revisit it if a lookup per bound request shows up in a profile (the snapshot
could carry the format of the bound repository).

**Applied in the spec:** R-EP-006, R-EP-007; [formats/oci.md](formats/oci.md) R-OCI-029.

### Q-EP-85 · The exposure view and check-exposure decide a version on its file's path as well

Status: **Superseded by [authorization.md](authorization.md) Q-AUTHZ-255** (owner, 2026-11-29): an exposure rule's path pattern
names packages and folders, a pattern inside a package is refused at the save (option (b) below, the test now derived from the
formats' own classification), and the view judges a version on the document's path and by the `versions` dimension. The text
below is the record.

Context: finding F-83 (H-646 in [endpoints-and-exposure.md](../security/endpoints-and-exposure.md), reproduced by
`TestR_EP_018_AVersionPathRuleHidesTheVersionFromNPMDocuments` before the change). Q-AUTHZ-251 judged a package's versions on
the package document's path, so a rule with `paths.exclude: ["tool/-/tool-2.0.0.tgz"]` refused the tarball on the endpoint while
the package document listed 2.0.0 with `latest` at it, `tool/2.0.0` answered 200, and check-exposure reported 2.0.0 exposed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Judge a version on the document's path and on its file's path, both must admit (chosen) | `ExposureView.Version` and check-exposure's version and tag verdicts ask the rules for the version's file (`catalog.Entry.VersionPath`) after the document's | The view lists exactly the versions the ceiling serves; the same rule as the grants' (Q-AUTHZ-255) | Two rule evaluations per version on an endpoint with rules |
| (b) Refuse path rules finer than a package's folder | 422 | Nothing to judge | The layout of files is not in the catalog; `versions` cannot hide one leaked file's version on a format whose versions have several spellings as reliably |
| (c) Leave it to the `versions` dimension | Document that path rules hide files only | No change | The preview and the documents disagree with the ceiling |

**Choice:** (a). The view's `Tag` follows `Version`, so a tag at a hidden version is dropped and npm's `latest` moves. A format
whose versions have no file of their own judges a version on the document's path alone.

**Rationale:** one rule is one promise, and a version entry stands for its file. The development agent would revisit this with
the grant side (Q-AUTHZ-255).

**Applied:** R-EP-012 (matching), R-EP-018; code `internal/authz/{exposure.go,exposure_service.go}`. Tests:
`TestR_EP_018_TheViewDecidesAVersionOnItsFilesPath`, `TestR_EP_018_AVersionPathRuleHidesTheVersionFromNPMDocuments`.

### Q-EP-86 · An endpoint's anonymous flag is the door, the levels are the content, and `internal` is not bound to an endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

Context: the visibility levels of [authorization.md](authorization.md) R-AUTHZ-033 replace the anonymous switch. An endpoint already
says whether requests without a credential are admitted (`auth.anonymous`), and further endpoints carry exposure rules.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `auth.anonymous` admits the anonymous subject, the levels decide what it reads, the exposure bounds both; `internal` reads wherever the endpoint accepts the user's credential (chosen) | R-EP-010 | Each key keeps one meaning; a further endpoint with its defaults (bound service-account tokens, no anonymous requests) sees no `internal` content because none of its callers is internal | An administrator who gives a further endpoint `token_types: [pat]` and `exposure: all` opens `internal` content there |
| (b) `internal` only on the default endpoint | A level bound to a door | Further endpoints never serve internal content | A new rule beside the exposure that says the same thing; a user's token behaves differently per endpoint |
| (c) A per-endpoint list of the levels it serves | Configurable | Explicit | Three inputs for one decision |

**Choice:** (a). The default endpoint's `auth.anonymous` is also the ceiling of `public` (Q-AUTH-232). A closed default endpoint keeps
its sign-in open ([Q-AUTH-1290](identity-and-authentication.md#q-auth-1290--a-closed-endpoint-keeps-its-sign-in-open)).

**Rationale:** the exposure rules are already the ceiling of an outside audience on a further endpoint and bind every subject
(R-EP-013); a level is a source of `read` like a grant, so the ceiling applies to it unchanged. The development agent would revisit
this if further endpoints are configured with personal tokens in practice.

**Applied in the spec:** R-EP-010; [authorization.md](authorization.md) R-AUTHZ-003, R-AUTHZ-035.

### Q-EP-87 · A host-root binding and an exposure rule name a well-known repository as any repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the well-known repositories of the project `upstream` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-066)
are named `upstream/<key>` in instance contexts. Binding a host to a repository at its root stays what R-EP-006 and R-EP-007 say
(owner's frame of 2026-11-20); an address without the project segment is not wanted (Q-REPO-370 (c)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Nothing new: `host_roots` may bind `upstream/docker-hub`, and an exposure rule may name `upstream/<key>` or a pattern over it; exposure through a team's virtual repository is decided on the addressed repository (Q-EP-11) (chosen) | The mechanisms read the repository per request | A Docker Engine mirror host can front the central Docker Hub repository; one rule set | A binding to a well-known repository that is off answers `404 repository_disabled` on the bound host, as for any disabled repository |
| (b) A built-in binding per well-known repository | `docker-hub.quader.example.com` | Shorter client configuration | Host names are configuration of the installation's network (INV-15), not of the product; R-EP-006 stays as it is |

**Choice:** (a). A binding to `upstream/scanner-trivy` binds nothing a client can use: every protocol request to it answers 404
(R-REPO-070). An endpoint with exposure rules that exposes a team's virtual repository exposes what its well-known members serve under
the rule's patterns, as far as the members' levels and grants let the endpoint's principals read them (H-61 applies).

**Rationale:** the well-known repositories are repositories with qualified names; every mechanism that names a repository works for
them. The development agent would revisit this if the owner wants hosts per registry.

**Applied in the spec:** R-EP-006 and R-EP-012 (unchanged, read with this); [repositories-and-proxy.md](repositories-and-proxy.md)
R-REPO-066.

### Q-EP-95 · The endpoint `scan` admits a blob token, and on the database routes a certificate name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It follows the
owner's decisions of 2026-11-20 on the malware scanning ([malware-scanning.md](malware-scanning.md) Q-MAL-7) and on a certificate and a name
per kind of pod.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One endpoint `scan`: an image scan token below `/v2/`, a blob token on `/scan/v1/blobs/`, the malware scanner's certificate name on the database routes (chosen) | Each credential on its routes only | One listener, one in-flight bound, one ingress rule; no credential reaches a route of another | The endpoint's rule is a table, not one sentence |
| (b) A second listener for the malware scanning | A port of its own | Separate rules | A second port, Service and ingress rule for the same peer kind and the same trust |
| (c) The blob token on the database routes too | One credential | — | A new pod cannot load its database before its first call ([malware-scanning.md](malware-scanning.md) Q-MAL-27) |

**Choice:** (a). **Applied in the spec:** R-EP-010; [architecture.md](architecture.md) R-ARCH-037.

### Q-EP-96 · An endpoint's Ingress passes TLS through by one key that the chart renders per controller

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It serves
the client certificates of the ClamAV installations ([formats/clamav.md](formats/clamav.md) Q-CLAMAV-8).

Context: the chart already knows the controller of an Ingress (`ingress.backendTLS.controller`: `haproxy`, `traefik`, `ingress-nginx`,
`manual`) and renders its backend keys per controller (R-HA-063). HAProxy Ingress's `ssl-passthrough` is a key of a host (read in its
documentation on 2026-11-21); ingress-nginx has the annotation of the same name behind a flag of the controller; Traefik's Ingress has
none.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `endpoints.<name>.ingress.tlsPassthrough`, rendered per controller, refused for `traefik`, nothing for `manual` (chosen) | One key; the chart drops what passthrough contradicts (the `tls` entries, the backend-TLS keys, the path rules) | The operator says what they want, not how their controller spells it; the validation catches the combinations that cannot work | One more key of the endpoint |
| (b) The operator sets the controller's annotation in `ingress.annotations` | Nothing new | No chart change | The chart keeps rendering backend-TLS keys and path rules that contradict a passthrough, and refuses `clientCaSecret` without `clientCertSecret` for `haproxy` |
| (c) Only a Service of its own (`service.type: LoadBalancer`) | No Ingress | Works with every controller | A load balancer and an address of its own per endpoint, which the owner's installations route through HAProxy Ingress |

**Choice:** (a); (c) stays possible with the keys there are. **Applied in the spec:** R-EP-008.

### Q-EP-97 · The conformance kit holds every format's merge to `Restricted`

Status: **Decided by the development agent** under the owner's rules (decision #14 of 2026-12-03: the format contract's text holds for every
format); it stands until the owner objects.

Context: honouring `Restricted` was each format's own test (npm, NuGet, Ansible); OCI's and Debian's merges ignored the flag and passed the
kit, whose check 5 tested the per-version source rule only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Check 5 derives a restricted case from every merge case of the fixture: for each remote part that supplies a version, once with nothing cached and once with one of its versions cached (chosen) | The source rule with the part supplying its cached versions only; a version it held besides comes from the next part that holds it, or is not listed | No fixture changes; every format is held to it, a new one too | The fixture needs a remote part that supplies a version (every format's has one) |
| (b) A restricted case each fixture declares | Per format | Format-shaped cases | A format can leave it out |

**Choice:** (a). A fixture without a remote part that supplies a version fails the check. The test format's defect
`merge-ignores-restricted` proves that the check catches a merge that ignores the flag. Run time: the kit runs Merge two more times per
remote part of a case, microseconds each.

**What it took per format.** npm, NuGet and Ansible passed as they were. OCI's tags list read no `Restricted`: a reader of a member whose
`cacheFillAction` is `deploy`, or a caller on an endpoint with `cache_fill: false`, saw every tag of the member's stored list and got
`404 MANIFEST_UNKNOWN` for each one the member had not stored. Such a member now contributes only the tags whose tag document, the manifest
itself, it stores (`HeldTags`), and those also when it stores no tags list ([formats/oci.md](formats/oci.md) R-OCI-027): the remote serves
them to such a caller from its cache (R-OCI-022). A pull of such a tag can still need a layer the member has not stored, which answers
`403 populate_not_permitted` as before; the rule is about the tags a list names. Debian's adapter honours the flag; its job's index is
[formats/debian.md](formats/debian.md) Q-DEB-148.

**Applied in the spec:** R-EP-018; [authorization.md](authorization.md) R-AUTHZ-008; [formats/oci.md](formats/oci.md) R-OCI-027. Code: `merge`
and `restrictedMerge` of [checks.go](../../internal/formats/formattest/checks.go); `Merge` of [oci/virtual.go](../../internal/formats/oci/virtual.go)
and `remoteMemberTags` of [oci/virtual_read.go](../../internal/formats/oci/virtual_read.go). Tests: `TestR_ARCH_010_Conformance` of each format,
the defect table of [format_test.go](../../internal/formats/formattest/testformat/format_test.go),
`TestR_AUTHZ_008_ARemoteMemberTheCallerMayNotFillListsOnlyTheTagsWhoseManifestItStored`.

### Q-EP-100 · A URL a client fetches without its credential carries a grant bound to the token

Status: **Decided by the development agent** on 2026-12-10, planning the Terraform registry — selected from the options below; it
stands until the owner objects.

Context: Terraform and OpenTofu send the registry's credential to the API and none to the archives and checksum files the API names
(read in both clients' source, [formats/terraform.md](formats/terraform.md)); a private repository must still serve them.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A stateless HMAC grant in the query, bound to the token, re-authorized at use (chosen) | R-EP-021 | About 2 builder-days (package TF-2) | No row per answer; revocation and permission changes act at once; every replica verifies with the key ring it has | The URL is a bearer credential for its lifetime (formats/terraform.md H-2961) |
| (b) A link of R-STOR-113 minted per answer | A stored `lnk` per download answer | A row per `terraform init` and its cleanup | Built | Rows pile up with every pipeline run; a link is made for people to share, its refusal is a `404` |
| (c) The object store's signed link (R-STOR-070) | `307` to the bucket | None | Built | Needs the installation's switch and a bucket the client can reach; the owner's object gateway is not public |
| (d) netrc on the runner | The job writes `~/.netrc` | A snippet | Nothing to build | Only Terraform's go-getter reads it, OpenTofu's provider download does not; the token sits in a file |
| (e) Archives readable without a credential | Authorization only at the API | None | Simplest | A private repository's files to anyone who guesses a path |

**Choice:** (a).

**Rationale:** the grant carries no authority of its own: it names the token, and the token is decided at use as if it had been
presented. A route declares it, so no format gets it by accident.

**Applied in the spec:** R-EP-021; [formats/terraform.md](formats/terraform.md) R-TF-005, R-TF-007, R-TF-009.

### Q-EP-101 · A format declares its bound-host paths, and a binding serves only its repository's format

Status: **Decided by the development agent** on 2026-12-10, planning the Terraform registry — selected from the options below; it
stands until the owner objects. It revisits [bastion.md](bastion.md) Q-BAS-183, whose condition ("a format to come with a bound host of
its own") the Terraform format meets.

Context: today the bound-host paths are derived (`catalog.Facts.BoundPrefixes` returns `/v2/` for the format that declares the registry
root and nothing for the others), and the dispatcher's `BoundRepository` reads a binding only for that format. The route-table check
(`httpserver.CheckRouteTable`) takes the host-root patterns as an argument that the application passes as `nil`.

| Option | What it means | Cost [I] | For | Against |
|---|---|---|---|---|
| (a) A fact of the format lists its bound-host paths; `BoundPrefixes` returns them (the registry root's `/v2/` stays derived); the dispatcher resolves a binding per format and routes a path only to the format that declared it; the application passes the declared paths to the route-table check (chosen) | One mechanism for OCI and Terraform | About 1.5 builder-days (package TF-1), an ADR for the contract change | A binding to a Terraform repository leaves `/v2/` in path mode, so the main host can be bound | A contract change |
| (b) A special case for Terraform in the dispatcher | A second hard-coded path | Less | Smaller | The next format with a discovery document repeats it; the Bastion's facts would not know it |

**Choice:** (a).

**Applied in the spec:** R-EP-006; [formats/terraform.md](formats/terraform.md) R-TF-002, Q-TF-3; [bastion.md](bastion.md) Q-BAS-562, revisited by Q-BAS-563.
Built in package TF-1 ([ADR-339](../decisions.md#adr-339--the-format-contract-gains-the-bound-paths-a-format-serves-at-the-root-of-a-bound-host)):
`catalog.Facts.BoundPaths` and `BoundPrefixes` of [bound.go](../../internal/formats/catalog/bound.go), `BoundRepository(r, f)` and the
bound paths of [dispatch/bound.go](../../internal/api/dispatch/bound.go), the call of `httpserver.CheckRouter` in
[app.go](../../internal/app/app.go).

### Q-EP-102 · A declared bound path is a route of its format, and every other binding answers 404

Status: **Decided by the development agent** on 2026-12-10, building package TF-1 — selected from the options below; it stands until
the owner objects. Its entry in the decision log:
[ADR-339](../decisions.md#adr-339--the-format-contract-gains-the-bound-paths-a-format-serves-at-the-root-of-a-bound-host).

Context: Q-EP-101 decides that a format declares its bound-host paths. Open were how the format serves one (its routes are matched below
`/api/<format>/<projectKey>/<repoKey>/`), what a declared path answers where the binding does not hold, which paths may be declared, and
whether the request counts for the download limits.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format's GET route whose template is the declared path serves it, with the path as the rest; `formats.Validate` refuses a declared path without such a route; the path answers the `404` problem wherever the binding does not hold for the format; only literal paths below `/.well-known/`, each of one format; the path is a protocol path of R-LIM-005, charged to the bound repository (chosen) | One route for the bound host and the path address; no new contract method | The request runs `serveRoute` like every route (the Bastion's marking, coarse check, read-only mode, lifecycle, limits); a declaration nothing serves cannot start | The document also answers by path, `/api/<format>/<projectKey>/<repoKey>/.well-known/…`, which no client asks for |
| (b) A method of the format for its bound paths | `ServeBound(path)` | No route below the repository | A second request path beside `serveRoute`; every check of a route reimplemented or skipped |
| (c) The rest is empty for a bound path | The dispatcher strips the declared path | No `.well-known` segment in a route | The empty rest is the repository's root, which a format may already serve |

**Choice:** (a). A failed lookup of the binding is answered in the format's shape; the refusals of the chain before the dispatcher
(a credential refused, a limit) are problem details, as on every path below `/.well-known/`.

**Rationale:** one request path for every route keeps every gate on the bound host without a list of what to call; a literal path below
the reserved prefix can collide with nothing of the UI, the API or another format, and the catalog refuses a second format's claim to it.
The development agent would revisit the reserved prefix when a client fixes a path at the host root outside `/.well-known/`.

**Applied in the spec:** R-EP-006; [usage-and-limits.md](usage-and-limits.md) R-LIM-005; [formats/terraform.md](formats/terraform.md)
R-TF-002. Code: `checkBoundPaths` of [catalog/bound.go](../../internal/formats/catalog/bound.go) and of
[formats.go](../../internal/formats/formats.go), `boundHandler` of [dispatch/bound.go](../../internal/api/dispatch/bound.go),
`httplimit.ProtocolPath`, `limitsRepo` of [wire_limits.go](../../internal/app/wire_limits.go), the doors of
[wire_doors.go](../../internal/app/wire_doors.go).
### Q-EP-105 · A grant is bound to the host name of the response base URL

Status: **Decided by the development agent** on 2026-12-10, building package TF-2 — selected from the options below; it stands until the
owner objects.

Context: R-EP-021 says the MAC covers "the URL's host". The format builds the URL on the request's response base URL (`Host.Links`,
R-EP-003), and the client fetches it from that host; a forwarded host and a port can make the raw `Host` header differ from it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The host name of the response base URL, lower case, no port (chosen) | Mint: the URL's host name; use: the base URL the chain resolved | Both sides read the value the chain decided; a port or a letter case the client writes does not matter | A grant opens the same path on another port of the same host name |
| (b) The raw `Host` header | What the client sent | No resolution | Differs behind a proxy that rewrites it; a client may add `:443` |

**Choice:** (a). A port names the same installation, so binding it would add a refusal and no protection.

### Q-EP-106 · The token of a grant is read by its ID and checked by its secret's hash

Status: **Decided by the development agent** on 2026-12-10, building package TF-2 — selected from the options below; it stands until the
owner objects.

Context: a grant names its token by `qdr_tid`; the token cache and its freshness gate (R-AUTH-023) are keyed by the SHA-256 of the
token's secret.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One indexed read of the hash and type by the ID, then the presented token's path by the hash (chosen) | `token.Service.CheckID`, `IdentityTokenSecretByID` | The same cache, gate, throttle and rejection events as a presented token: one rule for both | One primary-key read per grant use, after the MAC verified |
| (b) A second cache by token ID | No read for a cached token | Fewer reads | A second invalidation path for revocations, which a change message names by hash |
| (c) The row by ID on every use, without the cache | Revocation seen at once | Simplest | A second validation path beside R-AUTH-023 |

**Choice:** (a). The ID and the hash of a token never change, so the read cannot disagree with the cache; a forged grant fails the first
MAC before it, so the read costs only a grant signed with a key of the ring.

### Q-EP-107 · A request a grant or a registry token authenticated gets no grant

Status: **Decided by the development agent** on 2026-12-10, building package TF-2 — selected from the options below; it stands until the
owner objects.

Context: `Host.DownloadGrants().URL` mints for the token of the request. A route that declares the grant may itself render URLs, and a
registry token (R-OCI-005) carries a ceiling of its own beside its quader token.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Mint only for a PAT, a SAT or a CI token presented through `Authorization` or the API-key header (chosen) | A grant's request and a registry token's get the URL unchanged | A leaked grant ends at its `qdr_exp` and cannot renew itself; a grant never loses a registry token's ceiling | A client that fetched a document by grant gets URLs without one |
| (b) Mint for every request a token authenticated | Also by grant | A grant chain keeps working | A grant renews itself for as long as its token lives |

**Choice:** (a). The clients that need a grant send their token to the API, whose answers mint it.

**Applied in the spec:** R-EP-021; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-001,
[Q-AUTH-680](identity-and-authentication.md#q-auth-680--a-download-grant-ranks-between-authorization-and-the-session-cookie);
[operations-and-observability.md](operations-and-observability.md) R-OPS-013, Q-OPS-480. Code: [grant.go](../../internal/auth/grant.go),
[formathost/grants.go](../../internal/formathost/grants.go), `CheckID` of [validate.go](../../internal/auth/token/validate.go).

### Q-EP-108 · A format other than the registry root's may serve `/v2/` on a host bound to its repository

Status: **Decided by the development agent** on 2026-12-11, planning Ollama (L2) — selected from the options below; it stands until the
owner objects.

Context: Ollama calls `/v2/<namespace>/<model>/…` on the host of a model's name and has no setting for a path
([formats/ollama.md](formats/ollama.md) R-OLL-001). R-EP-006 lets a format declare bound paths below `/.well-known/` only, and `/v2/`
belongs to the registry root's format.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A fact `BoundRegistry`: on a host bound to its repository the format serves `/v2/` (chosen) | The dispatcher's `/v2/` match asks the binding for the format | One read of the binding per request, as today; the core routes, the token service and the enforcement point stay one | The match below `/v2/` reads the binding before it chooses the format |
| (b) Bound paths below `/v2/` declared per route | R-EP-006's mechanism | Literal paths | Ollama's paths carry two name segments and a reference: no literal pattern |
| (c) A second registry root | Two formats with `RegistryRoot` | — | `/v2/<p>/<r>/…` by path would have two owners |

**Choice:** (a). **Applied in the spec:** R-EP-022; [formats/oci.md](formats/oci.md) R-OCI-043; ADR-381.

### Q-EP-109 · A registry token's request gets a grant on a route that declares it, bound to the credential it narrows

Status: **Decided by the development agent** on 2026-12-11, planning Ollama (L2) — selected from the options below; it stands until the
owner objects. It narrows Q-EP-107 for such routes.

Context: Ollama presents only a registry token and reads a blob's parts without a credential ([formats/ollama.md](formats/ollama.md)
R-OLL-007).

| Option | For | Against |
|---|---|---|
| (a) On a declaring route, the grant names the credential the registry token narrows (chosen) | The grant re-decides that credential at use, on a path inside the token's grant; a revocation ends it | A grant outlives the registry token's minutes |
| (b) The grant names the registry token | Keeps its ceiling literally | A registry token is no row: nothing to read by `qdr_tid`, and it ends in minutes |
| (c) No grant: the parts read anonymously | Nothing to build | A private model to whoever knows a digest |

**Choice:** (a). **Applied in the spec:** R-EP-023; ADR-383.

### Q-EP-110 · A route may give its grants a life of up to 24 hours

Status: **Decided by the development agent** on 2026-12-11, planning Ollama (L2) — selected from the options below; it stands until the
owner objects.

| Option | For | Against |
|---|---|---|
| (a) `Route.DownloadGrantTTL`, at most 24 hours, capped by the credential's expiry (chosen) | A client that reuses one URL for a download of hours keeps it; the route that needs it says so, every other keeps the installation's 300 s | A bearer URL for a day on such a route ([H-3116](#h-3116--a-blobs-grant-is-a-bearer-url-for-24-hours)) |
| (b) Raise `server.download_grant_ttl`'s maximum | One setting | Every route's grants live as long |

**Choice:** (a). **Applied in the spec:** R-EP-023; [formats/ollama.md](formats/ollama.md) Q-OLL-6; ADR-383.

### Q-EP-111 · Every link to a screen is built on the web interface's origin, below `/ui/`

Status: **Decided by the development agent** on 2026-12-15 (package LO-140) — selected from the options below; it stands until the
owner objects. It extends ADR-642 from NuGet's licence link to every link to a screen.

Context: npm's search, Hugging Face's model URL and the delivery rules' refusal built their page links by hand on the response base
URL; npm's and Hugging Face's without `/ui/`, which the router answers `404`, and all of them on a further endpoint's own host, which
serves no web interface (Q-EP-13). The limits' refusal, the authentication stage's hints and npm's and the device's login did the same.

| Option | For | Against |
|---|---|---|
| (a) One builder, `qname.Page(<UIBaseURL>, <route>)`, reached through `LinkBuilder.Page` and `RequestInfo.Page` (chosen) | One place knows `/ui/` and the origin; a further endpoint's link names `server.base_url`, a Bastion's forward the Bastion's own pages (ADR-642) | Each caller still spells its route; a further endpoint's answer names the web interface's host, which its `ui_base_url` changes or turns off (Q-EP-112) |
| (b) Fix each link where it is built | No new function | The next link repeats the mistake |

**Choice:** (a). Where each link points:

| Link | Route below `/ui/` | Through |
|---|---|---|
| npm's search `links.npm` | `projects/<project>/packages/npm/<name>` | `LinkBuilder.Page` ([formats/npm.md](formats/npm.md) Q-NPM-116) |
| Hugging Face's model and commit URL, a `302` | `projects/<project>/packages/huggingface/<org>/<name>[@<commit>]` | `LinkBuilder.Page` ([formats/huggingface.md](formats/huggingface.md) Q-HF-129) |
| NuGet's `licenseUrl` of an unserved licence file | `projects/<project>/packages/nuget/<id>@<version>` | `LinkBuilder.Page` (Q-NUGET-199) |
| The delivery rules' "Ask for it at" | `projects/<project>/repositories/<repo>/upstream?name=<name>` | `LinkBuilder.Page`, `RequestInfo.Page` ([remote-curation.md](remote-curation.md) Q-CUR-285) |
| The limits' "Your limits" | `user-settings/usage` | `RequestInfo.Page` |
| A dormant owner's sign-in, an unknown Ollama key | `` (the start), `user-settings/ollama-keys` | `RequestInfo.Page` |
| npm's `loginUrl`, the device's `verification_uri` | `cli-login/<id>`, `device` | `UIBaseURL`; npm's `doneUrl` (`/auth/cli/…`, family `ui`) on the same origin |
| The vulnerability and the signature gates' "Details" | `vulnerabilities/…`, `projects/<project>/repositories/<repo>/files/<path>` | `RequestInfo.Page`; outside a request `server.base_url` |

**Applied in the spec:** R-EP-005; [formats/npm.md](formats/npm.md) R-NPM-037; [formats/huggingface.md](formats/huggingface.md) R-HF-037;
[remote-curation.md](remote-curation.md) R-CUR-004; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-034. Code:
`Page` of [address.go](../../internal/qname/address.go) and [context.go](../../internal/httpserver/context.go). Tests:
`TestR_EP_005_ARefusalLinksAPageOnTheWebInterfacesOrigin`, `TestR_EP_005_ABastionsForwardLinksItsOwnPages` (unit, microseconds); the
pages a browser opens, `OpenPage` of [replica.go](../../test/integration/testenv/replica.go) (`npm`, `huggingfacelocal`, a request
each).

### Q-EP-112 · A further endpoint's `ui_base_url` names the web interface its links name, or none

Status: **Decided by the development agent** on 2026-12-15 (package LO-140) — selected from the options below; it stands until the
owner objects. It closes the gap Q-EP-111 left: every link to a screen on a further endpoint named the host of `server.base_url`, and an
operator whose main host must stay inside the network had no way to keep it out of a customer's answers.

| Option | For | Against |
|---|---|---|
| (a) `endpoints.<name>.ui_base_url`: unset is `server.base_url`, an origin is that address, `""` names none (chosen) | One key with three states and no combination that contradicts itself; the empty value as "none" follows `rate_limit_class: ""`; the effective configuration shows the value | An operator reads the empty string's meaning in the reference |
| (b) `ui_base_url` plus a boolean `page_links` | Off reads as off | Two keys, and `page_links: false` with an address set says two things at once |
| (c) No setting; a further endpoint never names a page | No configuration | npm's web login and every refusal's link go for every endpoint, also where customers sign in to the web interface |

**Choice:** (a). The value is an origin (scheme, host, optional port; no path, query or fragment) of an address that reaches the default
endpoint, the web interface and `/auth/` both: npm polls its `doneUrl` there. The entry `default` refuses the key: the default endpoint
serves the web interface itself, on the request's base URL. A Bastion ignores it and names its own pages (ADR-642).

```yaml
server:
  endpoints:
    customers:
      listen: ":8443"                          # example
      base_url: https://packages.example.com   # example
      ui_base_url: https://quader.example.com  # default: server.base_url; "" names no page (Q-EP-113)
```

**Applied in the spec:** R-EP-005; the chart's `endpoints.<name>.uiBaseUrl`. Code: `UIBaseURL` and `PageLinks` of
[endpoints.go](../../internal/config/endpoints.go), `WithUIBaseURL` and `WithoutPageLinks` of
[clientaddr.go](../../internal/httpserver/clientaddr.go), set in `startEndpoint` of
[wire_endpoints.go](../../internal/app/wire_endpoints.go). Tests: the subtest `R-EP-005 a further endpoint's page links name …` of
`TestEndpoints` in [endpoints_test.go](../../internal/config/endpoints_test.go) (unit, milliseconds); the chart's subtest
`R-EP-005 uiBaseUrl is rendered as ui_base_url …`; npm's web login on the endpoint `proxied` of `TestR_NPM_048_DocumentsOnAnEndpointWithRules`
(integration, a request and a poll).

### Q-EP-113 · An endpoint that names no page answers without the link and offers no browser login

Status: **Decided by the development agent** on 2026-12-15 (package LO-140) — selected from the options below; it stands until the
owner objects. **Amended on 2026-12-26 by [Q-AUTH-3980](identity-and-authentication.md#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential)**:
a browser login also needs that the endpoint takes the token it mints, and starts without a credential wherever it is offered.

| Option | For | Against |
|---|---|---|
| (a) Leave each link out; the logins whose approval is a page answer as where they are off (chosen) | Every client keeps working the way it does against an installation without the login: npm falls back to its legacy login, Terraform finds no `login.v1` | A person on that endpoint learns from no answer where to ask or to sign in |
| (b) Name the endpoint's own base URL | Every sentence keeps an address | The endpoint serves no `/ui/`: every such link answers `404` |

**Choice:** (a). What a client on such an endpoint sees (`RequestInfo.Page` and `LinkBuilder.Page` answer `""`):

| Answer | With a `ui_base_url` | With `ui_base_url: ""` |
|---|---|---|
| npm's search | `links.npm` names the package's page | `links` is `{}` |
| Hugging Face's model and commit URL | `302` to the page | `404 not_found` |
| NuGet's `licenseUrl` of an unserved licence file | the version's page | empty |
| A refusal (delivery rules, limits, vulnerability, signature gate, dormant owner, unknown Ollama key) | its sentence and the page | its sentence alone; the hints say "in the web interface" |

The browser logins mint an unbound personal token, so an endpoint offers them where it names a page **and** its `auth.token_types` hold
`pat` **and** `auth.bound_tokens_only` is `false`. The default endpoint does unless its surface or its `auth` was narrowed; a further
endpoint does not by default.

| Request without a credential | Offered, whatever `auth.anonymous` | Not offered, `anonymous: true` | Not offered, `anonymous: false` |
|---|---|---|---|
| npm's web login (`POST -/v1/login`) | `200` with `loginUrl` and `doneUrl` on the web interface's origin, for every repository name | `404 not_found` "npm's web login is not offered on this endpoint, which …" with the reason: npm falls back to its legacy login, which asks for a token as password | `401` |
| The device grant (`POST /api/v1/auth/device/authorize`) | `200`, `verification_uri` on that origin | `400` `unauthorized_client` with the reason | `401` |
| Terraform's discovery on a bound host | `login.v1`; with `anonymous: false` nothing beside it | no `login.v1`; the challenge where the repository is not public | `401` |
| `GET /api/v1/auth/code/authorize` | `302` to the approval page on that origin | `400` `unauthorized_client` with the reason | `401` |

Terraform's login also needs `api` in the surface, which holds its two endpoints; without it its rows read "not offered".

**Applied in the spec:** R-EP-005; [formats/npm.md](formats/npm.md) R-NPM-037;
[identity-and-authentication.md](identity-and-authentication.md) R-AUTH-034, R-AUTH-036. Code: `hostLogins` of
[wire_clilogin.go](../../internal/app/wire_clilogin.go), `BrowserLoginRefusal` of
[endpoint.go](../../internal/httpserver/endpoint.go), `loginNotOffered` of [cli_login_api.go](../../internal/api/v1/cli_login_api.go).
Tests: `TestR_EP_005_AnEndpointWithoutPageLinksNamesNoPage`, `TestR_EP_005_AnEndpointOffersABrowserLoginWhereItTakesItsToken`,
`TestR_AUTH_034_ALoginWhoseTokenTheEndpointRefusesIsNotOffered`, `TestR_AUTH_036_AnEndpointThatRefusesTheTokenOffersNoBrowserLogin` and a
case each in the tests of npm's search, Hugging Face's redirect, the delivery rules', the gates' and the Ollama key's refusals (unit,
microseconds); the endpoints `proxied`, `closed`, `sealed`, `bound` and `customers` of `TestR_NPM_048_DocumentsOnAnEndpointWithRules`
(integration, a few requests).

### Q-EP-114 · The list of endpoints names the web interface an endpoint's links name

Status: **Decided by the development agent** on 2026-12-16 (package LO-141) — selected from the options below; it stands until the
owner objects. Built: `configurationOf` of [endpoints_api.go](../../internal/api/v1/endpoints_api.go), `EndpointConfiguration` of
[openapi.yaml](../../api/openapi.yaml), the field **Links to the web interface** of the endpoint's page. Tests:
`TestR_EP_016_AnEndpointsConfigurationNamesTheWebInterfaceItsLinksName` (unit, microseconds), the subtest
`R-EP-016 the endpoints with their configuration …` of `TestR_EP_016_EndpointAndExposureAPI` (integration, no further request), and the screen's spec
`the configuration names the web interface …`.

Context: `GET /api/v1/endpoints` answers each endpoint's configuration after its defaults; `ui_base_url` (Q-EP-112) was missing, so an
administrator could not see where a customer's answers send people, or that they send them nowhere.

| Option | For | Against |
|---|---|---|
| (a) `uiBaseUrl`: the origin, or `null` where `ui_base_url` is `""`; the default endpoint its own base URL (chosen) | One member as the key has one; `null` reads as "none" like `pool` and `rateLimit` | The default endpoint's links follow the request's base URL, of which the member names the canonical one |
| (b) `uiBaseUrl` beside a boolean `pageLinks` | Off reads as off | Two members for one key, the combination Q-EP-112 set aside |
| (c) The value as the file holds it (absent, `""` or an origin) | Literal | The list answers the configuration after its defaults everywhere else; `""` needs the reference to read |

**Choice:** (a). The screen shows the value among the Helm configuration's details, "None" where it is `null`: an expert's setting
(CLAUDE.md, details on demand), so the list's columns stay. **Applied in the spec:** R-EP-016, R-EP-017.

### Q-EP-115 · A format declares the classes an endpoint exposes whole and the documents it cuts

Status: **Decided by the development agent** on 2026-12-18 (package RPM-EP) — selected from the options below; it stands until the
owner objects. Built: `ExposureDimensions.Whole` and `Documents` of [exposure.go](../../internal/formats/exposure.go), `checkWhole` of
[formats.go](../../internal/formats/formats.go), `validateWhole` of [exposure_service.go](../../internal/authz/exposure_service.go) and
its replay in [journal_replay_exposure.go](../../internal/authz/journal_replay_exposure.go), `itemOf` of
[exposure.go](../../internal/authz/exposure.go)
([ADR-722](../decisions.md#adr-722--the-format-contract-gains-the-classes-an-endpoint-exposes-whole-and-the-documents-a-format-cuts)).
Tests: `TestR_EP_012_ARuleExposesAClassTheFormatExposesWholeWithoutNarrowing`,
`TestR_EP_013_APathWithoutAPackageOfAFormatThatCutsItsDocumentsIsDecidedOnTheRepository`,
`TestR_EP_012_AClassExposedWholeIsOneTheFormatSupportsWithAReason` (unit, microseconds), the subtest
`R-EP-012 R-RPM-029 an RPM remote is exposed whole …` of `TestR_EP_018_FormatsOnAnEndpointWithRules` (integration, one request).

Context: RPM's exposure ([formats/rpm.md](formats/rpm.md) R-RPM-029) meets two things the shared model had no word for. A remote's
metadata are its upstream's, signed by the upstream's key, and cannot be cut ([formats/rpm.md](formats/rpm.md) Q-RPM-92). A root's
`repomd.xml` and its files name no package, and the ceiling hid every path without a package of a format with package names, so no rule
could expose them, while the format cuts them to the view itself.

| Option | For | Against |
|---|---|---|
| (a) Two fields of `ExposureDimensions`, carried into `catalog.Exposure`: `Whole`, the classes a rule may not narrow, each with its reason, refused at the save and at the journal's replay; `Documents`, which makes the ceiling decide a path without a package as the repository's (chosen) | The decision point and the API learn both from the catalog as they learn the dimensions; a format that declares neither keeps its decisions; the refusal names the format's reason | Two contract fields, one format uses them |
| (b) The format answers `404` for a remote's narrowed items and authorizes its metadata by a coordinate of the repository | No contract change | A rule that cannot work is saved; a coordinate of the repository widens a grant limited to packages (R-AUTHZ-005) |
| (c) A remote of the format not exposable, its documents decided by path patterns | Nothing new | A distribution's mirror cannot be served on an endpoint; RPM refuses restricting path patterns (Q-AUTHZ-343) |

**Choice:** (a). The grants still decide on the path, so a grant limited to packages reads a root's metadata on no endpoint, as before.
**Applied in the spec:** R-EP-012, R-EP-018.

### Q-EP-117 · A rule of a format without the versions dimension refuses no version

Status: **Decided by the development agent** on 2026-12-18 (package EP-FIX) — selected from the options below; it stands until the
owner objects. Built: `ruleFormat` and `compileRule` of [exposure.go](../../internal/authz/exposure.go), whose compiled rule the row
compiler of [rows_compiled.go](../../internal/authz/rows_compiled.go) reads unchanged. Tests: the subtest
`R-EP-012 a rule of a format without the versions dimension refuses no version` of `TestR_EP_012_RuleMatching`, the apk-like and
ClamAV-like rules of `TestR_API_029_ReadScopeAgreesWithTheDecisionPoint` (the compiled rows answer as the decision point),
`TestR_EP_013_ARepositorysExposureDecidesAsTheDecisionPoint` (unit, `internal/authz`, microseconds);
`TestR_CLAMAV_008_ARuleForTheRepositoryServesEveryDatabase` (the format's kit, milliseconds, containers of hundreds of bytes). apk
declares the versions dimension since 2026-12-18 ([formats/alpine.md](formats/alpine.md) Q-APK-76), so the choice holds for ClamAV
alone now.

Context: `prereleases` defaults to `false`, and a format without the versions dimension refuses `true` with `422`
`dimension_not_supported` (R-EP-012). The compiled rule counted the default as a version constraint that such a format has no versioning
to judge, so every coordinate with a version was refused: an apk package's file, every ClamAV database and its signature, although the rule
named them.

| Option | For | Against |
|---|---|---|
| (a) `prereleases` counts only on a format with the versions dimension; elsewhere a rule narrows by package and path (chosen) | A rule exposes what its packages and paths name; one place (`compileRule`) that the ceiling, the view, check-exposure and the row compiler read | A stored `false` means nothing on such a format |
| (b) Such a format takes `prereleases: true`, and a rule must set it | No change of the evaluation | A flag that says nothing about the format decides it; a rule written with the default still hides everything |
| (c) apk and ClamAV declare the versions dimension | — | apk's indexes filter no version yet (Q-APK-29); ClamAV has no version a rule could name |

**Choice:** (a). **Rationale:** a dimension the format lacks cannot narrow, so its default must not either. A version list on such a
format, which the API refuses, still refuses every version (fail closed). What an endpoint with rules serves of apk and of the ClamAV
definitions widens to what their rules name. **Applied in the spec:** R-EP-012, R-EP-013; [formats/alpine.md](formats/alpine.md)
R-APK-025; [formats/clamav.md](formats/clamav.md) R-CLAMAV-008.

### Q-EP-118 · A path that names nothing the repository holds is decided on the repository

Status: **Decided by the development agent** on 2026-12-18 (package EP-FIX) — selected from the options below; it stands until the
owner objects. Built: `ExposureDimensions.RepositoryPaths` of [exposure.go](../../internal/formats/exposure.go), carried into
`catalog.Exposure`; `itemOf` of [exposure.go](../../internal/authz/exposure.go); Go's `ofRepository` of
[relay.go](../../internal/formats/go/relay.go)
([ADR-726](../decisions.md#adr-726--the-format-contract-gains-the-paths-an-endpoint-decides-on-the-repository)). Tests:
`TestR_EP_013_APathTheFormatAnswersForTheRepositoryIsDecidedOnTheRepository`,
`TestR_EP_013_ARepositorysExposureDecidesAsTheDecisionPoint` (unit, `internal/authz`, microseconds),
`TestR_GO_014_OnAnEndpointWithRulesTheRelayAnswersAsOnAnyEndpoint` (unit, `internal/formats/go`, milliseconds, two lookup lines and two
tiles of the test database).

Context: Go's relay of the checksum database ([formats/go.md](formats/go.md) R-GO-014) answers `supported`, `latest` and the tiles, which
name no module. The ceiling hid every path without a package of a format that cuts no document (Q-EP-115), so they answered `404` on every
endpoint with rules, and the go command reads `404` to `supported` as leave to ask `sum.golang.org` itself, past Quader, against the
owner's rule of 2026-12-15 ([formats/go.md](formats/go.md) Q-GO-44).

| Option | For | Against |
|---|---|---|
| (a) A predicate of the exposure adapter, `ExposureDimensions.RepositoryPaths`, carried into `catalog.Exposure`: the ceiling decides a path without a package it names as the repository's (chosen) | Decided by the coordinate's path, so the decision, its explanation, check-exposure and the kit agree; the grants can read the same declaration ([authorization.md](authorization.md) Q-AUTHZ-460); the format names its paths, `authz` no format | A contract field that one format uses |
| (b) Go declares `Documents` | No contract change | `Documents` says the format cuts every document without a package; a later Go path without a module that lists modules would be exposed unseen |
| (c) The relay authorizes the three as a coordinate of the repository | No contract change; a grant limited to packages reads them too | check-exposure of the path says hidden while the request is served |

**Choice:** (a). **Rationale:** the answers are the public database's, the same whatever the repository holds, so an endpoint that serves
the repository serves them, and the relay keeps the go command from the database there as on the default endpoint. An endpoint without an
enabled rule of the repository hides it whole, the relay's paths with it, as a missing repository.

**What an exposed answer reveals:** nothing of what the repository holds or hides. `supported` tells whether the remote relays the database
to the caller, `latest` is the public log's signed tree head, and a tile holds hashes, a data tile the records, of every module version the
public log records, not of the repository's. A lookup names its module and stays decided on it: a hidden module answers `404` without a
query, and a private path never reaches the database (R-GO-014). The grants decide the three on the repository too, so a caller who may
read any module of it reads them ([authorization.md](authorization.md) Q-AUTHZ-460). **Applied in the spec:** R-EP-012,
R-EP-013, R-EP-018; [formats/go.md](formats/go.md) R-GO-014.

### Q-EP-119 · A file stored under a digest is exposed as the format exposes the digest

Status: **Decided by the development agent** on 2026-12-23 (package SRF-FILES-1, SR-013) — selected from the options below; it stands until
the owner objects. Built: `keptFrom` of [kept.go](../../internal/files/kept.go), `ExposureOf` of
[edge/exposure.go](../../internal/api/edge/exposure.go), `Unexposed` of [oci/exposure.go](../../internal/formats/oci/exposure.go)
([Q-ARCH-1577](architecture.md#q-arch-1577--the-format-contract-gains-the-question-which-stored-paths-an-endpoint-does-not-expose)).

Context: the decision point decides a raw path by the package and the version it names. `app/_manifests/sha256:<hex>` and
`app/_blobs/sha256:<hex>` name an image and no version, so a rule that exposes `app:1.0` alone admitted the manifests and layers of every
other tag at `/files/`, in the items operations, in a listing and in a search, while `/v2/` answered them `404` (R-OCI-057).

| Option | For | Against |
|---|---|---|
| (a) The files layer asks the format, with the endpoint's view, which of the admitted paths it does not expose (chosen) | One rule for both roads: what `/v2/` serves is what `/files/` serves; a page is asked at once | A new question of the format contract |
| (b) No `_manifests/` and `_blobs/` on an endpoint with rules | No question | Hides the exposed images' files too, against R-EP-014 |
| (c) `ServeCheck` learns the endpoint | No new interface | It decides a download, not a listing, and runs after the item is found |

**Choice:** (a).

| Path of an image | On an endpoint with rules |
|---|---|
| a tag that is a version | the decision point, as before |
| a manifest or a layer by digest, an attachment tag | exposed when an exposed tag reaches it |
| the tags list a remote stored (`_taglist`) | not exposed: it names every tag of the upstream, and the registry cuts it before it answers |
| a folder of no package (`app/`, `app/_blobs/`) | not exposed ([Q-EP-59](#q-ep-59--raw-paths-of-a-format-with-package-names-on-an-endpoint-with-rules)) |

A document a remote stores and that names no version (npm's package document, a Cargo index file, Composer's `p2` document) is not exposed
as a file: it names every version of the upstream, and the protocol cuts it before it answers. This holds for every format whose rules cut
versions; a class exposed whole keeps its documents
([Q-EP-78360](#q-ep-78360--a-stored-file-whose-path-names-no-version-is-not-exposed)).

A virtual repository's rules decide what its members store, as in the protocol. A virtual repository of another format than the member's has
rules over paths, which decide every file; its members' formats are not asked. **Applied in the spec:** R-EP-014;
[formats/oci.md](formats/oci.md) R-OCI-057.

### Q-EP-3280 · The link builder reads the repository a registry's address names, on every endpoint

Status: **Decided by the development agent on 2026-12-25** (package GAP-23) — selected from the options below; it stands until the owner
objects.

Context: a client can name a repository by its URL inside a file it publishes, on another endpoint than the request's; Cargo does
([Q-CARGO-5751](formats/cargo.md#q-cargo-5751--this-registry-is-the-repository-on-every-endpoint-an-address-quader-does-not-know-is-taken-as-cargo-sends-it)).
A format sees only the base URL of its request.

| Option | For | Against |
|---|---|---|
| **(a) `LinkBuilder.RepositoryAt(registry)`: the repository of the request's format such a URL names, on any endpoint (chosen)** | The place that writes the URLs reads them; no format sees the list of endpoints | One method more in the format contract |
| (b) The list of base URLs given to the formats | No reading in the core | Every format builds and compares URLs by itself |

**Choice:** (a). It answers for `<base URL>/<the format's base path>`, with or without the last `/`, where the origin is the request's
own or one R-EP-003 lets an endpoint answer with (its base URL, an additional one, another of its hosts). Endpoints of another role or
pool count, as each process reads the whole configuration. It does not look whether the repository exists or who may read it; a
format compares the answer with the repository of its request and names no other to the caller.

Code: `RepositoryAt` of [links.go](../../internal/formathost/links.go), `AnswersAt` of [endpoint.go](../../internal/httpserver/endpoint.go),
`endpointOrigins` of [wire_endpoints.go](../../internal/app/wire_endpoints.go). Tested by `TestR_EP_003_TheRepositoryARegistrysAddressNames`,
`TestR_EP_003_TheOriginsAnEndpointAnswersAt` and `TestR_EP_003_TheOriginsOfEveryEndpoint`.

### Q-EP-6670 · A further endpoint's class has the request figures of Standard by default and follows the token service's caller

Status: **Decided by the development agent on 2026-12-26** (package GAP-50) — selected from the options below; it stands until the owner
objects.

Context: the class `external` had a proposed default of 50 requests a second and a burst of 200 for one token, set without a measurement.
The request figures of the profiles were set from one, so that normal use never reaches them
([Q-LIM-59](usage-and-limits.md#q-lim-59--the-built-in-profiles-request-figures-are-set-from-a-measurement-of-real-clients)). An `npm ci`
of 475 packages and the pull of a model with a layer per tensor (two requests a layer) are more than 200 requests at once. And the class
counted a token request at the address, since the token service authenticates its caller after the class.

**1. The default class**

| Option | For | Against |
|---|---|---|
| **(a) The request figures of Standard: 200 a second, a burst of 4,000 (chosen)** | A rule and numbers that exist; a token on a further endpoint has what a person has on the default one. Holds 1,998 layers at any speed and 100 a second after | One token may send 4,000 requests at once where it sent 200 |
| (b) A blob request that a manifest admitted costs a fraction | Counts a pull as one model | Needs a set of digests per caller in Valkey, written at every manifest and read at every blob; does nothing for a push, whose manifest comes last |
| (c) 50 a second, a burst of 5,000 | The sustained rate stays | A window of 100 s: the next model waits; installs in a row are refused |
| (d) A burst for the largest model a format accepts (20,003) | Every model at any speed | The same burst for every token of every format |
| (e) No class by default | Nothing to tune | In `audit` a further endpoint has no other request limit |

**2. Whose bucket a token request is in**

| Option | For | Against |
|---|---|---|
| **(a) The caller's once it is authenticated; the address's gets its unit back, also when the caller's is full (chosen)** | A token request counts where the caller's other requests count; what one caller sends too much leaves its neighbours' bucket alone, as a refused request counts nowhere (Q-LIM-110) | A refusal costs one credential check, which every other path pays before its class as well |
| (b) The address's | No code | Clients behind one address share a bucket for their tokens, whatever the class's key says |

**Choice:** (a) in both. The administrator's own class is untouched; the old numbers are
`external: {requests_per_second: 50, burst: 200, key: principal}`. The development agent would revisit the default when Standard's figures
change (a test holds the two equal).

Measured once on 2026-12-26 on the integration stack through a further endpoint with the default class: the pull of 1,531 tiny layers (3,064
requests, 14 s) and their push (3,063 requests) finish; with the old default a pull of 300 layers got a `429` after 182 requests.

**Applied in the spec:** R-EP-001, R-EP-015; [usage-and-limits.md](usage-and-limits.md) R-LIM-003;
[formats/ollama.md](formats/ollama.md) H-4393. Code: `endpointTake` of
[endpoint_ratelimit.go](../../internal/api/v1/endpoint_ratelimit.go), `EndpointClass` of
[httplimit.go](../../internal/limits/httplimit/httplimit.go), `Token.charge` of [token.go](../../internal/api/registry/token.go), the
default in [server.go](../../internal/config/server.go).

### Q-EP-11780 · A grant carries two MACs, one checked without a lookup, one over the token's stored hash

Status: **Decided by the development agent on 2026-12-26** (package GAP-10) — selected from the options below; it stands until the owner
objects.

Context: a grant named its token by the ID alone, which is no secret, so a copied key file of the ring sufficed to mint a grant for any
live token. A registry token is bound to its token's stored hash
([H-579](formats/oci.md#h-579--a-holder-of-the-stored-secret-key-ring-can-mint-registry-tokens)). The hash is known only after a read, and until then a forged grant cost no read
([Q-EP-106](#q-ep-106--the-token-of-a-grant-is-read-by-its-id-and-checked-by-its-secrets-hash)).

| Option | For | Against |
|---|---|---|
| **(a) Two MACs of 128 bits in the place of one of 256: the first as before, the second over the same and the hash (chosen)** | A forged grant still costs no read; the form and its length stay, so a Bastion reads it as before | Two HMACs per grant |
| (b) One MAC over the hash too | One HMAC | Every forged grant costs a read before it is refused, and its expiry is not yet verified when the answer depends on it (R-HF-034) |
| (c) The hash in the URL, as a registry token carries it | No read by the ID | The hash stands in every URL, and with it in proxies' logs |

**Choice:** (a). 128 bits are far beyond guessing at a server that counts each failure against the address.

**Consequence:** the authentication stage hands the hash to the format host with the request's credential, in a type that renders nothing
(`caller.TokenHash`).

**Applied in the spec:** R-EP-021. Code: [downloadgrant](../../internal/auth/downloadgrant/grant.go), `CheckID` of
[validate.go](../../internal/auth/token/validate.go), [formathost/grants.go](../../internal/formathost/grants.go).

### Q-EP-18010 · SCIM is a route family of its own

Status: **Decided by the development agent on 2026-12-27** (package GAP-33) — selected from the options below; it stands until the owner
objects.

Context: an identity provider in the cloud calls SCIM from its own network. The SCIM routes belonged to the family `api`, so the endpoint
it reached served the whole management API to that network.

| Option | For | Against |
|---|---|---|
| **(a) A family `scim` beside `ci_exchange` (chosen)** | An endpoint serves the user sync alone; the default endpoint can leave it out; the rule is the surface's, one place for the router, the stages, the chart and the edge | One more name in the list; `api` no longer brings SCIM |
| (b) A rule at the edge that lets only `/api/v1/scim` through | No change in Quader | Every operator writes it for their controller, and a mistake opens the management API |
| (c) A listener of its own, switched by `auth.scim` | No endpoint to configure | A second mechanism beside endpoints for hosts, certificates, network policies and rate limits |

**Choice:** (a) A family `scim` beside `ci_exchange`. A further endpoint that lists `scim` has to accept what the connector sends: a `sat` bound to no endpoint. The defaults of a
further endpoint do not, so its configuration is refused with the key to change, where the identity provider would otherwise read `401`
alone. The connector's token is not bound to the endpoint instead: it is issued before anybody says which endpoint serves SCIM.

**Consequence:** `surface: [api]` answers `404` on SCIM. The locations of SCIM's answers follow the endpoint of the request, and the settings
page shows the address of the first further endpoint that serves `scim`, else of the request's own.

**Applied in the spec:** R-EP-005, [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-039. Code: `familyOfPath` of
[surface.go](../../internal/httpserver/surface.go), `validateSCIMSurface` of [endpoints.go](../../internal/config/endpoints.go), `scimOrigin`
of [scim_api.go](../../internal/api/v1/scim_api.go).

### Q-EP-25990 · An upload is offered only on a host that takes it, and the page names the host that does

Status: **Decided by the development agent** on 2026-12-28 (GAP-71b); it stands until the owner objects. **Built:** `screenUpload` of
[screen_upload.go](../../internal/api/v1/screen_upload.go), `uploadElsewhere` of
[upload-elsewhere.ts](../../web/src/app/features/repositories/content/upload-elsewhere.ts). Tests:
`TestR_EP_005_TheFormatListSaysWhereAScreenUploadIsServed` (unit), cases of `repository-content.spec.ts` and `namespace-page.spec.ts`; the
renders `repository-rubygems-upload-elsewhere` and `namespace-ansible-upload-elsewhere`. The addresses of a client setup, a guide and Cargo's
publish line follow the same surfaces ([Q-EP-64020](#q-ep-64020--where-the-pages-host-serves-no-packages-the-client-setup-names-the-first-endpoint-that-does)).

Context: the screen publishes with a short-lived token to the client's own route on the origin of the page (Q-ANS-140). An installation may
serve its pages on a host with `surface: [ui, api]` and its clients on another one. The upload button stood there all the same, and the
upload ended in a `404` of the page's host.

| Option | For | Against |
|---|---|---|
| (a) `GET /api/v1/formats` says per format whether this endpoint takes its publish and which hosts do; the page shows the button or one sentence (chosen) | One rule for every format's upload; the page already reads the list; no request more | The list's answer depends on the endpoint and on whether the caller is signed in |
| (b) The upload goes to the other host from the page | The upload works | A cross-origin request with a credential: every installation would have to configure CORS and one more host in the page's policy |
| (c) Refuse the upload token with a reason | One place on the server | The person has chosen the file by then |
| (d) Always serve `packages` on the endpoint with `ui` | Nothing to say | It takes away what a separate host for administration is for |

**Choice:** (a). The answer is made from the endpoint's configured surface, not from what the role of the process leaves of it: the pods of
role `api` answer the list, and pods of role `packages` take the publish. A host is named only to a signed-in caller, since an endpoint does
not reveal to a stranger what another one serves; a visitor is offered no upload in any case. An endpoint with `exposure: rules` is named
nowhere, since it refuses every write. Where no host takes the publish, the sentence sends the reader to an administrator. Until the
page has read the list it shows neither. The publish
command beside the upload (RubyGems, VS Code extensions, Dart and Flutter, Hex) goes with it, since it names this host. A generic
repository's **Upload files** goes through the management API and is not affected.

**Applied in the spec:** R-EP-005, [formats/ansible.md](formats/ansible.md) R-ANS-061.

### Q-EP-34700 · A validator follows what the caller is shown, or the state of its source, by where the document is made

Status: **Decided by the development agent on 2026-12-30** (package SRF-VALIDATORRULE-1) — selected from the options below; it stands
until the owner objects. **Built:** `openIndex` of [index.go](../../internal/formats/conda/index.go), `callerFilter` of
[filter.go](../../internal/formats/conda/filter.go), `shardIndex` and `serveMerged` of
[handlers_virtual.go](../../internal/formats/conda/handlers_virtual.go), `undated` of [kept.go](../../internal/formats/conda/kept.go);
`list.serve` of [index.go](../../internal/formats/cran/index.go) and `handleVirtualList` of
[virtual_serve.go](../../internal/formats/cran/virtual_serve.go); the other formats were so. Tests:
`TestR_CONDA_010_AnIndexIsNamedAndDatedByWhatItShows`, `TestR_CONDA_017_AnIndexMadeForOneRequestStatesNoTime`,
`TestR_CONDA_015_AFilteredIndexWithoutAReadSetStatesNoTime`, `TestR_CRAN_008_AFilteredListIsKeptPerReadSet`,
`TestR_CRAN_020_AFilteredMergeIsKeptPerReadsOfTheMembers` (unit).

Context: a list filtered for its caller needs a validator and may state a time. Each format had chosen for itself whether they follow the
list or its source.

| Option | For | Against |
|---|---|---|
| **(a) From the key where that saves making the document, or where it is sent while it is written; else from the bytes, dated by the entries shown or not at all (chosen)** | A `304` of a large list costs no rendering; a list made in any case says nothing beyond what it lists | Two forms, which a new format has to choose between |
| (b) Always from the bytes | One form | Every revalidation makes the document; one past the bound of what a request holds has no validator |
| (c) Always from the key | One form | A document made in any case is downloaded again after a change it does not show |

**Choice:** (a). A validator moves at least with everything the caller is shown. It may also move with a hidden change where it is made from
the key, so that a `304` is answered before the document is made, or where the document is streamed. Where the document is made before the
answer in any case, the validator is of the shown bytes. The shown bytes state no time the caller's view does not have; where no time of the
shown lists is at hand, the document states none and no `Last-Modified` is sent. A removal can take a list's date back; only
`If-None-Match` decides its `304`.

**Applied in the spec:** R-EP-018, H-60; [formats/conda.md](formats/conda.md) R-CONDA-006, R-CONDA-010, R-CONDA-015, R-CONDA-017,
Q-CONDA-37, Q-CONDA-47, Q-CONDA-60750; [formats/cran.md](formats/cran.md) R-CRAN-005, R-CRAN-008, Q-CRAN-21610.

### Q-EP-44200 · The management API names the addressed repository by the subject, and one test holds every operation to it

Status: **Decided by the development agent on 2026-12-30** (package SRF-MEMBERNAMESAPI-1) — selected from the options below; it stands
until the owner objects. **Built:** `Subject.ExposureRules` and `Subject.Shown` of [authz.go](../../internal/authz/authz.go), filled by
`edge.SubjectFrom` ([subject.go](../../internal/api/edge/subject.go)); `endpointFacts` of
[endpoints_api.go](../../internal/api/v1/endpoints_api.go); the answers of the items, the search, the signatures, the attestation, npm's lookup and the
resolution. Tests: `TestR_EP_018_NoReadOfTheAPINamesAVirtualRepositorysMember` (integration, area `endpoints`),
`TestR_EP_018_AnAnswerOnAFileNamesTheAddressedRepository`, `TestR_EP_018_AVersionsSignaturesNameNoMember`,
`TestR_EP_018_AFileSearchShowsTheAddressedRepository`, `TestR_EP_018_TheExplanationNamesNoMemberOnAnEndpointWithRules` (unit).

Context: `formats.ServeRoute` words the errors of a format's route in one place. The management API has no such place for the body of an
answer: a member's name stands there as a value among values, in an address or in a signed statement. After a read through a virtual
repository an operation also needs the member's true name, to read more of the item and to decide on it.

| Option | For | Against |
|---|---|---|
| (a) A mark at every operation of the API document that says whether it names a member | Read beside the operation | A line at every operation; it states what its author believes, not what the operation answers |
| (b) A type for the member's name that no answer can write out | Holds at build time | The operations that read and decide by the member need the name, so it stays in reach |
| (c) One place that replaces or refuses a member's name in the finished answer | Holds for every operation | A name is a string: a repository's key may be any other word of the answer; a signed statement cannot be changed |
| (d) The endpoints with rules serve no management API | Nothing to hold | The web interface and the build tools' lookups end there |
| **(e) The subject of a request carries the endpoint's mode and says which name an answer uses; one test asks every read operation of the document that takes a repository (chosen)** | No entry point can leave the mode out, because none sets it; the test finds the operations by their answers, a new one too | A state the test does not build is not asked ([H-5269](../security/endpoints-and-exposure.md#h-5269--an-operation-that-names-a-member-in-a-state-no-test-builds-is-not-found)) |

**Choice:** (e).

| What | On an endpoint with exposure rules |
|---|---|
| An operation on content | names the addressed repository to every caller, administrators included: nothing can be done to the member there |
| An operation on the configuration | shows the members to who may read it (R-REPO-010) |
| The upstream's address of a file | is told to nobody, by the reason of Q-EP-60: it would tell that the repository proxies an upstream |
| A search | shows, links and filters a hit as the addressed repository's; two members' files at one path stay two hits |
| The resolution | counts every member in `unreadableMembers` and names no claimant, except to who may read the configuration |
| Quader's attestation of a member's file | is served through the virtual repository only where a rule of the endpoint is on the member, by the API and among an image's referrers alike: its signed statement names the member ([Q-EP-53990](#q-ep-53990--quaders-receipt-of-a-members-file-is-served-through-a-virtual-repository-where-a-rule-is-on-the-member)) |
| A repository no enabled rule is on | is read by no listing, so no count or coverage of an answer holds it |

An endpoint in mode `all` answers as before.

**Applied in the spec:** R-EP-018; [storage.md](storage.md) R-STOR-016, R-STOR-020; [api-and-ui.md](api-and-ui.md) R-API-028;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-019; [signatures.md](signatures.md) R-SIG-034, R-SIG-054, R-SIG-055;
[formats/npm.md](formats/npm.md) R-NPM-039.

### Q-EP-44290 · An answer names a member of a virtual repository by a tag of its row ID

Status: **Decided by the development agent** on 2026-12-30 (package SRF-RPMMEMBERPATH-1) — selected from the options below; it stands until
the owner objects. Built: `formats.MemberTag` and `formats.MemberByTag` of [member_tag.go](../../internal/formats/member_tag.go), the hash in
[membertag](../../internal/formats/membertag/membertag.go), which the index jobs import too. Tests:
`TestR_EP_018_AMembersTagIsSixteenHexDigitsOfItsRowID`, `TestR_EP_018_AMemberIsFoundByItsTagWhileItIsActive`; kit check 41 holds
every format to it (`TestR_EP_018_KitCheck41`).

Context: some answers of a virtual repository must tell its members apart, because two members can hold different bytes under one name: a
client that read one member's entry has to get that member's file. R-EP-018 lets no answer of an endpoint with rules name another
repository than the addressed one, and R-BAS-114 none that goes through a Bastion, which hands signed metadata on unchanged.

| Option | For | Against |
|---|---|---|
| **(a) A tag of the member's row ID, on every endpoint, from one function (chosen)** | One stored merge, one signature and one path in every cache; the same through a Bastion; a member's rename moves no path | A person no longer reads the member in a path; the row ID can be found by trying numbers |
| (b) A tag only on an endpoint with rules, the key elsewhere | The readable path stays on the other endpoints | A Bastion reads on an endpoint without rules and cannot rewrite a signed file; two spellings of one file |
| (c) No member in the path, the order of the members decides | Nothing to hide | Two members hold one file name with different bytes, and the client refuses the checksum |
| (d) A keyed hash, or a random tag stored with the member | The row ID stays unknown | A change of the key moves every path; a stored tag is a column and a field of the member list, to hide a number |

**Choice:** (a), `formats.MemberTag(repoID)`: the first 16 hex digits of the SHA-256 of `quader-member:<row ID>`.

**Rationale:** the member is found by comparing tags, so two members of one repository must not share one: with 16 digits that needs no rule,
with 8 it would happen in some installation and serve the wrong member's file. An answer names the member in `Quader-Resolved-From` where
that header is sent. What the tag gives away is
[H-5270](../security/endpoints-and-exposure.md#h-5270--a-members-tag-gives-its-row-id-to-who-tries-the-numbers).

**Applied in the spec:** R-EP-018, [formats/rpm.md](formats/rpm.md) R-RPM-019, [formats/debian.md](formats/debian.md) R-DEB-025 and R-DEB-027,
[formats/ansible.md](formats/ansible.md) R-ANS-022, [formats/terraform.md](formats/terraform.md) R-TF-020, [formats/nuget.md](formats/nuget.md) R-NUGET-023,
[bastion.md](bastion.md) R-BAS-114.

### Q-EP-53990 · Quader's receipt of a member's file is served through a virtual repository where a rule is on the member

Status: **Decided by the development agent** on 2026-12-31 (package SRF-OCIREFMEMBER-1) — selected from the options below; it stands until
the owner objects. Built: the predicate `ExposureView.TellsHolder` and `Engine.TellsHolder` of `internal/authz`, the mark
`oci_manifests.receipt`, `tellsHolder` and `reachOf` of [exposure.go](../../internal/formats/oci/exposure.go), `getAttestation` and the two signature reports
of the API. Tests: `TestR_EP_018_AVirtualRepositoryServesNoReceiptOfAMemberWithoutARule`,
`TestR_EP_018_AMembersReceiptIsServedWhereARuleIsOnTheMember`, `TestR_EP_018_AHolderIsToldOnlyWhereARuleIsOnIt`,
`TestR_OCI_057_TheReachLeavesAReceiptOut`.

Context: Quader's attestation of a file is a signed statement that names the repository holding the file (R-SIG-051). R-EP-018 lets no answer
of an endpoint with exposure rules name a member of a virtual repository, and a signed statement cannot be worded as the addressed
repository's without making another one. An admission controller or cosign reads the attestation of an image among its referrers at the
address the image is pulled from, so a policy can demand it there.

| Option | What a reader learns | A verifier at the virtual address | Cost |
|---|---|---|---|
| (a) Never through a virtual repository | nothing | Refused for every image; the client has to pull at the member's address | Small |
| **(b) Only where a rule of the endpoint is on the member (chosen)** | Of a member with a rule, which the endpoint names anyway, that it holds the file; of another nothing | Works once the operator adds one rule for the local repository; nothing changes at the client | A mark on the manifest's row |
| (c) Always, as a stated gap | Project, key, format and class of the member | Works | None, and R-EP-018 has an exception |
| (d) A second receipt that names the addressed repository | nothing | Works; a policy can pin the virtual repository | One document per file and virtual repository, issued again with every membership, rename and rule; "the virtual repository received it" is no fact |
| (e) A second receipt that names no repository | nothing | Works; no policy can pin a repository | Two signatures, two stored bundles and two referrers per file |
| (f) The one receipt names no repository | nothing | Works | The policy "received in the release repository" ends on every endpoint |

**Choice:** (b).

**Rationale:** an endpoint with rules serves nothing until a rule names it, and the receipt follows the same rule: an operator who wants it
verified through the virtual repository names the local repository by the product's own mechanism. (a) takes the receipt from the one client
its referrer exists for. (e) needs no rule and stays possible later; nothing of (b) stands in its way.

One rule holds for the API, the referrers list, a manifest or blob asked by digest and `/files/`, because the last three ask one reach
(R-OCI-057). The mark stands on the manifest's row and is written in its transaction, so no reach is kept that holds the receipt unmarked. A
referrer or an attestation of a publisher is never held back by it. What the choice leaves is
[H-5273](../security/endpoints-and-exposure.md#h-5273--a-receipt-read-through-a-virtual-repository-tells-which-shown-member-holds-the-file).

**Applied in the spec:** R-EP-018, Q-EP-44200; [signatures.md](signatures.md) R-SIG-034, R-SIG-054; [formats/oci.md](formats/oci.md) R-OCI-057.

### Q-EP-64020 · Where the page's host serves no packages, the client setup names the first endpoint that does

Status: **Decided by the development agent** on 2026-12-31 (SRF-SETUPHOST-1); it stands until the owner objects. **Built:** `clientsHost` of
[clients_host.go](../../internal/api/v1/clients_host.go), the member `host` of the client setup and the guide, the sentences of
[clients-elsewhere.ts](../../web/src/app/views/setup/clients-elsewhere.ts). Tests: `TestR_EP_005_TheClientSetupNamesAHostThatServesPackages`
(unit), the endpoint `pages` of `TestR_TF_013_TheReadOfARepositoryNamesTheHostItsEndpointBinds` (integration), cases of `client-setup.spec.ts` and
`repository-content.spec.ts`; the renders `client-setup-elsewhere`, `guide-elsewhere`, `guide-elsewhere-visitor` and `repository-cargo-elsewhere`.

Context: an installation may give its web interface a host of its own (`surface: [ui, api]`) and its clients one or several others. The setup
has one address per snippet, so with several endpoints one of them is named.

| Option | For | Against |
|---|---|---|
| (a) The first endpoint in the configuration that serves packages, one that shows every repository before one with rules (chosen) | No setting; every snippet can be pasted; the endpoint for the company's own clients comes before one for outsiders | With several alike, the operator's order of names decides |
| (b) A setting that names the clients' endpoint | Explicit | One more setting for what the endpoints say already |
| (c) Every host, as a choice on the page | Complete | A question a plain reader cannot answer, and it shows hosts for other audiences |
| (d) Always the page's host | Nothing to build | Its addresses answer `404` |

**Choice:** (a).

| Case | The setup names |
|---|---|
| The page's endpoint serves the format's family (`packages`; `files` for a format whose address is `/files/…`) | its own host, and `host` is `null` |
| Another endpoint with `exposure: all` serves it | that one: the default endpoint first, then by name |
| Only endpoints with rules serve it | the first whose rules show the caller this repository; no publish snippet, and the step **Publish** says that no host takes one |
| None serves it, the caller is not signed in, or the endpoint asked has exposure rules | none: no snippet, and the page sends the reader to an administrator, a visitor to the sign-in first |

The guide of a class names no repository, so it names no endpoint with rules. A certificate subject and a caller through a Bastion are
told of no other endpoint either.

**Rationale:** the rule of Q-EP-25990 holds here too: an endpoint does not reveal to a stranger what another one serves, and one with
rules serves an audience of its own, which it does not send to another door. A token bound to
endpoints opens no other one (R-EP-011), so its holder is told of those alone; the hosts of the upload follow the same rule. Whether a
repository can be read without a credential, and the host a repository is bound to (R-EP-006), are those of the endpoint named, so the
snippets are the ones that work there. A token the page creates is bound to no endpoint, so the page offers one only where the host
named takes it (`host.personalTokens`); a token for another host is an administrator's to issue. The setup for a Bastion's address does
not change.

**Applied in the spec:** R-EP-005; [api-and-ui.md](api-and-ui.md) R-API-030, R-UI-121;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-010, Q-REPO-533.

### Q-EP-65420 · Every address an answer gives a client names a host that serves it, by the rule of the client setup

Status: **Decided by the development agent** on 2026-12-31 (SRF-CLIENTADDRESSHOST-1, SRF-LINKHOST-1); it stands until the owner objects. **Built:** `hostOf` and
`addressBases` of [clients_host.go](../../internal/api/v1/clients_host.go), `snippetHosts` of
[ci_snippets_api.go](../../internal/api/v1/ci_snippets_api.go), `SnippetHosts` of [services.go](../../internal/ci/services.go), `Links` of
[links.go](../../internal/api/edge/links.go). Tests: `TestR_EP_005_EveryAddressForAClientNamesAHostThatServesIt` (unit, and integration area
`ci`), `TestR_CI_027_TheSnippetNamesAHostForEachThingTheJobAsks` (unit), cases of `repository-content.spec.ts`,
`repository-signing-keys.spec.ts`, `server-address.spec.ts`, `vulnerability-pages.spec.ts`, `file-link-dialog.spec.ts`,
`file-link-model.spec.ts` and `upstream-registry.spec.ts`.

Context: a page and an API answer give a client more than the setup's snippets: a repository's addresses, a file's download address, the address of a key
file, the hosts of a CI job. With `surface: [ui, api]` on the page's host, each of them stands on another endpoint, and not all on one.

| Option | For | Against |
|---|---|---|
| (a) The server names each address whole, on the host of its family, by the choice of Q-EP-64020 (chosen) | One rule for the choice and for who is told; the web interface and an API client read the same address | A repository's answer depends on the endpoint asked, so its tag does too |
| (b) The answers carry the endpoints, and each reader chooses | No choice in the server | Every reader repeats the rule; the hosts of other audiences are told |
| (c) A setting that names the clients' base URL | One value | One host cannot stand for four families, and it says what the endpoints say already |

**Choice:** (a).

| Address | Family | Where no host can be named |
|---|---|---|
| `addresses` of a repository, in both views | `packages`; `files` for `/files/…` | the address is left out |
| `downloadUrl` of an item, a file hit and a version's file | the same, by its path | `null` |
| `url` of a file's link, at its creation and shown again | `files`, on an endpoint that takes the token type `lnk` | `null`; `address`, the path, stays |
| `clients.address` of the upstream registry `clamav` | `packages` | `null` |
| `clientsBaseUrl` of a format in `GET /api/v1/formats`, beside `baseUrl`, the page's own host | the family of the format's address | `null` |
| The exchange of a CI snippet | `ci_exchange` | `409 ci_host_unknown` |
| The registry of a CI snippet, for each repository it names | `packages` | `409 ci_host_unknown` |
| The revocation in a CI snippet, and the endpoint of its Terraform provider | `api`, on the exchange's host where that one serves it | the snippet says that the token ends with its lifetime; a provisioning job answers `409 ci_host_unknown` |

An endpoint counts for a CI snippet only where it takes a token of the type `cit` that is bound to no endpoint. Where the registry's host has exposure
rules, a sentence stands in place of the publish command. A link is bound to no endpoint and opens on one with `bound_tokens_only` too, so
that key passes no endpoint over for it. The page that shows a link or the line for `freshclam` says in one sentence that its host
serves none where the address is `null`; a Bastion's address of the link stands beside it.

**Rationale:** who is told of another endpoint is decided in one place (`toldEndpoints`), so no answer tells more than the setup does. A
missing address is better than one that answers `404`, and a snippet is one text that works or not: one sentence stands in its place. The
answer of a write names no endpoint with rules, because the rules are asked of the stored repository; the next read does. The tag of a repository's
read, and of the read of `clamav`, holds the addresses where they are not the default endpoint's, so a reader revalidates to what its host is
told. A page of a Bastion keeps the Bastion's own address, which serves what it shows.

**Applied in the spec:** R-EP-005; [api-and-ui.md](api-and-ui.md) R-API-022, R-API-088, R-UI-035, R-UI-052, R-UI-188, R-UI-278; [ci-federation.md](ci-federation.md)
R-CI-027; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-010, R-REPO-073; [storage.md](storage.md) R-STOR-112.

### Q-EP-78360 · A stored file whose path names no version is not exposed

Status: **Decided by the development agent on 2027-01-01** (package SRF-FILESDOCS-1) — selected from the options below; it stands until
the owner objects. **Built:** `FilesSeam.Unexposed` and `hiddenPaths` of [hooks.go](../../internal/formathost/hooks.go), `Classify` of
[composer/routes.go](../../internal/formats/composer/routes.go), `readRows` of [kept.go](../../internal/files/kept.go). Tests:
`TestR_EP_014_AStoredDocumentWithoutAVersionIsNotExposed` (unit, over the registered formats),
`TestR_COMPOSER_027_AnArchiveUnderAHashIsDecidedByTheVersionOfItsRow` (unit), a case of `TestR_COMPOSER_014_To_R_COMPOSER_017_ARemoteReadsAComposerRepository` (integration area `composerremote`).

Context: the decision point decides a raw path by the package and the version it names, and has no version to decide where the path names a
package alone. A file of one version can have such a path (a Composer archive whose address holds a hash in the version's place, whose
stored row names the version), and a document of a package names many versions, which the protocol cuts before it answers, while the raw view
serves stored bytes and cuts nothing. A remote keeps its upstream's documents beside its files (`remote_cache_entries`), where `/files/` does
not look, so the rule is the guard of a format or a hook that stores one as a file.

| Option | For | Against |
|---|---|---|
| (a) The core hides a stored file whose path names no version, for every format whose rules cut versions (chosen) | One rule for every format, a new one included; no read and no query | A file without a version that lists none (a signing key) is hidden too; the protocol serves it |
| (b) Each format answers by its own `PathExposer` | A format can keep a harmless file | The same answer written once per format, and a format that forgets it shows the file |
| (c) The raw view serves the document cut | The path answers | The raw view would be a second protocol: a file's bytes, size and checksums would follow the endpoint |

**Choice:** (a).

| Stored path, on an endpoint with rules | Exposed |
|---|---|
| names a version | by the decision point, and by the version in the form the rules name it (Composer's `v2.1.0` is asked as `2.1.0`) |
| names no version | no |
| is of one version and does not say which (`PathInfo.VersionInRow`: a Composer archive under a hash) | by the version its stored row names; no where the row names none |
| names no version, and the endpoint exposes the addressed repository's class whole ([Q-EP-115](#q-ep-115--a-format-declares-the-classes-an-endpoint-exposes-whole-and-the-documents-it-cuts)) | yes |
| names nothing the repository holds (Go's checksum database, [Q-EP-118](#q-ep-118--a-path-that-names-nothing-the-repository-holds-is-decided-on-the-repository)) | yes |
| of a format that decides its stored paths itself (OCI, Q-EP-119; RPM, whose file names carry no epoch, [formats/rpm.md](formats/rpm.md) R-RPM-029) | as the format answers |
| of a format whose rules cut no versions | by the decision point |

The addressed repository's class decides: a virtual repository cuts its documents, so its member's are not exposed through it, a member of a
class that is exposed whole on its own included. A format's `Classify` therefore names the version of every file that is of one, whole and
as its path writes it; a format whose file names leave a part of the version out answers for its stored paths itself (`PathExposer`).
Composer's `Classify` names the version of a remote's archive; where the address holds a hash in the version's place it says so
(`VersionInRow`), and the version of the stored row decides the raw file as it decides the package route
([formats/composer.md](formats/composer.md) R-COMPOSER-027).

**Applied in the spec:** R-EP-014, Q-EP-119, R-COMPOSER-027.

### Q-EP-79180 · An endpoint's details name the client certificates it admits to an administrator

Status: **Decided by the development agent** on 2026-12-29 (SRF-ENDPOINTNAMES-1) — selected from the options below; it stands until the
owner objects. Built: `clientCertificates` of `EndpointConfiguration` in [openapi.yaml](../../api/openapi.yaml), `configurationOf` of
[endpoints_api.go](../../internal/api/v1/endpoints_api.go), three read-only fields of the endpoint's page. Tests:
`TestR_EP_016_TheClientCertificatesAnEndpointAdmitsAreTheAdministratorsToRead` (unit, under a millisecond) and the screen's spec
`the configuration names the client certificates …`.

| Option | For | Against |
|---|---|---|
| (a) Read-only in the endpoint's details, for an instance administrator (chosen) | "Who gets in here?" is answered without the server's configuration; a detail, not a form | A member of the answer that depends on the caller |
| (b) For everyone who reads endpoints | One answer for all | Names of an operator's own machines reach callers who administer no endpoint |
| (c) In the server's configuration only | No work | The page does not answer the question |

**Choice:** (a). `clientCertificates` holds whether a certificate is required, the DNS name patterns (R-EP-004) and whether a revocation list
is read; it is `null` where the endpoint asks for none and absent for any other caller. No file path and no authority is named. The
page shows it under **Helm configuration**. **Applied in the spec:** R-EP-016, R-EP-017.

## What this does not cover

### H-57 · A further endpoint runs with every credential of a `web` replica

Stage: every request on a further endpoint (R-EP-002), served by the main `web` pods or by the
endpoint's pool (R-EP-008).

Live for every installation that configures a further endpoint, most of all one reachable from the
internet. Subject: the database, object-store and Valkey credentials, the stored-secret key ring
and the private key of the listener pairs the pod loads (its own endpoint pair, and the pair of its
kind, which every pod holds, [ha-and-helm.md](ha-and-helm.md) R-HA-063) of the process that serves it. A pool keeps external load off internal pods and keeps the internal
listener closed on its pods, but its process holds the same credentials as every `web` replica, so
a flaw reachable through the external endpoint (request parsing, format code, H-1) reaches internal
data as from any other request. No reduced-privilege role exists for endpoint pools. The pair of an
endpoint pool is its kind's (`api` or `packages`), shared with that kind's main Deployment, and no pod
holds the pair of another kind (Q-HA-345). The cut into roles (phase 6a, built;
Q-EP-70, [ha-and-helm.md](ha-and-helm.md) Q-HA-79) narrows the subject for package endpoints: their pods are of role
`packages`, which mounts no OIDC client secret and no local administrator password and evaluates no session; the credentials listed
above stay ([architecture.md](architecture.md) H-517). What makes it real: an exploitable flaw in a code path that the
endpoint's surface exposes.

### H-58 · Exposure rules are bound to an endpoint name

Stage: `endpoint_exposure_rule.endpoint` (R-EP-012).

Live when an operator removes an endpoint from the configuration while its rules remain, and later
configures an endpoint under the same name for another audience: the old rules apply to the new
endpoint at once. Subject: the content those rules expose. Mitigation: inert rules are flagged by the
API, the screen and a startup warning, and can be deleted. What makes it real: reusing an endpoint
name without reviewing its rules.

### H-59 · Traffic routed to the default endpoint's port bypasses exposure

Stage: the default endpoint, port 8080, with `exposure: all` (R-EP-002, R-EP-003).

Live where the default endpoint checks no hosts (a binary run outside the chart, or chart values
that clear `endpoints.default.hosts`) and an edge route, a LoadBalancer Service or a hand-written
Ingress sends an external host to port 8080. Identification by listener then gives those requests
the default endpoint's surface and no ceiling. Bound customer tokens are refused there (R-EP-010),
so the exposure is limited to what `public` levels and unbound credentials reach on the default
endpoint. The chart renders the default endpoint's hosts whenever further endpoints exist, which
turns such traffic into `421`, and the NetworkPolicy of port 8080 limits who reaches it. What makes it
real: an edge misconfiguration together with a `public` repository or an unbound token on the external
side.

### H-60 · Package-level metadata reveals activity of hidden versions

Component: the validators and dates made from a document's key (R-EP-018). Subject: npm's package documents, whose `time.modified` and
`Last-Modified` keep the source document's value because they must never move backwards for downstream proxies (R-NPM-012, R-NPM-048);
the lists of CRAN and RubyGems and the indexes of a remote and a virtual Conda repository, for a caller who reads some of the names. Of
a Conda repository, a virtual one's index is meant only where it is kept for a read set; made for one request it states no time and has
the `ETag` of its bytes. So does a CRAN list. A remote Conda repository's shard index made for one request keeps its upstream's
`created_at`, and its `Last-Modified` and validator move with the upstream's document. A remote Ansible repository's lists have a validator
made from the upstream's documents. A page of OCI's tags list has a `Link` without a tag behind it only where more than 10,000 tags the
caller may not read follow it, or where the pages one request may ask of an upstream hold none. The time such a page takes still
grows with the tags it reads past, within the same bounds. RPM's `repomd.xml` on an endpoint with rules is made from its bytes,
which state the published tree's revision, the one its signature is dated by (Q-RPM-93). Live for every such document. A consumer
can tell that something in the package or the repository changed, though not what, and downloads the list once more. The name of a
hidden package or version is in none of them, and the `ETag` cannot be computed outside the installation where a read set is part of
it (Q-ARCH-88660). NuGet's documents on an endpoint with rules, Helm's index and a local Conda repository's follow what they show,
dates included. What makes it real: release timing that is itself confidential.

### H-61 · Exposure follows the members of an addressed virtual repository

Stage: rules on virtual repositories (R-EP-012, Q-EP-11).

Live when a virtual repository addressed through an endpoint gains a member that holds packages
matching one of the rule's patterns, and the endpoint's principals hold `read` on that member, for
example through a class selector. Their versions become retrievable without any change to an
exposure rule. Subject: the packages of the new member. Mitigation: rules that name packages exactly,
and grants for customer service accounts by repository key. What makes it real: broad name patterns
together with broad grants.

### H-3116 · A blob's grant is a bearer URL for 24 hours

Component: the download grant of a route with a life of its own (R-EP-023). Subject: the blobs of a private Ollama repository. Live:
the Ollama format's blob declares it (package OL-2). The `Location` of a blob carries a grant for 24 hours: whoever obtains the URL reads
that one blob with the credential's rights until the grant ends or the credential is revoked, which ends it at its next use within the bound of
R-AUTH-023. Ollama's server log can hold the URL with its query, as Go prints a failed request's URL [I]. What makes it real: a log or a
proxy log shared beyond the people who may read the model.

### H-3923 · A pull-through mirror with a path is shown by its requests for containerd and CRI-O, not by the clients

Component: the host-root route `/v2/` and the token service (R-EP-005). Subject: a containerd `hosts.toml` whose host carries
`/v2/<project>/<repository>` with `override_path`, and a CRI-O mirror whose location is `<host>/<project>/<repository>`. Shown: Podman pulls an
image through such a location of a private virtual repository, signed in at the mirror's host (`TestOCIVirtual`, set `oci`,
[oci_virtual_test.go](../../test/e2e/oci_virtual_test.go)); the requests the clients' sources send (containerd 2.4.2: the path, the password
grant's POST with the reference's own scope beside the challenge's; go.podman.io/image 5.42.0: the mirror's reference, scope and credential) are
answered through a virtual repository ([mirror_test.go](../../test/integration/ocivirtual/mirror_test.go), about 2 s). Not shown: no containerd or CRI-O binary pulls through such a mirror in a test, and which credential the kubelet's pull
secret hands containerd for the mirror's host is not read. Live: wherever an operator configures such a mirror for one of the two; the
documentation names none. What makes it real: a client version that builds its requests otherwise than the sources read, or a pull secret
that does not reach the mirror's host, which a repository anonymous readers may read does not need.
