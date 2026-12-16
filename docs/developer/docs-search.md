# The docs search

The search over the manual of a release ([agent.md](../spec/agent.md) R-AGENT-016 to R-AGENT-018, package AG-3): the binary
`quader-docs-search`, its index in a PostgreSQL of its own, and the two images the release publishes. The MCP endpoint (AG-5) and the
chart (AG-4) are not built yet; [What is left for AG-4 and AG-5](#what-is-left-for-ag-4-and-ag-5) names the seams they take.

What to have in your head first:

- **The index belongs to the release.** The release's job `docs-search` builds it once, embeds the whole manual with the real model, and
  ships it as the data directory of the image `guidedtraffic/quader-docs-search-postgres`. Nothing writes to it afterwards: the pod reads
  it as the reader role, every transaction read-only.
- **The model is pinned by checksums.** [model.sums](../../internal/docssearch/granite/model.sums) names the Hub repository, the revision
  and the SHA-256 of each file. The image build checks them on download, and the binary checks them again before it reads a file. Before
  it indexes or serves, the binary embeds the model card's example and stops when a similarity differs.
- **The binary is static.** It uses hugot's `backends` and `pipelines`, never the package `hugot`, which links CUDA and the C library
  ([Q-AGENT-23](../spec/agent.md#q-agent-23--the-docs-search-is-a-static-binary-without-hugots-session)). The archtest holds that.
- **No model runs in CI.** The integration area uses a stub embedder of 8 dimensions. The real model is checked at the release's index
  build, at every start of `serve`, and on demand with `QUADER_DOCS_SEARCH_MODEL`.

## Layout

| File | Responsibility |
|---|---|
| [internal/docssearch/chunk.go](../../internal/docssearch/chunk.go) | `Split`: the manual's pages into chunks at their headings (levels 1 to 3), 200 words at most, a page's summary first; each heading's byte range for `read_page` |
| [internal/docssearch/embed.go](../../internal/docssearch/embed.go) | the `Embedder` seam, `Model`, `Normalize`, the vector's text form for `halfvec` |
| [internal/docssearch/store.go](../../internal/docssearch/store.go) | `Build`: the schema, the index in one transaction, the reader role, the sizes |
| [internal/docssearch/fuse.go](../../internal/docssearch/fuse.go) | `Fuse`: weighted reciprocal rank, k = 60 |
| [internal/docssearch/search.go](../../internal/docssearch/search.go) | `Open`, `OpenAt` (the read-only pool), `ReadMeta`, `VectorRank`, `Names`, `NameRank`, `Rank` with the weights of Q-AGENT-22 |
| [internal/docssearch/tools.go](../../internal/docssearch/tools.go) | `SearchDocs` and `ReadPage`: their arguments, bounds, fields and errors; `Snippet` and `Cut` |
| [internal/docssearch/granite/](../../internal/docssearch/granite/granite.go) | the pinned model: `Pinned`, `Verify`, `Load`, `Embed` (CLS state, L2), `CheckCard` |
| [cmd/quader-docs-search/](../../cmd/quader-docs-search/main.go) | the modes `index` (the release's index build) and `serve` (the ops listener and the search listener, whose mux is empty until AG-5) |
| [hack/docs-search-eval/](../../hack/docs-search-eval/README.md) | the fusion's measurement, run once |
| [test/integration/docssearch/](../../test/integration/docssearch/docssearch_test.go) | the integration area: a ten-page manual against a throwaway pgvector container |
| [internal/archtest/docssearch.go](../../internal/archtest/docssearch.go) | who may import the search, what the binary may hold, and no native library loader in it |
| [tools/check-docs-search-pins.sh](../../tools/check-docs-search-pins.sh) | one hugot, GoMLX and model revision in the product and the measurement (`make versions-check`) |

## Flows

```mermaid
flowchart LR
  subgraph release["the release's job docs-search (build platform)"]
    M["docs-search-model<br/>download at the revision,<br/>sha256sum -c"] --> I["docs-search-index<br/>initdb --locale=C,<br/>quader-docs-search index"]
    X["docs-search-indexer<br/>the binary for the build platform"] --> I
    I --> P["docs-search-postgres<br/>pgvector image + data directory"]
    M --> S["docs-search<br/>distroless + binary + model"]
    B["docs-search-build<br/>the binary per target platform"] --> S
  end
  subgraph pod["the pod (AG-4)"]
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
| `make image-docs-search` | builds `guidedtraffic/quader-docs-search:<DEV_TAG>`: the binary and the model's files |
| `test/integration/run.sh ./test/integration/docssearch/` | the integration area (a stub embedder, a throwaway container of `DOCS_SEARCH_POSTGRES_IMAGE`) |
| `QUADER_DOCS_SEARCH_MODEL=<dir> GOEXPERIMENT=simd go test -tags NODOWNLOAD -run TheModelRunsAsItsCardSays ./internal/docssearch/granite/` | the real model against its card, where its files are at hand |

Run the two images together locally (`--plain-http` is for a local run only):

```sh
docker volume create dss-sock                                                                 # example
docker run -d --name dss-pg -v dss-sock:/var/run/postgresql guidedtraffic/quader-docs-search-postgres:dev
docker run -d --name dss -v dss-sock:/var/run/postgresql -p 127.0.0.1:8081:8081 guidedtraffic/quader-docs-search:dev serve --plain-http
curl -s http://127.0.0.1:8081/readyz
```

## The cost

Measured on the development machine (Apple M1 Ultra, 20 cores, Docker's Linux VM with 20 CPUs, under a load of about 20):

| Step | Wall | CPU | Data |
|---|---|---|---|
| The index build in `make docs-search-index` (on arm64, for arm64 twice and amd64 once) | 3 min 37 s, 4 min 12 s, 5 min 30 s | 42.7, 43.4, 46.1 CPU-minutes | 85 pages, 1,176 chunks; database 14.1 MB, the index's tables 5.7 MB; the image 588 MB |
| The same build natively (darwin/arm64) | 59 s | 7.1 CPU-minutes, 2.4 GB peak memory | the same |
| The image `guidedtraffic/quader-docs-search` | | | 456 MB, the model 390 MB of it |
| The integration area `docssearch` | 1.8 to 2.9 s for the test | | kilobytes; a stub of 8 dimensions; the pgvector image (174 MB compressed) pulled once per runner |
| The real model's card check (`QUADER_DOCS_SEARCH_MODEL`) | 1.2 s idle, 6 s under the lint's load | | the model's 390 MB read |

Not explained: the build in Docker's VM took six times the CPU of the native one. The release's runner is not measured. The `amd64`
database image, run under emulation, opened the data directory the `arm64` build wrote and answered vector, phrase and join queries
([Q-AGENT-24](../spec/agent.md#q-agent-24--the-index-is-built-once-on-the-build-platform-for-both-platforms)).

## What is left for AG-4 and AG-5

- **AG-5** registers `/mcp` in `routes` of [serve.go](../../cmd/quader-docs-search/serve.go) and calls `Index.SearchDocs` and
  `Index.ReadPage`, whose argument types carry the JSON schema tags.
- **AG-4** runs the two images in one pod. The database image starts as `postgres` on its own data directory. A pod with a read-only
  root copies `/usr/share/quader-docs-search/pgdata` into a volume first and keeps its mode at 0700. The socket directory
  `/var/run/postgresql` is a volume both containers mount. `serve` tries the database for `--database-wait` (one minute) while it
  starts. The job `docs-search` of [build.yml](../../.github/workflows/build.yml) answers both digests as `search_digest` and
  `postgres_digest`.
