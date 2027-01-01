# Endpoints and exposure

Open a further listener with its own hosts, certificates and credentials, and limit with exposure rules what outsiders read.

## What an endpoint is

The default endpoint is the client listener on port 8080: the UI, the management API, the package clients and `/files/`. A further
endpoint is another listener of the same processes, or of its own pool. A request belongs to the endpoint whose port it arrived on.

| Property | Decides | A further endpoint by default |
|---|---|---|
| Port, base URL | Its listener; the origin of the URLs it writes, such as npm tarball links | Required |
| UI base URL | The UI its answers link to | `config.server.base_url` |
| Hosts | The exact hosts it answers, or one wildcard such as `*.packages.example.com`; any other answers `421 misdirected_request` | The base URL's host |
| Certificates | Its own pairs, chosen by SNI | The pair of the pods that serve it |
| Surface | The route families: `ui`, `api`, `ci_exchange`, `scim`, `packages`, `files`; any other answers `404` | `packages` (`ui` is refused) |
| Accepted credentials | Token types, tokens bound to it, anonymous reads | Service-account tokens bound to it |
| Exposure | `rules`: only what its rules expose; `all`: no ceiling | `rules` |
| Cache fill | Whether a request may make a remote repository contact its upstream | Off |
| Rate limit, replica header, concurrency | A class of `server.endpoint_rate_limits`, `X-Quader-Replica`, requests in flight | `external` (200 a second per token, burst 4,000), `never`, 1,024 |

The default endpoint serves every family, accepts every token type unbound and anonymous reads, exposes `all` and fills caches;
`endpoints.default` tunes it. Without `packages` and `files`, its pages offer no uploads and name the endpoint clients use; give that
one `boundTokensOnly: false` and `pat` in `tokenTypes`, or it refuses personal tokens. With a further endpoint it answers only the
hosts of `config.server.base_url` and `additional_base_urls`; add others (the in-cluster Service) to `endpoints.default.hosts`.

`uiBaseUrl` is the UI's address in a further endpoint's answers; `""` means no page links or browser login.

## Configure endpoints with the Helm chart

Endpoints are never created on a screen: up to 16, named `^[a-z][a-z0-9-]{0,19}$`.

```yaml
endpoints:
  customers:                            # example: the endpoint name
    port: 8443                          # example; required
    baseUrl: https://packages.example.com   # example; required
    uiBaseUrl: https://quader.example.com   # default: config.server.base_url; "" = no page links
    surface: [packages]                 # default
    auth:
      tokenTypes: [sat]                 # default: pat | sat | cit | lnk | olk
      boundTokensOnly: true             # default
      anonymous: false                  # default
    exposure: rules                     # default: rules | all
    cacheFill: false                    # default
    tls:
      existingSecret: quader-packages-tls    # example; default: the pair of the pods that serve it
    pool:
      enabled: true                     # example; default false: served by the main pods
    ingress:
      enabled: true                     # example; default false
      className: haproxy                # example
      tls:
        - secretName: packages-edge-tls # example
          hosts: [packages.example.com] # example
    networkPolicy:
      from: []                          # default: from anywhere
```

