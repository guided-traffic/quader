# Security overview

What each part of an installation trusts, holds and exposes, for the operator; the full security architecture is on GitHub.

```mermaid
flowchart TD
  accTitle: Trust boundaries of an installation
  accDescr: Clients reach the ingress controller, which alone may report the client address and reaches the api and packages pods over verified HTTPS. Monitoring reaches the ops listener, which has no authentication of its own and is fenced by the NetworkPolicy. The worker calls the scanner pods over mutual TLS; the scanners hold no data credential. The roles reach PostgreSQL, Valkey and the object store with verified TLS, and the upstreams through the egress policy.
  C["Clients, browsers"] -->|HTTPS| E["Ingress controller<br/>trusted for the client address"]
  E -->|"HTTPS, verified"| AP["api · packages pods"]
  M["kubelet, monitoring"] -->|"ops :8081, NetworkPolicy"| AP
  W["worker pods"] -->|"mutual TLS"| S["scanner pods<br/>no data credential"]
  AP --> DS[("PostgreSQL · Valkey · object store<br/>verified TLS")]
  W --> DS
  AP -->|"egress policy"| U["Upstream registries"]
```

## What each part holds

| Part | Holds | Never holds |
|---|---|---|
| `api` pods | The database, Valkey and object-store credentials, the key ring, the sessions, the OIDC client secrets, the local administrator's password | — |
| `packages` pods | The database, Valkey and object-store credentials, the key ring | A sign-in secret; a session cookie counts as absent |
| `worker` pods | As `packages`, and the jobs | A client listener |
| Scanner pods | Their TLS pair, the internal CA, one call's scan token | The database, Valkey, the object store, the key ring |
| Restore and post-restore Jobs | The database owner's login, the object-store credentials, the key ring | Valkey, a listener |
| Migration Job | The database login | Valkey, the object store, the key ring, a listener |
| Kubernetes | The Secrets, mounted as files into the pods that need them | — Quader's ServiceAccount has no API token |

Whoever reads the local administrator Secret or the key ring holds the installation; whoever reads the database credentials reads every record
but the sealed secrets. Stored secrets (upstream passwords, signing keys, storage keys) are sealed under the key ring. It also signs the
revocation journal, so whoever holds only the object-store credential cannot plant an entry that a restore applies
([Objects Quader did not write](key-ring.md#objects-quader-did-not-write)).

## What is exposed

| Listener | Serves | Who reaches it |
|---|---|---|
| Client `:8080` | `/ui/`, `/api/v1/`, `/auth/`, `/docs/` on `api`; `/api/<format>/`, `/v2/`, `/files/` on `packages` | Anyone the NetworkPolicy admits (anywhere by default) |
| Further endpoints | Their surface, credentials and exposure rules ([Endpoints and exposure](endpoints.md)) | Their `networkPolicy.from` |
| Ops `:8081` | `/healthz`, `/readyz`, `/metrics`, without authentication unless `metrics.auth: static`; a Bastion the same | The `monitoring` namespace |
| Scan `:8082` on `packages` | One image or blob per scan token | The scanner pods |

Without a credential a caller reads only **Public** content, and only where the endpoint allows anonymous reads; with
`endpoints.default.auth.anonymous: false` only the sign-in answers ([Accepted credentials](endpoints.md#accepted-credentials)). The documentation
under `/docs/` follows the same gate. The system information and the replica list need `settings:read`; the version shows to anonymous
callers only with `system.public_version`.

## TLS

Every listener serves HTTPS with a pair per kind of pod, every connection to a data service verifies the server, and certificates
rotate without a restart ([TLS and certificates](tls-and-certificates.md)). The NetworkPolicies hold ingress rules only, one per port.
Outgoing requests to upstreams, identity providers, advisory sources and, once a day, the public chart repository
([the check for newer versions](../administer/dashboard.md#the-check-for-newer-versions), which you can turn off) pass the egress address policy
(`proxy.outbound.address_policy`). By default it refuses loopback, link-local and the clouds' metadata addresses, also behind a NAT64
prefix. A cluster with a NAT64 prefix of its own (`/32`, `/40`, `/48`, `/56`, `/64` or `/96`) lists it in `nat64_prefixes`; upstreams behind
one in `64:ff9b:1::/48` are refused until it is listed. Private ranges are allowed until you add them to `deny_cidrs`. The object store is not checked.

## The security architecture

The pages of [docs/security](https://github.com/guided-traffic/quader/tree/main/docs/security) on GitHub describe each mechanism and
its open gaps, one perspective per page:

| Page | About |
|---|---|
| [roles-and-trust-boundaries](https://github.com/guided-traffic/quader/blob/main/docs/security/roles-and-trust-boundaries.md) | The roles, the edge, endpoints, the ops listener |
| [data-and-secret-flow](https://github.com/guided-traffic/quader/blob/main/docs/security/data-and-secret-flow.md) | Where each credential lives and when it is read |
| [transport-encryption](https://github.com/guided-traffic/quader/blob/main/docs/security/transport-encryption.md) | Every TLS connection and its rotation |
| [privilege-footprint](https://github.com/guided-traffic/quader/blob/main/docs/security/privilege-footprint.md) | Quader's grants in PostgreSQL, Valkey, the object store, the pod and the network |
| [egress](https://github.com/guided-traffic/quader/blob/main/docs/security/egress.md) | Which outgoing connections the address policy checks |
| [documentation](https://github.com/guided-traffic/quader/blob/main/docs/security/documentation.md) | What `/docs/` exposes |

How to report a vulnerability: [SECURITY.md](https://github.com/guided-traffic/quader/blob/main/SECURITY.md).
