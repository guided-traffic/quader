# The agent: a chat that prepares, and the manual's search

Status: specified on 2026-12-16. Built: the manual's index and search (AG-3: R-AGENT-016 to R-AGENT-018), the docs-search pod (AG-4:
R-AGENT-019), the public endpoint with its limits (AG-5: R-AGENT-021 to R-AGENT-023), the server half of the chat (AG-7: R-AGENT-001
to R-AGENT-003, R-AGENT-006, R-AGENT-007, R-AGENT-009, R-AGENT-020), the tool registry (AG-8: R-AGENT-004, R-AGENT-005, R-AGENT-010
to R-AGENT-012), the panel (AG-9: R-AGENT-008, R-AGENT-013, R-AGENT-015), who may use it and what each user used (AG-10: R-AGENT-001,
R-AGENT-002, R-AGENT-009), the view each turn answers in with the panel for visitors (AG-11: R-AGENT-002, R-AGENT-013) and every
form's fill (AG-12: R-AGENT-011, R-AGENT-014); the plan
([agent-plan.md](../projektplan/plans/agent-plan.md)) is built whole, and each requirement names its package. Q-AGENT-1 to Q-AGENT-13
are the owner's decisions of 2026-12-14, Q-AGENT-14 is decided by the measurement AG-1, Q-AGENT-15 to Q-AGENT-36, Q-AGENT-39 to
Q-AGENT-43, Q-AGENT-45, Q-AGENT-47 to Q-AGENT-50, Q-AGENT-53 to Q-AGENT-56, Q-AGENT-58 to Q-AGENT-61 and Q-AGENT-65 are the development agent's.
The trust boundaries are [security/agent.md](../security/agent.md).

The owner, 2026-12-14: "Ich möchte für quader und quader-docs eine Agent Harness aufbauen, darüber soll der Nutzer Informationen über
die Konfiguration seiner Clients passend zu den verfügbaren Projekten, wie man Projekte aufbaut um bestimmte Inhalte abzubilden, eben
alles Infos und Aktionen rund um quader. Die UI von Quader und quader-docs sollen dazu auch einen MCP Endpunkt bekommen über den der
View von einem Agent auf relevante Inhalte umgestellt werden kann. Der Agent soll also in der Lage sein, beim erzeugen von Projekten zu
helfen, so dass der User dann ggf nur auf Create klicken muss weil der Agent beim ausfüllen der relevanten Felder maßgeblich
unterstützt hat. Aus den quader-docs soll ein RAG erzeugt werden, wenn nichts dagegen spricht gerne über eine postgres Instanz. Cool,
wäre es aber such wenn wir einen zentralen RAG auch für fremde Agent Clients anbieten könnten, der über das Internet erreichbar wäre und
trotzdem über rate limits geschützt ist. […] Die Agent Harness kann bei Cogpit als Referenz / Startpunkt bezogen werden."

This page specifies:

- **the chat**: a signed-in user asks in a panel of Quader's UI; the agent answers, reads with the user's rights and prepares views
  and forms; the user's click saves (R-AGENT-001 to R-AGENT-009);
- **the tool registry**: every view and every form of the UI, the API's read operations, nothing that writes (R-AGENT-010 to
  R-AGENT-012);
- **the panel** in the UI (R-AGENT-013 to R-AGENT-015);
- **the manual's search**: the binary `docs-search` over a read-only PostgreSQL with pgvector that each release fills, hybrid search,
  the pod an installation starts on request (R-AGENT-016 to R-AGENT-020);
- **the central endpoint**: the same search as a public MCP server with abuse limits, and `llms.txt` (R-AGENT-021 to R-AGENT-023).

| Topic | Owner |
|---|---|
| The management API's conventions, CSRF, the settings index | [api-and-ui.md](api-and-ui.md) R-API-006, R-API-037 |
| Stored secrets sealed with the key ring | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-033 |
| The outbound clients and their address policy | [security/egress.md](../security/egress.md) |
| The public documentation site `quader-docs` | [architecture.md](architecture.md) R-ARCH-039 |
| Secrets in the browser; the spinner; simple by default | [api-and-ui.md](api-and-ui.md) R-UI-043, R-UI-217, R-UI-067 |

## The shape

```mermaid
flowchart LR
  subgraph browser["The user's browser (signed in)"]
    PANEL["chat panel<br/>history in local storage"]
    VIEWS["Quader's views and forms<br/>(navigated and filled, never saved)"]
  end
  subgraph inst["A Quader installation (role api)"]
    API["POST /api/v1/agent/turns<br/>the loop on openai-go v4"]
    TOOLS["one dispatch point: UI tools,<br/>read tools with the user's rights"]
  end
  MODEL["the model endpoint the instance<br/>administrator enters (OpenAI-compatible)"]
  subgraph ds["docs-search pod (own Deployment)"]
    BIN["docs-search: embeddings,<br/>hybrid search, MCP"]
    PG[("PostgreSQL + pgvector<br/>the release's manual, read-only")]
  end
  CENTRAL["quader-docs.guided-traffic.com/mcp<br/>the same chart, rate-limited, anonymous"]
  EXT["other agent clients"]
  PANEL -- "turn: history + view state" --> API
  API <--> MODEL
  API --> TOOLS
  TOOLS -- "actions, carried out by the browser" --> VIEWS
  TOOLS -- "MCP: search_docs, read_page" --> BIN
  BIN --> PG
  EXT -- "MCP" --> CENTRAL
```

A turn that fills a form:

```mermaid
sequenceDiagram
  participant B as Browser (panel)
  participant A as Quader (role api)
  participant M as Model endpoint
  participant D as docs-search
  B->>A: POST /api/v1/agent/turns: history, view state
  A->>M: chat completion, streamed, with the tools
  M-->>A: tool call search_docs
  A->>D: MCP tools/call search_docs
  D-->>A: hits with page, anchor, version
  A->>M: tool result
  M-->>A: text, tool call form_fill
  A-->>B: events text, action form_fill, done (awaiting actions)
  B->>B: fills the form, marks the fields
  B->>A: POST /api/v1/agent/turns: history with the actions' results
  A-->>B: events text, done
  Note over B: the user reads the form and clicks Create: an ordinary API call
```

## Requirements

### R-AGENT-001 · The model endpoint and who may use the assistant are an instance setting, and without an endpoint the assistant is off
Priority: **P1** · Covers: quader-only

Built (package AG-7): the setting in [settings.go](../../internal/agent/settings.go) over the table `agent_settings` (migration
`00292_agent`), the operations in [agent_api.go](../../internal/api/v1/agent_api.go), the page **Admin area › Settings › Assistant** in
[agent-settings.ts](../../web/src/app/features/settings/agent-settings.ts). Tests: `TestR_AGENT_001_TheModelEndpointIsAnInstanceSetting`
(integration area `agent`), the unit tests `TestR_AGENT_001_*` of `internal/agent` and the web test `agent-settings.spec.ts`.
Built (package CT-1): the endpoint test in stages, `TestEndpoint` of [endpointcheck.go](../../internal/agent/endpointcheck.go) on the
stages of R-UI-288. Tests: `TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages` of `internal/agent`, the subtests `R-AGENT-001
R-UI-288 …` of `TestR_AGENT_001_TheModelEndpointIsAnInstanceSetting` (integration area `agent`), the `R-AGENT-001 R-UI-288` test of
`agent-settings.spec.ts`.
Built (package AG-10): who may use it, the switch and the lists in the table `agent_access` (migration `00293_agent_access`) and the rule `Decide` of
[access.go](../../internal/agent/access.go), checked by `Runner.Admit` of [loop.go](../../internal/agent/loop.go). Tests: the subtests
`R-AGENT-001` of `TestR_AGENT_001_R_AGENT_002_R_AGENT_009_WhoUsesTheAssistantAndWhatEachUsed` (integration area `agent`),
`TestR_AGENT_001_TheSwitchAndTheListsDecideWhoUsesTheAssistant` and the admissions of `internal/agent`, the web tests of
`agent-settings.spec.ts`.

