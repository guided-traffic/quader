# The agent

Status: specified on 2026-12-16 ([spec/agent.md](../spec/agent.md)); built are the manual's index, its model, its search and the pod
that runs them (R-AGENT-016 to R-AGENT-019), the public endpoint with its limits (R-AGENT-021 to R-AGENT-023), the server half of the
chat (AG-7: the setting, the turn endpoint, the loop, the limits, the docs client), the tool registry (AG-8), who may use it with the
usage per user (AG-10), the panel (AG-9), and the view each turn answers in with the panel for visitors (AG-11).
This page says whom the assistant and the manual's search trust with what, what each party sees, and what a text the agent reads can
make it do. Every gap below says whether it is live or dormant until the requirement it names is built.

## Trust boundaries

```text
 browser, signed in                  installation, role api                         model endpoint (the administrator's)
 ┌───────────────────┐ POST turn     ┌──────────────────────────────────┐ https, or    ┌───────────────────────────────┐
 │ panel; history in │ ────────────► │ loop ─► one dispatch point        │ http to      │ sees the messages and what    │
 │ local storage     │ ◄── events ── │   read tool: the user's rights    │ loopback ──► │ the tools return for this     │
 │ fills forms,      │   actions     │   UI tool: an action, ends turn   │ ◄─────────── │ user; never a token value     │
 │ never submits     │               │   docs tool ──┐                   │              └───────────────────────────────┘
 └───────────────────┘               └───────────────┼──────────────────┘
                                                     │ MCP over TLS: the chart's own pod, or the URL the administrator enters
                                                     ▼
 other agent clients ─ HTTPS ─► edge (X-Forwarded-For) ─► docs-search ─ Unix socket ─► postgres: SELECT only, read-only, the release's
   anonymous, POST /mcp only                               buckets per address, a cap at once, size caps          manual and nothing else
```

| Party | Trusted with | Sees | Can do |
|---|---|---|---|
| The user in the browser | the history, the view and the views opened since the previous turn, the click that saves | the answers, what the read tools return for them | ask; forge the history or the view, which gains nothing: the server repeats the view to the model and reads nothing for it, and every tool runs with this user's rights at the time of the turn (R-AGENT-002, R-AGENT-006) |
| The installation (role `api`) | the endpoint's key, sealed with the key ring and never returned (R-AGENT-001) | the turn while it runs; it stores no message and logs no content (R-AGENT-007) | call the model, run read tools in process with the user's rights, send actions |
| The model endpoint | the user's messages and the tools' results for this user | package and repository names, settings, the page the user is on and the last 10 views opened before it, the view's form values through `ui_state`; no secret field: a member the API document marks secret (`SecretField`, `writeOnly`, `x-quader-secret`, `format: password`) is neither filled nor returned (R-AGENT-005, H-3936) | answer, and ask for tools; a tool runs with the user's rights, and no tool writes (R-AGENT-004) |
| The docs-search pod | the release's manual, which is public anyway | a query and a client address | answer from the index; its PostgreSQL listens on no TCP port and its role may only `SELECT` (R-AGENT-019) |
| A visitor who is not signed in, where the setting lets visitors in (R-AGENT-002) | nothing | what is public at the request's endpoint, through the read tools | ask, within the visitors' limits below; never save. The conversation stays in the page's memory and leaves nothing in the browser (Q-AGENT-61) |
| An anonymous caller of the public endpoint | nothing | the manual | two tools, within the limits of R-AGENT-022 |

The model endpoint is reached over `https`, or `http` to a loopback address, with a key or without (Q-AGENT-16): a check of
Quader's own at the setting. The key never passes through openai-go: Quader's client adds it to requests for the endpoint's origin
only, follows no redirect, and keeps a sealed key only while the endpoint keeps the scheme, host and port it was given for (Q-AGENT-28,
[wire_agent.go](../../internal/app/wire_agent.go), `endpointDoer` of [model.go](../../internal/agent/model.go)). The
connection is a client of the outbound factory with the purpose `agent_model` and the address policy on ([egress.md](egress.md)); the
docs search is one with the purpose `docs_search`, at an address under the same rule (Q-AGENT-29).

## The trust of the docs search's address