The chart renders the Service and NetworkPolicy `<fullname>-ep-<name>`, an Ingress with `ingress.enabled`, and with `pool.enabled` the
Deployments `<fullname>-packages-ep-<name>` and `<fullname>-api-ep-<name>`. A pool keeps external load off the internal pods but holds
the same database, Valkey and object-store credentials. `hostRoots` binds a host to one repository, `<projectKey>/<repoKey>`: for an OCI
repository that host's `/v2/` is a Docker Engine mirror
([Container images](../formats/container-images.md#a-docker-engine-mirror-on-a-bound-host)). Every value:
[Helm values](../reference/helm-values.md#chart-quader), group **Endpoints**.

## Client certificates for ClamAV installations

ClamAV installations can fetch signatures with a client certificate instead of a token while
**ClamAV definition updates** is on at Internal or Public ([Upstream registries](../administer/upstream-registries.md#clamavs-definitions)).
Quader checks the certificate itself, so TLS must end at Quader: an Ingress with passthrough, or a Service of its own.

```yaml
endpoints:
  clamav:
    port: 8444                                   # example
    baseUrl: https://clamav.quader.example.com   # example
    exposure: all                                # example; with rules, one that names upstream/clamav
    auth:
      clientCertificates: true                   # default false
    tls:
      existingSecret: quader-clamav-tls          # example: the pair the clients see
      clientCaSecret: company-device-ca          # example: ca.crt, the CAs whose certificates are admitted
      clientDnsNames: ["*.clamav.example.com"]   # example; default []: every certificate of the CAs
      clientCrlSecret: company-device-crl        # example: ca.crl; default "": a revoked certificate is admitted until it expires
    ingress:
      enabled: true
      tlsPassthrough: true                       # default false
```

- Passthrough needs HAProxy Ingress, or ingress-nginx with `--enable-ssl-passthrough`; Traefik is refused. Without an Ingress,
  `service.type: LoadBalancer` gives the endpoint its own address.
- Every valid certificate of a CA in `clientCaSecret` is admitted: name the ClamAV hosts' CA, or
  [narrow it](tls-and-certificates.md#client-certificates-mutual-tls). An instance administrator sees the admitted DNS
  names on the [Endpoints screen](#the-endpoints-screen), under *Helm configuration*.
- A certificate only reads `upstream/clamav`; request log and usage store name its subject as the caller.

## Accepted credentials

An endpoint answers `401` to a token type outside `tokenTypes`, a token bound elsewhere and, under `boundTokensOnly`, an unbound one,
audited as `token.rejected`.

| Without a credential | Sign-in | Browser login of a tool | **Public** content |
|---|---|---|---|
| Default | yes | yes | yes |
| Default, `anonymous: false` | yes | yes | no, and [no level](../administer/permissions.md) is **Public** |
| Further | no | see below | only with `anonymous: true` |

On a further endpoint `npm login`, the device login and `terraform login` need `pat` in `tokenTypes`, `boundTokensOnly: false` and a
`uiBaseUrl` other than `""`; the last also `api` in `surface`.

### Bind a token to an endpoint

A token's scope lists endpoint names; empty is unbound. The token screens do not bind: use the management API with
`"scope": {"endpoints": ["customers"]}` or `quader admin token create --scope-file` ([Tokens](../administer/tokens.md)). Leaked, it is
useless elsewhere.

## Exposure rules

In mode `rules` they cap every read; they grant none.

- **Everyone is bound**, administrators included.
- **Hidden is missing:** unexposed content answers `404`, also at `/files/` and the API, audited as `deny.exposure`.
  [Explain access](../administer/permissions.md#explain-access) calls it missing too; ask on an endpoint without rules.
- **Read-only:** every write answers `403 endpoint_read_only`.
- **A virtual repository's members stay unnamed**, except in the configuration and the log (`info`). Quader's
  attestation names the one that holds the file and needs a rule there too. No `Cache-Status`.
- **Rules add up:** a rule names one repository and exposes what it admits; an exclude beats an include, a rule without patterns
  exposes everything. At most 1,000 per endpoint.
- **Formats:** as below; any other serves nothing.

| Format | A rule narrows by |
|---|---|
| Generic | paths |
| npm | names, versions, a range, pre-releases, dist-tags |
| NuGet, Go, OCI, Maven, Cargo, Composer, RubyGems, pub, Conan, [Hex](../formats/hex.md#on-a-customer-endpoint) | names, versions, a range, pre-releases; Go also relays its checksum database |
| RPM, Alpine, CRAN | names, versions, a range ([RPM](../formats/rpm.md#on-a-customer-endpoint), [Alpine](../formats/apk-packages.md#on-a-customer-endpoint), [CRAN](../formats/cran.md#on-a-customer-endpoint)) |
| ClamAV definitions | nothing: one rule for `upstream/clamav` serves all |

A change reaches every replica within about 2 seconds, also without Valkey; a replica unsure its rules are current answers
`503 authz_stale`. Rules belong to the endpoint's name: a new endpoint of that name inherits them.

## The Endpoints screen

**Who:** `endpoints:read` (admin, security-admin, auditor, repository-admin) reads; `endpoints:write` (admin, security-admin) changes rules
**Where:** **Admin area › Endpoints**

Changes need a recent sign-in.

![An endpoint's page: its read-only Helm configuration and its exposure rules](../shots/endpoint-detail.light.webp)

A rule's copy button copies the repository's address on this endpoint. A name no longer configured but with rules is
marked **Not configured**.

1. Select **New rule**, or a rule's **Edit**.
2. Choose the **Repository**, enter a **Name**, and fill in its format's patterns.
3. The **Preview** judges a package and its stored versions, or paths, against the form and the other rules, and names the
   deciding one.
4. Select **Create rule**, or **Review and save**, which first shows the difference.

On a virtual repository, `nginx` or `library/nginx` covers both only on its Docker Hub member; the preview says where members differ.

Patterns: `*` any characters but `/`, `**` any including `/`, `?` one character. A path pattern names a package or a folder, never a
version or a file of one: `tool/-/tool-2.0.0.tgz` is refused, hide a version with **Versions**. Versions compare in
their canonical form, a crate's as published (`0.1.0+zstd.1.5.6`); a range takes the format's syntax (`>=2.0.0` for npm, `[2.0,4.0)` for NuGet and Maven, `^1.2` for Composer).

## npm through a customer endpoint

- A package document lists only exposed versions; a tag on a hidden version disappears, and `latest` moves to the highest exposed release.
- Every URL uses the endpoint's host.
- Publishing answers `403 endpoint_read_only`, `npm audit` `501`.
- Without cache fill a remote serves only its cache, otherwise `403 populate_not_permitted`: fill it through the default endpoint.
- Package times stay real.

## NuGet through a customer endpoint

- Version lists, registrations and search list only exposed versions; counts and pages follow.
- A hidden version answers `404`, which the client reports as `NU1102`. Dependencies are not filtered: check their IDs in the **Preview**
  first.
- The service index lists no publish resource; a direct push answers `403 endpoint_read_only`.
- Pre-releases stay hidden unless a rule exposes them, whatever the client asks.

> [!WARNING]
> A request that reaches port 8080 has the default endpoint's rules, which expose everything the caller may read. Route external hosts
> only to their endpoint's Service and restrict port 8080 with `networkPolicy.ingress.http.from`.
