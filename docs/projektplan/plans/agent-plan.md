# AG · The agent harness: a chat in Quader that prepares what the user saves, and the manual's search for every agent

> **State (2026-12-16):** AG-1 (the measurement: granite on hugot's pure Go backend, [Q-AGENT-14](../../spec/agent.md#q-agent-14--the-embedding-model-and-its-runtime))
> and AG-2 (the spec [agent.md](../../spec/agent.md) and the security page) have landed; nothing of the feature is built. Worked out with
> the owner in an interview on 2026-12-14 ("Es soll also ausgearbeitet aber nicht bearbeitet werden"). Thirteen decisions, seven packages
> left. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-14 against `main` plus the landing chains 17 to 19 (`ab09fe793`). Marks: **[V]** read in
this repository's code, a dependency's module code or a page named beside it; **[I]** computed or inferred. Builder-days and the seconds
of tests to come are estimates [I].

## The owner's request

"Ich möchte für quader und quader-docs eine Agent Harness aufbauen, darüber soll der Nutzer Informationen über die Konfiguration seiner
Clients passend zu den verfügbaren Projekten, wie man Projekte aufbaut um bestimmte Inhalte abzubilden, eben alles Infos und Aktionen rund
um quader. Die UI von Quader und quader-docs sollen dazu auch einen MCP Endpunkt bekommen über den der View von einem Agent auf relevante
Inhalte umgestellt werden kann. Der Agent soll also in der Lage sein, beim erzeugen von Projekten zu helfen, so dass der User dann ggf nur
auf Create klicken muss weil der Agent beim ausfüllen der relevanten Felder maßgeblich unterstützt hat. Aus den quader-docs soll ein RAG
erzeugt werden, wenn nichts dagegen spricht gerne über eine postgres Instanz. Cool, wäre es aber such wenn wir einen zentralen RAG auch für
fremde Agent Clients anbieten könnten, der über das Internet erreichbar wäre und trotzdem über rate limits geschützt ist. […] Die Agent
Harness kann bei Cogpit als Referenz / Startpunkt bezogen werden." (the owner, 2026-12-14)

## The shape

```mermaid
flowchart LR
  subgraph browser["The user's browser (signed in)"]
    PANEL["chat panel<br/>history in local storage"]
    VIEWS["Quader's views and forms<br/>(navigated and filled, never saved)"]
  end
  subgraph inst["A Quader installation"]
    API["agent turn endpoint<br/>the loop on openai-go v4"]
    TOOLS["tool registry: views, forms (schemas from openapi.yaml),<br/>read operations with the user's rights"]
  end
  MODEL["the model endpoint the instance<br/>administrator enters (OpenAI-compatible)"]
  subgraph ds["docs-search pod (started on request, own Deployment)"]
    BIN["docs-search: hugot embeddings,<br/>hybrid search, MCP"]
    PG[("PostgreSQL + pgvector<br/>read-only, the release's manual")]
  end
  CENTRAL["quader-docs.guided-traffic.com/mcp<br/>the same chart, rate-limited, anonymous"]
  EXT["other agent clients"]
  PANEL -- "turn + history" --> API
  API <--> MODEL
  API --> TOOLS
  TOOLS -- "UI actions back to the browser" --> VIEWS
  TOOLS -- "search_docs, read_page" --> BIN
  BIN --> PG
  EXT --> CENTRAL
```

The user's click saves; the agent reads and prepares. The model endpoint sees what the tools return for this user, never a token value.

## The decisions

| # | Topic | Decision | The owner's words |
|---|---|---|---|
| 1 | The model | A chat built into Quader's UI, on the OpenAI-compatible endpoint the instance administrator enters; without one the feature is off. quader-docs gets no chat | "Option A" |
| 2 | What the agent may do | It reads and prepares; every write is the user's click. No write tool in this plan | "Agent liest und bereitet vor, Nutzer klickt" |
| 3 | External agents | No view control from outside: the tools are the embedded agent's only, in-process calls, no MCP endpoint on Quader and nothing agentic in the quader-docs UI. The manual's search may be public | "Option C, ich habe es mir überlegt. Der MCP steht nur dem eingebetteten Agent zur Verfügung." |
| 4 | Docs retrieval | A separate read-only PostgreSQL with pgvector whose content is released per release, started on request, never in an installation's operational database; hybrid search (`tsvector` beside the vectors) in it | "bei RAG denke ich an eine seperate ReadOnly Postgres bei der wir nur den Inhalt releasen und die auf Wunsch mitgestartet wird. Das wird nicht zu den Bewegungsdaten einer Installation gelegt" |
| 5 | Query embedding | The embedding model runs in the docs-search pod, pinned per release with the vectors; the pod never runs inside another workload | "Auf keinen Fall startet dieser Pod "irgendwo mit". Er läuft separat, seine cpu Zeit wird damit separat erfassbar" |
| 6 | Delivery | Images per release on the registry, not GitHub Pages (offline installations, digest and rollback, the owner's GitHub reduction of 2026-11-29); the vectorizer and PostgreSQL form one pod of two containers | "Ja gerne als separates Image. Der vectorisierer & die postgres dürfen aber wieder als ein Pod zusammengefasst werden." |
| 7 | Scope | Everything the UI can do: every view navigable, every form fillable, details and delete dialogs included; the user's click saves. A registry (views: route and state; forms: id and the schema from `api/openapi.yaml`) generates the tools; a test fails a view or form without an entry; token values never reach the model | "Option C mein bester" |
| 8 | Rule 1 | Narrowed to attribution: the agent feature names its model API and the embedding model it ships, with its licence, as any dependency ([rules.md](../rules.md#2--hard-rules) rule 1) | "Option a" |
| 9 | Code | Written new on libraries, not copied from Cogpit; Cogpit's design is the reference (one dispatch point for every tool call; "UI state is engine state": `ui_state`, `ui_navigate`) | "Option c, du sollst dich dazu aber erstmal umschauen welche Libs wir anbinden könnten." |
| 10 | Chat client | `github.com/openai/openai-go/v4` directly, the loop written in Quader | "openai-go v4 direkt, Schleife selbst schreiben" |
| 11 | Vectorizer | Quader's own Go binary `docs-search` with hugot's pure Go backend: it embeds the queries, serves the search and the public MCP endpoint, and embeds the manual at release time (one code and one model for index and query). AG-1 measured it on 2026-12-16: granite runs on it, the TEI fallback is not built ([Q-AGENT-14](../../spec/agent.md#q-agent-14--the-embedding-model-and-its-runtime)) | "Eigenes Go-Binary mit hugot, Messung als erster Schritt" |
| 12 | Conversations | In the browser only: local storage per user and instance, cleared at sign-out; each turn sends the history; the server keeps nothing and logs no content, only usage (tokens, tool calls) for a per-user limit. A forged history gains nothing: every tool runs with the user's rights | "Verlauf nur im Browser" |
| 13 | Central endpoint | `quader-docs.guided-traffic.com/mcp` (an ingress path rule to the docs-search pod) and `/llms.txt` at the site's root, served by the docs server; queries only in POST bodies, never in a URL | "A" |

Defaults stated in the interview and not objected to: the chat only for signed-in users; the public endpoint's limits are a token bucket
per client address (read from `X-Forwarded-For` of the trusted edge only, kept in memory, never logged), a global cap on concurrent
requests and caps on request and answer size; one chart, `quader-docs-search`, from Quader's release serves an installation and the
central deployment. Set here: an installation's agent searches its own docs-search pod when the chart starts it, or a URL its
administrator enters (the central endpoint, for example); nothing leaves an installation by default. The central endpoint serves the
newest release's manual, and every hit names its version.

## What exists today

- **The public manual** [V]: `cmd/quader-docs`, a stateless server with the documentation embedded, an image and the chart `quader-docs`
  per release (R-ARCH-039); `docs/manual/` holds 84 files, about 159,000 words (counted 2026-12-14). The owner's site
  `quader-docs.guided-traffic.com` runs it behind the external HAProxy (WAF, GeoIP to Europe and North America, no OAuth proxy); its
  privacy notice (`apps/quader-docs/app/cm-quader-docs-legal.yml` of his flux repository) says the search runs in the browser and the pods
  log no client address, while the edge logs each request line with the address for 168 hours. AG-6 changes the notice.
- **PostgreSQL** [V]: an installation requires `pg_trgm` only (migration 00214); pgvector is no contrib module, so it lives in the
  docs-search pod's own image, never as a requirement of the operational database.
- **Forms** [V]: the repository creation form (`web/src/app/features/repositories/repository-create.ts`) reads the format from its route
  and nothing else; no form can be filled from outside today.
- **Per-user state** [V]: `user_preferences` (R-API-021, revisioned) on the server; `web/src/app/core/storage.ts` in the browser.
- **Dependencies already in `go.mod`** [V]: pgx v5.11, kin-openapi (reads the schemas of `api/openapi.yaml`), goldmark (splits the manual).

## The libraries

| Layer | Library | Read in its code or on its page [V] |
|---|---|---|
| Chat client | `openai-go/v4` v4.7.0 (2026-12-12, Apache-2.0, Go 1.26) | `option.WithBaseURL`; `ChatCompletionAccumulator.JustFinishedToolCall` assembles streamed tool calls (`streamaccumulator.go`); a non-standard field such as `reasoning_content` through `ExtraFields`; a bearer key is sent over HTTP only to loopback, to any other host only over HTTPS (`internal/requestconfig/credential_transport.go`); the root package imports `gjson`, `sjson` and `coder/websocket` only, the AWS and Azure modules only its `bedrock/` and `azure/` packages |
| Embeddings | `knights-analytics/hugot` v0.9.1 (Apache-2.0) | pure Go backend on GoMLX, no cgo; a `featureExtraction` pipeline; "GOEXPERIMENT=simd gives this backend a significant performance boost", no numbers |
| Models | `ibm-granite/granite-embedding-97m-multilingual-r2` (default); `Qwen/Qwen3-Embedding-0.6B` (compared) | granite: Apache-2.0, ModernBERT, 384 dimensions, 32,768 tokens, German among its 52 enhanced languages, ONNX files shipped. Qwen3: Apache-2.0, 0.6B, 1,024 dimensions (32 to 1,024), 32k tokens, a query needs an instruction prefix |
| Vector store | pgvector 1.0.0 (PostgreSQL 15+); `pgvector/pgvector-go` (MIT) | pgx, `halfvec` |
| MCP | `modelcontextprotocol/go-sdk` (Cogpit pins v1.8.0) | streamable HTTP, a stateless mode |
| Fallback runtime | `huggingface/text-embeddings-inference` `cpu-1.10` (Apache-2.0) | ModernBERT and Qwen3 among its architectures |

Not taken: Genkit Go v1.15.0 (its OpenAI-compatible plugin sits on `openai-go` v1.8.2 and MCP on `mark3labs/mcp-go`, its Agents API is a
preview), Eino (pre-1.0, a graph framework for a loop that needs none), LangChainGo and `go-openai` (maintenance disputed, unofficial).
Ollama runs no ModernBERT.

A consequence for the manual: a model endpoint that takes a key speaks HTTPS unless it is on loopback.

## Packages

| Package | What | Source | Where | Tests and their cost | Days | After |
|---|---|---|---|---|---|---|
| **AG-3** | The binary `docs-search` and the release's index: the manual split by headings (goldmark), embedded with granite as AG-1 chose ([Q-AGENT-14](../../spec/agent.md#q-agent-14--the-embedding-model-and-its-runtime)), the fusion's weights set first by AG-1's questions and questions with exact names (AG-1 measured an even fusion below the vectors alone), written with a `tsvector` into PostgreSQL with pgvector; the search ranks both by reciprocal rank fusion and answers `search_docs` (page, heading, anchor, snippet, version) and `read_page`; the release builds the database image with the data and the binary's image with the model's files | decisions 4 to 6, 11 | `cmd/quader-docs-search/` (new), `internal/docssearch/` (new), the release workflow | unit: splitting, fusion (milliseconds); integration area `docssearch`: a ten-page manual indexed and searched (seconds, kilobytes) | 3 | AG-1, AG-2 |
| **AG-4** | The chart `quader-docs-search`: one Deployment of two containers, a read-only root file system, PostgreSQL in read-only mode, a network policy, its own resources; Quader's chart starts it on request (`docsSearch.enabled`) as its own Deployment; the release publishes images and chart | decisions 5, 6 | `deploy/helm/quader-docs-search/` (new), `deploy/helm/quader/`, the release workflow | chart: render and schema cases (about 0.5 s) | 2 | AG-3 |
| **AG-5** | The public endpoint: MCP over streamable HTTP, stateless, with `search_docs` and `read_page`; the limits (decision 13's defaults); `llms.txt` built with the manual and served by `quader-docs` at its root; the `quader-docs` chart's ingress path rule `/mcp` to the docs-search Service | decisions 3, 13 | `internal/docssearch/`, `cmd/quader-docs/`, `deploy/helm/quader-docs/` | unit: the limiter (milliseconds); integration `docssearch`: an MCP client's search and a refused burst (seconds) | 2 | AG-3 |
| **AG-6** | The owner's central deployment: the HelmRelease of `quader-docs-search` and the path rule beside `quader-docs`, the privacy notice changed to the server-side search; committed and pushed in his flux repository by the development agent (the owner, 2026-12-14: "AG-6 darfst du in apps/quader-docs committen"), the rollout watched read-only | decision 13 | his flux repository `apps/quader-docs` | the chart rendered with his values | 0.5 | AG-4, AG-5 |
| **AG-7** | The agent's server half: the instance setting of the model endpoint (URL, model, key as a stored secret, off without one) in the admin area; a turn endpoint that streams (server-sent events) and runs the loop on `openai-go` v4: read tools run on the server with the user's rights, UI tools end the turn as actions for the browser, whose results come back with the next turn's history; a per-user limit of turns and tokens; usage counted, no content logged; the docs tool on the installation's docs-search pod or the URL its administrator enters | decisions 1, 2, 10, 12 | `internal/agent/` (new), the API's handlers, `api/openapi.yaml`, the admin settings | a stub of an OpenAI-compatible server under `test/` (scripted streams, tool calls, `reasoning_content`); unit: the loop against it (milliseconds); integration area `agent`: a read tool for a user without the permission returns nothing, a UI action's round trip, no token value in any body the stub received, the limit (seconds, bytes) | 3 | AG-2 |
| **AG-8** | The tool registry: every view (route and state) and every form (id and its schema from `api/openapi.yaml` through kin-openapi) as entries; `ui_state` (what the user sees), `ui_navigate`, `form_fill` (fills, never submits), the read operations the views use; secret fields (`writeOnly`, a token or password format) never filled and never returned; a test fails a view or form without an entry | decision 7 | `internal/agent/tools/`, `web/src/app/core/` (the view and form registry) | unit: the generation and the completeness check (milliseconds); web unit tests of the registry | 3 | AG-2 |
| **AG-9** | The chat panel: one button in the top bar opens a side panel; the answer streams; every wait shows `<quader-loading>` (R-UI-217); the history in local storage per user and instance, cleared at sign-out; each form takes a fill through the registry and marks the fields the agent set until the user changes or saves them; simple by default (no settings in the panel); renders in both schemes, wide and narrow, German included | decisions 1, 2, 7, 12 | `web/src/app/features/agent/` (new), the forms' fill hook, the manual's page of the assistant | web unit tests; render states: the panel empty, streaming, with a filled creation form (about 6 states) | 4 | AG-7, AG-8 |
| **AG-10** | Who may use the assistant and what each used (the owner, 2026-12-16, [decisions.md](../decisions.md)): the switch for every signed-in user, allow and deny lists of users and groups, the anonymous switch with an anonymous reader's rights and its own limits (per client address, a shared daily budget); `agent_usage` with prompt and completion tokens apart, kept for the setting's retention; the admin area's usage per user and period and its API | the owner's 2026-12-16 points 1 to 3 | `internal/agent/` (settings, usage, admission), the migration `00292_agent.sql` (changed in place before it lands), `internal/api/v1/agent_api.go`, the admin area's assistant settings and a usage screen | unit: the access rule and the counters; integration `agent`: a denied user, an anonymous turn with public reads only, the usage read (seconds, bytes); renders of the settings and the usage screen | 3 | AG-7, AG-8 |
| **AG-11** | The view the assistant answers in (the owner, 2026-12-16, point 4): each turn's view in the model's context without a tool call, in words (the page's title, the project, repository or package, the open dialog and form) with the pages opened since the previous turn; the panel for anonymous callers when AG-10 lets them in | the owner's 2026-12-16 point 4 | `internal/agent/loop.go` (the turn's context), `web/src/app/features/agent/` (the trail of views) | unit: the context a view gives; web unit tests of the trail; an integration turn whose stub sees the view | 1 | AG-9, AG-10 |

Builder-days [I]: 21. Order: AG-1 and AG-2 have landed; AG-3, AG-7 and AG-8 at once; then AG-4 and AG-5; then AG-9 and AG-6. AG-7 and
AG-8 share `internal/agent/`: AG-7 owns the loop and the endpoint, AG-8 the registry below `tools/`. Every package updates the spec,
developer, security and manual pages its change reaches in the same change.

## The tests and what they cost in CI

No format adds anything: the registry's entries of a format's forms come from `api/openapi.yaml`, held by one unit test for all of them.
No model runs in CI: the loop is tested against the stub. New: one integration area `docssearch` (a ten-page manual, a few seconds [I])
and one area `agent` (one stack, a few seconds [I]); about 6 render states (about 30 s of a render leg [I]); chart cases under a second.
The release gains the index build of the manual: AG-1 measured 373 s of CPU for granite, about a minute and a half on four cores
(derived, not run on a runner); it is built once per release, never per push.

## Questions for the owner

None open.
