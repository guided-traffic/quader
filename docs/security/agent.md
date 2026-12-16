# The agent

Status: specified on 2026-12-16 ([spec/agent.md](../spec/agent.md)), not built; no code implements it yet. This page says whom the
assistant and the manual's search trust with what, what each party sees, and what a text the agent reads can make it do. Every gap
below is dormant until the requirement it names is built.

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
| The user in the browser | the history, the view's state, the click that saves | the answers, what the read tools return for them | ask; forge the history, which gains nothing: every tool runs with this user's rights at the time of the turn (R-AGENT-006) |
| The installation (role `api`) | the endpoint's key, sealed with the key ring and never returned (R-AGENT-001) | the turn while it runs; it stores no message and logs no content (R-AGENT-007) | call the model, run read tools in process with the user's rights, send actions |
| The model endpoint | the user's messages and the tools' results for this user | package and repository names, settings, the view's form values; no secret field: a `SecretField`, `writeOnly` or `x-quader-secret` member is neither filled nor returned (R-AGENT-005) | answer, and ask for tools; a tool runs with the user's rights, and no tool writes (R-AGENT-004) |
| The docs-search pod | the release's manual, which is public anyway | a query and a client address | answer from the index; its PostgreSQL listens on no TCP port and its role may only `SELECT` (R-AGENT-019) |
| An anonymous caller of the public endpoint | nothing | the manual | two tools, within the limits of R-AGENT-022 |

The model endpoint is reached over `https`, or `http` to a loopback address, with a key or without (Q-AGENT-16): a check of
Quader's own at the setting, beside openai-go's credential transport, which sends a key over plain `http` to loopback only. The
connection is a client of the outbound factory with the address policy on ([egress.md](egress.md)), as is the docs search of an
administrator's URL.

## What a text the agent reads can make it do

A README, a package's description, a repository's settings or a page of the manual is untrusted text once a tool returns it to the
model, and can carry instructions.

- **It can make the agent prepare, never save.** No tool writes, and `form_fill` sets fields without submitting (R-AGENT-004); a form
  or a delete dialog is submitted only by the user's click, as an ordinary request of that user. Every field the agent set is marked
  until the user changes it or the form is saved (R-AGENT-014).
- **It can make the agent read only what the user may read.** The read tools are `GET` operations run through the user's own
  authorization; hidden existence stays hidden (R-AGENT-006).
- **It cannot make the browser fetch an address.** The answer renders without raw HTML and images; a link to another origin shows its
  address and opens only on a click (R-AGENT-015).
- **It cannot reach a credential.** No secret field is ever an input or an output of a tool (R-AGENT-005).
- **It is bounded.** A turn makes at most 10 calls of the model in 120 s, and each user has a budget of turns and tokens a day
  (R-AGENT-003, R-AGENT-009).

## The public endpoint

`docs-search` serves `search_docs` and `read_page` over MCP to anyone, without a credential (R-AGENT-021, R-AGENT-022):

| Bound | Default (proposed) | Against |
|---|---|---|
| Token bucket per client address (an IPv6 `/64` as one) | 0.5 a second, burst 20 | one caller's loop |
| The address | the TCP peer, or the right-most untrusted entry of `X-Forwarded-For` when the peer is in `--trusted-proxies` | a forged header from outside the edge |
| Buckets held | 100,000 in the pod's memory; a refilled bucket is dropped | memory growth by many addresses |
| Requests at once per pod | 16 | the embedding's CPU |
| Request body | 16 KiB | large inputs |
| Answers | 10 hits of 600 characters; a page of 64 KiB | large outputs |

A query travels only in a `POST` body, so the edge's request log, which keeps each request line with its address, never holds one. The
pod logs method, path, status, duration and bytes, never an address, a forwarded header or a query, and no metric label holds either.

## What this does not cover

### H-3900 · The model endpoint's operator reads what the tools return for each user

Component: the loop of R-AGENT-003. Subject: every user who chats. Dormant until R-AGENT-001 is built; live on every installation whose
administrator enters an endpoint. The operator of that endpoint (a hosted provider, or whoever runs the server) receives each user's
messages and every result of a read tool: names of projects, repositories and packages, settings, the form values the user sees. No
token value goes there, but the picture of what the user may read does, and what the operator keeps or trains on is the operator's
policy. The panel does not name the endpoint, so a user does not see where the data goes; an administrator who repoints it receives
every later turn.

### H-3901 · Callers behind one address share the public endpoint's bucket

Component: the limiter of R-AGENT-022. Subject: anonymous callers of the central endpoint behind one NAT, proxy or IPv6 `/64`. Dormant
until R-AGENT-022 is built. One caller's burst refuses the others for the bucket's refill. What makes it real: a company's agents
behind one egress address, or an edge whose address is not in `--trusted-proxies`, which makes every caller the edge.

### H-3902 · Each docs-search pod keeps its own buckets

Component: the limiter of R-AGENT-022. Subject: the central endpoint's budget per address. Dormant until R-AGENT-022 is built; live
once the central deployment runs more than one pod. The buckets live in each pod's memory, so with `n` pods a caller whose requests
the Service spreads gets about `n` times the budget.

### H-3903 · Many addresses within their limits take the concurrency from everyone

Component: the cap of requests at once of R-AGENT-022. Subject: every caller of the central endpoint. Dormant until R-AGENT-022 is
built. A caller with many addresses stays under each bucket and holds the pod's 16 slots, so the others get `503`. The cap protects the
pod's CPU, not the callers' share of it; the edge's own limits are the next bound.

### H-3904 · A text a tool read can prepare a form the user saves without reading it

Component: `form_fill` and `ui_navigate` of R-AGENT-011. Subject: the user who chats, and what that user may change. Dormant until
R-AGENT-011 and R-AGENT-014 are built. An instruction in a README or a package description can make the agent fill a remote's upstream
address, a member's role or a delete dialog's target; the marks of R-AGENT-014 show what the agent set, and nothing stops a user who
clicks without reading.

### H-3905 · A link in an answer can carry data out on the user's click

Component: the renderer of R-AGENT-015. Subject: what the read tools returned to the model. Dormant until R-AGENT-015 is built. An
injected instruction can make the model write a link to another origin whose address holds data it read; the link shows that address
and opens only on a click, but a user who clicks sends it.

### H-3906 · The history stays in the browser after a session ends without sign-out

Component: the panel's storage of R-AGENT-008. Subject: the conversation and the tool results it holds. Dormant until R-AGENT-008 is
built. The key is removed at sign-out; a session that expires, or a browser closed without signing out, leaves the history in local
storage, where the next person at that browser profile and any script on the installation's origin can read it.

### H-3907 · A signed-in user can spend the model endpoint on anything within the daily limit

Component: the turn endpoint of R-AGENT-002. Subject: the administrator's budget at the model endpoint. Dormant until R-AGENT-002 is
built. The history is the browser's, so a user can send any conversation and use the endpoint for questions that have nothing to do
with Quader; R-AGENT-009's budget per user and day is the bound, and the endpoint's own spending limit the next.

### H-3908 · An installation that searches the central endpoint sends its users' questions there

Component: the docs search of R-AGENT-020. Subject: the questions the agent turns into `search_docs` queries. Dormant until R-AGENT-020
is built; live only where an administrator enters the central endpoint's URL (nothing leaves an installation by default). The operator
of `quader-docs.guided-traffic.com` and its edge see the installation's address and each query, which may name its projects or
packages; the pod logs no query, but the edge and its operator are outside Quader.
