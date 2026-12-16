# The assistant's server half

The setting of the model endpoint, the turn endpoint, the loop on openai-go and its one dispatch point, the daily limits and the client
of the manual's search ([spec/agent.md](../spec/agent.md) R-AGENT-001 to R-AGENT-009, R-AGENT-020; the trust boundaries in
[security/agent.md](../security/agent.md)). The tool registry is a seam AG-8 fills; the panel in the browser is AG-9's.

## A turn

```mermaid
sequenceDiagram
  participant B as Browser (session)
  participant H as CreateAgentTurn (api/v1)
  participant R as agent.Runner
  participant M as Model endpoint
  participant A as API router (in process)
  B->>H: POST /api/v1/agent/turns {messages, view}
  H->>H: session only, CheckHistory
  H->>R: Admit: setting on? day's budget? no turn of the user running? (agent_usage upsert, agent_turn claim, one transaction)
  H-->>B: 200 text/event-stream
  loop at most 10 calls, 120 s
    R->>M: chat completion, streamed, tools of the registry
    M-->>R: text pieces, tool calls
    R-->>B: text, usage
    R->>R: dispatch each tool call
    alt read tool
      R->>A: GET with the turn's request context
      A-->>R: the answer this session gets, cut at 32 KiB
    else ui_state
      R->>R: answer from the turn's view
    else docs tool
      R->>R: MCP call at the docs address
    else ui_navigate, form_fill
      R-->>B: action, then done {awaiting: actions, messages}
    end
  end
  R-->>B: done {messages}
```

## Files

| File | Responsibility |
|---|---|
| [internal/agent/settings.go](../../internal/agent/settings.go) | The singleton `agent_settings`: `Get`, `Update` (merge patch, revision, audit), the endpoint rule, the key sealed under `agent_settings.api_key` or a reference bound to the endpoint's host, `Connection` for a turn, `TestKey` for the endpoint test |
| [internal/agent/usage.go](../../internal/agent/usage.go) | `Usage.Admit` (one upsert that admits only under both budgets, `429 agent_limit_reached` with `Retry-After` at UTC midnight; then the claim of the user's one running turn in `agent_turn`, `409 agent_turn_running` while another holds it, the admission rolled back), `Usage.Charge` (tokens and tool calls of one call) and `Usage.Release` (the claim's end) |
| [internal/agent/history.go](../../internal/agent/history.go) | The history in the chat completion form, its checks (`400 malformed_request` at the message's pointer) and its translation to openai-go's parameters |
| [internal/agent/loop.go](../../internal/agent/loop.go) | `Runner`: `Admit`, `Run`, the stream's accumulation, `dispatch` (the one place a tool runs), the charge after each call |
| [internal/agent/model.go](../../internal/agent/model.go) | `endpointDoer`: the key as Bearer on the endpoint's origin only, the byte counter; `TestEndpoint`: the list of models and its verdict |
| [internal/agent/docs.go](../../internal/agent/docs.go) | `Docs`, the interface of the manual's search; `MCPDocs`, its go-sdk client, one stateless session per call; `ClientFor`, which sends the configured address alone on the client of `agent.docs_search_ca_file` |
| [internal/agent/events.go](../../internal/agent/events.go) | `Sink` and the server-sent events writer |
| [internal/agent/metrics.go](../../internal/agent/metrics.go) | `quader_agent_turns_total`, `quader_agent_tokens_total`, `quader_agent_tool_calls_total` |
| [internal/agent/reseal.go](../../internal/agent/reseal.go) | The key's part of `secrets-reencrypt` |
| [internal/agent/tools/tools.go](../../internal/agent/tools/tools.go) | The registry seam: `Read`, `View`, `Action`, `Docs` tools with compiled schemas; `Default()` holds the UI tools and two read tools |
| [internal/api/v1/agent_api.go](../../internal/api/v1/agent_api.go) | The five operations; `agentReader`, which serves a read tool's `GET` through the router; `agentSink`, which renders an error event as the request's problem |
| [internal/app/wire_agent.go](../../internal/app/wire_agent.go) | The store, the usage, the runner; `agentClients`: the `agent_model` and `docs_search` clients of the outbound factory, and with `agent.docs_search_ca_file` a `docs_search` client of its own on a trust store of that bundle alone (`TrustStore`, `WithRootCAs`) |
| [web/src/app/features/settings/agent-settings.ts](../../web/src/app/features/settings/agent-settings.ts) | **Admin area › Settings › Assistant**, its draft in `agent-settings-model.ts` |
| [test/agentstub/stub.go](../../test/agentstub/stub.go) | An OpenAI-compatible server for tests: scripted replies, streamed in pieces, tool calls split across chunks, `reasoning_content`, usage or none, an error status |

## Rules the code keeps

- **One dispatch point.** Every tool call goes through `Runner.dispatch`; a name the registry does not hold or arguments its schema
  refuses are a tool error to the model, and the turn goes on.
- **No content leaves the turn.** Nothing of a message, a tool's arguments or its result is logged, stored, put in a span or a metric
  label; `callError` never carries the endpoint's body. `agent_usage` holds counts only, `agent_turn` a turn's id and time.
- **A user's turns run one at a time** (Q-AGENT-33). `Run` ends the claim through `turnState.release` before the first `action`, before
  `done` and before `error`, so the browser's next turn, sent after these, finds it ended; a deferred call ends it when the browser went
  away. A claim its replica never ends lapses at `claimFor` (the turn's 120 s and 30 s), by the database's clock.
- **The key is Quader's.** openai-go gets no API key and no environment: `openai.NewChatCompletionService` with `option.WithBaseURL`,
  `option.WithHTTPClient(endpointDoer)` and no retries; the doer adds `Authorization` only for the endpoint's origin and the outbound
  client follows no redirect (`agent.NoRedirect`).
- **The docs search's CA is its address's alone** (Q-AGENT-45). `agent.docs_search_ca_file` goes into one trust store, built in
  `agentClients` and handed to one client, which `MCPDocs.ClientFor` uses for exactly `agent.docs_search_url`. Never add the bundle to
  `proxy.outbound.tls.ca_files` or give its store to another client: every outbound connection would then trust the cluster's issuer.
- **Read tools are API requests.** `agentReader` builds a `GET` from the tool's path with each path argument escaped as one segment and
  the rest as the query, and serves it with the turn's context, so `x-quader-permission` decides for the session.

## Tests

| Tier | Where | Run time | Data |
|---|---|---|---|
| Unit | `go test ./internal/agent/...` against the stub | about 0.6 s | bytes to 40 KiB (the cut test) |
| Unit | `TestR_AGENT_020_TheDocsSearchCA*` of `internal/app` (two CAs, two TLS servers of the test, every purpose's client) and `internal/config` | about 0.05 s | bytes |
| Integration `agent` | `test/integration/run.sh ./test/integration/agent/` | about 8 s (one stack, one replica, and a pool of the test's own that stands in for a second replica) | kilobytes |
| Web | `agent-settings.spec.ts` | under a second | none |
| Render | `admin-assistant`, `admin-assistant-read` | seconds of a render leg | the seed's one setting |

No model runs in a test: the stub answers what each test scripts, and the docs tool's integration test stands an MCP server of its own
in for `docs-search`.