- `GET` (`settings:read`) and `PATCH` (`settings:write`, `If-Match`, a JSON merge patch) `/api/v1/settings/agent` hold the model
  endpoint: `endpointUrl` (an OpenAI-compatible base URL), `model` (the name the endpoint takes), `apiKey` (a `SecretField`: sealed
  with the key ring or a `secretRef` bound to the endpoint's host, answered as `{"set": true}` or the reference, never returned), the
  docs search of R-AGENT-020 and the limits of R-AGENT-009. A change is audited as `settings.agent.changed` with the names of the
  changed fields, without the key; a session needs a recent sign-in for it ([api-and-ui.md](api-and-ui.md) R-API-007), and the form keeps
  its unsaved values but the key. Neither write is taken from a CI token. Of the system roles only `admin` holds `settings:write`;
  `security-admin` and `auditor` read the setting
  ([Q-AGENT-32](#q-agent-32--the-setting-is-read-with-settingsread-and-written-with-settingswrite)).
- The key goes to the endpoint's origin only, added by Quader's own client after the library's, and no redirect is followed; a sealed
  key is kept across a change of the endpoint only while its scheme, host and port stay (else 422 `value_needed`), a stored
  `secretRef` where its folder holds the new host (else 422 `credential_host`), and an endpoint removed takes its key with it ([Q-AGENT-28](#q-agent-28--the-key-goes-to-the-endpoints-origin-only-and-follows-no-redirect)).
- `endpointUrl` is `https`, or `http` to a loopback address; any other is refused `400 agent_endpoint_insecure`, with a key or without
  ([Q-AGENT-16](#q-agent-16--the-model-endpoint-speaks-https-or-http-to-loopback-with-a-key-or-without)).
- Without `endpointUrl` and `model` the assistant is off: `GET /api/v1/agent` answers `{"available": false, "allowed": false}`, the UI
  shows no button, to an administrator neither, and `POST /api/v1/agent/turns` answers `409 agent_off`. The owner, 2026-12-17, asked
  whether an administrator should see the button while it is off, the panel then naming the setting: "Ne, wir bleiben bei C, das passt
  schon." The setting is found in the admin area's settings, **Assistant**.
- Who may use it is part of the setting, `access`: `signedIn` (every signed-in user, `true` `# default`), `allow` and `deny` (users
  and groups, written as references `user:<name>` and `group:<name>`, stored by principal ID and answered with their names, at most
  1,000 each; a deleted principal leaves its list), and `anonymous` of R-AGENT-002. With `signedIn` on, every signed-in user except those
  the deny list names; with it off, only those the allow list names; on both lists, out. A user is named by the list where the user, or
  a group the authentication stage resolved for the request, is on it. The rule is checked at the admission of every turn, before the
  model is called, from PostgreSQL on whichever replica takes it: a caller it keeps out is refused `403 agent_not_allowed` and counts
  nothing ([Q-AGENT-54](#q-agent-54--who-may-use-the-assistant-a-switch-and-two-lists-of-users-and-groups)).

  ```mermaid
  flowchart LR
    C[caller] --> A{signed in?}
    A -- no --> V{access.anonymous and an endpoint that admits anonymous?}
    V -- yes --> Y[turn, as anonymous]
    V -- no --> N[403 agent_not_allowed]
    A -- yes --> D{on deny, or a group of it?}
    D -- yes --> N
    D -- no --> S{signedIn, or on allow, or a group of it?}
    S -- yes --> T[turn]
    S -- no --> N
  ```

- `GET /api/v1/agent` answers every caller, signed in or not, `{"available", "allowed"}`: whether the assistant is on, and whether the
  caller may take a turn by that rule, `false` for a token; nothing of the endpoint
  ([Q-API-593](api-and-ui.md#q-api-593--the-assistants-status-says-whether-the-caller-may-use-it-and-answers-every-caller),
  [Q-AGENT-60](#q-agent-60--the-panel-names-the-service-the-questions-go-to-a-name-of-the-setting-the-endpoints-host-by-default)).
- The connection to the endpoint is a client of the outbound factory with the purpose `agent_model`, the address policy on.
- The admin area's settings page holds the endpoint, the model and the key, then **Who may use it**: the box **Every signed-in user**,
  the allow list under it while the box is off, the deny list folded under it while it is empty, and the box of the visitors of
  R-AGENT-002; the docs address, the limits, the usage's retention and the visitors' limits, values in their
  fields, are behind **Advanced** ([Q-UI-2223](api-and-ui.md#q-ui-2223--the-assistants-access-the-two-boxes-in-the-plain-form-the-lists-where-they-are-needed)). **Test connection** calls `POST /api/v1/settings/agent/test` (`settings:write`, allowed in maintenance mode,
  on the budget of the upstream tests), which tests the typed endpoint and model with the typed or the stored key before the setting is
  saved, in the stages of R-UI-288, streamed as each is decided
  ([Q-AGENT-31](#q-agent-31--the-endpoint-test-is-an-operation-of-its-own-on-the-upstream-tests-budget)): **Address** (https, or http
  to loopback; another fails the stage, and nothing is sent), **DNS**, **TCP**, **TLS**, **HTTP** (any answer of the API, `401` too),
  **Authentication** (the models list without the key, then with it), **Models** (how many, every entry counted; the chosen one among them,
  or left to the tool call where the list was cut, [Q-AGENT-77](#q-agent-77--quader-reads-the-models-list-itself-as-a-stream-up-to-8-mib)) and **Tool call**
  (a chat completion in the shape of a turn that offers one harmless tool; passes on a call of it)
  ([Q-AGENT-66](#q-agent-66--the-assistants-test-fails-where-a-turn-would-fail),
  [Q-AGENT-67](#q-agent-67--the-tool-call-offers-current_time-and-waits-as-long-as-a-turn)).

Acceptance criteria:

- `PATCH` with `endpointUrl: http://10.0.0.5:8000/v1` answers `400 agent_endpoint_insecure`; with `http://127.0.0.1:8000/v1` it is saved.
- A `GET` after setting `apiKey` answers `{"set": true}`, and no answer of the API holds the key's value.
- With no endpoint set, a turn answers `409 agent_off`.
- A user the deny list names, directly or through a group, is refused `403 agent_not_allowed` and the day's counters stay unchanged;
  with `signedIn` off a member of a group on the allow list takes a turn and a user on no list is refused.
- The endpoint test passes **Models** for the last of 1,500 listed models and shows the count; for a list past the bound it says so and
  the tool call decides; a list read to its end without the model fails `model_not_listed`
  (`TestR_AGENT_001_TheEndpointTestReadsAModelsListOfAnyLength`).

### R-AGENT-002 · A turn is one streamed request of a UI session or of a visitor
Priority: **P1** · Covers: quader-only

Built (package AG-7): `CreateAgentTurn` of [agent_api.go](../../internal/api/v1/agent_api.go), the history's checks in
[history.go](../../internal/agent/history.go), the events in [events.go](../../internal/agent/events.go). Tests:
`TestR_AGENT_002_R_AGENT_006_R_AGENT_011_ATurnOfASession` (integration area `agent`), `TestR_AGENT_002_*` of `internal/agent`. The keep-alive: `SSE.KeepAliveDuring` of [sse.go](../../internal/httpserver/sse.go), test
`TestR_AGENT_002_R_UI_288_AStreamWritesKeepAlivesWhileItsWorkIsSilent` of `internal/httpserver`.
Built (package AG-10): the visitors' turn, `agentCaller` and `agentAnonymousOK` of [agent_api.go](../../internal/api/v1/agent_api.go),
the bucket of [bucket.go](../../internal/agent/bucket.go), the visitors' prompt of [loop.go](../../internal/agent/loop.go). Tests: the
subtest `R-AGENT-002` of `TestR_AGENT_001_R_AGENT_002_R_AGENT_009_WhoUsesTheAssistantAndWhatEachUsed` (integration area `agent`),
`TestR_AGENT_002_*` of `internal/agent`.
Built (package AG-11): the view in words, `ViewContext` of [view.go](../../internal/agent/tools/view.go) and `withView` of
[history.go](../../internal/agent/history.go); the trail of [agent-trail.ts](../../web/src/app/core/agent-trail.ts), sent by
`AgentViewer.view` of [agent-view.ts](../../web/src/app/features/agent/agent-view.ts). Tests: `TestR_AGENT_002_*` of
`internal/agent/tools` and `TestR_AGENT_002_TheViewIsInTheLastUserMessageWithoutAToolCall` of `internal/agent`; the subtest
`R-AGENT-002 the turn's view reaches the model in words, …` of `TestR_AGENT_002_R_AGENT_006_R_AGENT_011_ATurnOfASession` (integration
area `agent`); [agent-trail.spec.ts](../../web/src/app/core/agent-trail.spec.ts) and the `R-AGENT-002` tests of
[agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts).

- `POST /api/v1/agent/turns` takes `{"messages": [...], "view": {...}}` and answers `text/event-stream` with the events `text`
  (`{"text"}`, a piece of the answer), `tool` (`{"name", "outcome"}`, no arguments), `action` (`{"id", "tool", "arguments"}`, a UI
  action for the browser, R-AGENT-011), `usage` (`{"promptTokens", "completionTokens", "estimated"}`), `error` (a problem body) and
  `done`. `done` is `{"messages": [...]}`, or `{"awaiting": "actions", "messages": [...]}`: the messages the browser appends to its
  history ([Q-AGENT-27](#q-agent-27--a-turn-is-one-answer-and-done-carries-what-the-history-appends)). While the turn runs, the
  stream writes a comment (`: keep-alive`) every 15 s, which the browser skips: a model that is silent for a minute before its first
  token, as a local one is while it loads, is not cut by a proxy's idle timeout in front of Quader (HAProxy's 50 s by default).
- `messages` is the conversation in the chat completion form: roles `user`, `assistant` and `tool` only, at most 500 messages and 32
  tool calls in one. A `system` or `developer` message, and a history whose last message is the assistant's, are refused
  `422 validation_failed` at the message's pointer: the instructions are the server's
  ([Q-AGENT-30](#q-agent-30--a-refused-history-is-400-malformed_request)).
- `view` is what the browser shows: the page's title, the registry's route with its parameters and query, the open dialog, the open
  form's id with its values without secret fields (R-AGENT-005), and the trail: the views opened since the previous turn, the current
  one not among them, each its title, route and parameters, at most the last 10
  ([Q-AGENT-59](#q-agent-59--the-views-opened-since-the-previous-turn-the-last-10-cut-and-never-refused)).
- The model reads the view in every turn without a tool call: a block `<quader-view>` in words before the text of the history's last
  user message, in the copy the server sends; the history the browser keeps never holds it
  ([Q-AGENT-58](#q-agent-58--the-view-stands-in-words-before-the-turns-last-question-made-of-the-browsers-report-alone)).

  | The block says | From the view | Never |
  |---|---|---|
  | `Page:` the title, the registry's route and what it shows | `title`, `route` | the address of a route the registry does not name: "an address the registry names no view for" |
  | `It shows:` the names, by the registry's parameter names | `params` that name a thing | an `id`, a login's public code, a hash |
  | `Its state:` | the `query` members the registry names for the route | any other member |
  | `Open dialog:`, `Open form:` | `dialog`, `form.id` of the registry | a form's values (`ui_state` answers them, R-AGENT-005) |
  | `Opened since the previous question:` a line per view | `trail`, its last 10 | |

  Every text is cut at 120 characters and loses angle brackets and line breaks; the block is cut at 4 KiB at a line's end, with a line
  that says so. A view is cut, never refused; one of more than 16,384 values is left out. The view grants nothing: it is the browser's report, the server reads nothing for it, and
  every read still goes through the caller's rights (R-AGENT-006).
- A UI session takes a turn, and a caller without a credential where the setting lets visitors in; a request with a token is refused
  `403 session_required`. CSRF is checked as on every unsafe method of `/api/v1` (R-API-006)
  ([Q-AGENT-15](#q-agent-15--a-turn-is-taken-only-in-a-ui-session-and-streams-server-sent-events)).
- A visitor who is not signed in takes a turn while the setting's `access.anonymous` is on (`false` `# default`) and both the default
  endpoint and the request's endpoint admit requests without a credential (`endpoints.default.auth.anonymous`, R-EP-010); else the turn
  is refused `403 agent_not_allowed`. Switching `anonymous` on while the default endpoint admits none is refused
  `409 agent_anonymous_unavailable` ([Q-AGENT-55](#q-agent-55--visitors-who-are-not-signed-in-a-switch-off-by-default-and-limits-of-their-own)).
- A visitor's turn has its own system prompt, which says that the visitor is not signed in, that a read answers only what is public and
  that a `401` means a sign-in; its tools are those of every turn, with the anonymous caller's rights (R-AGENT-006)
  ([Q-AGENT-56](#q-agent-56--a-visitors-turn-uses-the-same-tools-with-the-anonymous-callers-rights)).
- A visitor's turn is admitted under limits of its own, in `limits.anonymous`: a token bucket per client address (the address the edge
  resolved, `X-Forwarded-For` only from a trusted proxy, R-ARCH-006; an IPv6 `/64` is one address) of `turnsPerHour` (20
  `# default (proposed)`) on the cluster limiter `agent.anonymous_turns`; one budget of `tokensPerDay` (200,000 `# default (proposed)`)
  every visitor shares in a UTC day; at most `turnsAtOnce` (4 `# default (proposed)`) visitors' turns at once on every replica together.
  A bucket that is empty answers `429 agent_limit_reached` with the bucket's `Retry-After`, a spent day `429 agent_limit_reached` at the
  next UTC midnight, every slot taken `409 agent_turn_running`; a turn the day or the slots refuse gives its address's turn back.

Acceptance criteria:

- A turn with a session answers `200 text/event-stream` and ends with `done`.
- The same body with a personal access token answers `403 session_required`; with a `system` message, `422 validation_failed`.
- Without a credential, the turn answers `403 agent_not_allowed` while `access.anonymous` is off; with it on, a read tool of the turn
  answers the public repository and the `401` of a repository the visitor may not read, and the turn counts in the one row of the
  visitors.
- The stub endpoint's last user message of a turn holds the view's block with the page's title, its route and the names it shows,
  followed by the question; the block of a repository the user may not read equals, but for the name, the block of one that does not
  exist.

### R-AGENT-003 · The loop: one dispatch point, read tools on the server, UI tools end the turn
Priority: **P1** · Covers: quader-only

Built (package AG-7): `Runner` and its one `dispatch` in [loop.go](../../internal/agent/loop.go), on the registry of
[internal/agent/tools](../../internal/agent/tools/tools.go) (R-AGENT-010). Tests: the unit tests of `internal/agent` against the stub of
[test/agentstub](../../test/agentstub/stub.go), `TestR_AGENT_003_*` of `internal/agent` (a read tool then text, `form_fill`, an unknown
tool, eleven tool calls, `reasoning_content`, the cut at 32 KiB, a failing endpoint, an endpoint that sends too much in a turn, in one
event or in text and tool calls, 34 tool calls in one message, the history a turn hands the browser, more than 1 MiB of results).

- The loop runs on `github.com/openai/openai-go/v4` with the endpoint's base URL
  ([Q-AGENT-10](#q-agent-10--the-chat-client-is-openai-go-v4-and-the-loop-is-written-in-quader)): it streams the completion, assembles
  the tool calls of the stream, and hands every tool call to one dispatch point, which looks the tool up in the registry (R-AGENT-010)
  and runs it ([Q-AGENT-9](#q-agent-9--written-new-on-libraries-cogpits-design-is-the-reference)).
- A read tool (R-AGENT-012) and a docs tool (R-AGENT-020) run on the server, and their results go back to the model in the same turn.
  `ui_state` answers from the turn's `view` (R-AGENT-011,
  [Q-AGENT-20](#q-agent-20--the-view-state-travels-with-each-turn-so-ui_state-ends-no-turn)).
- A UI action (`ui_navigate`, `form_fill`) ends the turn: the server sends it as an `action` event and `done` with
  `{"awaiting": "actions"}`; the browser carries the actions out and sends their results as `tool` messages with the next turn.
- A tool the registry does not hold, or arguments its schema refuses, give the model a tool error, and the turn goes on.
- A non-standard member of the stream (`reasoning_content`) is ignored, never shown and never stored.
- A turn is bounded ([Q-AGENT-17](#q-agent-17--the-bounds-of-a-turn-and-the-daily-limits-per-user)): at most 10 calls of the model, 120 s,
  a request body of 1 MiB, a tool result of 32 KiB to the model (cut, with a line that says so).
- What the endpoint sends is bounded too ([Q-AGENT-73](#q-agent-73--what-the-model-endpoint-and-the-docs-search-send-is-bounded-in-bytes-a-messages-tool-calls-in-number)):
  64 MiB in one turn, all its answers together, and in one endpoint test; 2 MiB and 16,384 values in one event of a stream; 2 MiB of text
  and tool calls that a turn keeps of the model's messages ([Q-AGENT-75](#q-agent-75--one-event-of-the-model-endpoint-is-bounded-in-bytes-and-values-what-a-turn-keeps-of-its-messages-in-bytes)).
  Past a bound the turn ends with `error` `agent_model_failed`, whose detail names the bound, and the test's stage fails with the same
  words. Of one message at most 32 tool calls are run; each further one, a UI action too, is answered to the model with a tool error. A
  message that names a 1025th ends the turn. The messages of `done` hold these 32 calls at most, with their answers, so the next turn
  takes what this one wrote ([Q-AGENT-8850](#q-agent-8850--the-browsers-history-holds-the-tool-calls-a-turn-ran)).
- A turn keeps at most 1 MiB of its tools' results. The last one before the bound is cut to what is left; each further tool is not run and
  answered to the model with a tool error that asks it to answer with what it has. A UI action has no result and still ends the turn. A
  text of more than 16,384 values is not decoded: a read tool's answer gives the sentence that asks for less, a call's arguments a tool
  error ([Q-AGENT-8860](#q-agent-8860--a-turn-keeps-1-mib-of-its-tools-results-and-decodes-no-text-of-more-than-16384-values)).
  A rest of less than 64 bytes counts as spent.
- An error of the endpoint is shown as its status, whatever its body; an error it streams as its type and its code
  ([Q-AGENT-76](#q-agent-76--an-error-of-the-model-endpoint-reaches-a-user-as-its-status-or-its-type-and-code)).

Acceptance criteria:

- Against the stub of an OpenAI-compatible server (under `test/`), a scripted stream with a read tool call, then text, gives one
  turn with two calls of the model and the tool's result in the second.
- A scripted stream that calls `form_fill` ends the turn with an `action` event and `done` `{"awaiting": "actions"}`, and the stub
  receives no second call.
- A stream that calls tools eleven times ends the turn after the tenth call of the model with `error` `agent_turn_bounded`.
- With the bounds lowered, a longer stream, several shorter ones of one turn, an event past its bytes or its values and more text and
  tool calls than a turn keeps end it with `agent_model_failed` and the bound in the detail; 1,024 whole tool calls in one event pass. A
  message of 34 tool calls runs 32, and the model's next call holds 34 results.
- The history with the messages of `done` and the browser's answers of the actions passes the next turn's check, also after a message of
  more calls than a turn runs, with a call whose id is missing or too long or whose name is.
- A turn that asks for 96 reads of 30,000 bytes keeps exactly 1 MiB of results: 35 reads run, the last is cut, and 61 calls are answered as
  not run. After 32 results of 32 KiB a UI action still ends the turn.
- An answer of the API with 20,000 small values gives the sentence that asks for less; one with 10,000 is filtered as before.

### R-AGENT-004 · The agent reads and prepares; the user's click saves
Priority: **P1** · Covers: quader-only

Built (package AG-8): the tools of [tools.go](../../internal/agent/tools/tools.go); `api_read` runs only the read operations of
R-AGENT-012, and no tool has an argument that submits. Test: `TestR_AGENT_004_NoToolWrites` of `internal/agent/tools`.

- No tool writes ([Q-AGENT-2](#q-agent-2--the-agent-reads-and-prepares-the-user-clicks)): no tool runs an operation with a method
  other than `GET`, and `form_fill` fills a form without submitting it; the registry knows the operations the forms submit only to
  check a fill against their input. A form or a dialog (the delete dialogs included) is submitted
  only by the user's click, as an ordinary request of that user.
- What a tool reads (a README, a package's description, a repository's settings) can make the agent prepare a view or a form; it can
  never save one.

Acceptance criteria:

- A unit test over the registry finds no tool that runs an operation whose method is not `GET`, and no tool that submits.

### R-AGENT-005 · No token value reaches the model
Priority: **P1** · Covers: quader-only

Built (packages AG-7 and AG-8): a read is an API `GET` of the turn's session, whose answers hold no token's or secret's value
(R-REPO-033), and the session's cookie, its CSRF token and the endpoint's key never enter a message; the registry removes secret
members by schema ([secret.go](../../internal/agent/tools/secret.go),
[Q-AGENT-36](#q-agent-36--a-fill-is-checked-leniently-a-reads-answer-strictly)). Tests: the subtest
`R-AGENT-005 no token value and no upstream password reaches the model, and no fill sets a secret field` of the integration area
`agent`; `TestR_AGENT_005_*` of `internal/agent/tools` (among them `TestR_AGENT_005_EverySecretOfTheAPIDocumentIsMarked`) and of
`internal/agent`.

- A secret field is a member whose schema in `api/openapi.yaml` is a `SecretField`, `writeOnly: true`, `x-quader-secret: true` or
  `format: password`, or a composite with such a branch. Every member and parameter of the document whose name or description says it
  holds a secret (a password, passphrase, token, credential, private or API key, a key's PEM, the code of an OAuth token request)
  carries such a mark, `writeOnly` on an input and `x-quader-secret` on an answer, or is a listed exception with its reason.
- `form_fill` never fills one: such a member is absent from the form's input `ui_catalog` shows (which names it by its path under
  `secretFields`), and a value for it is refused as a tool error, however deep it is nested.
  The browser's fill of a form refuses the same members, by the paths the generator writes from the document's marks
  (`AGENT_FORM_SECRETS`), not by their names: a member named like a secret that the document does not mark (the token ID of a
  permission's explanation) is filled.
- A read's answer loses every secret member its schema names before it reaches the model, and every member no schema describes (the
  content of a free object) whose name says it holds a secret; an answer that cannot be read whole as JSON is not passed on. The
  browser's `view` sends a form's values without them, and `ui_state` keeps of them, at any depth, only what the form's input
  describes, which names no secret.

Acceptance criteria:

- In the integration area `agent`, a user who holds a token and an upstream password in the installation runs turns that read the
  token list, a remote's settings and its creation form; no body the stub received contains either value.
- The unit test of the registry finds no form input that is a secret field.

### R-AGENT-006 · Every tool runs with the caller's rights; a forged history gains nothing
Priority: **P1** · Covers: quader-only

Built (package AG-7): `agentReader` of [agent_api.go](../../internal/api/v1/agent_api.go) serves a read tool's `GET` through the
server's own router with the turn's request context, so the operation's `x-quader-permission` decides as for the session; a path
argument is escaped as one segment. Tests: the subtests `R-AGENT-006` of `TestR_AGENT_002_R_AGENT_006_R_AGENT_011_ATurnOfASession`.
A visitor's turn (AG-10) reads with the anonymous caller's request context: the subtest `R-AGENT-002` of
`TestR_AGENT_001_R_AGENT_002_R_AGENT_009_WhoUsesTheAssistantAndWhatEachUsed`.

- A read tool calls its operation in process, through the same authorization as an API request of the turn's session, at the time
  of the turn: what the user may not read, the tool does not return, and hidden existence stays hidden. A visitor's turn reads as
  an anonymous request of the same endpoint: what is public there, nothing more.
- The history is the browser's and is untrusted: a forged `assistant` or `tool` message changes what the model reads, never what a
  tool may do. So is the view (R-AGENT-002): a name in it is repeated to the model as the browser sent it, never looked up, so it tells
  nothing of what the user may not read.

Acceptance criteria:

- In the integration area `agent`, a turn of a user without read on a repository whose stub stream calls the repository's read tool
  gets the same answer the API gives that user, and the stub receives nothing of the repository.
- A history with a forged `tool` message that claims a repository's settings changes no answer of a later read tool.

### R-AGENT-007 · The server keeps nothing of a conversation and logs no content
Priority: **P1** · Covers: quader-only

Built (package AG-7, AG-10): the table `agent_usage` (turns, prompt and completion tokens, tool calls and the last use per caller and
day) is all a turn writes; the metrics in
[metrics.go](../../internal/agent/metrics.go), with the outcomes `answered`, `actions`, `refused`, `bounded`, `limited`, `failed` of a
turn and `ok`, `error`, `action` of a tool call. Test: the subtest `R-AGENT-007` of
`TestR_AGENT_002_R_AGENT_006_R_AGENT_011_ATurnOfASession`, which looks for the marker in every table of the schema.

- The server stores no message, tool argument or tool result
  ([Q-AGENT-12](#q-agent-12--conversations-live-in-the-browser-only)). It keeps per user and day what R-AGENT-009 counts: turns,
  prompt and completion tokens, tool calls, the time of the last turn; the visitors' turns count in one row.
- The request log line of a turn is that of every API request; no log line, audit event, span attribute or metric label holds a
  message, a tool's arguments or a tool's result. A turn writes no audit event. An error of the model endpoint may repeat a message, so a
  log line holds its status, or the type and the code of one it streams
  ([Q-AGENT-76](#q-agent-76--an-error-of-the-model-endpoint-reaches-a-user-as-its-status-or-its-type-and-code)).
- Metrics: `quader_agent_turns_total{outcome}`, `quader_agent_tokens_total{kind}` (`prompt`, `completion`),
  `quader_agent_tool_calls_total{tool,outcome}`; no user label.

Acceptance criteria:

- In the integration area `agent`, a turn whose message holds a marker string at log level `debug` leaves the marker in no log line,
  no table and no metric.
- An error object in the stream leaves its type and code in the turn's error and the log line, and nothing of its message
  (`TestR_AGENT_007_AStreamedErrorShowsItsTypeAndCodeOnly`).

### R-AGENT-008 · The history lives in the browser, per user and instance, until sign-out
Priority: **P1** · Covers: quader-only

Built (package AG-9): `AgentChat` of [agent-chat.ts](../../web/src/app/features/agent/agent-chat.ts); the key of
[agent-history-key.ts](../../web/src/app/core/agent-history-key.ts), removed by `SessionStore`'s sign-out
([session-store.ts](../../web/src/app/core/session-store.ts)). Tests: the `R-AGENT-008` tests of
[agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts).

- The panel keeps the conversation in local storage through `BrowserStorage` (`web/src/app/core/storage.ts`) under the key
  `quader.agent.<principal id>`: the user's ID names the user, the installation's origin, whose storage it is, names the installation
  ([Q-AGENT-48](#q-agent-48--the-conversation-is-kept-under-the-users-id-and-a-call-the-browser-did-not-answer-is-answered-before-the-next-question)).
- The browser sends what one turn takes, 1 MiB and 500 messages: past it the oldest tool results are replaced by a line that says so, then
  the oldest questions are left out with their answers. The last question always stays. The conversation it keeps and shows is whole, and
  the panel marks where the part begins that the assistant reads. A question whose own answers are more than a turn takes is refused, and
  the panel says to ask more narrowly in a new conversation
  ([Q-AGENT-18430](#q-agent-18430--the-browser-sends-the-part-of-a-long-conversation-that-one-turn-takes)).
- Local storage that takes no more keeps the conversation with its oldest tool results replaced the same way, down to 1 MiB.
- Sign-out, and a sign-out in another tab, remove the key; so does a session that ends without one: the server ends it during use
  (`401 session_expired`, the dialog "Your session has ended"), or a load finds it ended or none, which removes every conversation
  of the browser, and a load signed in as another user removes the conversations of the others. Another user in the same browser
  sees nothing of it.
- Blocked storage keeps the conversation in memory for the page's life. A visitor's conversation is kept in memory for the page's
  life always, and the panel says so
  ([Q-AGENT-61](#q-agent-61--a-visitors-conversation-is-kept-in-the-pages-memory-only)).
- A **New conversation** action clears it.
- A call of a UI tool the browser did not answer (the user asked on during the actions, the page closed between two turns) gets a
  tool message that says it was not carried out, before the next question, so the model's endpoint never meets a call without its
  answer.

Acceptance criteria:

- A web unit test: after sign-out the key is gone; a second user's panel starts empty.
- A web unit test: after a turn with many results that ends in an action, the next turn's body has at most 1 MiB, ends with the action's
  result and holds an answer for every call.

### R-AGENT-009 · Per-user limits of turns and tokens, and what each user used
Priority: **P1** · Covers: quader-only

Built (package AG-7): `Usage` of [usage.go](../../internal/agent/usage.go), one conditional upsert per turn that admits only under both
budgets and the claim of the user's one running turn in the table `agent_turn`, in one transaction. Tests: `TestR_AGENT_009_AUsersLimits`
(integration area `agent`: the daily limit, and a turn refused on a second replica while the first runs), `TestR_AGENT_009_*` of
`internal/agent`.
Built (package AG-10): the prompt and completion tokens apart, the retention and its task `agent-usage-cleanup` (`Usage.Sweep`), the
read `ListAgentUsage` of [agent_usage_api.go](../../internal/api/v1/agent_usage_api.go) and the page
[agent-usage-page.ts](../../web/src/app/features/settings/agent-usage-page.ts). Tests: the subtest `R-AGENT-009` of
`TestR_AGENT_001_R_AGENT_002_R_AGENT_009_WhoUsesTheAssistantAndWhatEachUsed` (integration area `agent`, on the roles `web` and `api`),
`TestR_AGENT_009_*` of `internal/agent` and `internal/api/v1`, the web test `agent-usage-page.spec.ts`.

- Each user has a budget per UTC day: `limits.turnsPerDay` (200 `# default (proposed)`) and `limits.tokensPerDay` (2,000,000
  `# default (proposed)`) of the setting of R-AGENT-001. Every turn counts, a turn that carries the browser's action results too.
  Tokens are the prompt and completion tokens the endpoint reports for each call; an endpoint that reports none is charged a quarter of
  the bytes sent and received. A call is counted once, however it ends, also when the browser leaves in the middle of its answer; the
  report comes at an answer's end, so one that broke off is counted by its bytes.
- The counters are rows in PostgreSQL per user and day, so every replica of the role `api` sees the same figure. A row counts the
  turns, the prompt and the completion tokens apart, the tool calls and the time of the last turn; the daily budget is on their sum.
  The visitors of R-AGENT-002 count in one row, on the built-in principal `anonymous`.
- The days are kept for `limits.usageRetentionDays` (90 `# default (proposed)`, 1 to 730); the daily task `agent-usage-cleanup`
  (`35 3 * * *`, R-OPS-019) deletes the days before it. The admission deletes nothing
  ([Q-AGENT-53](#q-agent-53--the-usage-per-caller-and-day-prompt-and-completion-apart-kept-for-a-retention)).
- `GET /api/v1/agent/usage` (`usage:read`) answers each caller's sums of a period: `period` `today`, `7d`, `30d` or `90d` (`today`
  `# default`), or `from` and `to` (UTC days, both included); a row per user (`kind` `user`, `ref`, `name`, `displayName`) and one of
  the visitors (`kind` `anonymous`), with `turns`, `promptTokens`, `completionTokens`, `toolCalls`, `lastUsedAt`; sortable by each
  figure and by the name the list shows (`-promptTokens` `# default`), paged by a cursor, with the period's `sums`
  ([Q-API-592](api-and-ui.md#q-api-592--the-assistants-usage-is-one-list-per-period-sorted-and-paged-with-its-sums),
  [Q-AUTHZ-454](authorization.md#q-authz-454--the-assistants-usage-per-user-is-read-with-usageread)).
- **Admin area › Settings › Assistant › Assistant usage** (`/admin/settings/assistant/usage`, `usage:read`) shows that list: the
  periods, a range of days, the sums, a table that grows the page and loads more on request
  ([Q-UI-2224](api-and-ui.md#q-ui-2224--the-assistants-usage-is-a-page-under-its-setting)).
- A turn over either budget is refused before the model is called: `429 agent_limit_reached` with `Retry-After` at the next UTC
  midnight. A turn that crosses the token budget ends after its current call.
- A user's turns run one at a time, whichever replica takes them: a turn while the same user's previous turn runs is refused
  `409 agent_turn_running` before the model is called, and counts nothing. The claim is a row in PostgreSQL; the turn ends it before
  its first `action`, its `done` or its `error`, so the browser's next turn finds it ended, and a claim whose replica died lapses
  150 s after it was taken, by the database's clock
  ([Q-AGENT-33](#q-agent-33--a-users-turns-run-one-at-a-time-on-every-replica)). With one turn at a time a user's day ends at most one
  call of the model beyond the token budget.

Acceptance criteria:

- In the integration area `agent`, with `turnsPerDay: 2`, the third turn of a user answers `429 agent_limit_reached`, and another
  user's turn passes.
- While a turn of a user runs on one replica, the same user's turn is refused `409 agent_turn_running` there and on another replica,
  another user's turn passes, and once the first turn's `done` has arrived the next turn passes.
- After a turn whose endpoint reports 300 prompt and 20 completion tokens, the usage read of the role `web` and of the role `api`
  answers that user's row with `promptTokens` 300 and `completionTokens` 20, and the visitors as one row.

### R-AGENT-010 · Every view and every form has an entry of the registry
Priority: **P1** · Covers: quader-only

Built (package AG-8): the generator [uigen](../../internal/agent/tools/uigen/main.go), run by `make generate`, writes
[ui.json](../../internal/agent/tools/ui.json) for the server and `web/src/app/core/agent-registry.generated.ts` for the browser; the
API half is read from the embedded `api/openapi.yaml` with kin-openapi at the first turn that needs it
([api.go](../../internal/agent/tools/api.go)). Tests: `TestR_AGENT_010_*` of `internal/agent/tools` and its `uigen`; the web unit test
`agent-registry.spec.ts`.

- The registry holds every route of the UI's router (its path, its parameters and what the view shows) and every form and dialog that
  submits to the API (its id, the operation it submits, and its input schema from that operation's request body in `api/openapi.yaml`,
  read with kin-openapi) ([Q-AGENT-7](#q-agent-7--everything-the-ui-can-do-is-a-tool-the-users-click-saves)).
- The views are the built rows of the route table of R-UI-003, which the web test holds equal to the router; a form or dialog names
  the operation it submits where it is written, in a marker, and its id is that operationId
  ([Q-AGENT-35](#q-agent-35--the-registry-is-generated-from-the-route-table-and-from-a-marker-on-each-form)). The entries of a format's
  forms come from `api/openapi.yaml`, so a new format adds no entry by hand.
- A test fails a route, form or dialog without an entry, and an entry whose route or form no longer exists.

Acceptance criteria:

- A web unit test adds a route to a copy of the router's table and fails with its path.
- A Go unit test fails an entry whose operation is not in `api/openapi.yaml`.
- A Go unit test fails a `<form>` or a dialog title without a marker, with its file and line.

### R-AGENT-011 · The UI tools: `ui_state`, `ui_navigate`, `form_fill`
Priority: **P1** · Covers: quader-only

Built (package AG-8): the server half, in [tools.go](../../internal/agent/tools/tools.go) and
[catalog.go](../../internal/agent/tools/catalog.go). Built (package AG-9): the browser half, `AgentViewer` of
[agent-view.ts](../../web/src/app/features/agent/agent-view.ts) over the forms' fill hooks of
[agent-fill.ts](../../web/src/app/shared/agent-fill.ts); `ui_navigate` on every view, `form_fill` on two forms, the form of a new
repository and the dialog of a new project. Built (package AG-12a): the hooks of the 63 other forms of the repositories, projects,
packages, tokens, profile, file links, properties and property sets ([agent-fill-map.ts](../../web/src/app/shared/agent-fill-map.ts));
built (package AG-12b): the hooks of the 95 forms of the admin area's settings, limits, users, groups, roles, Bastions, upstream
registries, usage, cleanup rules and endpoints; built (package AG-12c): the hooks of the 60 forms of CI, service accounts, permissions,
vulnerabilities, the command-line sign-in and the signature dialogs
([Q-AGENT-47](#q-agent-47--every-form-takes-a-fill-through-a-hook-of-its-own-two-forms-in-ag-9-every-other-form-in-ag-12)). Tests: `TestR_AGENT_011_*` of
`internal/agent/tools` and of `internal/agent`; the subtest `R-AGENT-011` of the integration area `agent`; the `R-AGENT-011` tests of
[agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts) and
[repository-create.agent.spec.ts](../../web/src/app/features/repositories/repository-create.agent.spec.ts); for AG-12a
`TestR_AGENT_011_EveryFormTakesAFillOrIsListed` and `TestR_AGENT_005_EveryFillMapNamesInputMembersAndNoSecret` of
`internal/agent/tools/hooks_test.go`, [agent-fill-map.spec.ts](../../web/src/app/shared/agent-fill-map.spec.ts),
[repository-detail.agent.spec.ts](../../web/src/app/features/repositories/repository-detail.agent.spec.ts) and
[properties-dialog.agent.spec.ts](../../web/src/app/features/properties/properties-dialog.agent.spec.ts); for AG-12b the
`*.agent.spec.ts` of `features/settings`, `limits`, `bastions`, `upstream`, `users`, `cleanup` and `endpoints`, such as
[settings.agent.spec.ts](../../web/src/app/features/settings/settings.agent.spec.ts); for AG-12c
[ci-forms.agent.spec.ts](../../web/src/app/features/ci/ci-forms.agent.spec.ts),
[policy-editor.agent.spec.ts](../../web/src/app/features/permissions/policy-editor.agent.spec.ts),
[explain-page.agent.spec.ts](../../web/src/app/features/permissions/explain-page.agent.spec.ts) and
[service-account-detail.agent.spec.ts](../../web/src/app/features/service-accounts/service-account-detail.agent.spec.ts).

| Tool | Input | What happens |
|---|---|---|
| `ui_state` | none | the turn's `view`: `route` and `params` as the registry writes them, `query`, the open `dialog`, the ids of the `forms` on the page, and the open `form` with its id and `values` (no secret field, no member its input does not name) |
| `ui_navigate` | a registry route, its parameters, optionally its query and a form of the registry that opens in a dialog | the server checks the route and its parameters; the browser navigates and opens the dialog; nothing is submitted |
| `form_fill` | a form's id and values, any subset of its input | the server checks the values ([Q-AGENT-36](#q-agent-36--a-fill-is-checked-leniently-a-reads-answer-strictly)); the browser opens the form if it is not open, sets the fields and marks them (R-AGENT-014) |
| `ui_catalog` | none, words, or a route, a form or a read operation | the registry itself: every route; the views, forms and read operations whose words match; one entry in full (a form's input, an operation's parameters) ([Q-AGENT-34](#q-agent-34--one-read-tool-for-every-json-get-and-a-catalog-to-find-it)) |

- An action's result, sent back by the browser, says what was done or why not (a route the user may not open, a form that is not on
  the view, a field the form refused).
- Every form of the registry takes a fill, through a hook of its own, which sets its model's fields by the form's input, never the
  page's elements. A form without a hook (none since package AG-12) would answer `form_fill` with the reason, so the model tells the
  user the values to enter
  ([Q-AGENT-47](#q-agent-47--every-form-takes-a-fill-through-a-hook-of-its-own-two-forms-in-ag-9-every-other-form-in-ag-12)).
- The browser carries out at most 8 rounds of actions for one question, then stops and says so; the user's next question goes on
  ([Q-AGENT-50](#q-agent-50--the-browser-carries-out-at-most-eight-rounds-of-actions-per-question)).

Acceptance criteria:

- `form_fill` with a value its schema refuses gives the model a tool error and sends no action.
- In the integration area `agent`, a turn that navigates and fills, and the next turn with the browser's results, round-trip against
  the stub.

### R-AGENT-012 · The read operations are the `GET` operations of the API that answer JSON
Priority: **P1** · Covers: quader-only

Built (package AG-8): `api_read` of [tools.go](../../internal/agent/tools/tools.go) over the operations of
[api.go](../../internal/agent/tools/api.go). Tests: `TestR_AGENT_012_*` of `internal/agent/tools`.

- Every `GET` operation of `/api/v1` whose success answer is JSON is a read operation, named by its `operationId`, with its path and
  query parameters as its input schema; a download, a stream or a text is none. The one tool `api_read` runs them
  ([Q-AGENT-34](#q-agent-34--one-read-tool-for-every-json-get-and-a-catalog-to-find-it)).
- The answer passes R-AGENT-005's filter and R-AGENT-003's bound.

Acceptance criteria:

- The unit test of the registry finds a read operation for each `GET` operation of `/api/v1` with a JSON answer, and none for any
  other method.

### R-AGENT-013 · The chat panel
Priority: **P1** · Covers: quader-only

Built (package AG-9): [agent-panel.ts](../../web/src/app/features/agent/agent-panel.ts), loaded when it first opens; the button and
the availability in [app.html](../../web/src/app/app.html) and [agent-status.ts](../../web/src/app/core/agent-status.ts); the turn's
stream in [agent-api.ts](../../web/src/app/api/agent-api.ts), which loads with the panel. Tests:
the `R-AGENT-013` tests of [agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts); the render screen
`new-npm-assistant` of [assistant-panel.ts](../../web/e2e/renders/assistant-panel.ts).
Built (package AG-11): the button by `allowed`, for a visitor too, the visitor's empty panel, in
[agent-status.ts](../../web/src/app/core/agent-status.ts) and [agent-panel.ts](../../web/src/app/features/agent/agent-panel.ts). Tests:
the `R-AGENT-013` tests of [agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts) (the button, the deny list, a
visitor); the render screen `projects-anonymous-assistant`.

- While the assistant is on for the caller (R-AGENT-001: `available` and `allowed`), one button in the top bar opens a side panel
  beside the view; the view stays usable. A visitor who is not signed in sees it while the setting lets visitors in (R-AGENT-002); a
  signed-in user the deny list takes out does not. The button comes and goes without a reload (R-UI-213): the status is read once a
  minute while the window is seen, after a save of the setting, and a turn refused `409 agent_off` or `403 agent_not_allowed` takes it
  away at once.
- The panel is a column beside the content panel from 80 rem, a drawer over the view's end below, the whole width under 36 rem; its
  conversation is its one scroll and the field stands at its end
  ([Q-AGENT-49](#q-agent-49--the-panel-is-a-column-beside-the-view-a-drawer-on-a-narrow-window)). The owner allowed that scroll beside
  the page's under his rule R-UI-215 ([Q-UI-2216](api-and-ui.md#q-ui-2216--may-the-assistants-conversation-scroll-in-its-panel-beside-the-page)).
  The conversation is a narrow container: the facts of an error stand under their terms, and nothing scrolls across.
- A failure of the model endpoint (`agent_model_failed`) says that the language model did not answer as it should and who helps; the
  server's sentence, with the status, the type or the bound, is a fact of its card.
- Where the panel takes the whole width, it closes once the answer to a question that filled a form has come, so the filled form or
  dialog with its marks is what the user sees; the conversation stays and the top bar's button opens it again
  ([Q-AGENT-65](#q-agent-65--where-the-panel-takes-the-whole-width-it-closes-after-an-answer-that-filled-a-form)).
- The answer streams in as it comes; every wait shows `<quader-loading>` with the sentence of what it waits for (R-UI-217).
- Simple by default (R-UI-067): a field, the conversation and **New conversation**; no settings in the panel. A refusal of R-AGENT-009
  says when the budget returns. An empty panel says what the assistant does and that it knows the page the user is on; it names no
  service ([Q-AGENT-60](#q-agent-60--the-panel-names-the-service-the-questions-go-to-a-name-of-the-setting-the-endpoints-host-by-default)). A
  visitor's empty panel says that the assistant reads what is public, prepares nothing that needs a sign-in, and keeps the conversation
  on the page only
  ([Q-UI-2230](api-and-ui.md#q-ui-2230--the-assistants-empty-panel-names-the-service-and-tells-a-visitor-what-needs-a-sign-in)).
- Below the field one line holds the keys' hint, "Enter sends, Shift+Enter starts a new line.", at its start and **Send** at its end;
  the hint wraps in its own room, the button never
  ([Q-AGENT-72](#q-agent-72--the-keys-hint-stands-on-the-line-of-send)).
- Both schemes, wide and narrow, German and English.

Acceptance criteria:

- Render states: the panel empty, streaming, after a filled creation form, at the limit, after a failure of the model endpoint; both
  schemes, wide and narrow.
- Render state: a visitor's empty panel on the projects' list; both schemes, wide and narrow, German and
  English.

### R-AGENT-014 · A form marks what the agent filled until the user changes or saves it
Priority: **P1** · Covers: quader-only

Built (package AG-9): `AgentMarks` and `<quader-agent-mark>` of [agent-fill.ts](../../web/src/app/shared/agent-fill.ts), on
the form of a new repository and the dialog of a new project; built (package AG-12a) on the forms of the repositories, projects,
packages, tokens, profile, file links, properties and property sets, (package AG-12b) on the 95 forms of the admin area's settings,
limits, identities, Bastions, upstream registries, usage, cleanup rules and endpoints, and (package AG-12c) on the forms of CI, service
accounts, permissions, vulnerabilities, the command-line sign-in and the signature dialogs
([Q-AGENT-47](#q-agent-47--every-form-takes-a-fill-through-a-hook-of-its-own-two-forms-in-ag-9-every-other-form-in-ag-12)). Tests: the `R-AGENT-014` tests of
[agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts),
[repository-create.agent.spec.ts](../../web/src/app/features/repositories/repository-create.agent.spec.ts) and
[project-dialog.spec.ts](../../web/src/app/features/projects/project-dialog.spec.ts), and of
[agent-fill-map.spec.ts](../../web/src/app/shared/agent-fill-map.spec.ts),
[repository-detail.agent.spec.ts](../../web/src/app/features/repositories/repository-detail.agent.spec.ts) and
[properties-dialog.agent.spec.ts](../../web/src/app/features/properties/properties-dialog.agent.spec.ts); for AG-12c [ci-forms.agent.spec.ts](../../web/src/app/features/ci/ci-forms.agent.spec.ts),
[policy-editor.agent.spec.ts](../../web/src/app/features/permissions/policy-editor.agent.spec.ts) and
[service-account-detail.agent.spec.ts](../../web/src/app/features/service-accounts/service-account-detail.agent.spec.ts).

- A field `form_fill` set carries a mark and a line that the assistant filled it; the mark goes when the user changes the field or
  the form is saved or closed.
- The form's submit button is never pressed by the agent and is not moved into focus by a fill.

Acceptance criteria:

- A web unit test: after a fill the fields carry the mark; after a change of one field its mark is gone and the others' stay.

### R-AGENT-015 · The answer renders without HTML, images or hidden link targets
Priority: **P1** · Covers: quader-only

Built (package AG-9): [agent-markdown.ts](../../web/src/app/features/agent/agent-markdown.ts), which renders text and links only.
Tests: the `R-AGENT-015` tests of [agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts).

- The model's text is rendered as Markdown without raw HTML and without images
  ([Q-AGENT-21](#q-agent-21--the-answer-is-markdown-without-html-and-images-and-a-foreign-link-shows-its-address)): an image becomes its
  alternative text, so no answer makes the browser fetch an address.
- A link within the installation opens in place; a link to another origin shows its whole address, opens a new tab with
  `noopener noreferrer`, and only on the user's click.

Acceptance criteria:

- A web unit test renders an answer with `![x](https://example.com/?q=data)`, a `<script>` and a link to another origin: no `img`, no
  `script`, and the link's text is its address.

### R-AGENT-016 · Each release builds the manual's index
Priority: **P1** · Covers: quader-only

**Built** (AG-3): `Split` of [chunk.go](../../internal/docssearch/chunk.go), `Build` of [store.go](../../internal/docssearch/store.go),
the mode `index` of [cmd/quader-docs-search](../../cmd/quader-docs-search/index.go), the Containerfile's stages `docs-search-index` and
`docs-search-postgres`, `make docs-search-index`, the job `docs-search` of [build.yml](../../.github/workflows/build.yml); the nightly's
check of the index build on amd64, the job `docs-search-index` of [performance.yml](../../.github/workflows/performance.yml)
(`make docs-search-check`, the Containerfile's stage `docs-search-eval`); the developer page [docs-search.md](../developer/docs-search.md).

- The release splits its manual, the pages `internal/manual` loads from `docs/manual` (85 pages at 0.320.0), with goldmark: a page's
  summary is one chunk, then one chunk per section at the headings of levels 1 to 3, carrying the page, its title, the heading's path
  (`Title › Heading › Subheading`) and anchor. A section over 200 words is split between its blocks, a block over 200 words between its
  lines. Mermaid sources and raw HTML are left out; a table's cells are joined by ` | `.
- Each chunk is embedded with the release's embedding model (R-AGENT-017), its text being its heading path, a blank line and its body,
  and written into PostgreSQL with pgvector: the vector as `halfvec(384)`, and a generated `tsvector` of the `'english'` configuration
  with the title and heading path weighted A and the body B. Beside the chunks the index holds each page's Markdown and each heading's
  byte range for `read_page`, and one record of the model, its dimensions and the release's version. The build runs in one
  transaction, creates the reader role `quader_docs_search` (a login without a password that may `SELECT` the four tables and nothing
  else; `CREATE` on the schema `public` is revoked from everyone), then `VACUUM (FREEZE, ANALYZE)`.
- The release publishes two images per version ([Q-AGENT-6](#q-agent-6--images-per-release-on-the-registry-one-pod-of-two-containers)):
  `guidedtraffic/quader-docs-search` (the binary and the model's files) and `guidedtraffic/quader-docs-search-postgres` (PostgreSQL of
  `DOCS_SEARCH_POSTGRES_IMAGE`, pgvector and the index's data directory at `/usr/share/quader-docs-search/pgdata`). The index is built
  once per release, never per push, on the build platform; both platforms' database images take that one data directory
  ([Q-AGENT-24](#q-agent-24--the-index-is-built-once-on-the-build-platform-for-both-platforms)). The data directory listens on no TCP
  port, runs every transaction read-only, and its `pg_hba.conf` admits the reader role over the Unix socket and nothing else.
- The index build runs every night on amd64 with the real model, in the stages the release runs, so the release is never the first
  amd64 run of the model ([Q-AGENT-26](#q-agent-26--the-releases-index-build-runs-every-night-on-amd64-with-the-real-model)): the
  nightly's job `docs-search-index` builds the index of the commit's manual, checks the model's card, ranks the measurement's 54
  questions with the product's ranking and fails when a set's hit@5 falls below its floor (AG-1's 30 questions 0.93, each set of 12
  exact names 0.91). The indexer writes nothing to standard output; the stage `docs-search-index` fails when it does.
- `make docs-search-index` builds the database image locally as the release does. The stages build from the stage
  `docs-search-source`, which copies the module files, the manual and the packages the three programs import and nothing else, and
  the indexer carries the version but no commit and no date, so a change outside them leaves the index cached, a new commit included. On the development machine (darwin/arm64 host,
  Docker's Linux VM of 20 CPUs, under a load of about 20) three index builds took 3 min 37 s, 4 min 12 s and 5 min 30 s of wall time,
  42.7, 43.4 and 46.1 CPU-minutes, for 85 pages and 1,176 chunks; the database is 14.1 MB, the index's tables with their indexes 5.7 MB. The same build
  natively on macOS took 40 to 59 s and 7.0 to 7.1 CPU-minutes. The VM's six times the CPU is GoMLX's NEON assembly in Docker's VM, not a
  flag of the build ([docs-search.md](../developer/docs-search.md#the-cost-of-the-index-build)).

Acceptance criteria:

- A unit test splits a page with three sections into three chunks with their anchors, and the release's manual without a Mermaid source
  in any chunk ([chunk_test.go](../../internal/docssearch/chunk_test.go)).
- In the integration area `docssearch`, a ten-page manual is indexed and every chunk has its vector and its `tsvector`; the reader role
  reads the index and can neither write nor create
  ([docssearch_test.go](../../test/integration/docssearch/docssearch_test.go)).
- A unit test finds every package the binary, `tools/model-spdx` and `hack/docs-search-eval` build from, for both platforms, among the
  sources the stage `docs-search-source` copies, and names one the stage leaves out; another finds the indexer's build without the
  commit and the date ([docssearchsource_test.go](../../internal/tools/ciworkflows/docssearchsource_test.go)).

### R-AGENT-017 · The embedding model the release ships
Priority: **P1** · Covers: quader-only

**Built** (AG-3): [granite.go](../../internal/docssearch/granite/granite.go) with its pins
[model.sums](../../internal/docssearch/granite/model.sums), `Open` of [search.go](../../internal/docssearch/search.go), the
Containerfile's stages `docs-search-model`, `docs-search-build` and `docs-search`, the checks `CheckDocsSearchImports` and
`CheckDocsSearchStatic` of [internal/archtest](../../internal/archtest/docssearch.go), `make versions-check`
([check-docs-search-pins.sh](../../tools/check-docs-search-pins.sh)); the model's SPDX document (`SPDX` of
[spdx.go](../../internal/docssearch/granite/spdx.go), [tools/model-spdx](../../tools/model-spdx/main.go)) in the image, read into its SBOM
by the generator of [tools/sbom-generator](../../tools/sbom-generator/scan.sh) and checked by
[package.sh](../../tools/sbom-generator/package.sh) with [model-refs.sh](../../tools/sbom-generator/model-refs.sh); the model's name,
revision and licence in the manual (AG-4, [operate/docs-search.md](../manual/operate/docs-search.md)).

- One model embeds the manual at release time and each query at search time, in the binary `quader-docs-search` (the container
  `docs-search` of R-AGENT-019); the model's files and the vectors are pinned together per release
  ([Q-AGENT-5](#q-agent-5--the-query-embedding-runs-in-the-docs-search-pod-never-inside-another-workload),
  [Q-AGENT-11](#q-agent-11--the-vectorizer-is-quaders-own-go-binary-docs-search-on-hugot-measured-first)).
- The model is `ibm-granite/granite-embedding-97m-multilingual-r2` (Apache-2.0, 384 dimensions), pinned by its Hub revision and the
  SHA-256 of each of its files in `model.sums`: the graph `onnx/model.onnx` (one file, no external data), the tokenizer's three files,
  `config.json` and the licence. It runs on hugot's pure Go backend built with `GOEXPERIMENT=simd`; a text's vector is its first token's
  state (the model's card pools by CLS, which hugot's pipeline does not), L2-normalised, as the measurement AG-1 chose
  ([Q-AGENT-14](#q-agent-14--the-embedding-model-and-its-runtime)). A text is cut at 512 tokens.
- The image build downloads each file at the pinned revision and checks its SHA-256; the binary checks every file again before it
  reads any, and before it indexes or serves it embeds the model card's similarity example and refuses to go on when a similarity lies
  more than 0.002 from the card's.
- `quader-docs-search` is a static binary on the distroless base of the release (`RUNTIME_BASE_IMAGE`). It builds hugot's pipeline from
  hugot's packages `backends` and `pipelines`; the package `hugot` itself, which links a CUDA backend and with it the C library, is not
  linked ([Q-AGENT-23](#q-agent-23--the-docs-search-is-a-static-binary-without-hugots-session)).
- hugot, GoMLX and the model's revision are pinned once: the product's `go.mod` and the measurement's `hack/docs-search-measure/go.mod`
  require the same versions, and the measurement downloads the revision of `model.sums` (`make versions-check`).
- The model, its version and its licence are named in the release's notices and the manual, as any dependency (rule 1 as narrowed by
  [Q-AGENT-8](#q-agent-8--rule-1-is-narrowed-to-attribution)); the image carries the licence beside the model's files.
- The image's SBOM names the model: `model.sums` holds the licence's SPDX identifier beside the repository and the revision, and the
  image carries `/usr/share/quader-docs-search/model.spdx.json`, an SPDX 2.3 document of the model (the repository at its revision, its
  supplier, its licence, the package URL `pkg:huggingface/<repository>@<revision>`, the CPE
  `cpe:2.3:a:<owner>:<name>:<revision>:*:*:*:*:*:*:*` and each pinned file's SHA-256), dated with the build's commit time. The SBOM
  generator's syft and the release's SPDX files read SBOMs an image carries (`--select-catalogers +sbom-cataloger`), so the attestation
  of both platforms and the SPDX file name the model with its revision, licence and package URL; the release tags no docs search image
  whose attestation lacks it. The files' SHA-256 stay in the carried document: syft takes the package, not the files.
- The model's package carries the document's one CPE and no other. Syft makes up CPEs for a carried package that names none (22 for
  the model, from the name's parts, with vendors such as `ibm` and `ibm-granite/granite`), on which a scanner of the image can match
  another product's advisories; the pinned syft has no setting that turns this off, and the SPDX field `externalRefs` with the
  category `SECURITY` and the type `cpe23Type` stops it: syft keeps a CPE the document names and guesses none. The release tags no docs
  search image whose attestation or SPDX file gives the model's package another CPE.
- GoMLX runs the graph with concrete, padded shapes from the start: with dynamic axes the graph does not build, and hugot would print
  that to standard output before it retried.

Acceptance criteria:

- `quader-docs-search` refuses to start against an index whose recorded model or dimension differs from its own, naming both
  (integration area `docssearch`).
- A unit test reads the pins: the repository, a revision of 40 hex digits, a SHA-256 for the graph, the tokenizer and the licence; a
  file that differs is named. With `QUADER_DOCS_SEARCH_MODEL` set to a directory of the model's files, a unit test loads the real model
  and checks the card's example ([granite_test.go](../../internal/docssearch/granite/granite_test.go)); CI has no model and skips it.
- The architecture test: no package but the binary, `hack/`, `test/` and `tools/model-spdx` imports `internal/docssearch`, and the
  binary's closure holds neither the package `hugot` nor a native library loader.
- A unit test writes the model's SPDX document and finds the repository, the revision, the licence, the package URL, the one CPE and
  every pinned file's SHA-256, and holds the two names the release job reads from
  [model-refs.sh](../../tools/sbom-generator/model-refs.sh) equal to them
  ([granite_test.go](../../internal/docssearch/granite/granite_test.go)). The generator's check of every push
  (`make sbom-generator-check`) builds a test image that carries an SPDX document with a CPE and fails when the attestation of either
  platform does not name its package or gives it a CPE beside the document's.

### R-AGENT-018 · The search: vector and exact-name ranks fused, `search_docs` and `read_page`
Priority: **P1** · Covers: quader-only

**Built** (AG-3): [search.go](../../internal/docssearch/search.go), [fuse.go](../../internal/docssearch/fuse.go),
[tools.go](../../internal/docssearch/tools.go); the measurement [hack/docs-search-eval](../../hack/docs-search-eval/README.md). The MCP
endpoint that offers the two tools is R-AGENT-021.

- A query is ranked twice ([Q-AGENT-22](#q-agent-22--the-search-fuses-the-vector-ranking-with-a-ranking-of-exact-names)): by the
  cosine distance of its embedding to every chunk's (an exact scan, the top 50), and by the exact names it holds. A name is a word of the
  query that is a flag (`--key-ring`), a key or code with a dot or an underscore between its parts (`highAvailability.enforce`,
  `managed_by_config`) or an `X-` header, at most 8; each is searched as `phraseto_tsquery('english', name)` against the `tsvector`,
  the phrases joined by OR and ranked by `ts_rank_cd` (the top 50). A query without a name is ranked by its vector alone.
- The two lists are fused by weighted reciprocal rank, `w / (60 + rank)` summed per chunk, with the **vector ranking at weight 1 and
  the name ranking at weight 2**; a tie goes to the lower chunk. On the 30 questions of AG-1 and 12 that ask for an exact name this
  gave MRR 0.835 (hit@1 0.74, hit@5 1.00), against 0.740 for the vectors alone and 0.744 for AG-1's even fusion with
  `websearch_to_tsquery`; the 30 keep the vectors' 0.786, the 12 rise from 0.626 to 0.958. On 12 more exact names written after the
  rule and committed before their first run (the held-out set), the fusion ranked every expected page first (MRR 1.000, the vectors alone
  0.564); the rule took 11 of the 12 names, not `Proxy-Authorization`, which the vectors found first.
- `search_docs` `{query (1 to 512 characters), limit (1 to 10, 5 by default)}` answers hits with `page`, `title`, `heading`, `anchor`,
  `snippet` (at most 600 characters, cut at a word with `…`), `version` and `url` (from the binary's configured site address, when set);
  hits are distinct by page and anchor.
- `read_page` `{page, anchor?}` answers the page's Markdown, or the section of the anchor, with `version` and `url`; at most 64 KiB, cut
  at the last heading that fits with a line that names the sections left out and says that `read_page` with an anchor reads one, or, in
  a section without a heading that fits, at a blank line with a line that names the bytes left out.
- An unknown page or anchor answers a tool error (`ErrUnknownPage`), not an empty page; a malformed argument `ErrInvalidArgument`.
- The search runs as the reader role through a pool whose every transaction is read-only; one query is embedded at a time.

Acceptance criteria:

- A unit test fuses two ranked lists and gets the expected order; unit tests of the names, the arguments' bounds, the snippet and the
  cut ([search_test.go](../../internal/docssearch/search_test.go)).
- In the integration area `docssearch`, a query that only the lexical rank finds and one that only the vector rank finds each return
  their page first.

### R-AGENT-019 · The docs-search pod: its own Deployment, two containers, read-only
Priority: **P1** · Covers: quader-only

**Built** (AG-4): the chart [deploy/helm/quader/charts/quader-docs-search](../../deploy/helm/quader/charts/quader-docs-search/Chart.yaml) with its
[values.schema.json](../../deploy/helm/quader/charts/quader-docs-search/values.schema.json), Quader's chart through the subchart `docsSearch`
([_docs_search.tpl](../../deploy/helm/quader/templates/_docs_search.tpl)), `PoolConfig` of
[search.go](../../internal/docssearch/search.go), the release's job `release-helm-gh` and
[chart-digests.sh](../../.github/scripts/chart-digests.sh). The address reaches Quader's configuration as `agent.docs_search_url`, the
key R-AGENT-020 reads.

- The chart `quader-docs-search` renders one Deployment whose pod runs two containers: `docs-search` and `postgres`
  ([Q-AGENT-6](#q-agent-6--images-per-release-on-the-registry-one-pod-of-two-containers)). It never runs inside another workload, and it
  has its own resources, so its CPU is counted apart
  ([Q-AGENT-5](#q-agent-5--the-query-embedding-runs-in-the-docs-search-pod-never-inside-another-workload)).
- PostgreSQL holds only the release's index ([Q-AGENT-4](#q-agent-4--a-separate-read-only-postgresql-with-pgvector-released-per-release)),
  never an installation's operational data. It listens on no TCP port: `docs-search` reaches it on a Unix socket in a volume of the pod,
  with a role that may only `SELECT`, and the server runs with `default_transaction_read_only`. Its data directory is the image's,
  copied into the pod's own volume at start, so nothing outlives the pod. An init container copies the image's data directory into an
  `emptyDir`, and `postgres` runs as a native sidecar after it, its socket in a memory `emptyDir` at `/run/postgresql`
  ([Q-AGENT-41](#q-agent-41--postgresql-runs-as-a-native-sidecar-on-a-copy-of-the-images-data-directory)). The binary's connection also
  sets `default_transaction_read_only` itself, so a role that could write is refused as well.
- Both containers run with a read-only root file system and no privileges, without a service account token; `docs-search` serves TLS
  on 8443 from a cert-manager certificate (or an existing Secret), its operations port 8081 as well. A network policy admits 8443 from
  the peers the values name (Quader's role `api`, an ingress controller) and 8081 from the operations peers and the probe CIDRs, and
  nothing else. The chart refuses to render without a peer or without an issuer; plain HTTP (`tls.enabled: false`) is for a local run
  only, and Quader's chart refuses it. The public endpoint's bounds of R-AGENT-022 are values (`search.limits`, the binary's defaults),
  and so is the edge whose `X-Forwarded-For` the search believes (`search.trustedProxies`, empty `# default`, a prefix of length 0
  refused).
- Quader's chart starts it on request: `docsSearch.enabled: true` (`false` `# default`) renders it as a Deployment of its own,
  `<release>-docs-search`, and puts `https://<release>-docs-search.<namespace>.svc:8443/mcp` into Quader's configuration (R-AGENT-020).
  The chart is Quader's one subchart ([Q-AGENT-39](#q-agent-39--quaders-chart-carries-the-docs-search-as-its-one-subchart)); Quader
  verifies the pod's certificate with the CA of the pod's own TLS Secret alone: the key `docsSearch.tls.caKey` (`ca.crt` `# default`),
  mounted into Quader's replicas and named by `agent.docs_search_ca_file`, never `trustedCA`; no Job mounts it, since the migration
  Job runs before the Certificate has written the Secret
  ([Q-AGENT-40](#q-agent-40--quader-verifies-the-docs-search-with-the-ca-of-its-own-secret-never-with-trustedca)).
- The release publishes the chart beside Quader's, with the digests of both images written into its values; `release-helm-gh` waits for
  the job `docs-search` and fails when a digest is missing or another, or when the release's tag does not resolve to it.

Acceptance criteria:

- Chart cases: the Deployment, its two containers with read-only roots, the network policy; Quader's chart with `docsSearch.enabled`
  renders the Deployment beside Quader's and sets the address
  ([docs_search_chart_test.go](../../test/chart/docs_search_chart_test.go): `TestR_AGENT_019_TheDocsSearchChartRendersOnePodOfTwoContainers`,
  `TestR_AGENT_019_TheDocsSearchNetworkPolicyAdmitsOnlyTheNamedPeers`, `TestR_AGENT_019_TheDocsSearchChartRefusesAnOpenOrUnverifiableSearch`,
  `TestR_AGENT_019_QuaderStartsTheDocsSearchOnRequest`, `TestR_AGENT_019_TheReleasePublishesTheDocsSearchChart`).
- In the integration area `docssearch`, an `INSERT` through the binary's connection is refused, also as the owner of the table
  ([docssearch_test.go](../../test/integration/docssearch/docssearch_test.go)).
- Not in CI: on a kind cluster the pod became ready in about 11 s and answered over HTTPS with a verified certificate
  ([docs-search.md](../developer/docs-search.md#the-pod)); its search route comes with R-AGENT-021.

### R-AGENT-020 · An installation's agent searches its own pod or the URL its administrator enters
Priority: **P1** · Covers: quader-only

Built (package AG-7): `MCPDocs` of [docs.go](../../internal/agent/docs.go), behind the interface `Docs`, on the go-sdk's streamable
client; the configuration keys `agent.docs_search_url` and `agent.docs_search_ca_file` in
[agent.go](../../internal/config/agent.go), the clients in `agentClients` of [wire_agent.go](../../internal/app/wire_agent.go). Tests:
`TestR_AGENT_020_*` of `internal/agent` and the subtest `R-AGENT-020` of the integration area `agent`, against an MCP server of the test
that stands in for `docs-search` (AG-3 builds the real one; a test against it waits for AG-4's pod); the trust of the configured
address `TestR_AGENT_020_TheDocsSearchCA*` of `internal/app` and `internal/config`.

- The agent is an MCP client of `docs-search` and offers the model its two tools, `search_docs` and `read_page`
  ([Q-AGENT-18](#q-agent-18--the-installations-agent-is-an-mcp-client-of-docs-search)).
- The address is the chart's own pod when `docsSearch.enabled` sets it (configuration `agent.docs_search_url`, which then leads:
  `409 managed_by_config`), else `docsSearchUrl` of the setting (the central endpoint, for example), else none: the agent then has no
  docs tools. Nothing leaves an installation by default. One answer of either is read up to 1 MiB and 16,384 values; a larger one is a tool
  error that names the bound and nothing of the answer
  ([Q-AGENT-73](#q-agent-73--what-the-model-endpoint-and-the-docs-search-send-is-bounded-in-bytes-a-messages-tool-calls-in-number),
  [Q-AGENT-8860](#q-agent-8860--a-turn-keeps-1-mib-of-its-tools-results-and-decodes-no-text-of-more-than-16384-values)).
  Either address is `https`, or `http` to a loopback address
  ([Q-AGENT-29](#q-agent-29--the-docs-searchs-address-follows-the-endpoints-rule)).
- The connection is a client of the outbound factory with the purpose `docs_search`, the address policy on.
- The configured address alone may name its own CA bundle, `agent.docs_search_ca_file` (the chart's pod has a certificate of an
  in-cluster issuer): its client verifies `agent.docs_search_url` against that bundle instead of the system roots and
  `proxy.outbound.tls.ca_files`, and no other client of the installation trusts the bundle. An unreadable bundle, or one without a PEM
  certificate, refuses the start; the key without an `https` `agent.docs_search_url` is a configuration error. The administrator's
  `docsSearchUrl` is verified as every outbound connection is, against the system roots and `proxy.outbound.tls.ca_files`
  ([Q-AGENT-45](#q-agent-45--the-docs-search-pods-ca-is-trusted-for-its-address-alone)).

Acceptance criteria:

- Without an address, the tools sent to the stub hold neither docs tool.
- In the integration area `agent`, a turn whose stub stream calls `search_docs` gets the hits of a `docs-search` with the ten-page
  manual.
- With `agent.docs_search_ca_file`, the client of `agent.docs_search_url` connects to a server whose certificate the bundle signed and
  refuses one that another CA signed, a CA of `proxy.outbound.tls.ca_files` included; the model's client, the client of any other docs
  address and the default client of every other purpose refuse the bundle's server.

### R-AGENT-021 · The public endpoint: MCP over streamable HTTP, stateless, anonymous
Priority: **P1** · Covers: quader-only

**Built** (AG-5): `NewEndpoint` of [endpoint.go](../../internal/docssearch/endpoint.go), served by `serve` of
[cmd/quader-docs-search](../../cmd/quader-docs-search/serve.go) on its search listener; the Ingress
[ingress-mcp.yaml](../../deploy/helm/quader-docs/templates/ingress-mcp.yaml) and the rule of
[httproute.yaml](../../deploy/helm/quader-docs/templates/httproute.yaml) of the chart `quader-docs`. The central deployment is AG-6.

- `docs-search` serves MCP over streamable HTTP at `/mcp` in the stateless mode of `modelcontextprotocol/go-sdk` (v1.9.1), with the
  tools `search_docs` and `read_page` and nothing else, both marked read-only
  ([Q-AGENT-3](#q-agent-3--no-view-control-from-outside-the-manuals-search-may-be-public)). No credential is asked for or read. Each
  `POST` is answered by one JSON document, not an event stream
  ([Q-AGENT-42](#q-agent-42--the-public-endpoint-answers-json-not-an-event-stream)); every other path of the listener answers `404`.
- A caller's mistake (an argument out of bounds, a page or anchor the index lacks) is the tool's error with its message; any other
  failure is logged without the arguments and answered as a failed search.
- A query travels only in a `POST` body; `GET` and `DELETE` answer `405` with `Allow: POST`, and no URL carries a query
  ([Q-AGENT-13](#q-agent-13--the-central-endpoint-and-llmstxt)).
- The chart `quader-docs` routes `/mcp` of its hosts, exactly, to the Service of `quader-docs-search` in its namespace when
  `mcp.service` names it (empty by default): an Ingress of its own whose HAProxy Ingress keys verify the search's certificate by its
  Service's name and carry none of the site's annotations, and with `gateway.enabled` a rule of the HTTPRoute and a
  BackendTLSPolicy of the search ([Q-AGENT-43](#q-agent-43--mcp-gets-an-ingress-of-its-own)).
- The central endpoint at `quader-docs.guided-traffic.com/mcp` runs the newest release's chart, and every hit names its version.

Acceptance criteria:

- In the integration area `docssearch`, the go-sdk's client lists the two tools, searches and reads a section, and gets a tool's error
  for an unknown page and a limit out of bounds; `GET` and `DELETE /mcp` answer `405`
  ([docssearch_test.go](../../test/integration/docssearch/docssearch_test.go)).
- A chart case of `quader-docs` with `mcp.service` set renders the Ingress of `/mcp` with its keys, the HTTPRoute's rule and the
  search's BackendTLSPolicy, and names the endpoint to the site; without it none of them
  ([docs_chart_test.go](../../test/chart/docs_chart_test.go)).

### R-AGENT-022 · The public endpoint's limits, and what it keeps of a caller
Priority: **P1** · Covers: quader-only

**Built** (AG-5): [limit.go](../../internal/docssearch/limit.go) (`Limiter`, `ClientAddress`), the gate and the counters of
[endpoint.go](../../internal/docssearch/endpoint.go), the request log of [log.go](../../internal/docssearch/log.go); the flags of `serve`
([serve.go](../../cmd/quader-docs-search/serve.go)) and its `/metrics` on the ops listener.

- **Per address:** a token bucket per client address, an IPv6 client's `/64` as one ([Q-AGENT-19](#q-agent-19--the-public-endpoints-limits)):
  0.5 requests a second, a burst of 20 `# default (proposed)` (`--rate`, `--burst`). Every request to `/mcp` takes a token, a client's
  handshake included. The address is the TCP peer, or, when the peer lies in `--trusted-proxies` (addresses or CIDRs, a prefix of
  length 0 refused), the right-most address of `X-Forwarded-For` that is not a trusted proxy (as R-ARCH-006); no other header is read.
  A refusal answers `429` with `Retry-After`, the whole seconds until the bucket's next token.
- **Its memory:** the buckets live in the pod's memory, at most 100,000 `# default (proposed)` (`--max-clients`); beyond the bound new
  addresses share one bucket. A bucket that has refilled is dropped by a sweep every minute, whether or not anyone calls, and when the
  bound is reached; an address is so held at most its bucket's refill plus a minute after its last request, 100 s with the defaults
  ([Q-AGENT-63](#q-agent-63--a-bucket-is-dropped-at-the-first-sweep-after-it-refilled)).
- **All callers:** at most 16 requests at once per pod `# default (proposed)` (`--max-concurrent`); one more answers `503` with
  `Retry-After: 1`.
- **Sizes:** a request body of at most 16 KiB (`413` beyond); answers bounded by R-AGENT-018.
- **The order:** the address's token, the body with its size and the batch, then the slot, held only while the search answers. A body that
  arrives slowly waits alone, until the server's read timeout of 30 s ([Q-AGENT-74](#q-agent-74--a-slot-of-the-public-endpoint-is-taken-once-the-requests-body-is-there)).
- **One call a request:** a JSON-RPC batch answers `400`. go-sdk serves batches to a client of a protocol version before 2025-06-18,
  and one token would pay for as many calls as 16 KiB hold.
- **What it keeps:** nothing but the buckets above, in memory. The request log line holds method, path, status, duration and bytes, never an address, a forwarded
  header or a query; no metric label holds either. Metrics on the ops listener's `/metrics`:
  `quader_docs_search_requests_total{tool,outcome}` (`ok`, `invalid_argument`, `unknown_page`, `error`) and
  `quader_docs_search_refused_total{reason}` (`rate`, `concurrency`, `body`, `batch`).

Acceptance criteria:

- A unit test of the limiter: the 21st request of an address within a second is refused, another address passes, an IPv6 `/64` is one
  bucket, the bound shares a bucket and a refilled bucket is dropped; with no other call, the minute's sweep drops an address called
  once, keeps a bucket not yet refilled, and ends with its context; with the defaults an address is gone at the first sweep after its
  refill, at most 100 s after a drained bucket's last request and 62 s after a single request; a peer outside `--trusted-proxies` is
  keyed by itself whatever `X-Forwarded-For` says ([limit_test.go](../../internal/docssearch/limit_test.go)).
- A unit test of the endpoint: one request beyond the bound at once answers `503` with `Retry-After: 1`, a body above 16 KiB `413`, a
  batch `400`, each counted by its reason, and no log line holds the address or the query. With one slot, a request whose body does not
  arrive leaves the next one served, and a body too large or a batch is refused as such while the slot is taken.
- In the integration area `docssearch`, a burst from one address is refused with `429`, and the log holds neither the address nor the
  query ([docssearch_test.go](../../test/integration/docssearch/docssearch_test.go)).

### R-AGENT-023 · `llms.txt` at the site's root
Priority: **P1** · Covers: quader-only

**Built** (AG-5): `llmsTxt` of [docsite.go](../../internal/docsite/docsite.go), the flag `--mcp-url` of
[cmd/quader-docs](../../cmd/quader-docs/main.go), which the chart sets to `/mcp` of the site's origin when `mcp.service` is set.

- `quader-docs` serves `llms.txt` at the root of its base path (`/llms.txt` with the default `/`), built with the manual in the form of
  llmstxt.org: the site's title, one paragraph of what Quader is, the release, the MCP endpoint's address when `mcp.service` is set, and
  every page of the manual by section with its title, its address (absolute where the site knows its own, else below the base) and its
  summary. `text/plain; charset=utf-8`, the headers of every answer of the site.

Acceptance criteria:

- A unit test of `internal/docsite`: `llms.txt` lists every page of the manual's navigation once, names the MCP endpoint only where it is
  given, and lists the pages below the base without the site's address ([docsite_test.go](../../internal/docsite/docsite_test.go)).

## Tests and what they cost

No format adds anything: a format's forms come from `api/openapi.yaml`, held by one unit test for all. No model runs in CI: the loop
runs against the stub.

| Tier | What | Run time, data |
|---|---|---|
| Unit | the loop against the stub, the registry and its completeness, the splitter, the fusion, the limiter, `llms.txt`; the view in words before the last question, names and never ids or hashes, every parameter of the registry a name or left out, the cut at 4 KiB | milliseconds, bytes (the view's six tests about 0.02 s, 6 KiB for the cut); the registry's tests over `api/openapi.yaml` and the templates about 2 s, the web's about 1 s (built); the splitter's test of the release's manual about 0.3 s |
| Web unit | the panel, the stream's reader, the history and its sign-out, the marks, the view without secrets, the Markdown; the fill of the form of a new repository and of the dialog of a new project; the trail, the button by allowed and the deny list, the visitor's panel that stores nothing, the keys' hint on the line of **Send** | about 0.5 s, bytes (built: 19 tests; AG-11 adds 6) |
| Integration `agent` | the setting, rights, secrets, history, limit, one turn at a time across replicas, the round trip, the docs tool, who may use it, a visitor's turn, the usage read; the view the stub sees, the same for a repository the user may not read as for one that does not exist; a status that names nothing of the endpoint | about 8 s, kilobytes (built: four tests, one replica of `web`, one of `api` for the usage read, a pool of the test's own as a second replica, a stub endpoint and an MCP stub) |
| Unit | the model's SPDX document from `model.sums`, and the release job's `model-refs.sh` against it | tens of milliseconds, bytes |
| Unit (`ciworkflows`) | the stage `docs-search-source` copies every package of the three programs' closure for linux/amd64 and linux/arm64; the indexer is built without the commit and the date | 0.8 s (two `go list -deps`), no data |
| Unit (`docssearch`) | the limiter, the client address, the endpoint's `503`, `413`, batch refusal and log, a slow body that holds no slot | about 10 ms, bytes |
| Unit (`agent`) | the bounds of what the endpoint and the docs search send, lowered to 4 KiB; the 33rd tool call of a message | about 0.1 s, kilobytes |
| Integration `docssearch` | a ten-page manual indexed with a stub embedder of 8 dimensions and searched, a refused write, a refused model; the go-sdk's client over `/mcp` (0.01 s), a refused burst of 21 requests (0.04 s) | 2.7 to 2.9 s of a throwaway pgvector container (its image 174 MB compressed, pulled once per runner), kilobytes |
| SBOM generator (`sbom-generator` of Test and Release) | the test image carries a 1 KB SPDX document; both attestations must name its package with the document's CPE alone | one more file in the two-platform build the check runs anyway; not measured apart |
| Nightly `docs-search-index` (large, lane 3) | the release's index build on amd64 with the real model, the card, the product's ranking of 54 questions against the floors | about 12 minutes estimated (not yet run): the model's 390 MB, the pgvector image, the builds of the indexer and the check, the index (3.6 to 5.5 min in Docker on the development machine) |
| Chart | `quader-docs-search`, `docsSearch.enabled`, the release's digests of the chart, the path rule of `quader-docs` | about 0.4 s for the docs search's five tests, no data |
| Render | the panel's seven states on the form of a new npm repository (`new-npm-assistant`: empty, streaming, an answer, a filled form, the limit, a failure of the model endpoint, off), both schemes, wide and narrow, English and German; the settings page `admin-assistant` and the usage page `admin-assistant-usage` (built); a visitor's empty panel on the start page (`projects-anonymous-assistant`) | the panel 42 pictures per language, the walk 15 s of a render leg (measured locally), kilobytes |

No model runs in CI. The real model is checked where it runs: the release's index build and every start of `serve` embed the model
card's example and stop when it differs (R-AGENT-017), and `QUADER_DOCS_SEARCH_MODEL` runs the same check as a unit test on a machine that
has the model's files (1.2 to 6 s). Each push compiles the binary for both platforms and checks that it is static (seconds of the job
`build-no-node`). The nightly runs the release's index build on amd64 with the real model every night (Q-AGENT-26). The release gains
the job `docs-search`, beside the image job and holding none of it back; its index build took 3.6 to 5.5 minutes of wall time on the
development machine's Docker (R-AGENT-016); the runner's time is first measured by the nightly.

## Decisions

The owner decided Q-AGENT-1 to Q-AGENT-13 in the interview of 2026-12-14; each question from Q-AGENT-15 on was decided by the
development agent from the listed options, and the choices stand until the owner objects. Q-AGENT-27 to Q-AGENT-33 and Q-AGENT-45 were
decided while AG-7 was built, Q-AGENT-34 to Q-AGENT-36 while AG-8 was built, Q-AGENT-47 to Q-AGENT-50 while AG-9 was built,
Q-AGENT-53 to Q-AGENT-56 while AG-10 was built, Q-AGENT-58 to Q-AGENT-61 while AG-11 was built, Q-AGENT-65 while AG-12a was built, on the owner's words of 2026-12-16: "ein Admin muss die Usage pro User (token in / out)
nachvollziehen können", "es muss möglich sein den Agent Chat für alle User freizugeben oder zu sperren und mit white/black-lists für
spezifische User zu konkretisieren", "es müssen auch anonyme user freigegeben oder gesperrt werden können, damit sie sich beim
einrichten von public repos unterstützen lassen können", "der Agent muss wissen wohin der Nutzer gerade Navigiert hat und muss
daduech in der Lage seine eine Nutzerfrage im aktuellen Kontext zu beantworten". The owner reversed Q-AGENT-60 and decided Q-AGENT-72
on 2026-12-17 (AG-13).

### Q-AGENT-1 · A chat in Quader's UI on the administrator's model endpoint; quader-docs gets no chat

Status: **Decided by the owner on 2026-12-14**: "Option A".

**Choice:** a chat built into Quader's UI, on the OpenAI-compatible endpoint the instance administrator enters; without one the
feature is off. The public site `quader-docs` gets no chat.

**Applied in the spec:** R-AGENT-001, R-AGENT-013.

### Q-AGENT-2 · The agent reads and prepares; the user clicks

Status: **Decided by the owner on 2026-12-14**: "Agent liest und bereitet vor, Nutzer klickt".

**Choice:** every write is the user's click; no tool writes.

**Applied in the spec:** R-AGENT-004, R-AGENT-011, R-AGENT-014.

### Q-AGENT-3 · No view control from outside; the manual's search may be public

Status: **Decided by the owner on 2026-12-14**: "Option C, ich habe es mir überlegt. Der MCP steht nur dem eingebetteten Agent zur
Verfügung."

**Choice:** the tools are the embedded agent's only, called in process: Quader has no MCP endpoint, and the UI of `quader-docs` nothing
agentic. Only the manual's search is offered to other agents.

**Applied in the spec:** R-AGENT-003, R-AGENT-021.

### Q-AGENT-4 · A separate read-only PostgreSQL with pgvector, released per release

Status: **Decided by the owner on 2026-12-14**: "bei RAG denke ich an eine seperate ReadOnly Postgres bei der wir nur den Inhalt
releasen und die auf Wunsch mitgestartet wird. Das wird nicht zu den Bewegungsdaten einer Installation gelegt".

**Choice:** the index lives in a PostgreSQL of its own with pgvector, whose content each release ships, started on request, never in
an installation's operational database; the search is hybrid, a `tsvector` beside the vectors. An installation's database keeps needing
`pg_trgm` and `fuzzystrmatch` only (migrations 00214 and 00376); pgvector is no contrib module and lives in the pod's own image.

**Applied in the spec:** R-AGENT-016, R-AGENT-018, R-AGENT-019.

### Q-AGENT-5 · The query embedding runs in the docs-search pod, never inside another workload

Status: **Decided by the owner on 2026-12-14**: "Auf keinen Fall startet dieser Pod "irgendwo mit". Er läuft separat, seine cpu Zeit
wird damit separat erfassbar".

**Choice:** the model runs in the `docs-search` pod, pinned per release with the vectors; the pod is its own Deployment.

**Applied in the spec:** R-AGENT-017, R-AGENT-019.

### Q-AGENT-6 · Images per release on the registry; one pod of two containers

Status: **Decided by the owner on 2026-12-14**: "Ja gerne als separates Image. Der vectorisierer & die postgres dürfen aber wieder als
ein Pod zusammengefasst werden."

**Choice:** images per release on the registry, not GitHub Pages (offline installations, digest and rollback, the owner's reduction of
GitHub of 2026-11-29); the vectorizer and PostgreSQL form one pod of two containers.

**Applied in the spec:** R-AGENT-016, R-AGENT-019.

### Q-AGENT-7 · Everything the UI can do is a tool; the user's click saves

Status: **Decided by the owner on 2026-12-14**: "Option C mein bester".

**Choice:** every view navigable and every form fillable, details and delete dialogs included; a registry (views: route and state;
forms: id and the schema from `api/openapi.yaml`) generates the tools, and a test fails a view or form without an entry; token values
never reach the model.

**Applied in the spec:** R-AGENT-005, R-AGENT-010 to R-AGENT-012.

### Q-AGENT-8 · Rule 1 is narrowed to attribution

Status: **Decided by the owner on 2026-12-14**: "Option a".

**Choice:** the agent feature names its model API and the embedding model it ships, with its licence, as any dependency
([rules.md](../projektplan/rules.md#2--hard-rules) rule 1 says so since 2026-12-14).

**Applied in the spec:** R-AGENT-017.

### Q-AGENT-9 · Written new on libraries; Cogpit's design is the reference

Status: **Decided by the owner on 2026-12-14**: "Option c, du sollst dich dazu aber erstmal umschauen welche Libs wir anbinden
könnten."

**Choice:** the code is written new on libraries, not copied from Cogpit; Cogpit's design is the reference: one dispatch point for
every tool call, and the UI's state as the engine's state (`ui_state`, `ui_navigate`).

**Applied in the spec:** R-AGENT-003, R-AGENT-011.

### Q-AGENT-10 · The chat client is openai-go v4, and the loop is written in Quader

Status: **Decided by the owner on 2026-12-14**: "openai-go v4 direkt, Schleife selbst schreiben".

| Option | Against |
|---|---|
| (a) `github.com/openai/openai-go/v4`, the loop in Quader (chosen) | |
| (b) Genkit Go | its OpenAI-compatible plugin sits on `openai-go` v1, its MCP on another library, its Agents API is a preview |
| (c) Eino | before 1.0, a graph framework for a loop that needs none |
| (d) LangChainGo, `go-openai` | maintenance disputed, unofficial |

**Choice:** (a).

**Applied in the spec:** R-AGENT-003.

### Q-AGENT-11 · The vectorizer is Quader's own Go binary docs-search on hugot, measured first

Status: **Decided by the owner on 2026-12-14**: "Eigenes Go-Binary mit hugot, Messung als erster Schritt".

**Choice:** the binary `docs-search` with hugot's pure Go backend embeds the queries, serves the search and the public endpoint, and
embeds the manual at release time: one code and one model for index and query. The measurement AG-1 comes first; if hugot fails, the
TEI CPU image (`docs-embedder-tei`) and a Go API container take its place, three containers in the pod.

**Applied in the spec:** R-AGENT-016, R-AGENT-017, Q-AGENT-14.

### Q-AGENT-12 · Conversations live in the browser only

Status: **Decided by the owner on 2026-12-14**: "Verlauf nur im Browser".

**Choice:** local storage per user and instance, cleared at sign-out; each turn sends the history; the server keeps nothing and logs no
content, only usage (tokens, tool calls) for a per-user limit. A forged history gains nothing: every tool runs with the user's rights.

**Applied in the spec:** R-AGENT-006 to R-AGENT-009.

### Q-AGENT-13 · The central endpoint and llms.txt

Status: **Decided by the owner on 2026-12-14**: "A".

**Choice:** `quader-docs.guided-traffic.com/mcp`, an ingress path rule to the docs-search pod, and `/llms.txt` at the site's root,
served by the docs server; queries only in `POST` bodies, never in a URL. The defaults stated in the interview stand: the chat only for
signed-in users; the public endpoint's limits are a token bucket per client address (from `X-Forwarded-For` of the trusted edge only,
in memory, never logged), a global cap on concurrent requests and caps on request and answer size; one chart, `quader-docs-search`,
serves an installation and the central deployment.

**Applied in the spec:** R-AGENT-002, R-AGENT-021 to R-AGENT-023.

### Q-AGENT-14 · The embedding model and its runtime

Status: **Decided by the measurement AG-1 on 2026-12-16** — the owner's Q-AGENT-11 lets a measurement choose; its method, questions
and raw numbers are in [hack/docs-search-measure/README.md](../../hack/docs-search-measure/README.md).

Measured on an Apple M1 Ultra (darwin/arm64, Go 1.27.5, `CGO_ENABLED=0`, hugot v0.9.1) under a load of 21 to 58; one query's cost is CPU
time with `GOMAXPROCS=1`; hits ranked by page on 30 questions, 15 German and 15 English. Lexical search alone found an expected page in the
top five for 0.17 of them (`websearch_to_tsquery`) or 0.63 (its terms joined with OR).

| Option | What it is | Measured by AG-1 |
|---|---|---|
| (a) `ibm-granite/granite-embedding-97m-multilingual-r2` on hugot's pure Go backend | Apache-2.0, ModernBERT, 384 dimensions, 32,768 tokens, German among its 52 enhanced languages, ONNX files shipped | runs, the model card's similarities to 4 decimals; one query 33 ms (217 ms without `GOEXPERIMENT=simd`); 1.3 GiB with the model loaded; the manual's 1,174 chunks in 373 s of CPU (about 1.5 min on 4 cores, derived); hit@5 1.00, MRR 0.79 (German 0.73, English 0.84) |
| (b) `Qwen/Qwen3-Embedding-0.6B` on hugot's pure Go backend | Apache-2.0, 0.6B parameters, 32 to 1,024 dimensions, 32k tokens; a query needs an instruction prefix | runs from an export without a key-value cache (the onnx-community export is refused); one query 489 ms (3.5 s without simd); 4.7 GiB; the manual in 3,552 s of CPU (about 13.5 min on 4 cores, derived); hit@5 1.00, MRR 0.81 (German 0.84, English 0.79) |
| (c) Either model on `huggingface/text-embeddings-inference` `cpu-1.10` (`docs-embedder-tei`) | the fallback of Q-AGENT-11 if (a) and (b) fail on hugot | not needed: both run on hugot |

**Choice:** (a), granite on hugot's pure Go backend built with `GOEXPERIMENT=simd`. Both models find an expected page in the top five
for every question, German included, and Qwen3's lead of one question at hit@1 is within what 30 questions can separate; granite costs a
fifteenth of the CPU per query, a tenth to index the manual and a quarter of the memory, so the docs-search pod stays small and the
release's index build short. The TEI fallback and its third container are not built.

Not measured, and carried to AG-3: linux/amd64 and the runner's CPU (the 4-core figures derive from CPU time here); pgvector's
`halfvec` rounding; quantised graphs; questions with exact names. An even reciprocal rank fusion with the lexical ranking lowered
granite's MRR to 0.72, mostly in German: R-AGENT-018's weights are set by AG-3.

**Applied in the spec:** R-AGENT-017 names granite, its runtime and its pooling; R-AGENT-018 leaves the fusion's weights to AG-3.

### Q-AGENT-15 · A turn is taken only in a UI session and streams server-sent events

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A UI session only; one `POST` that answers `text/event-stream` (chosen) | The chat is the panel's; the endpoint's budget is not a general model proxy for scripts with a token; one request per turn, through the edge as any response | A script cannot drive the assistant |
| (b) Sessions and tokens | Automation | Any token holder spends the administrator's model budget on anything |
| (c) A WebSocket | Both directions | A second transport through the edge for what one stream carries |

**Choice:** (a), with `403 session_required` for a token.

**Rationale:** the actions go to the browser and come back as the next turn, so the server never waits on the browser. The development
agent would revisit this if the owner wants the assistant from a command line.

**Applied in the spec:** R-AGENT-002.

### Q-AGENT-16 · The model endpoint speaks https, or http to loopback, with a key or without

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `https`, or `http` to loopback, always (chosen) | What the tools return is the user's data; it never crosses a network in plain text; the same rule as openai-go's credential transport and Q-TFP-17 | A model server in the cluster needs TLS |
| (b) As openai-go: plain `http` only without a key | A plain in-cluster model server works | Package names, settings and questions in plain text on the network |

**Choice:** (a).

**Rationale:** the rule is Quader's own check at the setting, so it holds whatever the library does. The development agent would revisit
this if the owner wants a plain in-cluster endpoint behind an explicit switch.

**Applied in the spec:** R-AGENT-001.

### Q-AGENT-17 · The bounds of a turn and the daily limits per user

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Per user and UTC day, turns and tokens, rows in PostgreSQL; per turn 10 model calls, 120 s, 1 MiB in, 32 KiB per tool result (chosen) | The same figure on every replica; a day is what a person reads; a turn that loops on tools ends | A row write per turn |
| (b) Buckets in Valkey (R-ARCH-034) | No table | A rate, not a budget a person can read; lost with Valkey |
| (c) No turn bound | | A model that calls tools in a loop spends the day's budget in one turn |

**Choice:** (a), with 200 turns and 2,000,000 tokens a day as the proposed defaults.

**Rationale:** the history is sent with each turn, so tokens grow with a conversation's length; 2,000,000 holds about a hundred turns of
a long conversation. The development agent would revisit the numbers with the first installation's usage.

**Applied in the spec:** R-AGENT-003, R-AGENT-009.

### Q-AGENT-18 · The installation's agent is an MCP client of docs-search

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) MCP, the same endpoint the public serves (chosen) | The installation's own pod and the central endpoint are one client and one URL setting; one protocol to test | MCP's framing for two calls |
| (b) A plain JSON API beside MCP | Smaller | Two surfaces of one search; the central endpoint would need both |

**Choice:** (a).

**Rationale:** the owner's default that an installation may use the central endpoint by URL needs the public protocol. The development
agent would revisit this if MCP's cost per call shows in AG-1's latency.

**Applied in the spec:** R-AGENT-020.

### Q-AGENT-19 · The public endpoint's limits

Status: **Decided by the development agent on 2026-12-16**, within the owner's shape of Q-AGENT-13 — the numbers stand until the
owner objects.

| Option | For | Against |
|---|---|---|
| (a) 0.5 per second and a burst of 20 per address, an IPv6 `/64` as one; 100,000 buckets; 16 at once; 16 KiB in (chosen) | An agent's few searches for one question pass; a loop is slowed within seconds; memory stays bounded | Callers behind one address share a bucket |
| (b) A bucket per full IPv6 address | | One client with a `/64` gets 2^64 buckets |
| (c) Buckets in Valkey | One budget across replicas | A Valkey for a stateless public pod |

**Choice:** (a).

**Rationale:** the cap of 16 at once bounds the embedding's CPU per pod; AG-1's latency per query sets it if one CPU serves fewer. The
development agent would revisit the numbers after the central endpoint's first month.

**Applied in the spec:** R-AGENT-022.

### Q-AGENT-20 · The view state travels with each turn, so ui_state ends no turn

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `view` in each turn's body; `ui_state` answers from it (chosen) | A question about what the user sees costs no round trip | The body carries the view each time (a few hundred bytes) |
| (b) `ui_state` as an action the browser answers | | Every such question ends the turn and costs a second one |

**Choice:** (a).

**Rationale:** the view is the browser's anyway and secret-free by R-AGENT-005. The development agent would revisit this if a view's
state outgrows the body.

**Applied in the spec:** R-AGENT-002, R-AGENT-011.

### Q-AGENT-21 · The answer is Markdown without HTML and images, and a foreign link shows its address

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Markdown without raw HTML and images; a foreign link shows its address and opens on a click (chosen) | Text a tool read cannot make the browser fetch an address with data in it; the user sees where a link goes | No pictures in answers |
| (b) Plain text | Nothing to sanitize | Lists, code and links unreadable |
| (c) The README sanitizer as it is | One renderer | It allows images |

**Choice:** (a).

**Rationale:** an image in an answer would be fetched without a click, the shortest way for an injected text to send data out. The
development agent would revisit this if answers need pictures from the installation itself.

**Applied in the spec:** R-AGENT-015.

### Q-AGENT-22 · The search fuses the vector ranking with a ranking of exact names

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

Measured by [hack/docs-search-eval](../../hack/docs-search-eval/README.md) on the 30 questions of AG-1 and 12 that ask for an exact name
(MRR by page).

| Option | For | Against |
|---|---|---|
| (a) Vectors at 1, the full text of the question (`websearch_to_tsquery`) at 1 | the plan's even fusion | MRR 0.744; the 30 fall from 0.786 to 0.759, German most |
| (b) Vectors alone | one list; the 30 at 0.786 | an exact name the vectors miss stays missed: the 12 at 0.626 (`--skip-duplicate` at rank 16, `--scope-file` at 20) |
| (c) Vectors at 1, the question's lexemes joined by OR at 0.1 | the best full-text weight: the 30 at 0.824 | 5 questions up and 3 down, within what 30 questions can separate; the 12 stay at 0.632 |
| (d) Vectors at 1, exact names at 2 (chosen) | MRR 0.835, hit@5 1.00; the 12 at 0.958; a question without a name keeps its vector ranking | the name rule was written after a first run had shown the 12 questions' failures; a name of another shape is no name to it |

**Choice:** (d). Weight 4 gave the same order as 2; weight 1 left two names at rank 2.

**Held out:** because the rule was written after the 12 questions' first run, 12 more exact names
([held-out-names.json](../../hack/docs-search-eval/held-out-names.json)) were written afterwards from pages and keys the tuning had not
looked at, and committed before their first run. On them the fusion ranked every expected page first (MRR 1.000, hit@1 1.00), the
vectors alone reached MRR 0.564 and hit@5 0.67, and the rule took 11 of 12 names: `Proxy-Authorization`, a header without `X-`, is no
name to it, and the vectors found its page first. The rule is not revised: it did not drop on names it had not seen.

**Rationale:** an exact name is what the vectors miss and what the full text of a question finds only among the noise of its other
words; a phrase per name finds the page that names it. The development agent would revisit this when users' questions show names of
another shape, or when a full-text list gains more than noise on a larger set of questions.

**Applied in the spec:** R-AGENT-018.

### Q-AGENT-23 · The docs search is a static binary without hugot's Session

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

hugot's package `hugot` imports its CUDA backend (`gomlx/compute-cuda`), whose loader (`purego`) links the binary dynamically against the
C library even with `CGO_ENABLED=0`. The release's distroless base `static-debian13` has no C library, and a binary built on Alpine asks
for musl's loader: the first index build failed with `quader-docs-search: not found`.

| Option | For | Against |
|---|---|---|
| (a) hugot's packages `backends` and `pipelines`, as `NewGoSession` and `NewPipeline` use them (chosen) | a static binary on the release's one base; no CUDA code in the image | 30 lines that follow hugot's session code, checked by the archtest and the card's example |
| (b) A base with the C library (`distroless/base-debian13`) | hugot's API as documented | a second runtime base to pin and scan; a CUDA loader in a pod that has no GPU; the builder's C library must match the base's |
| (c) A build tag in hugot that leaves CUDA out | upstream | not there in v0.9.1 |

**Choice:** (a), held by `CheckDocsSearchStatic` and by the static check of the job `build-no-node`.

**Rationale:** one base for every image of the release, and nothing loaded at run time. The development agent would revisit this when
hugot offers its session without CUDA, or when the docs search should use a GPU.

**Applied in the spec:** R-AGENT-017.

### Q-AGENT-24 · The index is built once on the build platform for both platforms

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Once on the build platform; both platforms' images take its data directory (chosen) | one embedding run per release; no emulation | a data directory crosses architectures; both are little-endian 64-bit with the same alignment, and the build sets the C locale. Verified once: the `linux/amd64` image (under emulation) opened the directory an `arm64` build wrote and answered a vector, a phrase and a join query |
| (b) Once per platform, the other under emulation | each directory written by its own architecture | the embedding under QEMU, many times the CPU of (a) |
| (c) In the pod at its start | no data directory in an image | every pod embeds the manual for minutes and needs the model's CPU before it is ready |

**Choice:** (a), with `initdb --locale=C`, so no text ordering depends on the C library of either architecture.

**Rationale:** the index is a pure function of the release, and the embedding is its one costly step. The development agent would
revisit this if an architecture's PostgreSQL refused the other's directory.

**Applied in the spec:** R-AGENT-016.

### Q-AGENT-25 · The integration area runs its own pgvector container

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The integration stack's PostgreSQL (`INTEGRATION_POSTGRES_IMAGE`, `library/postgres`) has no pgvector.

| Option | For | Against |
|---|---|---|
| (a) A throwaway container of `DOCS_SEARCH_POSTGRES_IMAGE` in the area, with the stack's certificates and `pg_hba.conf` (chosen) | the release's own base, tested as it ships; the stack, the UI profile and the Compose setup stay as they are | a second to start it per run, and a pull of 174 MB (the amd64 image, compressed) on a runner that does not hold it |
| (b) The stack's PostgreSQL on the pgvector image | one server | every tier and the Compose setup on another image for one area; the stack restarted |
| (c) pgvector built into the stack's image | the same image name | an image of our own to build and pin |

**Choice:** (a), the pattern of the Valkey area's throwaway server.

**Rationale:** the smallest change: one area needs pgvector, and the other areas run what they ran. The development agent would revisit
this if another area needs pgvector.

**Applied in the spec:** R-AGENT-016.

### Q-AGENT-26 · The release's index build runs every night on amd64 with the real model

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The release builds the index on the build platform of its job `docs-search`, the large class on amd64; the index was built and measured
on arm64 only (natively and in Docker's VM). GoMLX's amd64 kernels (AVX2, AVX-512) are other code than the NEON kernels measured.

| Option | For | Against |
|---|---|---|
| (a) Every push in Test and Release | every change checked before it lands | about 12 minutes of a large runner per push for a check whose risk is the model's runtime, not the change (CLAUDE.md: tests stay runnable) |
| (b) A push leg only when the docs search's code, `model.sums`, `go.mod` or the Containerfile changes | before the release that carries such a change | a path list to keep in step with the stages; a GoMLX or hugot bump comes through `go.mod`, which most dependency pushes touch |
| (c) In the release before the images are pushed | the release's own run | the release would still be the first amd64 run, and a failure is found while publishing |
| (d) The nightly, one job on the large class at the end of lane 3 (chosen) | the release's stages on the release's runner class every night, within a day of any change; lane 3 ends at about 178 of lane 1's 260 minutes, so the night is no longer | a change released on the day it lands is checked the night after |

**Choice:** (d), with the floors of hit@5 for the product's ranking: AG-1's 30 questions 0.93 (28 of 30), each of the two sets of 12
exact names 0.91 (11 of 12). Measured on arm64: 1.00 for each. Two of the 30 rank their page fifth (de01, de13), so a vector that moves
within the card's tolerance of 0.002 can push them out of the top 5; a third miss is no longer such an edge. The exact names rank on their
phrases, which do not depend on the platform; one miss of 12 is allowed for a vector that changes a tie.

**Rationale:** the risk is the model's runtime on amd64 and the index's quality there, which changes with a dependency, not with a
push's own lines. No cheaper place runs before every release without running on pushes; the nightly costs one runner job a night and
finds a broken runtime before the next release a day later at the latest. The development agent would revisit this when a release
fails in `docs-search` on something the nightly did not show.

**Applied in the spec:** R-AGENT-016, R-AGENT-018.

### Q-AGENT-27 · A turn is one answer, and done carries what the history appends

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-002 named the events but not how the browser's history learns what the model said and what the server's tools returned, nor
whether a cut turn resumes.

| Option | For | Against |
|---|---|---|
| (a) One `POST` answer, not resumable; `done` carries the messages to append: the model's last message and, when it awaits actions, the results of the tools the server ran for it (chosen) | The browser's history is complete without parsing `text` pieces; the next turn holds every `tool_call_id` the model expects; nothing is kept on the server | The rounds before the last of a turn (a read, then text) are not in the history, only their outcome |
| (b) `done` carries every message of the turn | The model sees its earlier reads in the next turn | The history grows by every tool result, the token budget with it |
| (c) A resumable stream of R-API-051 with `id` and `Last-Event-ID` | A cut connection resumes | The server would keep the turn's events, which R-AGENT-007 rules out |

**Choice:** (a). A cut turn is sent again; its tokens are charged once per call that happened.

**Rationale:** the history is the browser's (Q-AGENT-12) and each turn sends what a turn takes of it (Q-AGENT-18430); carrying only the last round keeps it short.
The development agent would revisit this if answers suffer from the missing earlier rounds.

**Applied in the spec:** R-AGENT-002; [api-and-ui.md](api-and-ui.md) R-API-051 names the turn as a stream that does not resume.

### Q-AGENT-28 · The key goes to the endpoint's origin only, and follows no redirect

Status: **Decided by the development agent on 2026-12-16**, amended 2026-12-24 (package SRL-CREDHOST-1, SR-297: a kept key is bound to
the scheme and the port too) — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Quader's client adds `Authorization: Bearer` on the endpoint's origin only, after openai-go's checks; no redirect is followed; a sealed key stays only at the same scheme, host and port, for a save and for a test alike (chosen) | The key never reaches another host, a redirect's target included; the library never sees it, so its credential rules and its environment (`OPENAI_*`) play no part | A model server behind a redirect has to be entered at its final address |
| (b) `option.WithAPIKey` of openai-go | Less code | The library decides where the key goes and reads environment variables |

**Choice:** (a). Removing the endpoint removes the key. A stored `secretRef` is bound by its folder alone, so it stays on another port or
host of its domain, and a test reads it for the endpoint tested.

**Rationale:** the key is the administrator's spend at a third party; the rule is Quader's own. The development agent would revisit
this if an endpoint needs another header than Bearer.

**Applied in the spec:** R-AGENT-001.

### Q-AGENT-29 · The docs search's address follows the endpoint's rule

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `docsSearchUrl` and `agent.docs_search_url` are `https`, or `http` to loopback (chosen) | The questions the model searches for are the users' words; the same rule as the endpoint's | AG-4's pod in the cluster needs TLS, as Quader's other in-cluster services have |
| (b) Plain `http` allowed for the docs search | A pod without a certificate works | Questions in plain text on the network |

**Choice:** (a).

**Rationale:** a search query says what a user works on. The development agent would revisit this if AG-4 finds TLS for the pod
costlier than its worth.

**Applied in the spec:** R-AGENT-020.

### Q-AGENT-30 · A refused history is 400 malformed_request

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects. **Superseded by
[Q-ARCH-1518](architecture.md#q-arch-1518--a-refusal-has-the-status-of-its-kind)** on 2026-12-22: `422 validation_failed` at the same pointer.

R-AGENT-002 said `400 invalid_request`, which is no code of the catalogue.

| Option | For | Against |
|---|---|---|
| (a) `400 malformed_request` with the message's pointer (chosen) | The catalogue's code for a body that breaks the operation's rules; the pointer names the message | |
| (b) A new code `agent_history_refused` | Specific | A code for what the pointer already says |

**Choice:** (a). A `developer` message is refused as a `system` message is, and so is a history whose last message is the assistant's.

**Rationale:** the browser builds the history; a refusal is its bug, not the user's. The development agent would revisit this if the
panel needs to tell refusals apart.

**Applied in the spec:** R-AGENT-002.

### Q-AGENT-31 · The endpoint test is an operation of its own, on the upstream tests' budget

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-001 asked for a test before the setting is saved and named no operation.

| Option | For | Against |
|---|---|---|
| (a) `POST /api/v1/settings/agent/test` with the form's endpoint, model and key (`{"set": true}` for the stored one), `settings:write`, allowed in maintenance mode, on the per-user budget of the upstream tests; its stages (R-UI-288) (chosen) | Tests what is typed before a save; the key stays on the server; the same shape and limits as a remote's connection test | One operation more |
| (b) Save, then test the stored setting | No operation | A wrong endpoint is live until the test says so |

**Choice:** (a). The answer is the staged result of R-UI-288 (Q-AGENT-66); the address policy's refusal fails the stage Address.

**Rationale:** the owner's rule of 2026-11-12 tests a remote's connection where it is entered, and an endpoint is entered the same
way. The owner's rule of 2026-12-17 (R-UI-288) added a chat completion with a tool call as the last stage (Q-AGENT-67).

**Applied in the spec:** R-AGENT-001.

### Q-AGENT-32 · The setting is read with settings:read and written with settings:write

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-001 said "an instance administrator" sets the endpoint and named no permission. The endpoint receives every user's messages
and what the read tools return for them (H-3900 of [security/agent.md](../security/agent.md)), so who may change it is who decides
where the installation's data goes.

| Option | For | Against |
|---|---|---|
| (a) `settings:read` and `settings:write`, as every instance setting (storage, outbound proxies, log levels) (chosen) | Of the system roles only `admin` holds `settings:write`, which is the spec's "instance administrator"; `auditor` and `security-admin` read the setting, the key as `{"set": true}`; a token narrowed to the system item `settings:write` of an `admin` writes it, as every other setting; the CI guard (Q-AUTHZ-446) already refuses a provisioning token on it | The same permission changes the log levels and the storage settings, so it is not a right of its own |
| (b) `{role: admin}` on all three operations | Says "instance administrator" literally | `auditor` and `security-admin` could not read where the data goes; a token cannot be narrowed to this setting |
| (c) `security-settings:write` for the writes | The endpoint is a decision about where data goes | `security-admin` holds it too, so a second role could send every conversation to an endpoint of its choice, which widens the spec |
| (d) A capability of its own, `agent:write` | The narrowest right | A capability more in R-AUTHZ-010's table, the token scopes and the role bundles, for a setting only `admin` holds anyway |

**Choice:** (a). Who holds it: the system role `admin` through a user, a group or a global service account bound to it (a project's
service account takes no system role, Q-AUTHZ-175). No project role grants a capability, so no Owner of a project gets it. A CI
token's provisioning bundle (Q-AUTHZ-445) holds `settings:write`, but `updateAgentSettings` and `testAgentEndpoint` declare no
`x-quader-ci: provisioning` and stand in the guard of `ci_provisioning_test.go`, so a CI token is refused on both whatever its rights.

**Rationale:** the writers are exactly the spec's instance administrators, and reading the setting is what an auditor checks. The
development agent would revisit this if a role other than `admin` were to receive `settings:write`: then (d) keeps the endpoint
`admin`'s.

**Applied in the spec:** R-AGENT-001.

### Q-AGENT-33 · A user's turns run one at a time on every replica

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-009 charges a turn after each call of the model, so turns of one user that run at once were all admitted before the first
charge and each spent one call beyond the day's budget; the turns of the day were the only bound of how many ran at once. The turns
of one user can land on different replicas of the role `api`.

| Option | For | Against |
|---|---|---|
| (a) One turn at a time per user: a row per user in PostgreSQL, claimed in the admission's transaction, ended before the turn's last event, lapsing at the turn's bound and a grace (150 s) by the database's clock; a second turn `409 agent_turn_running` (chosen) | The day ends at most one call beyond the budget, whatever a user starts; every replica sees the row; a refused turn counts nothing; a dead replica's claim needs no sweep | A user with two windows waits for the first turn |
| (b) A bound of `n` turns at once | Two windows both answer | `n - 1` calls beyond the budget remain; a count instead of a row |
| (c) Reserve an estimate of the tokens before each call | Keeps parallel turns | A call's completion is not known before it runs, so the estimate is crossed anyway; a second write per call |
| (d) A PostgreSQL advisory lock for the turn | No table | Holds a connection of the pool for up to 120 s per running turn, and does not hold through a pooler in transaction mode |
| (e) A lock in the replica's memory | No write | Does not hold across replicas |

**Choice:** (a). The chat of R-AGENT-002 sends a turn only after the previous one's `done` (a UI action ends a turn, and the browser
sends the next with the results), so one conversation never meets the refusal; only a second window or tab does, for at most a turn's
120 s. `429` would tell the browser to wait for `Retry-After`; the refusal is the state of another request, so it is a `409`, as
`sync_running` and `reindex_running` are.

**Rationale:** the budget is the administrator's spending limit at the endpoint (H-3907); one call beyond it per user and day is what
R-AGENT-009's "a turn that crosses the token budget ends after its current call" accepts. The development agent would revisit this if
users asked for parallel conversations: then (b) with `n = 2`.

**Applied in the spec:** R-AGENT-009.

### Q-AGENT-34 · One read tool for every JSON GET, and a catalog to find it

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-012 made each `GET` a view reads a tool of its own. The route table names no operation (a view's reads are in its
component's code), and `api/openapi.yaml` holds 285 `GET` operations below `/api/v1` with a JSON answer (counted on 2026-12-16).

| Option | For | Against |
|---|---|---|
| (a) One tool `api_read` (an operation's id and its parameters) over every JSON `GET` of `/api/v1`, and `ui_catalog`, which finds views, forms and read operations by words and shows one in full (chosen) | Five tools of fixed size in every call of the model; a new operation is reachable without a change; the server checks the parameters against the operation's | The model looks an operation up before it reads it, a call more |
| (b) A tool per `GET` a view reads | The model sees each schema up front | The reads are in TypeScript, so the set is a hand-kept list or a guess from the code |
| (c) A tool per `GET` of the API | No lookup | 285 tool definitions with their schemas in the prompt of every call of the model, whatever the question |

**Choice:** (a). The user's rights bound what a read returns (R-AGENT-006), not the list.

**Rationale:** the authorization of each operation decides what the user may read, so a narrower list protects nothing the rights do
not, and a list of what views read would go stale. The development agent would revisit this if models answer worse with the lookup:
then (b) for the most used reads beside `api_read`.

**Applied in the spec:** R-AGENT-011, R-AGENT-012; H-3900 of [security/agent.md](../security/agent.md).

### Q-AGENT-35 · The registry is generated from the route table and from a marker on each form

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-010 asks for every route and every form and dialog that submits, generated, never a hand-kept list. The router is code with
lazy areas and matchers, and nothing in a template tied a form to the operation it submits.

| Option | For | Against |
|---|---|---|
| (a) The views from the built rows of the route table of R-UI-003, which a web test holds equal to the router; the forms from a marker where each is written: `data-agent-form` on every `<form>` and every dialog title, the typed member `agentForm` of every confirmation; its value the operationIds the form submits, or `none`; a generator writes both halves (chosen) | A form without a marker fails `make generate` and a test with its file and line; the id says what a save runs; the input comes from the operation, so a format's forms add nothing | Every form and dialog carries a marker (186 in templates, about 100 confirmations on 2026-12-16) |
| (b) Infer the operation from the Angular code that submits | No marker | The call sits behind services and helpers; an inference misses or guesses |
| (c) A hand-kept table | Simple | Goes stale, which R-AGENT-010 rules out |

**Choice:** (a). A form that submits to one of several operations (create or replace, the instance's or a project's) names each; a
form that submits nothing to the API (a search, a filter, the sign-in, a message) is `none`. The parameters are the route table's
names (`{project}`, `{key}`), and the browser maps a path to its route (`viewOf`, `pathOf` of `web/src/app/core/agent-registry.ts`).

**Rationale:** the marker sits beside the form, so whoever adds a form names its operation in the same change; one source feeds the
server and the browser. The development agent would revisit this if Angular could carry typed metadata of a form that the generator
reads instead.

**Applied in the spec:** R-AGENT-010, R-AGENT-011.

### Q-AGENT-36 · A fill is checked leniently, a read's answer strictly

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-011 checks a fill against the form's input schema and R-AGENT-005 removes secret members; neither said what a partial fill,
a merge-patch form (whose body schema is a free object), a dialog without a body or a cut answer are.

| Option | For | Against |
|---|---|---|
| (a) A fill is checked with every member optional and `oneOf` read as `anyOf`, a secret or read-only member refused; a merge-patch form takes the `200` answer of the `GET` of its path as its input; an operation without a JSON body takes its query parameters; a read's answer is filtered by its schema, a member no schema describes by its name, and withheld whole when it cannot be read as JSON (more than 1 MiB, or cut); the view's form values keep only what the input describes (chosen) | A partial fill passes and a wrong value or an unknown member fails; a secret is refused at any depth; a cut answer never passes a secret by accident | An input over 24 KiB is shown without its descriptions, so `ui_catalog`'s answer fits a tool result |
| (b) The input as the document has it | Exact | A fill that leaves a required field to the user is refused; similar branches of a `oneOf` refuse a valid fill |
| (c) No check; the browser's form validates | Less code | The model learns of a mistake a turn later; R-AGENT-011 asks for a tool error |

**Choice:** (a). The API document is read at the first turn that needs it (about 0.35 s and 10 MB of heap, measured on 2026-12-16),
not at the start.

**Rationale:** a fill prepares; the user's save runs the operation's full validation. The development agent would revisit this if
models fill the wrong branch of a `oneOf` often.

**Applied in the spec:** R-AGENT-005, R-AGENT-011.

### Q-AGENT-39 · Quader's chart carries the docs search as its one subchart

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

`docsSearch.enabled` must render the docs search as a Deployment of its own beside Quader's (Q-AGENT-5, R-AGENT-019), while the chart
`quader-docs-search` is also released and installed alone (an installation beside several Quaders, a central search).

| Option | For | Against |
|---|---|---|
| (a) A subchart: the chart's directory is `charts/quader-docs-search` of Quader's chart, a dependency with the alias `docsSearch` and the condition `docsSearch.enabled` (chosen) | one set of templates for both ways to install it; `helm package` of Quader's chart carries it with no build step and no stale copy, and the release packages the same directory alone; Quader's values reach it under `docsSearch` | R-HA-028's "no subcharts" gains an exception; the standalone chart's path lies inside another chart |
| (a′) The same subchart from its own directory `deploy/helm/quader-docs-search`, by a link in `charts/` or a `file://` dependency | the chart beside the other three | a link makes Helm log a line on every render; a `file://` dependency needs `helm dependency build` before every render (tests, the dev profile, e2e, the release after its `sed`), and a forgotten build renders a stale copy |
| (b) Templates of its own in Quader's chart | no dependency | the same Deployment, policy and certificate twice, kept in step by hand |
| (c) Two releases the operator installs, the address entered by hand | Quader's chart unchanged | not "started on request": the operator copies an address and a CA, and an upgrade of one forgets the other |

**Choice:** (a). The subchart's objects are named `<release>-docs-search`; its values carry no `enabled`, so Quader's `false` decides.

**Rationale:** the one way that keeps a single source for the pod. The development agent would revisit this if a second chart has to be
carried the same way.

**Applied in the spec:** R-AGENT-019; [ha-and-helm.md](ha-and-helm.md) R-HA-028.

### Q-AGENT-40 · Quader verifies the docs search with the CA of its own Secret, never with trustedCA

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The pod serves TLS with a certificate from the issuer `docsSearch.tls.certManager.issuerRef` names, usually a CA of the cluster that
Quader's outbound client does not trust by itself.

| Option | For | Against |
|---|---|---|
| (a) The key `ca.crt` of the pod's own TLS Secret (`docsSearch.tls.caKey`), mounted into Quader's pods and named by `agent.docs_search_ca_file`, which only the docs search's client reads (chosen) | trust limited to this one address; cert-manager writes `ca.crt` beside the pair for a CA or Vault issuer, so nothing is copied and a renewed CA arrives by itself; the pod mounts the one key, never `tls.key` | the key is read by the agent's client (AG-7); an issuer that writes no `ca.crt` needs `caKey` empty and a certificate the system roots verify |
| (b) `docsSearch.enabled` requires `trustedCA`, which the operator fills with the issuer's CA | no code | `trustedCA` is trusted by every outbound TLS connection (upstreams, OIDC issuers, GitLab, webhooks; R-HA-043), so a cluster CA meant for the docs search would vouch for an upstream as well |
| (c) The issuer's own CA Secret | the CA at its source | for a `ClusterIssuer` it lies in cert-manager's namespace, out of reach of the release, and it holds the CA's private key |
| (d) Plain HTTP inside the cluster | nothing to trust | the search's queries carry what a user asks, readable on the node's network; the agent's rule for the address (AG-7) allows HTTP only to loopback |

**Choice:** (a). The render refuses `docsSearch.tls.enabled: false` and a `config.agent.docs_search_url` or
`config.agent.docs_search_ca_file` of the operator's own while `docsSearch.enabled`.

**Rationale:** the CA the pod's certificate chains to is beside the certificate already, and trusting it for one address costs one
mount. (b) was the first choice of this package; the agent's client taking a CA of its own removed its reason. The development agent
would revisit this if an issuer in use writes no `ca.crt` and its certificate is not publicly trusted.

**Applied in the spec:** R-AGENT-019.

### Q-AGENT-41 · PostgreSQL runs as a native sidecar on a copy of the image's data directory

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The image's data directory holds the index; PostgreSQL writes its lock file, its WAL position and its statistics there even when every
transaction is read-only, so it cannot run on a read-only root.

| Option | For | Against |
|---|---|---|
| (a) An init container copies the directory into an `emptyDir` (`cp -a`, mode 0700 kept), `postgres` runs on it as a native sidecar (`restartPolicy: Always`) (chosen) | read-only roots in both containers; the sidecar is up before `serve` starts and stops after it; nothing outlives the pod | Kubernetes 1.29 or later (the chart asks for 1.31); the copy costs the index's size in the node's disk and a second at start |
| (b) Two ordinary containers, `serve` retrying until the socket appears | no init container | a start that logs failures, and a shutdown that may stop PostgreSQL before `serve` |
| (c) The root writable for `postgres` | no copy | a container that can rewrite its own binaries and the index |

**Choice:** (a), the `emptyDir` bounded by `postgres.dataSizeLimit` (256 Mi `# default`), the socket in a memory `emptyDir` of 1 Mi.

**Rationale:** the order of start and stop is Kubernetes', not a retry loop's, and both roots stay read-only. The development agent would
revisit this if the index outgrows a copy at start.

**Applied in the spec:** R-AGENT-019.

### Q-AGENT-42 · The public endpoint answers JSON, not an event stream

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

Streamable HTTP lets a server answer a `POST` with one JSON document or with an event stream; go-sdk's default is the stream.

| Option | For | Against |
|---|---|---|
| (a) One JSON document per `POST` (`JSONResponse`, chosen) | nothing for an edge to buffer or keep open; the answer's bytes are known when it is logged; `curl` reads it | no progress notifications during a call |
| (b) An event stream per `POST` | progress notifications | a stateless server of two tools that answer in milliseconds has nothing to stream; an edge that buffers holds each answer until it ends |

**Choice:** (a). Both are the transport the specification names, and every client reads both.

**Rationale:** the tools answer at once and the stateless server sends no request of its own. The development agent would revisit this
if a tool ever runs long enough to report progress.

**Applied in the spec:** R-AGENT-021.

### Q-AGENT-43 · /mcp gets an Ingress of its own

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) An Ingress of its own for `/mcp`, with the search's backend keys and none of the site's annotations (chosen) | HAProxy Ingress takes `secure-sni` and `secure-verify-ca-secret` per Ingress, so each backend is verified by its own Service's name; a certificate annotation of the site (cert-manager's) does not claim the host's Secret from a second Ingress | a second object; an annotation the edge needs on `/mcp` goes into `mcp.annotations` |
| (b) A second path in the site's Ingress | one object | the search's certificate would be checked against the site's Service name and fail |
| (c) The operator writes the rule beside the chart | no chart change | untested, and every operator writes it again |

**Choice:** (a), `pathType: Exact`.

**Rationale:** both backends speak TLS with certificates of their own Service names; the edge must verify each by its own. The
development agent would revisit this if the chart takes an ingress controller whose backend keys are per path.

**Applied in the spec:** R-AGENT-021.

### Q-AGENT-45 · The docs-search pod's CA is trusted for its address alone

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The chart's `docs-search` pod (R-AGENT-019) serves `https` with a certificate of a cert-manager issuer of the cluster, at the address
the chart writes into `agent.docs_search_url`. Quader verified it only if the issuer's CA went into `trustedCA`
(`proxy.outbound.tls.ca_files`), which every outbound TLS connection trusts: remotes' upstreams, OIDC discovery and JWKS, webhooks,
CI providers, the model endpoint (R-REPO-035, R-HA-043). Whoever can have that issuer sign a certificate could then stand in for any of those.

| Option | For | Against |
|---|---|---|
| (a) `agent.docs_search_ca_file`, a PEM bundle that verifies `agent.docs_search_url` instead of the system roots and `proxy.outbound.tls.ca_files` (chosen) | A private in-cluster address needs only its own CA; neither a public CA nor a CA of `trustedCA` can stand in for the pod; no other client gains a CA | A pod behind a public certificate needs no key, so an operator who sets one for such an address must name that CA too |
| (b) The same key, beside the system roots and `proxy.outbound.tls.ca_files` | A wrongly set bundle still connects to a publicly certified address | Every public CA and `trustedCA` can stand in for the pod, which only sees the users' questions; the bundle adds trust and takes none |
| (c) The same key, beside the system roots only | The issuer's CA stays out of `trustedCA` | A public CA can still stand in for an in-cluster name it should never certify |
| (d) The issuer's CA in `trustedCA` (as it was) | No key | Every outbound connection trusts a cluster's issuer (AG-4's gap H-3940, which this key and Q-AGENT-40 closed) |
| (e) The key also for the administrator's `docsSearchUrl` | One trust for both addresses | The key is the operator's configuration, the setting the administrator's: the setting would gain a CA the operator chose for another address |

**Choice:** (a). The bundle is loaded where the client is built: unreadable, or without a PEM certificate, it refuses the start, as
`proxy.outbound.tls.ca_files` does; it is read again at most every 10 s on use, as every outbound trust store (R-REPO-035), so a rotated
issuer's CA needs no restart. The key without an `https` `agent.docs_search_url` is a configuration error. The client serves exactly the
configured address; the administrator's `docsSearchUrl`, which the configuration overrides while both are set, keeps the trust of
every outbound connection, the system roots and `proxy.outbound.tls.ca_files`.

**Rationale:** the questions a user asks are what the docs search receives (H-3908); the pod's certificate is the only one that may
receive them at that address, and the issuer that signs it is the cluster's, not one the installation's other connections should
trust. The development agent would revisit this if an installation pointed `agent.docs_search_url` at a publicly certified address and
wanted a private CA for it at once: then (b).

**Applied in the spec:** R-AGENT-020.

### Q-AGENT-63 · A bucket is dropped at the first sweep after it refilled

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The limiter swept only when a new address called a minute after its last sweep, so a quiet pod held an address until its restart. A
sweep every minute on a timer now runs whether or not anyone calls. What it drops decides how long an address is held:

| Option | For | Against |
|---|---|---|
| (a) The buckets that have refilled (chosen) | The limit never loosens: a dropped bucket is what a new one would be; at most the refill plus a minute after the last request, 100 s with the defaults | The bound grows with `--burst` / `--rate` |
| (b) The buckets idle for a minute, refilled or not | A bound that ignores the limits | With a refill longer than a minute, a drained caller gets a new burst early; up to two minutes held anyway |
| (c) The refilled ones, every 20 s | Within a minute with the defaults | Three times the sweeps of up to 100,000 buckets under the limiter's lock, for a bound that still follows the limits |

**Choice:** (a). `Limiter.Run` sweeps until the server's context ends; the sweep when the bound is reached stays.

**Rationale:** the sweep is there to forget an address without weakening the limit, and only a refilled bucket can be forgotten
without that. The development agent would revisit this if a privacy notice needed a bound below the refill time: then (c) with the
interval below the refill.

**Applied in the spec:** R-AGENT-022.

### Q-AGENT-47 · Every form takes a fill through a hook of its own: two forms in AG-9, every other form in AG-12

Status: **A build stage of the owner's decision [Q-AGENT-7](#q-agent-7--everything-the-ui-can-do-is-a-tool-the-users-click-saves)**,
set by the development agent on 2026-12-16. It decides nothing of the scope: every form of the registry takes a fill.

Q-AGENT-7 makes every form a tool. The browser sets a form's fields through a hook of that form, which sets its model as the form's
own controls do (a class chosen first, a disclosure opened for a field in it, a secret never set), never through the page's
elements. The registry names 220 forms (`internal/agent/tools/ui.json`, 2026-12-16), each with a model of its own, so the hooks come
in two stages:

| Stage | Forms | State |
|---|---|---|
| AG-9 | the form of a new repository (`createProjectRepository`) and the dialog of a new project (`createProject`) | built |
| AG-12a | the 63 other forms whose first source lies under `features/repositories/`, `projects/`, `packages/`, `tokens/`, `profile/`, `file-links/`, `properties/`, `property-sets/` or `shared/access/`: 30 by the map of their fields, 2 by hand, 31 confirmations and forms with a note alone; the steps in [developer/agent.md](../developer/agent.md#letting-a-form-take-a-fill) | built |
| AG-12b | the 95 forms whose first source lies under `features/settings/`, `limits/`, `users/`, `groups/`, `roles/`, `bastions/`, `upstream/`, `usage/`, `cleanup/` or `endpoints/`: 41 by the map of their fields, 11 by hand, 43 confirmations, dialogs a row's button opens and forms with a note alone | built |
| AG-12c | the 60 forms whose first source lies under `features/ci/`, `service-accounts/`, `permissions/`, `vulnerabilities/`, `cli-login/` or `shared/signatures/`: 36 by the map of their fields, 15 of them with a form known only once the view's inputs or first read tell it, and 24 confirmations | built |

Until a form has its hook, `form_fill` on it answers the reason, and the model tells the user the values to enter:

```mermaid
flowchart LR
  M[form_fill] --> V{form on the view?}
  V -- no --> D{a dialog with an opener?}
  D -- yes --> O[open it, then fill]
  D -- no --> R1[reason: open its view first]
  V -- yes --> H{hook?}
  H -- yes --> F[set the fields, mark them]
  H -- no --> R2[reason: tell the user the values]
```

**Applied in the spec:** R-AGENT-011, R-AGENT-014.

### Q-AGENT-48 · The conversation is kept under the user's ID, and a call the browser did not answer is answered before the next question

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-008 asks for a key that names the user and the installation; it did not say what names them, nor what happens to a call of a
UI tool the browser never answered.

| Option | For | Against |
|---|---|---|
| (a) `quader.agent.<principal id>` in the installation's local storage; an unanswered call gets a tool message "not carried out" before the next question (chosen) | The origin is the installation, so no other installation reads it; the ID never changes with a rename; the endpoint never meets a call without its answer | Two installations under one origin, behind one host and two paths, would share a user's conversation only if the IDs met |
| (b) The username and the host in the key | Readable | A renamed user loses the conversation; the host is the origin already |
| (c) Drop the unanswered call from the history | Shorter | The model forgets what it asked to do; the next turn reads as if it had never proposed it |

**Choice:** (a).

**Applied in the spec:** R-AGENT-008.

### Q-AGENT-49 · The panel is a column beside the view, a drawer on a narrow window

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-013 asks for a side panel beside the view that leaves the view usable; it did not say where it stands at each width. Whether its
conversation may scroll beside the page is not this decision's: R-UI-215 is the owner's rule, and he allowed it on 2026-12-17
([Q-UI-2216](api-and-ui.md#q-ui-2216--may-the-assistants-conversation-scroll-in-its-panel-beside-the-page)).

| Option | For | Against |
|---|---|---|
| (a) A column of 24 rem beside the content panel from 80 rem, a drawer over the view's end without a backdrop below, the whole width under 36 rem; the conversation scrolls in the panel, the field stays at its end (chosen) | The form being filled stays beside the answer on a wide window; the field is always in reach; the page's own scroll is not touched | A second scroll beside the page's, which the owner allowed (Q-UI-2216) |
| (b) A modal dialog | One scroll | The view the assistant fills is covered |
| (c) The conversation grows the page | One scroll | The field moves to the page's end; the view scrolls with every answer |

**Choice:** (a) for where the panel stands; its scroll is the owner's (a) of Q-UI-2216.

**Applied in the spec:** R-AGENT-013.

### Q-AGENT-65 · Where the panel takes the whole width, it closes after an answer that filled a form

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

Under 36 rem the panel takes the whole width (Q-AGENT-49). A fill there sets a form the user cannot see: a form of the page lies under
the panel, and a dialog the fill opened stands over a dimmed panel that cannot be closed while the dialog is open, so after the dialog the
panel still covers the page.

| Option | For | Against |
|---|---|---|
| (a) The panel closes once the answer of a question that filled a form has come; the conversation stays, the top bar's button opens it again (chosen) | The user sees the filled form and its marks at once, with nothing to close; the answer was read as it streamed | The panel closes without the user's act |
| (b) The panel stands over the dialog's backdrop | The panel can be closed while the dialog is open | The panel covers the dialog it filled |
| (c) Nothing changes | No surprise | The user closes the panel by hand to see what was filled, after a dialog as well |

**Choice:** (a). A wider window keeps the panel: from 36 rem the drawer leaves the view's start in sight, and a dialog stands over it.

**Applied in the spec:** R-AGENT-013.

### Q-AGENT-50 · The browser carries out at most eight rounds of actions per question

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

R-AGENT-003 bounds a turn on the server; a question whose turns end in actions starts a new turn after each round in the browser, and
each counts against R-AGENT-009's budget. Nothing bounded the rounds.

| Option | For | Against |
|---|---|---|
| (a) 8 rounds, then the panel stops and says so; the next question goes on (chosen) | A model that navigates in circles costs at most 8 turns of the day's 200; a navigation and a fill need two | A long task needs a second question |
| (b) No bound | Nothing stops a long task | A loop spends the day's budget |
| (c) One round | Cheapest | Navigate, then fill, takes two questions |

**Choice:** (a).

**Applied in the spec:** R-AGENT-011.

### Q-AGENT-53 · The usage per caller and day, prompt and completion apart, kept for a retention

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The owner: "ein Admin muss die Usage pro User (token in / out) nachvollziehen können". `agent_usage` held one sum of tokens per user
and day, and the admission deleted a user's earlier days, so nothing was left to read.

| Option | For | Against |
|---|---|---|
| (a) One row per caller and UTC day with turns, prompt and completion tokens apart, tool calls and the last use; kept for `limits.usageRetentionDays` (90 `# default (proposed)`, 1 to 730), deleted by the daily task `agent-usage-cleanup`; the visitors in one row on the built-in principal `anonymous`; a backup keeps the table (chosen) | The admission's upsert stays one statement and the daily budget its sum; a period is a sum over at most 730 rows per caller; a deleted user's rows go with it (foreign key) | A day is the finest grain |
| (b) A row per turn | Any grain | A row per question for 90 days, and the time of each question, which the administrator does not need, is personal data kept |
| (c) Feed the download limits' usage store (R-LIM-028) | One usage screen | Its subjects, places and hourly buckets are about downloads; the assistant has neither place nor bytes |
| (d) Keep the deletion at the admission, read only today | No retention to set | The owner's period of 7, 30 or 90 days cannot be read |

**Choice:** (a). The admission deletes nothing; the sweep runs once a day on a worker (`35 3 * * *`, R-OPS-019) and reads the retention
from the setting, so a shorter one takes effect at the next run. `agent_turn`, the claims of running turns, stays transient.

**Rationale:** the day is the unit of the budget the administrator sets and of the periods the owner named. The development agent would
revisit this if an administrator needed the hour of a spend: then (b) for a shorter retention.

**Applied in the spec:** R-AGENT-007, R-AGENT-009.

### Q-AGENT-54 · Who may use the assistant: a switch and two lists of users and groups

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The owner: "es muss möglich sein den Agent Chat für alle User freizugeben oder zu sperren und mit white/black-lists für spezifische User
zu konkretisieren".

| Option | For | Against |
|---|---|---|
| (a) `access.signedIn` (on `# default`), `allow` and `deny` of users and groups, written as references, stored by principal ID in `agent_access` with a foreign key; on: everyone but the deny list; off: only the allow list; on both: out; a member of a listed group counts as listed; checked at each admission from PostgreSQL, `403 agent_not_allowed` (chosen) | One rule for both lists; a renamed user stays listed; a deleted one leaves the list; every replica decides alike at once; a refused turn counts nothing | A read of the lists per turn |
| (b) A capability `agent:use` given through roles | The authorization's own mechanism | No project role grants a capability (Q-AUTHZ-175), so the plain user of R-UI-067 could only be let in through a system role; a deny needs a rule of its own anyway |
| (c) The lists by name in the setting's JSON | No table | A renamed user falls off, a deleted one stays, and a new user of the same name inherits the entry |
| (d) The lists cached on each replica | No read per turn | A change reaches a replica late; a user taken out keeps turning there |

**Choice:** (a). The groups are those the authentication stage resolved for the request, the same the authorization decides with. A
list holds at most 1,000 entries; an unknown reference is a `422` at its index. A token is never allowed (R-AGENT-002).

**Rationale:** the owner's switch with exceptions both ways, where the decision is the authorization's own data. The development agent
would revisit this if lists of service accounts were wanted: none takes a turn today.

**Applied in the spec:** R-AGENT-001.

### Q-AGENT-55 · Visitors who are not signed in: a switch off by default, and limits of their own

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

The owner: "es müssen auch anonyme user freigegeben oder gesperrt werden können, damit sie sich beim einrichten von public repos
unterstützen lassen können". A visitor's turn spends the administrator's endpoint for someone Quader does not know.

| Option | For | Against |
|---|---|---|
| (a) `access.anonymous` (off `# default`); switching it on is refused `409 agent_anonymous_unavailable` while the default endpoint admits no anonymous request, and a turn needs the request's endpoint to admit one; a token bucket per client address (`turnsPerHour`, 20 `# default (proposed)`) on the cluster limiter `agent.anonymous_turns`, one shared `tokensPerDay` (200,000 `# default (proposed)`), at most `turnsAtOnce` (4 `# default (proposed)`) at once in `agent_turn`'s slots (chosen) | An installation that admits no visitor never runs a visitor's turn; one address cannot spend the day; the day's spend has a ceiling; the slots bound the model's load from strangers on every replica | Visitors behind one address (a company's NAT) share its bucket (H-3953) |
| (b) The signed-in users' limits per address | One set of limits | 200 turns and 2,000,000 tokens per address and day; a script on many addresses multiplies them |
| (c) One shared budget only | Simplest | One visitor spends every visitor's day |
| (d) A captcha before a visitor's turn | Keeps scripts out | A third-party service in the browser; Quader has none |

**Choice:** (a). The address is the client address the edge resolved (`X-Forwarded-For` only from a trusted proxy, R-ARCH-006), an IPv6
`/64` as one, as the download limits key an anonymous caller (R-LIM-002). A turn the day or the slots refuse gives its address's turn
back.

**Rationale:** the switch is the administrator's, and each of the three bounds closes one way to spend the endpoint. The development
agent would revisit this if visitors were refused for a shared address in practice: then a larger bucket, or (d).

**Applied in the spec:** R-AGENT-002.

### Q-AGENT-56 · A visitor's turn uses the same tools with the anonymous caller's rights

Status: **Decided by the development agent on 2026-12-16** — it stands until the owner objects.

A visitor reads what is public and can save nothing; the turn's tools must not show more and should not lead into what needs a sign-in.

| Option | For | Against |
|---|---|---|
| (a) The same registry and tools; the read tools run with the anonymous request's context; a system prompt of its own says that the visitor is not signed in and that a `401` asks for a sign-in (chosen) | The authorization decides what a visitor reads, as for every request; no second registry to keep in step; `ui_navigate` and `form_fill` only move the visitor's own browser | The model may still offer a form the visitor cannot save, which the API refuses at the click |
| (b) A registry filtered to the public operations | The model sees fewer tools | A second list that drifts from `x-quader-permission`; it grants nothing (a) does not refuse |
| (c) No tools, answers from the manual only | Nothing read | A visitor cannot be helped to find a public repository, the owner's case |

**Choice:** (a). **Rationale:** R-AGENT-006 already makes every read the caller's; the prompt tells the model what the caller is. The
development agent would revisit this if visitors' turns spent their budget on refused reads: then (b).

**Applied in the spec:** R-AGENT-002, R-AGENT-006.

### Q-AGENT-58 · The view stands in words before the turn's last question, made of the browser's report alone

Status: **Decided by the development agent on 2026-12-16** (package AG-11) — it stands until the owner objects.

The owner, 2026-12-16: "der Agent muss wissen wohin der Nutzer gerade Navigiert hat und muss daduech in der Lage seine eine Nutzerfrage
im aktuellen Kontext zu beantworten". Until AG-11 the model saw the view only when it called `ui_state`, which it rarely did for "what
is this?".

| Option | For | Against |
|---|---|---|
| (a) A block `<quader-view>` in words before the text of the history's last user message, in the copy the model reads; the browser's history never holds it (chosen) | No tool call; the block carries the user's authority, not the server's, as the browser's report should; the conversation before the last question stays the same bytes, so an endpoint's prefix cache keeps it; an earlier view does not pile up in the history | The block repeats in every turn of an action round |
| (b) The view appended to the system prompt | One place | A name another person chose (a package's, a project's) would read with the server's authority; every turn changes the first message, so no prefix cache holds |
| (c) A second system message before the last message | Separate from the question | Many chat templates of self-hosted models refuse a system message after the first; the same authority as (b) |
| (d) The server reads the view's project, repository or package and adds what it holds | Richer context | A read for every turn the model did not ask for; a mistake in it would tell whether a hidden repository exists |

**Choice:** (a). The block holds the page's title, the registry's route and what it shows, the parameters that name a thing
(`project`, `key`, `format`, `name`, `version` and the other names of `namingParams` in
[view.go](../../internal/agent/tools/view.go); an `id`, a login's public code and a hash are left out, R-UI-283), the query members the
registry names for the route, the open dialog and the open form by id, never a value (those stay `ui_state`'s, R-AGENT-005), and the
trail of Q-AGENT-59. It reads nothing: a name the user may not read is repeated as sent, so the words of a hidden repository are those
of one that does not exist (R-AGENT-006). A route the registry does not name is said to be unknown, without its address, which may
hold anything the user typed. Angle brackets and line breaks are taken out of every text, so no text closes the block.

**Rationale:** the view is what the user reports, and only the user's tools may confirm it. The development agent would revisit this if
an endpoint in use refused or mangled a user message of this shape.

**Applied in the spec:** R-AGENT-002, R-AGENT-006.

### Q-AGENT-59 · The views opened since the previous turn: the last 10, cut and never refused

Status: **Decided by the development agent on 2026-12-16** (package AG-11) — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The browser keeps every view it opens in memory from the first page on, a query alone not as a new one, and each turn sends the views since the previous turn, the current one not among them, at most the last 10; the server cuts each text at 120 characters, keeps the last 10 entries and cuts the block at 4 KiB at a line's end, with a line that says so (chosen) | "This one" after a few clicks is answerable; at most about a thousand tokens a turn; a long title never costs the question | Eleven views back is gone |
| (b) Only the current view | Smallest | "The repository before" is not answerable |
| (c) The whole navigation of the session | Complete | Grows without bound, and with it every turn's tokens |
| (d) Refuse a view over the bound with `400` | Strict | The user cannot shorten the page they stand on: the question would be lost for a title |

**Choice:** (a). The trail is cleared when the caller changes (sign-in, sign-out); it never leaves the browser but in a turn.
**Rationale:** ten is the number of views a person can still mean by "the one before", and the bound keeps a turn's added context
under the size of one tool result. The development agent would revisit this if users asked about views further back.

**Applied in the spec:** R-AGENT-002.

### Q-AGENT-60 · The panel names the service the questions go to: a name of the setting, the endpoint's host by default

Status: **Reversed by the owner on 2026-12-17**, on his installation, where the panel named an internal host: "Hier wird mit:
"litellm.k8s-main.wds18.net" ein interner Endpunkt an User exposed. Entferne den Abschnitt: […] vollständig." What holds now (package
AG-13): the panel names no service; the setting's `serviceName` (migration `00295_agent_no_service_name` drops its column) and the
status's `service` are removed. Where the questions go is the installation's to say in its privacy notice (R-UI-226, H-3900). The
decision as it stood:

Until AG-11 the empty panel said that the questions go to "the language model service your administrator has set up", not to which
one (H-3900).

| Option | For | Against |
|---|---|---|
| (a) `serviceName` of the setting, at most 64 characters, one line; none, or the endpoint's host, is stored as none and answered as the host, so it follows the endpoint; the status answers it as `service` to a caller who is `allowed` (chosen) | The user sees where the data goes; an administrator can say "our vLLM in Frankfurt" instead of an internal host name, and a host name that means nothing to users is not the only choice; the field shows a value, as a default should | One column and one field more |
| (b) The endpoint's host alone | Nothing to set | `vllm-0.ml.svc.cluster.local` tells a user nothing, and the administrator cannot hide an internal name from visitors |
| (c) The model's name | Already in the setting | Names the model, not who receives the data |

**Choice:** (a), the field behind **Advanced** of the setting (R-UI-067: the default works). A caller who is not `allowed` gets no
`service`, so a visitor of an installation that keeps visitors out learns nothing of the endpoint.
**Rationale:** the user's question is "who reads this?", and the administrator knows the answer best. The development agent would
revisit this if administrators wanted the panel to link a privacy notice of the service.

**Applied in the spec:** R-AGENT-001, R-AGENT-013; [security/agent.md](../security/agent.md) H-3900.

### Q-AGENT-72 · The keys' hint stands on the line of Send

Status: **Decided by the owner on 2026-12-17** (package AG-13): "Bringe den Text: "Enter sends, Shift+Enter starts a new line." auf
die gleiche Zeile wie Send um Platz zu sparen." Built: [agent-panel.ts](../../web/src/app/features/agent/agent-panel.ts) and its
styles. Test: the first `R-AGENT-013` test of [agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts).

Until AG-13 the hint stood on a line of its own between the field and the buttons.

**Choice:** the hint at the start of the buttons' line, **Stop** and **Send** at its end. The hint wraps in the room the buttons leave;
a button never wraps or shrinks. The field still names the hint as its description (`aria-describedby`), so a screen reader reads it
with the field.

**Applied in the spec:** R-AGENT-013.

### Q-AGENT-61 · A visitor's conversation is kept in the page's memory only

Status: **Decided by the development agent on 2026-12-16** (package AG-11) — it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) In memory for the page's life; a reload or a closed tab ends it, and the panel says so (chosen) | Nothing of a stranger's conversation stays in a browser others may use; no key to name it by, nothing to remove at a sign-in | A reload starts a new conversation |
| (b) Session storage of the tab under one key of the visitors | Survives a reload | A shared computer's next visitor in the same tab reads it; it must be removed at a sign-in |
| (c) Local storage under one key of the visitors | Survives a closed tab | Every later visitor of that browser reads it |

**Choice:** (a). A sign-in ends it with the page's load; the signed-in user's own conversation follows R-AGENT-008. **Rationale:** a
visitor's question is about public content and short; keeping it costs more than asking again. The development agent would revisit
this if visitors asked for a conversation across a reload.

**Applied in the spec:** R-AGENT-008, R-AGENT-013.

### Q-AGENT-66 · The assistant's test fails where a turn would fail

Status: **Decided by the development agent on 2026-12-17** (package CT-1) — it stands until the owner objects. Built: `TestEndpoint` of
[endpointcheck.go](../../internal/agent/endpointcheck.go). Test: `TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages` of
`internal/agent` (against a model stub in process, about 0.5 s).

Context: R-UI-288 names the assistant's stages after TLS (HTTP, Authentication, Models, Tool call) and leaves open which answers fail
them.

| Option | For | Against |
|---|---|---|
| (a) A stage fails where a turn would fail: **Address** for plain http to a host that is no loopback (`agent_endpoint_insecure`, nothing sent; the form's test answers it as a stage, a save still `400`); **HTTP** for no answer or a `5xx` (`401`, `403` and `404` pass: the server is there); **Authentication** for `404` (no models list at that address), another error status (`http_status`), a `401`/`403` without a key (`key_required`) or with it (`key_refused`); **Models** when the endpoint lists models and the chosen one is not among them (`model_not_listed`), the tool call then not reached; **Tool call** skipped while no model is chosen (`no_model`), and failed for an answer without the call (`no_tool_call`, `other_tool`), an error status (`http_status`), an error the endpoint reported while it answered (`endpoint_error`), a bound of Quader crossed (`answer_too_long`) and an answer that broke off or that nobody can read (`answer_broken`) (chosen) | The first failed stage is the cause a turn would meet; a test of a form without a model still says what the endpoint offers | An endpoint that serves a model it does not list fails a test its turns would pass |
| (b) A model not listed is a note on a passed stage, and the tool call runs | Covers endpoints that list some models only | The common mistake, a typo in the model's name, ends as a tool call's error of the endpoint instead of a word |
| (c) Every refusal of the request a `4xx` of the operation, as before | One form for refusals | An insecure address is a cause of a connection like the others, and R-UI-288 shows causes as stages |

**Choice:** (a). An empty models list passes **Models**: an endpoint that lists nothing still serves its model, and the tool call
says whether it does. So does a list that was cut before it named the model
([Q-AGENT-77](#q-agent-77--quader-reads-the-models-list-itself-as-a-stream-up-to-8-mib)). **Rationale:** a test answers "will a turn work?", so it fails at the first stage a turn would fail.

**Applied in the spec:** R-AGENT-001, R-UI-288.

### Q-AGENT-67 · The tool call offers current_time and waits as long as a turn

Status: **Decided by the development agent on 2026-12-17** (package CT-1) — it stands until the owner objects. Built: `toolCall` of
[endpointcheck.go](../../internal/agent/endpointcheck.go). Test: the cases "all stages passed", "no tool call" and "another tool" of
`TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages`.

| Option | For | Against |
|---|---|---|
| (a) One streamed chat completion in the shape of a turn (the same client, the key on the endpoint's origin only, `stream_options.include_usage`): a system message, a user message that asks to call the tool, one function `current_time` without parameters; passes on a call of that function, waits as long as a turn (`TurnTimeout`, 120 s) (chosen) | Tests what a turn needs: streaming, tool calling, the same request; a local model that loads for a minute passes; the tool reads nothing and is never run | One completion's tokens per test |
| (b) A non-streamed completion | Simpler to read | A server that streams no tool calls would pass the test and fail every turn |
| (c) A tool of the assistant's own set | Closer to a turn | Its schema is large, and the test would hand the model a real tool's description for nothing |

**Choice:** (a). The tool is offered, never executed: Quader answers no tool result, and the test ends with the call.
**Rationale:** the owner's rule of 2026-12-17 asks for a real request that confirms the model can use tools; a turn is the request
to confirm.

**Applied in the spec:** R-AGENT-001, R-UI-288.

### Q-AGENT-73 · What the model endpoint and the docs search send is bounded in bytes, a message's tool calls in number

Status: **Decided by the development agent on 2026-12-23** (SR-176) — it stands until the owner objects. Built: `countedBody` and
`assemble` of [model.go](../../internal/agent/model.go), `boundedAnswers` of [docs.go](../../internal/agent/docs.go), `MaxToolCalls` of
[loop.go](../../internal/agent/loop.go). Tests: `TestR_AGENT_003_AnEndpointThatSendsTooMuchEndsTheTurn`,
`TestR_AGENT_003_AMessageRunsAtMost32ToolCalls`, `TestR_AGENT_020_AnOversizedDocsAnswerIsAToolErrorWithoutItsText` and a case of
`TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages`.

Context: a turn had a bound of time and of model calls, none of what the other side sent within them. Both libraries read whole answers
and error bodies into memory, so either operator could fill the replica that ran the turn.

| Option | For | Against |
|---|---|---|
| (a) The body wrapper that counts the bytes fails the read past 64 MiB of a turn or an endpoint test; the docs client reads through a transport that fails an answer past 1 MiB; of one message 32 tool calls are run (chosen) | One place holds streams, whole answers and error bodies of both libraries | The numbers are estimates: 100,000 streamed tokens at about 300 bytes a chunk are some 30 MiB; the search's largest page is 64 KiB, sent twice in its answer |
| (b) A bound of size per purpose in the outbound factory | Holds for every outbound document | The proxy's downloads must be exempt and every purpose needs a number; much wider than the assistant |
| (c) Trust both operators with availability too | No code | The central docs search is a party outside the installation, which could then stop a replica |

**Choice:** (a), without a setting. The bound is the turn's, not the call's: the counter is the turn's, and one number then says what a turn
can hold. A tool call past the 32nd is answered, not run, as the protocol wants an answer for every call and a model that fans out widely
can go on in its next message. The browser is handed the calls that were run alone
([Q-AGENT-8850](#q-agent-8850--the-browsers-history-holds-the-tool-calls-a-turn-ran)).

A message that names a tool call past the 1024th ends the turn: the bytes alone do not bound what a turn keeps of tool calls, because a
call's number, not the count of calls sent, decides how much is kept. What one event and a turn's messages take is bounded by
[Q-AGENT-75](#q-agent-75--one-event-of-the-model-endpoint-is-bounded-in-bytes-and-values-what-a-turn-keeps-of-its-messages-in-bytes).

**Applied in the spec:** R-AGENT-003, R-AGENT-020.

### Q-AGENT-74 · A slot of the public endpoint is taken once the request's body is there

Status: **Decided by the development agent on 2026-12-23** (SR-174) — it stands until the owner objects. Built: `gate.ServeHTTP` of
[endpoint.go](../../internal/docssearch/endpoint.go). Test: `TestR_AGENT_022_ASlowBodyHoldsNoSlot`.

Context: the slot was taken before the body was read. One address that announced 16 bodies and sent none held every slot for the 30 s of the
read timeout, within its bucket, and everyone else got `503`.

| Option | For | Against |
|---|---|---|
| (a) The bounded body is read, and its size and the batch checked, before the slot (chosen) | The slot bounds what it is for, the embedding; a wrong request is refused as such while the pod is busy | Bodies still arriving are not counted by the slots; each holds at most 16 KiB, and the bucket bounds them per address, as it does slow headers |
| (b) (a) with a read deadline of 5 s for the body | Frees the connection sooner | Without a slot held the 30 s hurt nobody; one more deadline to set and to reset |
| (c) Document it under H-3903 | No code | One address is enough, which H-3903 does not say |

**Choice:** (a). The server's read timeout stays the bound of a slow body.

**Applied in the spec:** R-AGENT-022.

### Q-AGENT-75 · One event of the model endpoint is bounded in bytes and values, what a turn keeps of its messages in bytes

Status: **Decided by the development agent on 2026-12-24** (SR-176) — it stands until the owner objects. Built: `eventBody`, `kept` and
`onlyRead` of [model.go](../../internal/agent/model.go). Tests: `TestR_AGENT_003_AnEventIsReadUpToItsBounds`,
`TestR_AGENT_003_ATurnNamesTheBoundItsEndpointCrossed`, `TestR_AGENT_003_OnlyWhatQuaderReadsOfAChunkIsKept` and a case of
`TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages`.

Context: the 64 MiB of [Q-AGENT-73](#q-agent-73--what-the-model-endpoint-and-the-docs-search-send-is-bounded-in-bytes-a-messages-tool-calls-in-number)
count bytes as they arrive. An event is decoded whole, every line of it up to the empty line, and can take many times its bytes when it is
decoded; and what Quader keeps of the model's messages stays until the turn ends.

```mermaid
flowchart LR
  E[model endpoint] --> C["countedBody<br/>64 MiB a turn"] --> V["eventBody<br/>2 MiB, 16,384 values an event"]
  V --> D[library decodes the event] --> O["onlyRead<br/>what Quader reads"] --> K["kept<br/>2 MiB a turn"] --> A[accumulator]
```

*What bounds one event, and where*

| Option | For | Against |
|---|---|---|
| (a) A bound of bytes for one line | The smallest change | A line is not an event: an event may have many |
| (b) A bound of bytes for one event | No counting inside an event | The bytes alone do not bound what an event takes when it is decoded, or the bound would be too low for an honest answer |
| (c) Bytes and values of one event, counted before the library in `endpointDoer.Do`, and the accumulator gets only what Quader reads (chosen) | The bytes can be generous to an honest answer; the one place every request of the library passes, so a turn and the test share it; the content type the endpoint names decides nothing | A small scanner of Quader's own |
| (d) Decode the stream with types of Quader's own | Quader decides what is built | Takes back [Q-AGENT-10](#q-agent-10--the-chat-client-is-openai-go-v4-and-the-loop-is-written-in-quader), the owner's |
| (e) A decoder registered with the library for the content type | Checks a whole event | The endpoint chooses its content type; the registry is the process's |
| (f) Charge a turn to the replica's memory guard | The pattern of requests that hold more than a download | The charge must be the worst case, so a replica would admit a handful of turns at once |
| (g) Keep it as a documented gap | No code | The replica that runs a turn also serves the UI and the API |

*How large one event may be*

| Option | For | Against |
|---|---|---|
| (a) 1 MiB | | Too near a whole answer sent as one event: 128,000 output tokens are 0.8 to 0.9 MB once non-ASCII text is escaped in an argument |
| (b) 2 MiB and 16,384 values (chosen) | 16 bytes for each of 128,000 tokens; more than twice the values of 1,024 whole tool calls in one event; a real stream holds a few dozen at most | A longer answer, sent as one event, is cut off |
| (c) 4 or 8 MiB | More room | For answers no documented limit allows, at the cost of the turns a replica holds at once |

*What a turn keeps of the model's messages*

| Option | For | Against |
|---|---|---|
| (a) Nothing beyond the 64 MiB of the stream | One number | What is kept can take many times what a replica should hold for one turn |
| (b) 2 MiB for one message | Follows the event's bound | Spent ten times in one turn: every message goes back to the model with the next call |
| (c) 2 MiB for one turn, all its messages together (chosen) | The unit of Q-AGENT-73; Quader's tool calls are kilobytes, so a turn's sum is its last answer; a message past 1 MiB cannot be sent with the next turn anyway | A turn that writes more is cut off: more than 4,000 tokens a second for its 120 s |
| (d) Lower the 64 MiB | No new counter | Most of a stream is its envelope, so honest streams would be cut |

**Choice:** (c), (b) and (c), constants without a setting. The values are the commas and opening brackets outside strings, which bound the
parts of a JSON text. A line end closes a string, as JSON has none inside one, so a quote in a comment hides nothing. What a turn keeps
is the text, the refusal and each tool call's id, type, name and arguments.
**Rationale:** the endpoint is trusted with content, not with a replica's memory. What Quader never reads is not kept, what it keeps is
bounded for the turn, and none of the numbers cuts a real answer. What remains is [H-5047](../security/agent.md#h-5047--what-a-turn-holds-in-memory-is-bounded-and-not-charged-to-the-replicas-memory-guard).

**Applied in the spec:** R-AGENT-003.

### Q-AGENT-76 · An error of the model endpoint reaches a user as its status, or its type and code

Status: **Decided by the development agent on 2026-12-24** (SR-176) — it stands until the owner objects. Built: `endpointDoer.Do` and
`streamedErrorIn` of [model.go](../../internal/agent/model.go), `callError` of [loop.go](../../internal/agent/loop.go), `shown` of
[endpointcheck.go](../../internal/agent/endpointcheck.go). Tests: `TestR_AGENT_003_AnErrorAnswerNamesItsStatus`,
`TestR_AGENT_003_AnEmptyErrorMemberIsNoError`, `TestR_AGENT_007_AStreamedErrorShowsItsTypeAndCodeOnly`.

Context: an error answer's body was decoded whole, though Quader reads only the status. An `error` object inside a `200` stream
reached the user's panel and a log line with every word of the endpoint's, whatever its size, and those words may repeat the conversation.

| Option | For | Against |
|---|---|---|
| (a) As it was | No change | Against R-AGENT-007, and a body's size decides the memory |
| (b) No error body reaches the library, at most 64 KiB of it are read; a streamed error gives the turn and the log line its type and code, the endpoint test its words (chosen) | One rule for both forms of an error; the words are read by who acts on them, the administrator (R-UI-288) | A user no longer reads a helpful sentence, such as a quota's; the type and the code stand for it |
| (c) Hand the library a part of the body, show a user the first 200 characters of the message | Keeps the words | The message may repeat the conversation, which no log line may hold |

**Choice:** (b). The type and the code are shown only when each is at most 40 bytes of letters, digits, `_`, `-` and `.`, so neither can
carry content. The test's **Tool call** stage shows the error's message, without the key and cut at 1 KiB. An `error` that is `null` is none, and the event is read as any other; every other value is an error. **Rationale:** the type and the code play the
part the status plays for an error answer.

**Applied in the spec:** R-AGENT-003, R-AGENT-007.

### Q-AGENT-77 · Quader reads the models list itself, as a stream, up to 8 MiB

Status: **Decided by the development agent on 2026-12-24** (SR-176) — it stands until the owner objects. Built: `readModels` and `listed`
of [endpointcheck.go](../../internal/agent/endpointcheck.go). Tests: `TestR_AGENT_001_TheEndpointTestReadsAModelsListOfAnyLength`,
`TestR_AGENT_001_TheModelsListGetsTheKeyOnTheEndpointsOriginOnly`.

Context: with a key the list was decoded whole, and can take many times its bytes when it is decoded; without one Quader read 1 MiB,
and a longer list showed as none. Both kept 1,000 names, so the test failed for a chosen model after the 1,000th.

| Option | For | Against |
|---|---|---|
| (a) As it was | No change | The false "is not among them" |
| (b) 1 MiB for every whole answer | One number | The largest public list read, 489 models on 2026-12-24, is 984,896 bytes: the next models would refuse it |
| (c) Quader reads the whole body, 4 MiB, and decodes the ids | Little code | Holds the list to read one member of each entry |
| (d) Quader reads it as a stream, 8 MiB, counts every entry and looks for the model in all of them (chosen) | Holds one entry at a time; eight times today's largest list; a longer list fails nothing | The key is no longer proven by a request of the library, which the tool call still makes |

**Choice:** (d), for the request without the key and the one with it, which goes to the endpoint's origin only (Q-AGENT-28). **Models**
fails with `model_not_listed` only for a list read to its end; one that was cut, by the bound or by the endpoint, says "at least" how
many it lists and why (the fact `count`, digits, and `countCut` beside it, `too_long` or `broken_off`), and the tool call decides, as for
an endpoint that lists none. An answer that is no models list lists none.
**Rationale:** the list is the one answer whose honest size is near a megabyte and grows with every new model, and Quader reads one
member of it.

**Applied in the spec:** R-AGENT-001.

### Q-AGENT-8850 · The browser's history holds the tool calls a turn ran

Status: **Decided by the development agent on 2026-12-30** — it stands until the owner objects. Built: `assistantOf`, `inHistory` and
`identified` of [history.go](../../internal/agent/history.go). Test: `TestR_AGENT_003_ATurnHandsTheBrowserAHistoryTheNextTurnTakes`.

Context: of a message with more than 32 tool calls 32 are run, and a history with more than 32 calls in one message is refused. A turn that
ended with an action handed the browser every call the model had named, so each later turn of the conversation was refused.

| Option | For | Against |
|---|---|---|
| (a) `done` holds the calls that were run and their answers; the turn and the check share one constant (chosen) | Writer and checker agree by construction; the history stays small | The history says 32 where the model said more: it is the record of what was done, which a later turn needs |
| (b) The check takes 1,024 calls | One line | Every later request carries up to 992 calls that did nothing |
| (c) The turn ends with an error | Nothing odd is stored | A turn that could do its work fails |

**Choice:** (a). The model of the same turn still gets an answer for every call, and a call among the 32 that is answered as not run
([Q-AGENT-8860](#q-agent-8860--a-turn-keeps-1-mib-of-its-tools-results-and-decodes-no-text-of-more-than-16384-values)) is held with
that answer. A call without a name is left out as well, since it could not run, and a call without an id gets one of Quader's before
it is answered: an action's answer from the browser has to name it. A call whose name is longer than a tool's can be is left out as well,
and an id of more than 256 characters is replaced, as the document bounds both.

**Applied in the spec:** R-AGENT-003.

### Q-AGENT-8860 · A turn keeps 1 MiB of its tools' results and decodes no text of more than 16,384 values

Status: **Decided by the development agent on 2026-12-30** — it stands until the owner objects. Built: `answer` and `keep` of
[loop.go](../../internal/agent/loop.go), `ValueCounter` of [values.go](../../internal/agent/tools/values.go), used by `eventBody`,
`boundedAnswer`, `Registry.Answer`, `Registry.Arguments` and `Runner.Run`. Tests: `TestR_AGENT_003_ATurnKeepsAtMost1MiBOfToolResults`,
`TestR_AGENT_003_AViewOfTooManyValuesIsLeftOut`, `TestR_AGENT_003_ATextOfTooManyValuesIsNotDecoded`,
`TestR_AGENT_020_ADocsAnswerOfTooManyValuesIsNotDecoded`.

Context: [Q-AGENT-75](#q-agent-75--one-event-of-the-model-endpoint-is-bounded-in-bytes-and-values-what-a-turn-keeps-of-its-messages-in-bytes)
bounds what the model endpoint sends. What Quader's own tools and the docs search add was bounded for each call only, and in bytes only.

*What bounds the turn's results*

| Option | For | Against |
|---|---|---|
| (a) 1 MiB for the turn's results together (chosen) | Bounds what adds up, by the number a conversation may carry anyway; a turn still reads 32 full results or hundreds of small ones; the model is told and answers | A turn that gathers more ends its reading early |
| (b) Fewer tools of one message | No new number | Takes parallel reads from honest turns, and several messages still add up |
| (c) Fewer calls of the model | No new number | Ends honest turns of several steps |
| (d) Charge what a turn keeps to the replica's memory guard | Would close H-5047 for the tools | Needs measured factors; a package of its own once the bounds are in |

*What bounds a text that is decoded*

| Option | For | Against |
|---|---|---|
| (a) The values of one event, 16,384, counted over the whole text before it is decoded (chosen) | One number for whatever a turn decodes whole; an answer of the API with more values is longer than the 32 KiB the model reads, and the sentence that asks for less helps it more than a cut JSON; an honest answer of the docs search has under two hundred | One pass over the text first |
| (b) Fewer bytes for an answer of the docs search | One number changes | A page is 64 KiB, sent twice, and the bytes do not bound what is decoded |
| (c) Leave it | No code | Most of what a turn took beside the endpoint's part |

**Choice:** (a) and (a), constants without a setting. An error's text counts as a result; the lines Quader adds, that a result was
cut or a tool not run, do not. A docs answer is counted across its empty lines, which end an event of the model's stream but may
stand between the values of one JSON text. The arguments of a call and the browser's view are decoded whole too, so they have the
same bound; a view past it is left out, and the turn then decodes it neither for its block nor for `ui_state`, as a view is never
refused ([Q-AGENT-59](#q-agent-59--the-views-opened-since-the-previous-turn-the-last-10-cut-and-never-refused)). The bound is of
what a turn decodes after its request was read: the request's body, with the history and the view in it, is read under the API's
rules for a body (R-API-003) within its 1 MiB.
**Rationale:** the bound that was missing is the turn's, and the count of values is the one that holds what decoding takes. No turn is
charged to the memory guard: [H-5047](../security/agent.md#h-5047--what-a-turn-holds-in-memory-is-bounded-and-not-charged-to-the-replicas-memory-guard) stays.

**Applied in the spec:** R-AGENT-002, R-AGENT-003, R-AGENT-020.

### Q-AGENT-18430 · The browser sends the part of a long conversation that one turn takes

Status: **Decided by the development agent on 2026-12-31** (package SRF-AGENTREPLYSIZE-1) — selected from the options below; it stands
until the owner objects.

Context: a turn takes 1 MiB and 500 messages (R-AGENT-002). The browser keeps the conversation, and the conversation only grows.

| Option | For | Against |
|---|---|---|
| **(a) The browser sends what fits: the oldest tool results become a line, then the oldest questions go; the panel marks where the part begins that the assistant reads (chosen)** | A conversation goes on; one rule in the one place that knows the request's exact size; what goes first is what the panel never shows | The assistant forgets the beginning, and the panel has to say so |
| (b) The server holds the reply of a turn that ends in an action to what the request has left | No change of the panel | A conversation still ends at its bound, and close to it the look-ups are cut without a word to the user |
| (c) Nothing is shortened; the panel says to start a new conversation | Words only | The thread is lost |

**Choice:** (a). The results of the browser's own actions stay: they are small, and the panel's line about the action is read from them.
The messages are counted first, so a conversation of many short ones keeps the results it can send. The same shortening serves local
storage, of which a browser gives an installation 5 Mi characters (measured on 2026-12-31 in the three engines of the renders). The
document's bounds of a message's text and of a call's arguments are the request's 1 MiB, so the body is the one bound.

**Applied in the spec:** R-AGENT-003, R-AGENT-008. Code: `sendable` of [agent-chat.ts](../../web/src/app/features/agent/agent-chat.ts),
the line and the sentence of [agent-panel.ts](../../web/src/app/features/agent/agent-panel.ts), `spent` of
[loop.go](../../internal/agent/loop.go), `identified` and `inHistory` of [history.go](../../internal/agent/history.go). Tests: the
`R-AGENT-008` tests of [agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts),
`TestR_AGENT_003_ATurnHandsTheBrowserAHistoryTheNextTurnTakes`, `TestR_AGENT_003_ATurnKeepsAtMost1MiBOfToolResults`.

## What this does not cover

- A tool that writes, an MCP endpoint on Quader, and a chat on `quader-docs` (Q-AGENT-2, Q-AGENT-3, Q-AGENT-1).
- A model run by Quader: the model endpoint is the administrator's.
- The security gaps of these mechanisms are on [security/agent.md](../security/agent.md#what-this-does-not-cover).
