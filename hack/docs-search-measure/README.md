# The docs search's embedding runtime and model: the measurement

AG-1 of the agent plan, run once on 2026-12-16. It decides whether the docs search embeds with hugot's pure Go backend (decision 11)
and with which model. A measurement, not a test: nothing here runs in CI, nothing enters the product, and this module has a `go.mod`
of its own so the product's `go.mod` gains nothing.

## The result

| Question | Answer |
|---|---|
| Does hugot's pure Go backend run the models? | Yes, both, with `CGO_ENABLED=0`: each reproduces its model card's similarity example to four decimals |
| One query on one CPU (`GOEXPERIMENT=simd`) | granite 33 ms, Qwen3 489 ms (median CPU time); without it 217 ms and 3.5 s |
| The whole manual embedded | granite 6.2 CPU-minutes, Qwen3 59 CPU-minutes; a 4-core runner about 1.5 and 13.5 minutes (derived) |
| Hit quality, 30 questions | granite and Qwen3 alike (MRR 0.79 and 0.81, hit@5 1.00 both); lexical alone far below (MRR 0.31 at best, 0.17 on German); fusing lexical with either model lowered MRR |
| Decision | **granite on hugot's Go backend; no TEI fallback** ([below](#the-decision)) |

## Method

| Part | How |
|---|---|
| Machine | Apple M1 Ultra, 20 cores, 128 GiB, macOS; Go 1.27.5 darwin/arm64 (the repository's toolchain), `CGO_ENABLED=0`. Shared with other builders: the load average stood between 21 and 58 throughout, each run's load is in its row |
| Runtime | `github.com/knights-analytics/hugot` v0.9.1, `NewGoSession` (GoMLX's Go backend, `github.com/gomlx/compute` v0.1.41), the feature extraction pipeline's `RunRaw` (unpooled token states); pooling and normalisation in [model.go](model.go). Shape buckets: sequence 32, 64, 128, 256, 512; batch 1, 8; a text is truncated at 512 tokens |
| granite | [`ibm-granite/granite-embedding-97m-multilingual-r2`](https://huggingface.co/ibm-granite/granite-embedding-97m-multilingual-r2) at commit `d0638e6c9b1f30388df3fd3187951b547c422883`, its own `onnx/model.onnx` (fp32, 390 MB); CLS pooling, no prefix (its card); 384 dimensions |
| Qwen3 | [`Qwen/Qwen3-Embedding-0.6B`](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B) (commit `97b0c614be4d77ee51c0cef4e5f07c00f9eb65b3`, no ONNX of its own) as the export [`medialab-sciencespo/Qwen3-Embedding-0.6B-ONNX`](https://huggingface.co/medialab-sciencespo/Qwen3-Embedding-0.6B-ONNX) at commit `b3cb89df1240e1327c08928a62cac268141eee06` (fp32, 2.4 GB); last-token pooling, queries prefixed with `Instruct: Given a web search query, retrieve relevant passages that answer the query\nQuery:` (its `config_sentence_transformers.json`); 1,024 dimensions |
| Correctness | [probe.go](probe.go) embeds each model card's example and compares the similarities: granite's 3 × 3 and Qwen3's 2 × 2 matrices agree to four decimals (largest difference 0.0000) |
| Chunks | [chunk.go](chunk.go): every page the site serves (`docs/manual/<section>/<page>.md`, 85 pages) parsed with goldmark (GFM) and split at its headings `#` to `###`; a section over 200 words is split between its blocks, a block over 200 words between its lines (long tables); Mermaid sources and raw HTML left out. A chunk's text is `Title › Heading › Subheading`, a blank line, its body. 1,174 chunks, 150,916 words, 137 words median, 262 at most |
| Index | [index.go](index.go): every chunk once, batches of 8 chunks sorted by token count |
| Latency | [latency.go](latency.go): 54 queries (the 30 questions and 24 more of [questions.json](questions.json), 27 English and 27 German), each embedded alone; a first pass compiles every shape, the second is measured; `GOMAXPROCS=1`. macOS has no `taskset`: one CPU means `GOMAXPROCS=1` (no cgo, so no thread runs outside the Go scheduler); each query's CPU time is measured beside its wall time, because on the loaded machine the process got only 0.6 to 0.7 of a CPU |
| Lexical | PostgreSQL 14.23 (Homebrew, a throwaway cluster; no PostgreSQL with pgvector was at hand, and the lexical half needs none): a `tsvector` of the `'english'` configuration, heading path weighted A and body B, ranked by `ts_rank_cd`, top 50 chunks. **AND**: `websearch_to_tsquery('english', question)` as it stands; **OR**: the same lexemes joined with `\|` |
| Vector | exact cosine over all chunks (as pgvector without an approximate index), top 50 chunks |
| Fusion | reciprocal rank fusion of the two top-50 chunk lists, k = 60 |
| Hits | [eval.go](eval.go): a page ranks where its best chunk ranks; hit@k: an expected page among the first k pages; MRR: the reciprocal rank of the first expected page, 0 when none is among the pages of the top 50 chunks |

## The questions

Written by reading the manual before anything ran; a question hits when any of its pages ranks.

<details>
<summary>30 questions with their expected pages</summary>

| ID | Topic | Question | Expected pages |
|---|---|---|---|
| en01 | client setup | How do I configure npm to install packages from Quader? | `formats/npm`, `formats/client-setup` |
| en02 | client setup | How do I sign in with docker and push an image to Quader? | `formats/container-images` |
| en03 | client setup | Where do I find the address and the token to set up my client? | `formats/client-setup` |
| en04 | client setup | How do I point Terraform at Quader to install providers? | `formats/terraform` |
| en05 | project layout | How should I lay out projects and repositories for several teams? | `administer/projects`, `use/repositories` |
| en06 | project layout | What roles can a member of a project have? | `administer/projects` |
| en07 | project layout | Can I move a repository to another project? | `administer/projects` |
| en08 | remote upstream | How do I test the connection to the upstream of a remote repository? | `administer/remote-repositories` |
| en09 | remote upstream | How do I create a remote repository that caches Maven Central? | `formats/maven`, `administer/remote-repositories` |
| en10 | remote upstream | Can I block a package that a remote repository would fetch from its upstream? | `security/remote-curation` |
| en11 | cleanup | How can old versions be deleted automatically? | `administer/cleanup-rules` |
| en12 | cleanup | How do I restore a package I deleted by mistake? | `use/trash-can` |
| en13 | access | How do I give a group read access to all repositories of a project? | `administer/projects`, `administer/permissions` |
| en14 | Bastion | What is a Bastion and when do I need one? | `bastion/what-a-bastion-is` |
| en15 | signing | How do I verify the signature of a container image? | `security/signatures`, `formats/container-images` |
| de01 | client setup | Wie richte ich pip ein, damit es Pakete aus Quader installiert? | `formats/pypi` |
| de02 | client setup | Wie konfiguriere ich NuGet für Quader? | `formats/nuget` |
| de03 | client setup | Wie nutze ich Quader als Mirror für die Docker Engine? | `formats/container-images` |
| de04 | project layout | Wie lege ich ein neues Projekt an? | `administer/projects` |
| de05 | project layout | Was ist der Unterschied zwischen lokalen, Remote- und virtuellen Repositories? | `use/repositories` |
| de06 | remote upstream | Wie ändere ich die Upstream-URL eines Remote-Repositories? | `administer/remote-repositories` |
| de07 | remote upstream | Wie binde ich Docker Hub als Remote ein, damit Images zwischengespeichert werden? | `formats/container-images`, `administer/remote-repositories` |
| de08 | cleanup | Wie lösche ich automatisch alte Versionen, die seit Monaten niemand heruntergeladen hat? | `administer/cleanup-rules` |
| de09 | access | Wie erstelle ich ein Token für meine GitLab-CI-Pipeline, um Pakete zu veröffentlichen? | `use/ci-jobs`, `use/ci-pipelines` |
| de10 | access | Wie mache ich ein Repository öffentlich, sodass man es ohne Anmeldung lesen kann? | `administer/permissions`, `use/repositories`, `administer/projects`, `administer/sign-in-and-identity` |
| de11 | access | Wie erstelle ich ein persönliches Zugriffstoken? | `use/access-tokens` |
| de12 | Bastion | Wie richte ich eine Bastion ein? | `bastion/set-up-a-bastion` |
| de13 | Bastion | Wie begrenze ich anonyme Downloads an einer Bastion? | `bastion/limits-and-blocking` |
| de14 | signing | Wie signiere ich eine Ansible-Collection? | `formats/ansible-collections` |
| de15 | signing | Welche Repositories liefern nur verifizierte, signierte Artefakte aus? | `security/signatures` |

</details>

## The numbers

### Runtime

| Model | Loads and runs on the Go backend | Load | Card example |
|---|---|---|---|
| granite | Yes. GoMLX first tries one graph for dynamic shapes, fails to broadcast an attention mask (`axis #1 is dynamic for one operand … BinaryOp (Add)`), logs it once and retries with concrete shapes, which works | 0.6 to 0.8 s | 0.0000 off |
| Qwen3 (medialab-sciencespo export) | Yes | 0.6 to 0.8 s | 0.0000 off |
| Qwen3 (onnx-community export, the most downloaded) | **No**: it is a decoder export with a key-value cache; hugot's feature extraction refuses its inputs: `unsupported text input rank 4 for past_key_values.0.key` | — | — |

### One query on one CPU

`GOMAXPROCS=1`, 54 queries; granite's average 14.4 tokens, Qwen3's 33.1 (its instruction prefix is about 20 of them). The second run
measured each query's CPU time too; the first run's process got 0.6 to 0.96 of its CPU, so its wall times are the contended ones.

| Model | Build | Wall median | Wall p95 | CPU median | CPU p95 | First query (compiles) | Model load | Peak RSS | Load before → after |
|---|---|---|---|---|---|---|---|---|---|
| granite | `GOEXPERIMENT=simd` | 33.6 ms | 47.5 ms | 33.4 ms | 39.5 ms | 179 ms | 0.73 s | 1,315 MiB | 34.1 → 35.2 |
| granite | without | 217.2 ms | 231.6 ms | 217.0 ms | 225.1 ms | 263 ms | 0.65 s | 1,314 MiB | 35.2 → 28.6 |
| Qwen3 | `GOEXPERIMENT=simd` | 495.8 ms | 577.1 ms | 489.0 ms | 571.2 ms | 1.36 s | 0.67 s | 4,794 MiB | 28.6 → 21.6 |
| Qwen3 | without | 4,684 ms | 8,483 ms | 3,539 ms | 4,293 ms | 4.45 s | 0.67 s | 4,722 MiB | 21.6 → 57.7 |

<details>
<summary>The first run (wall time only)</summary>

| Model | Build | Wall median | Wall p95 | CPU/wall | Load before → after |
|---|---|---|---|---|---|
| granite | without | 301.1 ms | 775.8 ms | 0.62 | 34.4 → 43.6 |
| granite | `GOEXPERIMENT=simd` | 33.7 ms | 121.6 ms | 0.70 | 43.6 → 40.8 |
| Qwen3 | without | 3,499.7 ms | 4,536.6 ms | 0.96 | 40.8 → 22.9 |
| Qwen3 | `GOEXPERIMENT=simd` | 567.0 ms | 802.2 ms | 0.87 | 22.9 → 35.6 |

</details>

`GOEXPERIMENT=simd` builds with this toolchain and makes a query 6.5 (granite) to 7 (Qwen3) times cheaper: only with it does the Go
backend build its SIMD and assembly kernels (`gomlx/compute`'s README). The peak RSS is about three (granite: 390 MB of fp32 weights)
and two (Qwen3: 2.4 GB) times the ONNX file.

### Index time

| Model | Chunks | Tokens | Wall, 20 cores | CPU time | Tokens per second | Peak RSS | Load before → after |
|---|---|---|---|---|---|---|---|
| granite | 1,174 | 242,981 (12 truncated at 512, longest 601) | 75.3 s | 372.6 s | 3,227 | 2,253 MiB | 29.6 → 43.0 |
| Qwen3 | 1,174 | 244,941 (14 truncated, longest 618) | 365.0 s | 3,551.8 s | 671 | 7,964 MiB | 40.4 → 45.6 |

Derived, not run: a 4-core runner. The 20-thread runs above spent 372.6 s (granite) and 3,551.8 s (Qwen3) of CPU. A run of granite
with `GOMAXPROCS=4` on this machine spent 340.4 s of CPU in 167.9 s of wall time at a load of 58 → 55, so it got about two of its four
CPUs. On four uncontended cores as fast as these, granite takes about 340 s / 4 ≈ **1.5 minutes** and Qwen3 about 3,552 s × 340/373 / 4
≈ **13.5 minutes**, before any loss to imperfect scaling.

### Hit quality

The baseline lexical AND finds a page for 5 of 30 questions: `websearch_to_tsquery` requires every lexeme of a question in one
chunk. The manual is English only, so a German question meets the `'english'` lexemes only through product words (NuGet, Bastion,
Docker Hub).

| Method | Language | n | hit@1 | hit@3 | hit@5 | MRR |
|---|---|---|---|---|---|---|
| lexical (websearch_to_tsquery, AND) | all | 30 | 0.17 | 0.17 | 0.17 | 0.167 |
| lexical (websearch_to_tsquery, AND) | de | 15 | 0.00 | 0.00 | 0.00 | 0.000 |
| lexical (websearch_to_tsquery, AND) | en | 15 | 0.33 | 0.33 | 0.33 | 0.333 |
| lexical (the same lexemes, OR) | all | 30 | 0.07 | 0.47 | 0.63 | 0.308 |
| lexical (the same lexemes, OR) | de | 15 | 0.00 | 0.27 | 0.33 | 0.167 |
| lexical (the same lexemes, OR) | en | 15 | 0.13 | 0.67 | 0.93 | 0.450 |
| granite | all | 30 | 0.67 | 0.93 | 1.00 | 0.786 |
| granite | de | 15 | 0.60 | 0.87 | 1.00 | 0.727 |
| granite | en | 15 | 0.73 | 1.00 | 1.00 | 0.844 |
| granite + lexical AND (RRF) | all | 30 | 0.57 | 0.90 | 0.97 | 0.719 |
| granite + lexical AND (RRF) | de | 15 | 0.60 | 0.87 | 1.00 | 0.727 |
| granite + lexical AND (RRF) | en | 15 | 0.53 | 0.93 | 0.93 | 0.711 |
| granite + lexical OR (RRF) | all | 30 | 0.60 | 0.80 | 0.93 | 0.723 |
| granite + lexical OR (RRF) | de | 15 | 0.60 | 0.67 | 0.87 | 0.699 |
| granite + lexical OR (RRF) | en | 15 | 0.60 | 0.93 | 1.00 | 0.747 |
| qwen3 | all | 30 | 0.70 | 0.90 | 1.00 | 0.814 |
| qwen3 | de | 15 | 0.73 | 0.93 | 1.00 | 0.839 |
| qwen3 | en | 15 | 0.67 | 0.87 | 1.00 | 0.789 |
| qwen3 + lexical AND (RRF) | all | 30 | 0.60 | 0.87 | 0.97 | 0.746 |
| qwen3 + lexical AND (RRF) | de | 15 | 0.73 | 0.93 | 1.00 | 0.839 |
| qwen3 + lexical AND (RRF) | en | 15 | 0.47 | 0.80 | 0.93 | 0.654 |
| qwen3 + lexical OR (RRF) | all | 30 | 0.57 | 0.80 | 0.90 | 0.718 |
| qwen3 + lexical OR (RRF) | de | 15 | 0.53 | 0.73 | 0.80 | 0.683 |
| qwen3 + lexical OR (RRF) | en | 15 | 0.60 | 0.87 | 1.00 | 0.752 |

<details>
<summary>Each question's rank of its first expected page</summary>

0: not among the pages of the top 50 chunks.

| Question | lexical (websearch_to_tsquery, AND) | lexical (the same lexemes, OR) | granite | granite + lexical AND (RRF) | granite + lexical OR (RRF) | qwen3 | qwen3 + lexical AND (RRF) | qwen3 + lexical OR (RRF) |
|---|---|---|---|---|---|---|---|---|
| en01 | 0 | 3 | 3 | 6 | 1 | 4 | 7 | 1 |
| en02 | 1 | 2 | 1 | 1 | 1 | 1 | 1 | 1 |
| en03 | 0 | 2 | 1 | 3 | 1 | 1 | 3 | 1 |
| en04 | 1 | 4 | 2 | 1 | 2 | 2 | 1 | 2 |
| en05 | 0 | 4 | 2 | 2 | 3 | 4 | 4 | 3 |
| en06 | 1 | 2 | 1 | 1 | 1 | 1 | 1 | 1 |
| en07 | 1 | 2 | 1 | 1 | 1 | 1 | 1 | 1 |
| en08 | 1 | 2 | 1 | 1 | 1 | 1 | 1 | 1 |
| en09 | 0 | 3 | 1 | 2 | 3 | 1 | 2 | 1 |
| en10 | 0 | 4 | 1 | 1 | 2 | 2 | 2 | 2 |
| en11 | 0 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
| en12 | 0 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
| en13 | 0 | 4 | 3 | 3 | 3 | 3 | 3 | 4 |
| en14 | 0 | 13 | 1 | 3 | 5 | 1 | 4 | 5 |
| en15 | 0 | 2 | 1 | 2 | 1 | 1 | 2 | 2 |
| de01 | 0 | 0 | 5 | 5 | 8 | 4 | 4 | 6 |
| de02 | 0 | 3 | 1 | 1 | 1 | 1 | 1 | 2 |
| de03 | 0 | 2 | 3 | 3 | 1 | 1 | 1 | 1 |
| de04 | 0 | 0 | 1 | 1 | 1 | 1 | 1 | 1 |
| de05 | 0 | 7 | 1 | 1 | 5 | 1 | 1 | 6 |
| de06 | 0 | 0 | 1 | 1 | 1 | 1 | 1 | 1 |
| de07 | 0 | 2 | 1 | 1 | 1 | 1 | 1 | 1 |
| de08 | 0 | 0 | 1 | 1 | 1 | 1 | 1 | 1 |
| de09 | 0 | 2 | 2 | 2 | 1 | 3 | 3 | 1 |
| de10 | 0 | 6 | 3 | 3 | 4 | 1 | 1 | 2 |
| de11 | 0 | 0 | 1 | 1 | 1 | 1 | 1 | 1 |
| de12 | 0 | 4 | 3 | 3 | 2 | 2 | 2 | 2 |
| de13 | 0 | 9 | 5 | 5 | 4 | 2 | 2 | 4 |
| de14 | 0 | 0 | 1 | 1 | 1 | 1 | 1 | 1 |
| de15 | 0 | 0 | 1 | 1 | 6 | 1 | 1 | 6 |

</details>

## The decision

**granite on hugot's pure Go backend, no TEI fallback.** Both models run in pure Go and find an expected page in the top five for
every question, German included, with Qwen3 ahead by one question at hit@1 (a difference 30 questions cannot tell from noise); granite
answers a query in 33 ms on one CPU against Qwen3's 489 ms, embeds the manual with a tenth of the CPU time and needs about a
quarter of the memory (1.3 against 4.8 GiB), so the docs-search pod stays small and the release's index build stays at a couple of minutes.

For AG-3, from the same numbers: reciprocal rank fusion with the lexical ranking made both models worse on these questions (granite's
MRR 0.79 → 0.72), above all in German, where the English `tsvector` contributes noise. Decision 4's hybrid search is still worth its
`tsvector` for exact names (keys, error codes, configuration keys) that these questions do not ask about; the fusion should be weighted
towards the vectors or used only when the lexical query matches, and measured again with such questions.

## What this does not cover

- **Linux and amd64.** Only darwin/arm64 (NEON kernels; the M1 has no SME) was measured. The release runner and the nodes the
  docs-search pod will run on run Linux, their architecture was not checked here; on amd64 the Go backend uses its AVX2 and AVX-512
  kernels. Per-core speeds will differ; that the ratio between the models holds there is expected, not measured.
- **The 4-core runner** is derived from CPU time, not run: CPU time divided by 4 assumes perfect scaling (a lower bound for the wall
  time) on cores as fast as an M1 Ultra's.
- **One CPU without contention.** The machine's load never fell below 21 on 20 cores; the CPU time per query stands for the cost on a
  CPU of its own, the wall time is what a contended CPU gave.
- **pgvector and PostgreSQL 15+.** The vectors were searched exactly in process with float32; pgvector's `halfvec` (the plan's choice)
  rounds them to 16 bits, which can swap near ties, and an HNSW index, which 1,174 rows do not need, could miss neighbours. PostgreSQL 14
  stood in for the 15+ pgvector 1.0 requires; that `websearch_to_tsquery` and `ts_rank_cd` rank alike there was not checked.
- **Quantised models.** Only fp32 graphs ran; granite's `model_quint8_avx2.onnx` and Qwen3's int8 exports were not tried.
- **A larger question set.** 30 questions separate lexical from vector search clearly, not granite from Qwen3.

## Notes for AG-3

- hugot resolves an ONNX graph's external data against the model's directory, not the graph's: a graph with `model.onnx_data` lies at
  the directory's root (Qwen3; granite has none).
- `NewGoSession` links `github.com/gomlx/compute-cuda` (through purego, no cgo; inert without a GPU) and the Hub downloader; hugot's
  build tag `NODOWNLOAD` drops the downloader.
- The feature extraction pipeline mean-pools; granite needs CLS and Qwen3 last-token pooling, so the binary pools `RunRaw`'s token
  states itself, as [model.go](model.go) does, and caps the tokenizer at the largest sequence bucket (`Tokenizer.MaxAllowedTokens`).

## Licences

| Part | Licence |
|---|---|
| granite-embedding-97m-multilingual-r2 | Apache-2.0 (its card and `LICENSE`) |
| Qwen3-Embedding-0.6B and the medialab-sciencespo export | Apache-2.0 (both cards) |
| hugot v0.9.1 | Apache-2.0 |
| GoMLX: `gomlx`, `compute`, `compute-onnx`, `compute-cuda`, `onnx-gomlx`, `go-huggingface`, `go-xla` | Apache-2.0 |
| `eliben/go-sentencepiece`, `ebitengine/purego` | Apache-2.0 |
| `microsoft/onnxruntime/go`, `knights-analytics/ortgenai` (in the module graph, not linked by the Go session) | MIT |
| goldmark, pgx (already in the product's `go.mod`) | MIT |

## Run it

```shell
hack/docs-search-measure/run.sh /path/to/scratch   # downloads about 2.8 GB once; about 25 minutes on a loaded 20-core machine
```

[run.sh](run.sh) downloads the models at the commits above (ONNX and tokenizer JSON only, each into a new empty directory), builds
with and without `GOEXPERIMENT=simd`, runs the probe, the latency, the index and the evaluation against a throwaway PostgreSQL, and
writes nothing into the checkout.