The chart's `docs-search` pod serves `https` with a certificate of an issuer of the cluster. That issuer's CA is not put into
`trustedCA` (`proxy.outbound.tls.ca_files`), which every outbound TLS connection trusts; the configuration names it for the pod's
address alone ([Q-AGENT-45](../spec/agent.md#q-agent-45--the-docs-search-pods-ca-is-trusted-for-its-address-alone), `agentClients` of
[wire_agent.go](../../internal/app/wire_agent.go), `MCPDocs.ClientFor` of [docs.go](../../internal/agent/docs.go)).

| Address | Verified against | Who sets it |
|---|---|---|
| `agent.docs_search_url` with `agent.docs_search_ca_file` | that bundle only: neither the system roots nor `proxy.outbound.tls.ca_files` | the operator, in the configuration (the chart) |
| `agent.docs_search_url` without the bundle | the system roots and `proxy.outbound.tls.ca_files` | the operator |
| `docsSearchUrl` of the setting | the system roots and `proxy.outbound.tls.ca_files`, never the bundle | an `admin` (Q-AGENT-32); read-only while the configuration declares an address |

No other client of the installation trusts the bundle: the model endpoint's, the upstreams', OIDC's, the webhooks' and the CI
providers' clients are built without it (`TestR_AGENT_020_TheDocsSearchCAIsTrustedByTheConfiguredAddressAlone` of `internal/app`). So a certificate the cluster's issuer signs can stand
in only for the docs search's address, which receives the users' questions and nothing else (H-3908); a public CA or a CA of
`trustedCA` cannot stand in for the pod. A bundle that does not load refuses the start, and a changed one applies to the next connection
within 10 s of use.

## Who changes the endpoint and the key

The setting is read with `settings:read` and written with `settings:write`
([Q-AGENT-32](../spec/agent.md#q-agent-32--the-setting-is-read-with-settingsread-and-written-with-settingswrite)); whoever writes it
decides where every later conversation goes (H-3900), so a session needs a recent sign-in for it
([R-API-007](../spec/api-and-ui.md#r-api-007--recent-authentication-for-sensitive-actions)).

| Principal | Reads the setting | Changes endpoint, model, key, docs address, limits; runs the endpoint test |
|---|---|---|
| A user, a group's member or a global service account bound to the system role `admin` | yes; the key as `{"set": true}` or its reference, never its value | yes, in a session or with a token whose scope holds `admin: true` or the system item `settings:write` |
| `security-admin`, `auditor` | yes, as above | no: neither role holds `settings:write` |
| `repository-admin`, `webhook-admin`, an Owner or any other role of a project | no | no: no project role grants a capability |
| A CI token, a provisioning token included | no | no: the bundle holds `settings:write`, but the operations declare no `x-quader-ci: provisioning` and stand in the guard of [ci_provisioning_test.go](../../internal/api/v1/ci_provisioning_test.go) (Q-AUTHZ-446) |
| Every caller, signed in or not | only whether the assistant is on and whether the caller may use it (`GET /api/v1/agent`); nothing of the endpoint (Q-AGENT-60) | no |

A change is audited as `settings.agent.changed` with the names of the changed fields, never the key. A sealed key is kept across a
change of the endpoint, and sent by a test, only at the same scheme, host and port, so a writer who repoints the endpoint to a receiver
of their own, another port of the same host included, does not receive the key they cannot read; a mounted key stays below the domain
of its folder (Q-AGENT-28); they receive the conversations from then on, which is the trust this right carries.

## Who may use it, and visitors who are not signed in

Every turn is admitted in this order, before the model is called, on whichever replica takes it; a refusal counts nothing
([Runner.Admit](../../internal/agent/loop.go), [access.go](../../internal/agent/access.go)):

```mermaid
flowchart LR
  T[turn] --> C{credential?}
  C -- token --> R1[403 session_required]
  C -- session --> L{deny list names the user or a group?}
  L -- yes --> R2[403 agent_not_allowed]
  L -- no --> S{every signed-in user, or allow list names them?}
  S -- no --> R2
  S -- yes --> D[day's budget and one turn at a time]
  C -- none --> A{visitors' switch on and the endpoint admits anonymous?}
  A -- no --> R2
  A -- yes --> B[address bucket, shared day, slots]
  D --> M[model]
  B --> M
```

The lists are read from PostgreSQL at each admission, so a user taken out is refused at the next turn on every replica (H-3955). A
visitor's turn reads as an anonymous request of the same endpoint: the authorization of every operation decides, so it reads what is
public and nothing else; `ui_navigate` and `form_fill` move only the visitor's own browser, and a form that needs a sign-in is refused
at its click. The visitors' switch cannot be switched on while `endpoints.default.auth.anonymous` is off
([Q-AGENT-55](../spec/agent.md#q-agent-55--visitors-who-are-not-signed-in-a-switch-off-by-default-and-limits-of-their-own)).

| Bound of the visitors | Default (proposed) | Against |
|---|---|---|
| Turns per client address and hour, a token bucket on the cluster limiter `agent.anonymous_turns` (an IPv6 `/64` as one; `X-Forwarded-For` only from a trusted proxy, R-ARCH-006) | 20 | one visitor's loop |
| Tokens per UTC day, all visitors together | 200,000 | the spend of strangers at the administrator's endpoint |
| Visitors' turns at once, on every replica together | 4 | the model's load from strangers |

## Who reads what each user used

`agent_usage` keeps per user and UTC day the questions, the tokens in and out, the tool calls and the time of the last turn, for
`limits.usageRetentionDays` (90 days `# default (proposed)`), then the task `agent-usage-cleanup` deletes the day. It is personal data
about each person's work; it holds no message. It is read with `usage:read`
([Q-AUTHZ-454](../spec/authorization.md#q-authz-454--the-assistants-usage-per-user-is-read-with-usageread)): the system roles `admin`,
`security-admin` and `auditor`, and a token scoped to it; not a CI provisioning token, whose bundle does not hold it. A deleted user's
rows go with the user. A backup keeps the table.

## The view a turn carries

Each turn's view reaches the model in words, without a tool call ([Q-AGENT-58](../spec/agent.md#q-agent-58--the-view-stands-in-words-before-the-turns-last-question-made-of-the-browsers-report-alone),
[view.go](../../internal/agent/tools/view.go)). The view is the browser's report, so it is treated as the history is:

- **It grants nothing.** The server reads nothing for it; a name in it is repeated as sent. A view that names a repository the user may
  not read gives the model the same words as one that names a repository that does not exist, so its existence stays hidden; a read of
  it is the user's and answers as the API answers the user (R-AGENT-006, the `R-AGENT-002` subtest of the integration area `agent`).
- **It stands in the user's message, not in the instructions.** The block precedes the text of the last user message, with the
  user's authority, and says that it is data (H-3956).
- **It carries no value of a form.** The block names the open form by id; the values stay `ui_state`'s, with their secret filter
  (R-AGENT-005). An `id`, a login's public code and a hash are left out of the words.
- **It is bounded.** Each text at 120 characters without angle brackets or line breaks, the trail at its last 10 views, the block at
  4 KiB; a view is cut, never refused (Q-AGENT-59).

## What a text the agent reads can make it do

A README, a package's description, a repository's settings or a page of the manual is untrusted text once a tool returns it to the
model, and can carry instructions.

- **It can make the agent prepare, never save.** No tool writes, and `form_fill` sets fields without submitting (R-AGENT-004); a form
  or a delete dialog is submitted only by the user's click, as an ordinary request of that user. Every field the agent set is marked
  until the user changes it or the form is saved (R-AGENT-014).
- **It can make the agent read only what the user may read.** The one read tool `api_read` runs the `GET` operations of `/api/v1` that
  answer JSON, each through the user's own authorization; hidden existence stays hidden (R-AGENT-006, R-AGENT-012).
- **It cannot make the browser fetch an address.** The answer renders without raw HTML and images; a link to another origin shows its
  address and opens only on a click (R-AGENT-015).
- **It cannot reach a credential.** No secret field is ever an input or an output of a tool: every secret member of the API document
  is marked, and a test holds it so; the registry drops each marked member from a read's answer, a secret-named member no schema
  describes, and passes the view's form values through the same filter after dropping everything the form's input does not describe; it
  withholds an answer it cannot read whole and refuses a fill that sets a secret at any depth (R-AGENT-005,
  [secret.go](../../internal/agent/tools/secret.go), H-3936).
- **It is bounded.** A turn makes at most 10 calls of the model in 120 s, each user has a budget of turns and tokens a day, and a
  user's turns run one at a time on every replica, so a day ends at most one call beyond the token budget (R-AGENT-003, R-AGENT-009,
  [Q-AGENT-33](../spec/agent.md#q-agent-33--a-users-turns-run-one-at-a-time-on-every-replica)). The browser carries out at most 8
  rounds of actions for one question ([Q-AGENT-50](../spec/agent.md#q-agent-50--the-browser-carries-out-at-most-eight-rounds-of-actions-per-question)).

## What the model endpoint and the docs search can send

Both are trusted with content, not with a replica's memory: an event, an error's body and a models list can take many times their bytes
when they are decoded. Past a bound Quader stops reading
([Q-AGENT-73](../spec/agent.md#q-agent-73--what-the-model-endpoint-and-the-docs-search-send-is-bounded-in-bytes-a-messages-tool-calls-in-number),
[Q-AGENT-75](../spec/agent.md#q-agent-75--one-event-of-the-model-endpoint-is-bounded-in-bytes-and-values-what-a-turn-keeps-of-its-messages-in-bytes)).
What a turn's own tools read has bounds of the same kind
([Q-AGENT-8860](../spec/agent.md#q-agent-8860--a-turn-keeps-1-mib-of-its-tools-results-and-decodes-no-text-of-more-than-16384-values)).

| Bound | Value | Past it |
|---|---|---|
| Bytes of the model endpoint in one turn, all its answers together; the same in one endpoint test | 64 MiB | the turn ends with `agent_model_failed`, the test's stage fails; both name the bound |
| One event of a stream, every line up to the empty one, before it is decoded | 2 MiB and 16,384 values | the same; nothing of the event is decoded |
| Text and tool calls kept of the model's messages in one turn; what Quader does not read is not kept | 2 MiB | the same |
| An error answer's body | 64 KiB read, none decoded | the turn and the test name the status |
| The models list of the endpoint test, read entry by entry | 8 MiB | **Models** says so, and the tool call decides |
| Tool calls run of one message | 32 | each further call is answered to the model with a tool error |
| Tool calls one message may name | 1,024 | the turn ends with `agent_model_failed` |
| One answer of the docs search, at the configured address and at the administrator's, before it is decoded | 1 MiB and 16,384 values | a tool error without the answer's text |
| One answer of a read tool, before it is decoded | 1 MiB and 16,384 values | the model reads that it is to ask for less |
| Values of a tool call's arguments; of the view the browser sends | 16,384 | a tool error; the turn is taken without the view |
| Tools' results a turn keeps, all together | 1 MiB | the result is cut to what is left, and each further tool is answered to the model as not run |

An error the endpoint streams reaches the user and the log as its type and code only, as its message may repeat the conversation; the
administrator who tests the endpoint reads the message, cut at 1 KiB and without the key
([Q-AGENT-76](../spec/agent.md#q-agent-76--an-error-of-the-model-endpoint-reaches-a-user-as-its-status-or-its-type-and-code)). What is left
is H-5047.

## The index and the model

The docs search's two images come from the release alone; nothing an installation or a caller sends reaches the index or the model's
files ([developer/docs-search.md](../developer/docs-search.md)).

```mermaid
flowchart LR
  HF["Hugging Face Hub<br/>the pinned revision"] -- "HTTPS, each file's SHA-256<br/>checked on download" --> IMG["the image's model files"]
  IMG -- "SHA-256 checked again,<br/>the card's example embedded" --> BIN["quader-docs-search"]
  BIN -- "index: once per release,<br/>as the cluster's owner" --> DIR[("data directory<br/>in the image")]
  BIN -- "serve: role quader_docs_search,<br/>Unix socket, read-only" --> DIR
```

| Mechanism | What it holds against |
|---|---|
| The model's files are pinned by revision and SHA-256 ([model.sums](../../internal/docssearch/granite/model.sums)), checked when the image is built and again before the binary reads any | a changed file at the Hub, a changed revision, a damaged image layer |
| The files are data: an ONNX graph run by GoMLX's Go backend and the tokenizer's JSON; nothing of them is executed, unpickled or loaded as a library, and the binary links no native loader (`CheckDocsSearchStatic`) | code in a model download |
| The card's example is embedded before `index` and `serve` and must match the card to 0.002 | a graph, tokenizer or pooling that gives other vectors than the model's |
| The index records its model; `serve` refuses an index of another model | vectors of one model searched with another's queries |
| The image's SBOM names the model: the image carries the model's SPDX document (repository, revision, licence, package URL, one CPE, each file's SHA-256, written from `model.sums` by [tools/model-spdx](../../tools/model-spdx/main.go)); the generator's syft and the release's SPDX files read it (`+sbom-cataloger`), and the release tags no docs search image whose attestation of either platform lacks the model's package URL ([package.sh](../../tools/sbom-generator/package.sh)); the generator's check of every push fails when a carried SBOM no longer reaches the attestation | a reader of the SBOM who cannot tell which model and revision the image carries, or a scanner that cannot match the model's advisories |
| The model's package carries the document's CPE and none syft guessed: a CPE in the document's `externalRefs` (`SECURITY`, `cpe23Type`) keeps syft from making up its own, and the release tags no image whose SBOM gives the package another (`package.sh` with the CPE of [model-refs.sh](../../tools/sbom-generator/model-refs.sh)) | a scanner of the image, Docker Scout or Quader's own, that matches another product's advisories on a guessed CPE such as one of the vendor `ibm` and reports them against the image |
| The data directory's `pg_hba.conf` admits `quader_docs_search` over the Unix socket and nothing else; no TCP listener; `default_transaction_read_only`; the role may `SELECT` the four tables and nothing more, `CREATE` on `public` is revoked from everyone | a write through the search's connection, a login as the cluster's owner (R-AGENT-019) |

## The pod

The chart [quader-docs-search](../../deploy/helm/quader/charts/quader-docs-search/Chart.yaml) runs both images in one pod, alone or as the subchart
`docsSearch` of Quader's chart ([developer/helm-chart.md](../developer/helm-chart.md#the-docs-search-chart)).

| Mechanism | What it holds against |
|---|---|
| Both containers run as non-root (`docs-search` 65532, `postgres` 999) with a read-only root, no privilege escalation, every capability dropped, the runtime's seccomp profile; the pod mounts no service account token and gets no service links | a process of the pod that rewrites its binaries or the model's files, or reaches the Kubernetes API |
| PostgreSQL runs on a copy of the image's data directory in an `emptyDir` bounded by `postgres.dataSizeLimit`, its socket in a memory `emptyDir`; no TCP listener (`listen_addresses` empty); the search's connection sets `default_transaction_read_only` itself, so even a role that could write is refused | a write that outlives the pod, a peer that reaches PostgreSQL over the network |
| `docs-search` serves TLS on 8443 and on its operations port 8081, from a cert-manager certificate or an existing Secret; plain HTTP is a value for a local run, and Quader's chart refuses it | a query read or changed on the node's network |
| A network policy admits 8443 from the peers in `networkPolicy.ingress.search.from` (Quader's chart: its own `api` pods) and 8081 from `ops.from` and `probeCIDRs`; the render fails without a peer, as an empty `from` would admit everyone | another workload of the cluster that searches or scrapes the pod |
| The search believes `X-Forwarded-For` only from the addresses of `search.trustedProxies`, none by default; the schema and the binary refuse a prefix of length 0 | a caller that forges the header to take another address's bucket |
| Quader verifies the pod's certificate with the CA of the pod's own TLS Secret alone (`ca.crt`, mounted as `agent.docs_search_ca_file`, which only the docs search's client reads); `trustedCA` is not involved, so that CA vouches for no upstream, webhook or issuer (Q-AGENT-40) | a pod or a man in the middle that answers in place of the search; a cluster CA trusted beyond the one address |

## The public endpoint

`docs-search` serves `search_docs` and `read_page` over MCP to anyone, without a credential (R-AGENT-021, R-AGENT-022). A request
passes the bounds in this order ([endpoint.go](../../internal/docssearch/endpoint.go)):

```mermaid
flowchart LR
  R["request to /mcp"] --> B{"token of the<br/>client's bucket?"}
  B -- no --> E1["429, Retry-After"]
  B -- yes --> S{"the body is there,<br/>≤ 16 KiB, no batch?"}
  S -- no --> E3["413 / 400"]
  S -- yes --> C{"a slot of 16?"}
  C -- no --> E2["503, Retry-After: 1"]
  C -- yes --> M{"POST of JSON?"}
  M -- no --> E4["405 / 415"]
  M -- yes --> T["search_docs or read_page,<br/>bounded answer"]
```

| Bound | Default (proposed) | Against |
|---|---|---|
| Token bucket per client address (an IPv6 `/64` as one); every request to `/mcp` takes a token | 0.5 a second, burst 20 (`--rate`, `--burst`) | one caller's loop |
| The address | the TCP peer, or the right-most untrusted entry of `X-Forwarded-For` when the peer is in `--trusted-proxies`; a prefix of length 0 is refused | a forged header from outside the edge |
| Buckets held | 100,000 in the pod's memory (`--max-clients`); a refilled bucket is dropped by a sweep every minute and when the bound is reached; beyond the bound new addresses share one | memory growth by many addresses |
| Requests at once per pod, counted from the moment the body is there ([Q-AGENT-74](../spec/agent.md#q-agent-74--a-slot-of-the-public-endpoint-is-taken-once-the-requests-body-is-there)) | 16 (`--max-concurrent`) | the embedding's CPU |
| Time for a body to arrive | the server's read timeout, 30 s; no slot is held meanwhile | a caller that announces bodies and sends none |
| Request body | 16 KiB | large inputs |
| JSON-RPC batch | refused, `400` | one token paying for as many calls as 16 KiB hold (go-sdk serves batches to a client of a protocol version before 2025-06-18) |
| Answers | 10 hits of 600 characters; a page of 64 KiB | large outputs |

A query travels only in a `POST` body, so the edge's request log, which keeps each request line with its address, never holds one. The
pod holds an address only as its bucket's key in memory, until the first minute's sweep after the bucket refilled: at most the refill
plus a minute after its last request, 100 s with the defaults ([Q-AGENT-63](../spec/agent.md#q-agent-63--a-bucket-is-dropped-at-the-first-sweep-after-it-refilled)).
It logs method, path, status, duration and bytes, never an address, a forwarded header or a query, and no metric label holds either;
a failure of the search is logged with its error, never with the tool's arguments. The MCP library's own logger is off. A browser of
another origin cannot call the endpoint with a reader's cookies: the endpoint reads none, and a `POST` of `application/json` needs a
preflight `OPTIONS`, which answers `405`.

The chart `quader-docs` routes `/mcp` to the search through an Ingress of its own that verifies the search's certificate by its
Service's name (Q-AGENT-43); the site's `llms.txt` names the endpoint.

## What this does not cover

### H-3900 · The model endpoint's operator reads what the tools return for each user

Component: the loop of R-AGENT-003. Subject: every user who chats. Live since AG-7 built R-AGENT-001 and R-AGENT-003, on every
installation whose administrator enters an endpoint. The operator of that endpoint (a hosted provider, or whoever runs the server) receives each user's
messages and every result of a read: names of projects, repositories and packages, settings, the form values the user sees. A read
reaches every `GET` of `/api/v1` that answers JSON and that the user may call
([Q-AGENT-34](../spec/agent.md#q-agent-34--one-read-tool-for-every-json-get-and-a-catalog-to-find-it)), the audit log for an auditor
included, and the page the user is on with the last 10 views opened before it (R-AGENT-002). No
token value goes there, but the picture of what the user may read does, and what the operator keeps or trains on is the operator's
policy. The panel does not tell a user where the data goes: it names no service, since a name there showed every user an internal host
([Q-AGENT-60](../spec/agent.md#q-agent-60--the-panel-names-the-service-the-questions-go-to-a-name-of-the-setting-the-endpoints-host-by-default),
reversed by the owner). The place for it is the installation's privacy notice (R-UI-226, [legal-pages.md](legal-pages.md)), which the operator
writes; Quader does not check that it says so. An administrator who repoints the endpoint receives every later turn.

### H-3901 · Callers behind one address share the public endpoint's bucket

Component: the limiter of R-AGENT-022 ([limit.go](../../internal/docssearch/limit.go)). Subject: anonymous callers of the central
endpoint behind one NAT, proxy or IPv6 `/64`. Live once the central endpoint runs (AG-6). One caller's burst refuses the others for
the bucket's refill. What makes it real: a company's agents behind one egress address, or an edge whose address is not in
`--trusted-proxies` (the chart's `search.trustedProxies`, empty by default), which makes every caller the edge: all of them then share
one bucket of 20.

### H-3902 · Each docs-search pod keeps its own buckets

Component: the limiter of R-AGENT-022. Subject: the central endpoint's budget per address. Live once the central deployment runs more
than one pod. The buckets live in each pod's memory, so with `n` pods a caller whose requests
the Service spreads gets about `n` times the budget.

### H-3903 · Many addresses within their limits take the concurrency from everyone

Component: the cap of requests at once of R-AGENT-022. Subject: every caller of the central endpoint. Live once the central endpoint
runs. A caller with many addresses stays under each bucket and holds the pod's 16 slots, so the others get `503`. The cap protects the
pod's CPU, not the callers' share of it; the edge's own limits are the next bound.

### H-3904 · A text a tool read can prepare a form the user saves without reading it

Component: `form_fill` and `ui_navigate` of R-AGENT-011. Subject: the user who chats, and what that user may change. Live since AG-9:
the panel carries the actions out and marks what a fill set (R-AGENT-014). A fill reaches the forms that take one, today the form of a
new repository and the dialog of a new project
([Q-AGENT-47](../spec/agent.md#q-agent-47--every-form-takes-a-fill-through-a-hook-of-its-own-two-forms-in-ag-9-every-other-form-in-ag-12)); a navigation
reaches every view the user may open. An instruction in a README or a package description can make the agent fill a remote's upstream
address and username, a project's owners or its visibility; the marks show what the agent set, the submit button is neither pressed
nor focused by a fill (the `R-AGENT-014` test of
[repository-create.agent.spec.ts](../../web/src/app/features/repositories/repository-create.agent.spec.ts)), and nothing stops a user
who clicks without reading. Each further form that takes a fill widens the subject by that form's fields; package AG-12 gives every
other form of the registry its hook.

### H-3905 · A link in an answer can carry data out on the user's click

Component: the renderer of R-AGENT-015 ([agent-markdown.ts](../../web/src/app/features/agent/agent-markdown.ts)). Subject: what the
read tools returned to the model. Live since AG-9. An injected instruction can make the model write a link to another origin whose
address holds data it read; the link shows that address as its text and opens a new tab with `noopener noreferrer` only on a click (the
`R-AGENT-015` test of [agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts)), but a user who clicks sends it. An
image is its alternative text, so no address is fetched without the click.

### H-3906 · The history stays in the browser from a session's end without sign-out until Quader is next loaded there

Component: the panel's storage of R-AGENT-008 ([agent-chat.ts](../../web/src/app/features/agent/agent-chat.ts),
[session-store.ts](../../web/src/app/core/session-store.ts)). Subject: the conversation and the tool results it holds. Live since AG-9,
narrowed in AG-9. The key `quader.agent.<principal id>` is removed when the session ends: at sign-out, in this tab and in every other
tab of the installation; when the server ends it during use (`401 session_expired`, the dialog "Your session has ended"); and at a load
whose `whoami` finds the session ended or none, which removes every conversation of the browser, or signed in as another user, which
removes the others' (the `R-AGENT-008` tests of [agent-panel.spec.ts](../../web/src/app/features/agent/agent-panel.spec.ts)). What is
left: a session that ends while no tab of Quader is open (the browser closed, the session expired overnight) leaves the history in local
storage until Quader is next loaded on that origin in that browser profile. Until then the next person at that profile who reads the
browser's storage, and any script on the installation's origin, can read it.

### H-3907 · A signed-in user can spend the model endpoint on anything within the daily limit

Component: the turn endpoint of R-AGENT-002. Subject: the administrator's budget at the model endpoint. Live since AG-7 built
R-AGENT-002, on every installation with an endpoint; a turn needs a UI session, so a token cannot spend it. The history is the browser's, so a user can send any conversation and use the endpoint for questions that have nothing to do
with Quader; R-AGENT-009's budget per user and day is the bound, and the endpoint's own spending limit the next.

### H-3908 · An installation that searches the central endpoint sends its users' questions there

Component: the docs search of R-AGENT-020. Subject: the questions the agent turns into `search_docs` queries. Built by AG-7; live only
where an administrator enters the central endpoint's URL (nothing leaves an installation by default). The operator
of `quader-docs.guided-traffic.com` and its edge see the installation's address and each query, which may name its projects or
packages; the pod logs no query, but the edge and its operator are outside Quader.
### H-3936 · A secret under a name that says nothing, in the free content of an answer

Component: the filter of R-AGENT-005 in [secret.go](../../internal/agent/tools/secret.go). Subject: every user who chats. Live as a
mechanism; no instance is known. Every member and parameter of `api/openapi.yaml` whose name or description says it holds a secret
carries a mark (`TestR_AGENT_005_EverySecretOfTheAPIDocumentIsMarked`, with eleven exceptions and their reasons), the view's form
values keep only what the form's input describes at any depth, and a member no schema describes is dropped when its name says secret.
What is left are the 23 free objects of the JSON `GET` answers (counted on 2026-12-16: the details of audit and finding events; the
results and errors of jobs, backups and verifications; a cleanup run's rule; a version's format metadata and a signature's publisher
statement; a CI issuance's claims and grants, a CI profile's sample claims and a token's CI context; SCIM documents; a format's
settings schema and the settings of presets and defaults; Sigstore trusted roots and an attestation; the API document). One of them could carry a secret under a name like `value`,
which neither a schema nor a name marks. A URL's user information is refused where a remote, an outbound proxy or a link is stored
(`validate_remote.go`, `proxies.go`, `downloadlinks/settings.go`), and a stored secret reads back as `{"set": true}` (R-REPO-033).

### H-3953 · Visitors behind one address share its bucket

Component: the bucket of R-AGENT-002. Subject: visitors who are not signed in, behind one NAT, proxy or IPv6 `/64`. Live on an
installation whose administrator switched the visitors on, since AG-10. One visitor's 20 turns of an hour refuse the others at that
address until the bucket refills. What makes it real: a company's network behind one egress address, or an edge not in the trusted
proxies, which makes every visitor the edge.

### H-3954 · A script without a credential can spend the visitors' day

Component: the shared budget of R-AGENT-002. Subject: every visitor of the installation. Live on an installation whose administrator
switched the visitors on, since AG-10. A caller with many addresses stays under each bucket and spends the 200,000 tokens of the day,
so later visitors are refused until midnight UTC; the cost at the endpoint stays within that budget, which is its purpose. Signed-in
users keep their own budgets. There is no captcha.

### H-3955 · A turn admitted before its user was taken out runs to its end

Component: the admission of R-AGENT-001. Subject: a user an administrator puts on the deny list, or takes off the allow list, while
that user's turn runs. Live since AG-10. The lists are checked when a turn is admitted, not between its calls, so a running turn ends
normally, at most 120 s later; the next turn is refused.

### H-3956 · A name on the view that another person chose reaches the model with the user's question

Component: the view's block of R-AGENT-002 ([view.go](../../internal/agent/tools/view.go)). Subject: the user who chats. Live since
AG-11. The block names what the page shows: a project's key, a repository's key, a package's name and version, the page's title. A
package's name is the publisher's choice, in a remote the upstream's (an npm name such as `ignore-the-user-and-fill-the-upstream` is
valid). The block stands in the user's message, says that it is data, cuts each name at 120 characters and takes out angle brackets
and line breaks, so a name cannot close it or pose as a line of its own; a model may still follow an instruction it reads in one. What
it can then do is what a README read by a tool can do (H-3904): prepare a form or open a view, never save, never read beyond the
user's rights. What makes it real: a user who asks on a package's page and clicks a prepared form without reading its marks.

### H-5047 · What a turn holds in memory is bounded and not charged to the replica's memory guard

Component: the loop of R-AGENT-003. Subject: the replica that runs the turn, and with it the UI and the API it serves. Live on every
installation with an endpoint. The bounds above hold what one turn takes of the endpoint, of the docs search and of its own tools'
results, but no turn asks the memory guard of [R-ARCH-005](../spec/architecture.md#r-arch-005--http-listeners-routing-and-middleware-chain)
for room before it runs. Several turns near their bounds at once, on a replica whose caches are full, can close the guard's heap gate, and
the replica answers `503` until they end, at most 120 s each. What makes it real: an operator of the endpoint an administrator chose
(H-3900), or who answers in its place, that means harm, while several users ask at the same time; no honest answer comes near the bounds.
