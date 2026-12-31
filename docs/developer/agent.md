# The assistant

The setting of the model endpoint, the turn endpoint, the loop on openai-go and its one dispatch point, the daily limits and the client
of the manual's search, who may use it, what each caller used, the tool registry, and the panel in the browser that carries the actions out
([spec/agent.md](../spec/agent.md) R-AGENT-001 to R-AGENT-015, R-AGENT-020; the trust boundaries in [security/agent.md](../security/agent.md)).

## A turn

```mermaid
sequenceDiagram
  participant B as Browser (session or visitor)
  participant H as CreateAgentTurn (api/v1)
  participant R as agent.Runner
  participant M as Model endpoint
  participant A as API router (in process)
  B->>H: POST /api/v1/agent/turns {messages, view}
  H->>H: no token, CheckHistory
  H->>R: Admit: allowed (Decide)? visitor: the address's bucket; day's budget? no turn of the caller running, or a free visitors' slot? (agent_usage upsert, agent_turn claim, one transaction)
  H-->>B: 200 text/event-stream
  loop at most 10 calls, 120 s, 64 MiB from the endpoint, 2 MiB an event, 2 MiB of text and tool calls kept, 1 MiB of tools' results kept
    R->>M: chat completion, streamed, tools of the registry
    M-->>R: text pieces, tool calls
    R-->>B: text, usage
    R->>R: dispatch each tool call, at most 32 of a message (done holds these)
    alt api_read
      R->>A: GET with the turn's request context
      A-->>R: the answer this session gets, its secret members removed, cut at 32 KiB
    else ui_state, ui_catalog
      R->>R: answer from the turn's view, or from the registry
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
| [internal/agent/usage.go](../../internal/agent/usage.go) | `Usage.Admit` (one upsert per caller and UTC day that admits only under both budgets, `429 agent_limit_reached` with `Retry-After` at UTC midnight; then the claim in `agent_turn`: a user's one running turn, `409 agent_turn_running` while another holds it, or one of the visitors' slots; the admission rolled back), `Usage.Charge` (prompt tokens, completion tokens and tool calls of one call, apart), `Usage.Release` (the claim's end), `Usage.Sums` (the usage read), `Usage.Sweep` (the job `agent-usage-cleanup`: days before the retention go) |
| [internal/agent/access.go](../../internal/agent/access.go) | Who may use it: `Decide` (the one rule), the allow and deny lists in `agent_access` with their names resolved, `AnonymousAvailable` (the visitors' switch and an endpoint that admits anonymous requests), `NotAllowed` (`403 agent_not_allowed`) |
| [internal/agent/bucket.go](../../internal/agent/bucket.go) | The visitors' bucket per address prefix, the limiter `agent.anonymous_turns` of the shared limiter set |
| [internal/agent/history.go](../../internal/agent/history.go) | The history in the chat completion form, its checks (`422 validation_failed` at the message's pointer) and its translation to openai-go's parameters |
| [internal/agent/loop.go](../../internal/agent/loop.go) | `Runner`: `Admit`, `Run`, the stream's accumulation, `answer` (which call is run, and what the turn keeps of its result), `dispatch` (the one place a tool runs), the one charge of each call, however it ends |
| [internal/agent/model.go](../../internal/agent/model.go) | `endpointDoer`: the key as Bearer on the endpoint's origin only; the bounds of what the endpoint sends (`modelBounds`, which a test lowers): `countedBody` counts a turn's bytes, `eventBody` one event's bytes and values before the library decodes it; `assemble` cuts a chunk to what Quader reads, counts it in `kept` and hands it to the accumulator; `streamedErrorIn`, the type and code of an error in the stream, which Quader finds itself (the library reads the stream in its events mode) |
| [internal/agent/endpointcheck.go](../../internal/agent/endpointcheck.go) | `TestEndpoint`: the endpoint test in the stages of R-UI-288 (Address with the https rule, DNS, TCP, TLS, then HTTP, Authentication, Models and Tool call) on `outbound.NewConnectionTest`; `readModels`, the models list entry by entry |
| [internal/agent/docs.go](../../internal/agent/docs.go) | `Docs`, the interface of the manual's search; `MCPDocs`, its go-sdk client, one stateless session per call; `ClientFor`, which sends the configured address alone on the client of `agent.docs_search_ca_file`; `boundedAnswers`, the transport that fails an answer past `MaxDocsAnswer` or `tools.MaxValues` |
| [internal/agent/events.go](../../internal/agent/events.go) | `Sink`; the server-sent events writer is `httpserver.SSE` of [sse.go](../../internal/httpserver/sse.go), shared with the connection tests; `KeepAliveDuring` writes a keep-alive every 15 s while a turn runs |
| [internal/agent/metrics.go](../../internal/agent/metrics.go) | `quader_agent_turns_total`, `quader_agent_tokens_total`, `quader_agent_tool_calls_total` |
| [internal/agent/reseal.go](../../internal/agent/reseal.go) | The key's part of `secrets-reencrypt` |
| [internal/agent/tools/tools.go](../../internal/agent/tools/tools.go) | The registry: `ForAPI` (the five tools over the generated UI half and the API document), `Arguments` (schema, then the check of a route, a form's values, an operation's parameters), `Request` and `Answer` of a read, `State` of `ui_state` |
| [internal/agent/tools/api.go](../../internal/agent/tools/api.go) | The API half, built once at the first turn that needs it: every operation below `/api/v1/` with its parameters and its form input as JSON schema, the read operations |
| [internal/agent/tools/secret.go](../../internal/agent/tools/secret.go) | What a secret field is, `secretName` (the words of a name that says secret), the removal from a form's input, and `walk`, the one filter of a read's answer and of an open form's values; the lenient check of a fill (Q-AGENT-36) |
| [internal/agent/tools/values.go](../../internal/agent/tools/values.go) | `ValueCounter` and `MaxValues`: the values of a JSON text counted before anything decodes it (Q-AGENT-8860) |
| [internal/agent/tools/catalog.go](../../internal/agent/tools/catalog.go) | `ui_catalog`'s answer |
| [internal/agent/tools/view.go](../../internal/agent/tools/view.go) | `ViewContext`: the turn's `view` in words, the block `<quader-view>` that `withView` of `history.go` puts before the last question (the page's title, its registry view, the names among its parameters, its state, an open dialog or form by its id, the views opened since the previous question); a value cut at 120 characters, the block at 4 KiB |
| [internal/agent/tools/uigen/main.go](../../internal/agent/tools/uigen/main.go) | The generator of the UI half (`go generate ./internal/agent/tools`, part of `make generate`): the views from the route table of R-UI-003, the forms from the markers, each form's secret members from the API document's marks (`tools.FormSecrets`); writes [ui.json](../../internal/agent/tools/ui.json) and `web/src/app/core/agent-registry.generated.ts` (`AGENT_FORMS`, `AGENT_FORM_SECRETS`) |
| [web/src/app/core/agent-registry.ts](../../web/src/app/core/agent-registry.ts) | The browser's half: `viewOf` and `pathOf` between a router path and a registry route, `formsOn` of a page, the type `AgentFormMarker` of a confirmation's `agentForm` |
| [internal/api/v1/agent_api.go](../../internal/api/v1/agent_api.go) | The operations of the setting (the test streamed by `streamConnectionTest` of `conntest_stream.go`), the status (`{available, allowed}` for the caller) and the turns; `agentReader`, which serves a read tool's `GET` through the router; `agentSink`, which renders an error event as the request's problem |
| [internal/api/v1/agent_usage_api.go](../../internal/api/v1/agent_usage_api.go) | `GET /api/v1/agent/usage`: the period, the sort, the keyset pages over the sums per caller |
| [internal/app/wire_agent.go](../../internal/app/wire_agent.go) | The store, the usage, the visitors' bucket, the job `agent-usage-cleanup`, the registry over the embedded API document, the runner; `agentClients`: the `agent_model` and `docs_search` clients of the outbound factory, and with `agent.docs_search_ca_file` a `docs_search` client of its own on a trust store of that bundle alone (`TrustStore`, `WithRootCAs`) |
| [web/src/app/features/settings/agent-settings.ts](../../web/src/app/features/settings/agent-settings.ts) | **Admin area › Settings › Assistant**, its draft in `agent-settings-model.ts` |
| [web/src/app/features/settings/agent-usage-page.ts](../../web/src/app/features/settings/agent-usage-page.ts) | **Admin area › Settings › Assistant › What each user used** |
| [web/src/app/core/agent-status.ts](../../web/src/app/core/agent-status.ts) | Whether the assistant is on and allowed for the caller, a signed-in user or a visitor (the top bar's button shows only for `usable()`, read once a minute while the window is seen), and whether the panel is open; a change of the caller closes the panel and clears the trail; part of the first page |
| [web/src/app/core/agent-trail.ts](../../web/src/app/core/agent-trail.ts) | `AgentTrail`: the views opened since the previous turn (path and title, at most 10 besides the current one), taken once by each turn; the current page's title; part of the first page |
| [web/src/app/api/agent-status-api.ts](../../web/src/app/api/agent-status-api.ts) | `AgentStatusApi`: whether the assistant is on, in the first page |
| [web/src/app/api/agent-api.ts](../../web/src/app/api/agent-api.ts) | `AgentApi`: a turn's stream (its own `POST` read as it arrives, not a method of the first page's `ApiClient`), loaded with the panel, over `postEventStream` of `event-stream.ts`, whose `EventReader` reads the server-sent events of the text received so far, each once |
| [web/src/app/features/agent/agent-panel.ts](../../web/src/app/features/agent/agent-panel.ts) | The panel, loaded when it first opens (`@defer` in `app.html`, whose place while it loads appears after the delay of every load by the stylesheet, without a timer of the block's own, which would bring the defer timers into the first page): the conversation, the waits, the refusals, the field |
| [web/src/app/features/agent/agent-chat.ts](../../web/src/app/features/agent/agent-chat.ts) | `AgentChat`: the history in local storage under `quader.agent.<principal id>`, a visitor's in memory only, a question's turns and its rounds of actions (at most `MAX_ACTION_ROUNDS`), `completed` for a call the browser never answered, `sendable` for the part of a long conversation a turn takes (Q-AGENT-18430) |
| [web/src/app/features/agent/agent-view.ts](../../web/src/app/features/agent/agent-view.ts) | `AgentViewer`: the turn's `view` (title, route, query, dialog, forms, the open form's values without secrets, the trail by the registry's routes) and an action carried out, with its result for the model |
| [web/src/app/features/agent/agent-markdown.ts](../../web/src/app/features/agent/agent-markdown.ts) | The answer's Markdown as text and links only (R-AGENT-015) |
| [web/src/app/shared/agent-fill.ts](../../web/src/app/shared/agent-fill.ts) | A form's fill hook (`AgentForms`, `AgentFillTarget`), its marks (`AgentMarks`, `<quader-agent-mark>`), and a form's secret members by the API document's marks (`isSecretMember`, `withoutSecrets`, over the generated `AGENT_FORM_SECRETS`) |
| [web/src/app/shared/agent-fill-map.ts](../../web/src/app/shared/agent-fill-map.ts) | `agentFill`, a form's hook from a map of its signals; `fillFields`, the fill a hook by hand calls |
| [test/agentstub/stub.go](../../test/agentstub/stub.go) | An OpenAI-compatible server for tests: scripted replies, streamed in pieces, tool calls split across chunks, `reasoning_content`, usage or none, an error status, a body as written |

## Who is admitted

```mermaid
flowchart LR
  T[turn] --> K{token?}
  K -- yes --> X[403 session_required]
  K -- no --> V{visitor?}
  V -- yes --> VA{visitors' switch and anonymous endpoint?}
  VA -- no --> N[403 agent_not_allowed]
  VA -- yes --> BK{address bucket}
  BK -- empty --> L[429]
  BK -- ok --> U
  V -- no --> D{on the deny list, itself or a group?}
  D -- yes --> N
  D -- no --> S{every signed-in user, or on the allow list?}
  S -- no --> N
  S -- yes --> U[Usage.Admit: day's budget, then the claim]
```

The order is the point: nothing counts before `Decide` said yes, and a visitor's bucket turn is given back when the day's budget refuses.
Visitors count as one caller, `principal.AnonymousID`, with the shared budget `anonymous.tokensPerDay` and `anonymous.turnsAtOnce` slots
in place of the one running turn.

## Rules the code keeps

- **One dispatch point.** Every tool call goes through `Runner.dispatch`; a name the registry does not hold or arguments its schema
  refuses are a tool error to the model, and the turn goes on.
- **No content leaves the turn.** Nothing of a message, a tool's arguments or its result is logged, stored, put in a span or a metric
  label; `callError` carries of the endpoint's error its status, or the type and code of one it streams. `agent_usage` holds counts only, `agent_turn` a turn's id and time.
- **A user's turns run one at a time** (Q-AGENT-33). `Run` ends the claim through `turnState.release` before the first `action`, before
  `done` and before `error`, so the browser's next turn, sent after these, finds it ended; a deferred call ends it when the browser went
  away. A claim its replica never ends lapses at `claimFor` (the turn's 120 s and 30 s), by the database's clock.
- **The key is Quader's.** openai-go gets no API key and no environment: `openai.NewChatCompletionService` with `option.WithBaseURL`,
  `option.WithHTTPClient(endpointDoer)` and no retries; the doer adds `Authorization` only for the endpoint's origin and the outbound
  client follows no redirect (`agent.NoRedirect`).
- **The docs search's CA is its address's alone** (Q-AGENT-45). `agent.docs_search_ca_file` goes into one trust store, built in
  `agentClients` and handed to one client, which `MCPDocs.ClientFor` uses for exactly `agent.docs_search_url`. Never add the bundle to
  `proxy.outbound.tls.ca_files` or give its store to another client: every outbound connection would then trust the cluster's issuer.
- **Reads are API requests.** `Registry.Request` builds the `GET` of the operation `api_read` names with each path argument escaped as
  one segment and the rest as the query; `agentReader` serves it with the turn's context, so `x-quader-permission` decides for the
  session, and keeps up to `MaxReadAnswer` (1 MiB) so `Registry.Answer` reads it whole before the cut to 32 KiB.

## Adding a form or a dialog

Every `<form>` and every dialog title (`quaderDialogTitle`) names the operation it submits, and every confirmation its `agentForm`
(Q-AGENT-35); `make generate` fails on one without, with its file and line.

| Where | Marker |
|---|---|
| A `<form>` or a dialog's `<h2 quaderDialogTitle>` | `data-agent-form="createProjectRepository"`; several when it submits one of them (`"createCiIssuer replaceCiIssuer"`); `"none"` when it submits nothing to the API |
| A confirmation (`ConfirmData`) | `agentForm: 'deleteRepository'`, an array of operationIds, or `'none'`; the type allows operationIds of the API only |

Then run `make generate` and commit `ui.json` and `agent-registry.generated.ts`. A new route needs no step of its own: its row in the
route table of R-UI-003, which `app.route-table.spec.ts` already demands, is its entry.

## Letting a form take a fill

Every form of the registry takes a fill (Q-AGENT-7), through a hook of its own; package AG-12 gives the forms their hooks
([Q-AGENT-47](../spec/agent.md#q-agent-47--every-form-takes-a-fill-through-a-hook-of-its-own-two-forms-in-ag-9-every-other-form-in-ag-12)).
A form without one answers `form_fill` with the reason, and the model tells the user the values.

| File | What a form's hook uses of it |
|---|---|
| [agent-fill-map.ts](../../web/src/app/shared/agent-fill-map.ts) | `agentFill(form, map, options)`, the helper; for a hook by hand `fillFields(given, { form, fields, marks, closed, missing })`, `fillDocument(given, { form, doc, apply, marks, closed, refuse, misfit })` and `joinOutcomes`; the fields `text`, `whole`, `flag`, `oneOf`, `texts`, `principals`, `converted` (with `UNITS` or `factorUnit`), `unless`, `guarded`, `lineList`, `refusedField`, or a `FillField` of the form's own |
| [agent-fill.ts](../../web/src/app/shared/agent-fill.ts) | `AgentForms` (`register`, `registerOpener`), the openers' answers (`openWhen`, `lacks`, `rowConfirmation`, `rowDialog`), `FillOutcome`, `AgentMarks`, `<quader-agent-mark>`, `confirmationFill`, `noteFill` |
| [agent-view.ts](../../web/src/app/features/agent/agent-view.ts) | Nothing to change: it finds the hook by the form's id, opens a dialog through its opener, waits for the hook's `ready` (at most 5 s), and answers the model |
| [ui.json](../../internal/agent/tools/ui.json) | The 222 forms of the registry with the files that hold them |
| [forms-without-fill.txt](../../internal/agent/tools/testdata/forms-without-fill.txt) | The forms without a hook yet; a form's line goes in the change that gives it one |
| `api/openapi.yaml` | The form's input: the operation's request body, or its query where it has no body |

**The helper.** A form that holds each member of its input in a signal of its own, one to one, takes its fill from a map:

```ts
protected readonly marks = agentFill('createProject', {
  key: this.key,                                   // a bare signal: its current value says its kind
  visibility: oneOf(this.chosenLevel, VISIBILITY_LEVELS, { read: this.shownLevel }),
  owners: texts(this.owners),
}, { values: () => this.body() });
```

The map's keys are typed by the operation's input (a key the API does not have fails the build); a nested member is dotted
(`alternatePackage.name`). The helper registers the form, sets the given members in the map's order (a member that decides which
fields show stands first), type-checks each, marks what it set, and refuses the rest with a reason the model reads: a misfit
(`key takes a text of at most 32 characters.`), a member without a field, and a member the API document marks secret or one that holds such a member (`AGENT_FORM_SECRETS` of `agent-registry.generated.ts`, which `uigen` writes from the document's marks), never set; its refusal is the form's own reason for it where the form gives one (a `refusedField`, `missing`, `refuse`), otherwise the general sentence that a secret is the user's. `open`
opens the disclosure a field stands in, `read` names what the form shows where it is not the signal. The template puts
`<quader-agent-mark [on]="marks.has('key')" />` as the field's last child or right after the field component, never in a wrapper of its own: the rules of [agent-mark.scss](../../web/src/app/shared/agent-mark.scss), the mark's unencapsulated styles that load with the first form holding a mark, find the field from where the mark stands (its `.field`, fieldset or group, a container that holds a field's label or error beside the mark, or else the element right before it) and draw one accent bar over the field and the line, also through a grid's gap, which `AgentMark` measures (`--agent-mark-reach`) so the bar meets the field exactly; a mark right under a heading bars the section the heading names (a card), at its inner edge; an off mark takes no room. The save calls `marks.clear()`. A dialog a page opens
gets `registerOpener(form, open, destroyRef)` on that page; an opener that cannot open returns the reason.

| Field or option | For |
|---|---|
| `oneOf(signal, choices, { none })` | A choice; `choices` a function where the form reads them first (the profiles stored); `none` where the operation names the empty value `null` (a preference left to the browser) |
| `converted(signal, unit, min, max, { none })` | A number the API counts in seconds, bytes or bytes per second that the field shows in `UNITS.days`, `hours`, `mebibytes` (three decimals each), `megabytesPerSecond` (whole), or a `factorUnit(name, factor, digits)` of its own with the decimals the field's own check accepts; a value the field cannot hold exactly in them is refused; `none` the field's text for null where null means none or unlimited (an empty field) |
| `principals(signal, kinds, { single })` | People, groups or service accounts by their references (`user:alice`); the server refuses one that does not exist |
| `unless(off, field)`, `guarded(field, reason)` | A field the form's format or state turns off: the function gives the reason ("no value while …", or a sentence) |
| `lineList(read, write, split)` | A list of texts the form holds as the lines of a text area |
| `refusedField(reason)` | A member whose value the user picks (a file to upload) |
| `values`, `closed`, `missing`, `note` | The body the form would send; why it takes no fill now; the reason for a member without a field; what the model tells the user |
| `chosen` | A form of several operations the user chooses between (once or kept in sync): the fill's operation chooses |
| `ready` | A form whose fields show only after a read (a section that loads the stored values when it opens): the fill waits for it, then fills what shows |
| an id list as `form` | One form that sends one of several operations by where it stands (a token's owner) |
| a function as `form` | A form known only later (create or replace once an input is set, a project's or the instance's): it registers once the function gives an id, again when the id changes |

`noteFill(note)` is the fill of a form with nothing the assistant may set (only a file, only a secret, a name that is part of the
address): it refuses each member and answers the note.

**A confirmation** (`Confirm.ask` with an `agentForm`) takes the fill of `ConfirmDialog`, which sets nothing and answers a note that
the person confirms. Its hook is the opener on its page, which opens it for the page's object; a confirmation of a row returns
`rowConfirmation('…')`, the reason that each row has its button.

**A hook by hand** (`inject(AgentForms).register({ form, values, fill }, destroyRef)` with `AgentMarks`, its `fill` through `fillFields`, as
[repository-create.ts](../../web/src/app/features/repositories/repository-create.ts)) where the map cannot serve:

| Kind of form | Why the map does not fit | Examples |
|---|---|---|
| A form with a draft model | Its body is built from a draft whose members depend on each other (a class or mode first, a format's settings, a remote's sign-in) | the form of a new repository, a repository's settings, an item's properties (its members are the keys) |
| A settings form that sends a merge patch | Its body is the difference to the document it loaded; `fillDocument` merges the given leaves into the document, applies it and marks what the form took | the admin area's settings pages |
| A form split over sections that save apart | Each section fills its part (`fillFields`), the hook joins the outcomes (`joinOutcomes`), and a section's save clears its members' marks (`marks.clear(...)`) | the malware settings and their rescans |
| A member that names another object | The value is found by a search before it is set (a repository, a member of a virtual repository); the hook refuses it with the reason where it cannot search | the member picker, a grant's principal |
| A form with a secret member | The secret is refused at any depth; the map leaves it out | a token's or a remote's credentials |

Who holds which kind, by the first source directory of a form in `ui.json`
([Q-AGENT-47](../spec/agent.md#q-agent-47--every-form-takes-a-fill-through-a-hook-of-its-own-two-forms-in-ag-9-every-other-form-in-ag-12)):

| Directories | Helper | By hand | Confirmation or note alone |
|---|---|---|---|
| `features/repositories/`, `projects/`, `packages/`, `tokens/`, `profile/`, `file-links/`, `properties/`, `property-sets/`, `shared/access/` (66 forms) | 32 | 3 (`createProjectRepository`, `updateRepository`, `patchItemProperties`) | 31 (24 confirmations, 7 with a note alone) |
| `features/settings/`, `limits/`, `users/`, `groups/`, `roles/`, `bastions/`, `upstream/`, `usage/`, `cleanup/`, `endpoints/` (95 forms) | 41 | 11 (`updateBastion`, the four forms of a cleanup rule, `createExposureRule`, `replaceExposureRule`, `putStorageSettings`, `updateDownloadLinkSettings`, `updateMalwareSettings`, `setRegistryPresets`) | 43 (40 confirmations and dialogs a row's button opens, 3 with a note alone: `resumeDeletions`, `bindRole`, `allowBastionProject`) |
| `features/ci/`, `service-accounts/`, `permissions/`, `vulnerabilities/`, `cli-login/`, `shared/signatures/` (60 forms) | 36, 15 of them in five views whose form is known only later (a function as `form`: the CI issuer, delegation and mapping editors, the policy editor, a service account's page) | 0 | 24 confirmations |

**The checks.** `hooks_test.go` of `internal/agent/tools` reads the `.ts` files of `web/src/app`: a form has a hook when an
`agentFill` or a `register` names it, or, for a confirmation, an opener does: as a quoted id, a list of them, or a name the same file
declares (a constant, a field, a method or a function that returns the id; `form` shorthand included), followed two declarations deep. The forms without one must equal
`forms-without-fill.txt`, and every map's member must be a member of its operation's input and neither a secret field nor an object
that holds one. A hook gets a unit test like [repository-create.agent.spec.ts](../../web/src/app/features/repositories/repository-create.agent.spec.ts);
a form on the helper needs none beyond a field the helper does not know.

## Tests

| Tier | Where | Run time | Data |
|---|---|---|---|
| Unit | `go test ./internal/agent/...` against the stub and the small document of `tools/testdata` | about 0.6 s | bytes to 40 KiB (the cut test) |
| Unit, view | `TestR_AGENT_002_*` of `tools/view_test.go` (the block's words, names and never ids or hashes, every parameter of the registry a name or left out, an unknown route, the cut at 4 KiB) and `TestR_AGENT_002_TheViewIsInTheLastUserMessageWithoutAToolCall` of `loop_test.go` | about 0.02 s together | bytes, 6 KiB for the cut |
| Unit | `TestR_AGENT_020_TheDocsSearchCA*` of `internal/app` (two CAs, two TLS servers of the test, every purpose's client) and `internal/config` | about 0.05 s | bytes |
| Unit, registry | `TestR_AGENT_005_NoFormInputHoldsASecretField`, `TestR_AGENT_005_EverySecretOfTheAPIDocumentIsMarked` (a new secret member of `api/openapi.yaml` gets `writeOnly` on an input, `x-quader-secret` on an answer, or an exception in `secretmarks_test.go` with its reason), `TestR_AGENT_010_*`, `TestR_AGENT_012_EveryJSONGetOfTheAPIIsARead` over `api/openapi.yaml` and the templates of `web/src/app` | about 3 s | the document (2.4 MB) read three times (once by the generator's check, for each form's secret members), 839 files of `web/src/app` read |
| Unit, access | `access_test.go` of `internal/agent` (the rule's table, refusal before counting, the bucket's give-back, the retention's bounds), `agent_usage_api_test.go` of `internal/api/v1` (the period, the pages in every sort) | well under a second | bytes |
| Integration `agent` | `test/integration/run.sh ./test/integration/agent/`; among its turns the view that reaches the stub, and a repository the user may not read against one that does not exist (the two last messages the same but for the name) | about 8 s (one stack, one replica, and a pool of the test's own that stands in for a second replica) | kilobytes |
| Web | `agent-settings.spec.ts`; `agent-registry.spec.ts` (the router walked once); `agent-trail.spec.ts` (order, a query stays on its view, last 10, once per turn) | about a second each | none |
| Web, panel | `agent-panel.spec.ts` (with the button by allowed, the deny list, `403 agent_not_allowed`, the visitor's panel that stores nothing, the trail once per turn, the keys' hint on the line of **Send**), `repository-create.agent.spec.ts`, the fill test of `project-dialog.spec.ts` | about 0.5 s | bytes |
| Unit, hooks | `TestR_AGENT_011_EveryFormTakesAFillOrIsListed`, `TestR_AGENT_005_EveryFillMapNamesInputMembersAndNoSecret`, `TestR_AGENT_011_TheCheckReadsAFormHoweverTheHookNamesIt` of `tools/hooks_test.go` over the `.ts` files of `web/src/app` and the document | about a second together | the document, the sources read once each |
| Web, helper | `agent-fill-map.spec.ts` (order, marks, the refusals, a query's form, a nested member, a field turned off, a choice of none, a principal, a closed form, the operation a fill chooses, a form known later and registered again under its new id, a read before the fill, a guarded field, a secret by the API document's marks and a name that only sounds like one, a secret's own reason before the secret sentence, a list held as lines, a unit's decimals and null for unlimited, a confirmation's note, a row's reason) | about 0.05 s | bytes |
| Web, hooks | `repository-detail.agent.spec.ts` (sections opened, another section's member refused, a save clears its own marks), `properties-dialog.agent.spec.ts` (the block opens the editor, a key set, added, removed, a reserved key refused) | about 0.3 s together | bytes |
| Web, hooks of the admin area | `*.agent.spec.ts` of `features/settings`, `limits`, `bastions`, `upstream`, `users`, `cleanup`, `endpoints` (26 tests: each hook by hand, a field the helper does not know such as days for seconds, the openers of a page's buttons, the Bastion card a fragment names) | about 1.8 s together, 3 s with the set-up | bytes |
| Web, forms known later | `ci-forms.agent.spec.ts` (an issuer's CI system first and More settings opened, a read-only issuer, a delegation, a stored mapping's condition and grants, what every job reads), `policy-editor.agent.spec.ts`, `service-account-detail.agent.spec.ts`, `explain-page.agent.spec.ts` (a token's ID taken, its value refused) | about 0.7 s together | bytes |
| Web, openers | `view-openers.agent.spec.ts`: each opener of the CI, service account, permission and vulnerability views, the state it refuses in with the sentence the assistant reads, and the state it opens its dialog in; an issuer's tabs opened by address | about 0.8 s | bytes |
| Render | `admin-assistant`, `admin-assistant-read`, `admin-assistant-usage`; `new-npm-assistant` (the panel's seven states, each turn answered in the browser); `assistant-fill-deprecation`, `assistant-fill-settings` and `assistant-fill-project` (a dialog filled by its map, a settings page by its hook, AG-9's dialog of a new project); `admin-settings-auth-assistant` (the token lifetimes in days for the API's seconds, filled and marked); `admin-user-assistant`, `admin-group-assistant`, `admin-signing-key-assistant`, `admin-bastion-assistant`, `admin-storage-assistant` (fields that stand side by side, filled, each mark under its own field); `admin-service-accounts-assistant` and `admin-ci-new-assistant` (a new service account and a new issuer filled through the panel and saved by the person: the save sends the filled values, answered in the browser with nothing stored); at 390 px each shows the filled form with the panel closed after the answer, Q-AGENT-65 | seconds of a render leg | the seed's one setting, a dozen usage rows |

No model runs in a test: the stub answers what each test scripts, and the docs tool's integration test stands an MCP server of its own
in for `docs-search`.
