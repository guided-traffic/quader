# The docs search

The search over the manual of a release ([agent.md](../spec/agent.md) R-AGENT-016 to R-AGENT-019, R-AGENT-021, R-AGENT-022, packages
AG-3, AG-4 and AG-5): the binary `quader-docs-search`, its index in a PostgreSQL of its own, the two images and the chart
`quader-docs-search` the release publishes, and the public MCP endpoint with its limits.

What to have in your head first:

- **The index belongs to the release.** The release's job `docs-search` builds it once, embeds the whole manual with the real model, and
  ships it as the data directory of the image `guidedtraffic/quader-docs-search-postgres`. Nothing writes to it afterwards: the pod reads
  it as the reader role, every transaction read-only.
- **The model is pinned by checksums.** [model.sums](../../internal/docssearch/granite/model.sums) names the Hub repository, the revision
  and the SHA-256 of each file. The image build checks them on download, and the binary checks them again before it reads a file. Before
  it indexes or serves, the binary embeds the model card's example and stops when a similarity differs.
- **The binary is static.** It uses hugot's `backends` and `pipelines`, never the package `hugot`, which links CUDA and the C library
  ([Q-AGENT-23](../spec/agent.md#q-agent-23--the-docs-search-is-a-static-binary-without-hugots-session)). The archtest holds that.
- **No model runs per push.** The integration area uses a stub embedder of 8 dimensions. The real model is checked every night on amd64
  (the job `docs-search-index` of the nightly, `make docs-search-check`), at the release's index build, at every start of `serve`, and on
  demand with `QUADER_DOCS_SEARCH_MODEL`.
- **The endpoint is anonymous and bounded.** `/mcp` serves the two tools over MCP to anyone, stateless, one JSON answer per `POST`;
  a token bucket per client address, 16 requests at once, 16 KiB of body and no JSON-RPC batch hold it. Its log lines and metrics
  hold no address and no query.
- **The SBOM names the model.** The image carries `model.spdx.json`, written from `model.sums`; the SBOM generator reads it into the
  attestation, and the release tags no image whose attestation lacks the model's package URL or gives the model a CPE syft guessed.
  The document names the model's CPE, so syft guesses none; the pinned syft has no setting for it.

## Layout

| File | Responsibility |
|---|---|
| [internal/docssearch/chunk.go](../../internal/docssearch/chunk.go) | `Split`: the manual's pages into chunks at their headings (levels 1 to 3), 200 words at most, a page's summary first; each heading's byte range for `read_page` |
| [internal/docssearch/embed.go](../../internal/docssearch/embed.go) | the `Embedder` seam, `Model`, `Normalize`, the vector's text form for `halfvec` |
| [internal/docssearch/store.go](../../internal/docssearch/store.go) | `Build`: the schema, the index in one transaction, the reader role, the sizes |
| [internal/docssearch/fuse.go](../../internal/docssearch/fuse.go) | `Fuse`: weighted reciprocal rank, k = 60 |
| [internal/docssearch/search.go](../../internal/docssearch/search.go) | `Open`, `OpenAt` (the read-only pool), `ReadMeta`, `VectorRank`, `Names`, `NameRank`, `Rank` with the weights of Q-AGENT-22 |
| [internal/docssearch/tools.go](../../internal/docssearch/tools.go) | `SearchDocs` and `ReadPage`: their arguments, bounds, fields and errors; `Snippet` and `Cut` |
| [internal/docssearch/endpoint.go](../../internal/docssearch/endpoint.go) | `NewEndpoint`: the go-sdk's stateless MCP server of the two tools at `/mcp`, the gate (bucket, body, batch, slots), the errors a caller reads; `Metrics` |
| [internal/docssearch/limit.go](../../internal/docssearch/limit.go) | `Limits` and their defaults, `ParseTrustedProxies`, `ClientAddress` (R-ARCH-006's rule), `Limiter` (a bucket per address or IPv6 `/64`, bounded; `Run` drops the refilled ones every minute until the server's context ends) |
| [internal/docssearch/log.go](../../internal/docssearch/log.go) | the request line: method, path, status, duration, bytes |
| [internal/docssearch/granite/](../../internal/docssearch/granite/granite.go) | the pinned model: `Pinned`, `Verify`, `Load`, `Embed` (CLS state, L2), `CheckCard`; [spdx.go](../../internal/docssearch/granite/spdx.go): `SPDX`, `PURL` and `CPE`, the model as an SPDX 2.3 document |
| [tools/model-spdx/](../../tools/model-spdx/main.go) | writes the model's SPDX document in the image build (stage `docs-search-indexer`), dated with the commit's time |
| [tools/sbom-generator/package.sh](../../tools/sbom-generator/package.sh) | fails when an image's SBOM attestation or SPDX file does not name a package URL, or, with a CPE given, gives that package another CPE; build.yml asserts the model with it |
| [tools/sbom-generator/model-refs.sh](../../tools/sbom-generator/model-refs.sh) | the model's package URL and CPE from `model.sums`, for the release job, which has no Go; a unit test holds them equal to `PURL` and `CPE` |
| [cmd/quader-docs-search/](../../cmd/quader-docs-search/main.go) | the modes `index` (the release's index build) and `serve` (the search listener with `/mcp`; the ops listener with the probes and `/metrics`) |
| [deploy/helm/quader/charts/quader-docs-search/](../../deploy/helm/quader/charts/quader-docs-search/values.yaml) | the pod: the search, PostgreSQL as a native sidecar on a copy of the image's data directory, TLS, the network policy; the chart `quader`'s subchart `docsSearch` ([helm-chart.md](helm-chart.md#the-docs-search-chart)) |
| [hack/docs-search-eval/](../../hack/docs-search-eval/README.md) | the fusion's measurement; with `--check` the nightly's check of the card and the hit@5 floors |
| [test/integration/docssearch/](../../test/integration/docssearch/docssearch_test.go) | the integration area: a ten-page manual against a throwaway pgvector container, searched directly and through the go-sdk's client over `/mcp` |
| [internal/archtest/docssearch.go](../../internal/archtest/docssearch.go) | who may import the search, what the binary may hold, and no native library loader in it |
| [tools/check-docs-search-pins.sh](../../tools/check-docs-search-pins.sh) | one hugot, GoMLX and model revision in the product and the measurement (`make versions-check`) |

## Flows

```mermaid
flowchart LR
  subgraph release["the release's job docs-search (build platform)"]
    M["docs-search-model<br/>download at the revision,<br/>sha256sum -c"] --> I["docs-search-index<br/>initdb --locale=C,<br/>quader-docs-search index"]
    X["docs-search-indexer<br/>the binary for the build platform"] --> I
    I --> P["docs-search-postgres<br/>pgvector image + data directory"]
    M --> S["docs-search<br/>distroless + binary + model<br/>+ model.spdx.json"]
    X -- "model.spdx.json" --> S
    B["docs-search-build<br/>the binary per target platform"] --> S
  end
  subgraph nightly["the nightly's job docs-search-index (large, amd64)"]
    I -. "the same stages" .-> E["docs-search-eval<br/>card, product's ranking,<br/>hit@5 floors"]
  end
  subgraph pod["the pod (deploy/helm/quader/charts/quader-docs-search)"]
    D["quader-docs-search serve"] -- "Unix socket, reader role,<br/>read-only transactions" --> PG[("postgres")]
  end
  S -. image .-> D
  P -. image .-> PG
```

A query (`SearchDocs`):

```mermaid
sequenceDiagram
  participant C as caller
  participant S as SearchDocs
  participant E as granite (one at a time)
  participant P as PostgreSQL
  C->>S: query, limit
  S->>E: embed the query
  E-->>S: 384 floats, normalised
  S->>P: VectorRank: ORDER BY embedding <=> query, top 50
  S->>P: NameRank: phraseto_tsquery per name, OR, ts_rank_cd, top 50
  S->>S: Fuse: vector 1, names 2
  S->>P: the rows of the fused ids, in order
  S-->>C: hits distinct by page and anchor, snippets of 600 characters
```

## Commands

| Command | What it does |
|---|---|
| `make docs-search-index` | builds `guidedtraffic/quader-docs-search-postgres:<DEV_TAG>` for `IMAGE_ARCH` as the release does: the model downloaded and checked, the whole manual embedded on this machine, PostgreSQL loaded |
| `make image-docs-search` | builds `guidedtraffic/quader-docs-search:<DEV_TAG>`: the binary, the model's files and their SPDX document |
| `make image-docs-search-program` | builds the same image without the model, which the job `container-scan` scans before a release |
| `make docs-search-check` | the nightly's check for `IMAGE_ARCH`: the index built as above, then the card and the product's ranking of the 54 questions of [hack/docs-search-eval](../../hack/docs-search-eval/README.md) against the hit@5 floors; keeps nothing but the build cache |
| `test/integration/run.sh ./test/integration/docssearch/` | the integration area (a stub embedder, a throwaway container of `DOCS_SEARCH_POSTGRES_IMAGE`) |
| `make chart-lint`, `make chart-test` | the chart's value sets and its render cases (`TestR_AGENT_019_*`, about 0.4 s of the chart tests) |
| `QUADER_DOCS_SEARCH_MODEL=<dir> GOEXPERIMENT=simd go test -tags NODOWNLOAD -run TheModelRunsAsItsCardSays ./internal/docssearch/granite/` | the real model against its card, where its files are at hand |

Run the two images together locally (`--plain-http` is for a local run only) and call a tool:

```sh
docker volume create dss-sock                                                                 # example
docker run -d --name dss-pg -v dss-sock:/run/postgresql guidedtraffic/quader-docs-search-postgres:dev
docker run -d --name dss -v dss-sock:/run/postgresql -p 127.0.0.1:8081:8081 -p 127.0.0.1:8443:8443 \
  guidedtraffic/quader-docs-search:dev serve --plain-http
curl -s http://127.0.0.1:8081/readyz
curl -s http://127.0.0.1:8443/mcp -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_docs","arguments":{"query":"bastion","limit":1}}}'
```

## The public endpoint

`serve`'s flags of the endpoint ([serve.go](../../cmd/quader-docs-search/serve.go)); the bounds and their order are on
[security/agent.md](../security/agent.md#the-public-endpoint).

| Flag | Default | What it bounds |
|---|---|---|
| `--trusted-proxies` | empty | the edge's addresses or CIDRs, whose `X-Forwarded-For` names the client; empty keys every request by its TCP peer |
| `--rate`, `--burst` | `0.5`, `20` | the requests a client address earns a second, and makes at once |
| `--max-clients` | `100000` | the buckets held in memory |
| `--max-concurrent` | `16` | the requests served at once |

The chart `quader-docs-search` passes them from `search.trustedProxies` and `search.limits`. `serve`'s `--database` defaults to the
reader role over the socket in `/run/postgresql`, where the chart's pod mounts it.

A tool's error a caller made (`ErrInvalidArgument`, `ErrUnknownPage`) reaches the caller with its message; any other is logged with
its error and answered "the search failed". The counters `quader_docs_search_requests_total{tool,outcome}` and
`quader_docs_search_refused_total{reason}` are on the ops listener's `/metrics`.

## The cost of the index build

Measured on the development machine (Apple M1 Ultra, 16 performance and 4 efficiency cores, Docker Desktop's Linux VM with 20 CPUs,
under a host load of 20 to 70 from other work):

| Step | Wall | CPU | Data |
|---|---|---|---|
| The index build in `make docs-search-index` (on arm64, for arm64 twice and amd64 once) | 3 min 37 s, 4 min 12 s, 5 min 30 s | 42.7, 43.4, 46.1 CPU-minutes | 85 pages, 1,176 chunks; database 14.1 MB, the index's tables 5.7 MB; the image 588 MB |
| The same build natively (darwin/arm64) | 40 to 59 s | 7.0 to 7.1 CPU-minutes, 2.4 GB peak memory | the same |
| The image `guidedtraffic/quader-docs-search` | | | 456 MB, the model 390 MB of it |
| The integration area `docssearch` | 1.8 to 2.9 s for the test | | kilobytes; a stub of 8 dimensions; the pgvector image (174 MB compressed) pulled once per runner |
| The real model's card check (`QUADER_DOCS_SEARCH_MODEL`) | 1.1 s idle, 6 s under the lint's load | | the model's 390 MB read |
| The nightly's `docs-search-index` on the large class (amd64) | about 12 minutes, estimated until its first run | | the model's 390 MB, the pgvector image, Go modules |

**Why Docker's VM takes six times the CPU.** Not a flag of the build: both binaries are `go1.27.5-X:simd` with the tag `NODOWNLOAD`,
GoMLX detects the same features in both (NEON, FP16, dot product; no SVE, no SME), the VM runs arm64 (no emulation), and the gap is
not the number of threads: embedding 16 to 160 chunks took 7.9 to 9.1 times the native CPU at `GOMAXPROCS` 1, 4 and 20 alike. A CPU profile at `GOMAXPROCS=1` puts 85 % of the VM's time in one kernel,
`neonLargeKernelFloat32Asm_4x16`: 39.7 s in the VM against 3.5 s natively for the same 16 chunks. GoMLX's own microkernel benchmark
shows it: its hand-written NEON assembly runs at 88 to 92 GFlop/s natively and 9 to 14 in the VM, its Go SIMD kernels at 43 to 53 in
both. Down to the instruction: loads of two or four vector registers at once (`LD1 {v.4s-v.4s}`, `LDP q`) stream 7 to 35 times slower in
the VM; a load of one register is 1.5 times slower, `FMLA` and a sequential memory stream run at native speed, scalar SHA-256 at 1.2 to
1.4 times. With
`GOMLX_GO_NEON_ASM=false` the VM's 16 chunks took 10.6 CPU-seconds against 9.3 natively. The cause of the slow loads lies in the
hypervisor: Docker Desktop runs the VM on Apple's Virtualization framework with Rosetta enabled; whether its x86 memory ordering
mode is what slows these loads was not tested. The release builds on amd64, where these kernels do not run, so the VM's numbers say
nothing about the release's runner; the nightly measures that. The `amd64` database image, run under emulation, opened the data directory
the `arm64` build wrote and answered vector, phrase and join queries
([Q-AGENT-24](../spec/agent.md#q-agent-24--the-index-is-built-once-on-the-build-platform-for-both-platforms)).

**The cache.** The stage `docs-search-source` copies only the packages the three programs build from (the binary,
`tools/model-spdx`, `hack/docs-search-eval`), the manual among them, and the indexer, the binary the stage `docs-search-index` runs,
carries the version but no commit and no date (the index records the version of `--version` and nothing of either). So
`make docs-search-index` and `make docs-search-check` rebuild the index only when the manual, one of those packages or the version
changes, not on a new commit. A package that joins their closure without a `COPY` fails
`TestR_AGENT_016_TheIndexSourceCopiesEveryPackageItBuilds`
([docssearchsource_test.go](../../internal/tools/ciworkflows/docssearchsource_test.go)). The index layer follows the indexer's binary
by content: a change that leaves the binary byte for byte the same (a comment in a copied package) reruns the Go builds, about 20 s
each, and keeps the index. The image `docs-search` ships the binary of the stage `docs-search-build`, with the commit and the date.
No CI build of these images reads or writes a build cache (no `cache-from` or `cache-to` in any workflow; `setup-buildx-action`
starts an empty builder per job), so the release and the nightly build the index every time; the gain is local, where the lander's
gate runs `make docs-search-check`.

## The pod

The chart runs the two images in one pod ([helm-chart.md](helm-chart.md#the-docs-search-chart)). The init container `pgdata` copies
`/usr/share/quader-docs-search/pgdata` into an `emptyDir` with `cp -a`, which keeps its mode at 0700; `postgres` starts on the copy as a
native sidecar, so it runs before `serve` and stops after it, with the socket in a second `emptyDir` at `/run/postgresql` (the
Debian image's `/var/run` is a link to `/run`). `serve` connects there as `quader_docs_search`. The release's job `release-helm-gh`
waits for the job `docs-search` and writes its `search_digest` and `postgres_digest` into the chart.

Measured once on a single-node kind cluster (Kubernetes 1.37, arm64, the images of `make image-docs-search` and
`make docs-search-index`): the pod was ready 11 s after the install; `docs-search` held 928 MiB of working set at rest, `postgres`
30 MiB; a pod with the api labels reached `:8443` over TLS verified with the issuer's CA, and a pod without them, and the ops port from
any pod, timed out under kindnet's network policy.
