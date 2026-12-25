# The documentation search

Run the search over this release's manual in a pod of your installation, so the assistant reads the manual without leaving it.

```mermaid
flowchart LR
  accTitle: How the assistant reaches the documentation search
  accDescr: Quader's api pods call the docs-search container over HTTPS and check its certificate with the CA of the pod's own TLS Secret; it turns the question into a vector with the model and reads the manual's index from PostgreSQL over a socket inside the pod.
  A["Quader · api pods"] -->|"HTTPS, checked with the pod's CA"| D["docs-search · the model"]
  D -->|"socket in the pod, read-only"| P["postgres · the manual's index"]
```

Every release publishes two images and the chart `quader-docs-search` beside the chart `quader`. The pod holds the search with its
embedding model and a PostgreSQL with the release's manual, already indexed. It writes nothing that outlives it and opens no
connection of its own. The chart `quader` starts it as a Deployment of its own when you ask; nothing starts it by default.

| Container | Image | What it does |
|---|---|---|
| `docs-search` | `guidedtraffic/quader-docs-search:v<version>` | Turns each question into a vector with the model and searches the index; serves HTTPS on 8443, probes on 8081 |
| `postgres` | `guidedtraffic/quader-docs-search-postgres:v<version>` | Holds the index, read-only; no network port, only a socket inside the pod |

## Start it with Quader

```yaml
docsSearch:
  enabled: true
  tls:
    certManager:
      issuerRef:
        name: cluster-ca              # example: a CA issuer of cert-manager
```

The chart then runs `<release>-docs-search` and sets the configuration key `agent.docs_search_url` to
`https://<release>-docs-search.<namespace>.svc:8443/mcp`. In **Admin area › Settings › Assistant**, under **Advanced**, the field
**Documentation search** shows that address, read-only. Quader reaches the pod over HTTPS only and checks its certificate against the
CA in `ca.crt` of the pod's TLS Secret, which cert-manager writes for a CA issuer; that CA is trusted for this address alone, not for
upstreams. For an issuer that writes no `ca.crt` and whose certificates your system roots trust, set `docsSearch.tls.caKey: ""`. Only
the `api` pods of the release may connect. Every value, with its default:
[Helm values › Chart quader-docs-search](../reference/helm-values.md#chart-quader-docs-search), set under `docsSearch`.

Installed on its own behind the [public documentation](public-documentation.md), the chart needs two values more: the ingress
controller in `networkPolicy.ingress.search.from`, so that it may connect, and the controller's addresses in `search.trustedProxies`.
Without them every caller behind the controller shares one limit.

| Pod | Replicas | Requested CPU, memory | Memory limit |
|---|---|---|---|
| `docs-search` (both containers) | 1 | 0.3, 1.6 GiB | 2.5 GiB |

The model takes about 1 GiB once loaded. A question costs about 33 ms of CPU. The pod is ready about 10 s after its start.

## The embedding model and its licence

| | |
|---|---|
| Model | [`ibm-granite/granite-embedding-97m-multilingual-r2`](https://huggingface.co/ibm-granite/granite-embedding-97m-multilingual-r2), revision `d0638e6c9b1f30388df3fd3187951b547c422883` |
| Licence | [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0); its text is in the image beside the model's files, `/usr/share/quader-docs-search/model/LICENSE` |
| Where it runs | In the pod only, on the CPU; nothing is downloaded at run time |
| Checked | Each file against its SHA-256 before the model is loaded, and the model card's example before the pod serves |

The image's SBOM names the model with its revision and licence, as any other dependency.

## What it keeps of a caller

| What | Kept |
|---|---|
| The question | Not at all: it reaches the pod over TLS and is not stored or logged |
| The client address | In memory only, as the key of its request limit, until the sweep once a minute finds the limit refilled: at most 100 s after its last request with the default limits; never in a log or a metric |
