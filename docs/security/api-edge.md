# The management API's edge: rate limits, cross-origin access, compression, the handler bound, stored outcomes

Perspective: what stops one caller from taking the capacity of the others, which origins a browser script may call from, and
which parts of a response Quader keeps. The mechanisms are the cluster limiter ([R-ARCH-034](../spec/architecture.md)), the
general rate-limit classes ([R-API-016](../spec/api-and-ui.md)), CORS ([R-API-018](../spec/api-and-ui.md)), the response
headers, the compression and the handler bound of R-API-017 and the idempotency keys of R-API-014. How to use them is in
[http-api.md](../developer/http-api.md) and [valkey.md](../developer/valkey.md#rate-limit-counters).

## Rate limits

The protocol paths (`/api/<format>/…`, `/files/…`, `/v2/…`) are limited by the download limits of
[usage-and-limits.md](usage-and-limits.md), keyed by the caller's subject, and in mode `enforce` only: in `audit` nothing there is
refused or slowed ([Q-LIM-4](../spec/usage-and-limits.md#q-lim-4--in-audit-nothing-on-a-protocol-path-is-refused-or-slowed-the-package-classes-of-r-api-016-included), the owner's decision of 2026-11-19; H-1015 on that page). Of the
package classes only `api_package_write` is left, for what publishes on a protocol path in `enforce` (the unsafe methods, but for a
registry's token request and the steps of its blob uploads, Q-LIM-4170); `api_package_read` and
`api_package_anonymous` are removed. The classes of the management API below hold in both modes.

| Aspect | What the code does |
|---|---|
| Where it runs | The chain's stage 7, after authentication ([ratelimit.go](../../internal/api/v1/ratelimit.go), [wire_api.go](../../internal/app/wire_api.go)); the classes `api_read`, `api_write`, `api_anonymous` cover `/api/v1/`; `api_package_write` covers what publishes on every protocol path in `enforce` (Q-API-344, Q-LIM-4170). The registry's `/v2/_token` authenticates its caller itself, after stage 7, and takes the request's limits there for that caller (Q-LIM-4171). The login, token-validation and CI-exchange limits are the identity area's (R-AUTH-038, R-CI-021) and use the same limiter. |
| Whose budget | `api_read` / `api_write`: the token ID, else the principal ID. `api_package_write`: the caller's subject of R-LIM-001 (a user with all its tokens, a technical token, a CI project). `api_anonymous`: the client address the chain resolved (R-ARCH-006), so it is as trustworthy as `server.trusted_proxies`, taken as the prefix of R-LIM-002: an IPv6 client holds its whole `/64`, and a bucket per address would give it one per request (`TestR_API_016_EveryCredentialKindLandsInItsClass` lists the class and bucket of every credential kind). An endpoint's class keys an address the same way; a token request it moves from the address to the caller the token service authenticated (Q-EP-6670). A token is not exempt because its owner is an administrator unless `api.rate_limits.exempt_admins` is set and the authorizer says `content:bypass`. |
| What a request without a credential costs | The download limits leave out a package request the decision point is certain to challenge: its address names a repository the installed grant index holds with artifacts that are not `public` (`ChallengedByLevels`, [Q-API-290](../spec/api-and-ui.md#q-api-290--package_anonymous-does-not-charge-a-request-the-decision-point-challenges)). A NuGet client's first attempt of every request is such a request; its repetition with the token is charged to the token. The registry's paths are judged the same way ([Q-API-357](../spec/api-and-ui.md#q-api-357--a-registry-request-without-a-credential-that-is-answered-with-the-challenge-is-not-charged-either)): the version check `/v2/` and a registry client's first attempt at such a repository. Such a request is bounded by stage 4 only, as it was when the authentication stage refused it before the visibility levels; it costs the route match and one decision on the index in memory, no database read. A repository key the index does not hold is charged, because its request asks PostgreSQL whether the repository was just created; so are a path that names no repository, `/files/` and a replica without an index. |
| What Valkey holds | Counters under the key family `rl` ([valkey_ratelimit.go](../../internal/cluster/kv/valkey_ratelimit.go)): the limiter name, a SHA-256 of the bucket, a window number, a count. No token, no principal, no address in clear (R-ARCH-030), every key with an expiry of two windows. Valkey never holds a grant or a decision. |
| Refused requests count | The counter is incremented before the decision, so hammering does not win budget back; the `Retry-After` is computed from the same counters. |
| Without Valkey | Each replica answers from a local token bucket with `rate ÷ n` and `max(1, burst ÷ n)`; no Valkey call is attempted while the client reports itself unavailable, and a failing call costs at most `valkey.command_timeout`. The limiter never fails a request because Valkey failed. `quader_ratelimit_fallback{limiter}` shows it. |
| Memory | The local buckets of a limiter are bounded (`MaxFallbackBuckets`, 100,000); idle ones are dropped first, and a dropped bucket starts full. |

An attacker who can write to Valkey can reset or fill counters, which lets requests through or locks callers out of the API.
It cannot read a credential from them and it cannot change what a caller may do: the effect is availability and abuse budget
only. The local administrator lockout stays in PostgreSQL for that reason (R-AUTH-038).

A stage applies its rules to the route family a path belongs to, and only where the endpoint serves that family. The router asks the
same question before it runs a handler ([router.go](../../internal/httpserver/router.go),
[Q-ARCH-1570](../spec/architecture.md#q-arch-1570--npms-exchange-is-recognised-at-its-two-places-and-the-router-runs-no-handler-for-an-unserved-family)),
so no handler serves a request that the limits passed over as an unknown path.

## Replica load protection

The rate limits share a budget between callers; stage 4 of the chain protects the replica itself, before authentication
([R-ARCH-005](../spec/architecture.md#r-arch-005--http-listeners-routing-and-middleware-chain),
[Q-ARCH-240](../spec/architecture.md#q-arch-240--a-replica-admits-what-its-memory-holds-memory-slots-and-a-heap-gate-in-step-4)).
A request beyond the endpoint's `max_in_flight`, beyond the bytes the replica's memory holds for requests (the memory slots, [Q-ARCH-328](../spec/architecture.md#q-arch-328--admission-charges-the-bytes-a-request-holds-and-the-caches-hold-now-not-a-worst-case-per-request-and-the-caches-budgets)), or while the live heap is at 80 % of the Go
memory limit, or while the kernel's memory of the replica (the send buffers of its connections) is at 80 % of its share of the container
([Q-ARCH-500](../spec/architecture.md#q-arch-500--the-kernels-share-of-the-container-holds-the-send-buffers-of-the-requests-and-the-guard-charges-and-reads-it); a response beyond that share waits for a send buffer before it writes),
gets `503 server_busy` with `Retry-After: 1` and costs nothing more than the answer
([memory.go](../../internal/httpserver/memory.go), [chain.go](../../internal/httpserver/chain.go)). A replica under overload
therefore refuses instead of being OOM-killed, which would cut every transfer it holds. Clients that ask for downloads and stop
reading are such an overload: before Q-ARCH-500 a thousand of them OOM-killed a 1 GiB replica in a forced reproduction, through the kernel's socket
buffers, which the heap does not show. What a format reads from an upstream while a remote fills counts too, though the fetch outlives
the request that started it ([Q-ARCH-1566](../spec/architecture.md#q-arch-1566--what-a-remotes-fetch-reads-counts-against-the-replicas-memory)):
one fetch at a time may take more than is free, and the replica refuses new requests while it does. What the guard does not stop: one client's
slow requests holding every slot ([H-322](../spec/architecture.md#h-322--slow-requests-of-one-client-take-the-memory-slots-of-every-client)),
retained memory beyond the cache budgets that the chart checks ([H-323](../spec/architecture.md#h-323--a-replica-that-retains-memory-above-the-low-water-mark-refuses-every-request)),
a cache that grows after a request was admitted ([H-539](../spec/architecture.md#h-539--a-cache-that-grows-after-a-request-was-admitted-is-outside-the-memory-charges)),
and the kernel's memory of a replica whose cgroup is not its own ([H-988](../spec/architecture.md#h-988--where-the-replicas-cgroup-is-not-its-own-the-kernels-memory-is-outside-the-guard)).

Connections are bounded before the guard: a client listener holds at most four per request of its in-flight limit (16,384 with
the defaults, a Bastion's 4,096), kept-alive ones included. At the cap the oldest idle connection is closed for the new one, and
without an idle one the new one waits until one closes or turns idle; none is refused ([Q-ARCH-1081](../spec/architecture.md#q-arch-1081--a-client-listener-holds-at-most-four-connections-per-request-of-its-in-flight-limit-and-the-oldest-idle-one-makes-room),
[conncap.go](../../internal/httpserver/conncap.go)). So a client that opens connections and sends nothing holds a bounded share (11 to 33 KiB a connection, measured) of
the replica's memory and file descriptors, and at the cap it delays every other client's new connection until
`server.read_header_timeout` closes its own; such connections are not idle and are never closed for a new one. The cap's memory
is not the guard's ([H-2543](#h-2543--the-connection-cap-derives-from-max_in_flight-not-from-memory)).

## Cross-origin access

CORS is off until `api.cors.allowed_origins` lists exact origins (scheme, host, optional port; the configuration refuses a
wildcard, a path or another scheme). It then applies to requests that carry an `Authorization` header: the preflight is
answered for a listed origin, and the actual answer names the origin and exposes the headers of R-API-018.
`Access-Control-Allow-Credentials` is never sent, so the session cookie is not usable cross-origin, and a request without
`Authorization` gets no CORS header at all. The preflight of an allowed origin is answered before authentication and before the limiter (Q-API-138), so a preflight
does not use up budget; the other requests of that origin are authenticated as any other. Code: [cors.go](../../internal/api/v1/cors.go).

## Response headers

Every `/api/v1/` answer carries `Cache-Control: no-store`, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`,
`Referrer-Policy: no-referrer` (stage 7) and `X-Content-Type-Options: nosniff` (the chain, for every answer). A handler that
returns something cacheable replaces `Cache-Control` (the problem catalog does, and the legal pages answer `no-cache` with their ETag,
[legal-pages.md](legal-pages.md#who-can-read-them)).

## Compressed answers

A JSON answer of at least 1 KiB is gzip-compressed for a client that accepts it ([compress.go](../../internal/httpserver/compress.go)).
Compression next to a secret lets an attacker who can add his own text to the same answer read the secret from its length (the
BREACH class), so an answer that carries a secret is never compressed:

| Layer | What it catches | Where |
|---|---|---|
| `x-quader-secret: true` on the property that carries the secret | every operation whose success answer can reach the property: 18 today, those that issue, rotate or exchange a token or a device code, and the creation and the reveal of a file's link; the list and the read of links answer a schema without the link and are compressed ([Q-API-576](../spec/api-and-ui.md#q-api-576--the-list-and-the-read-of-links-answer-a-schema-without-the-link)) | `secretFinder` in [answer_marks.go](../../internal/api/v1/answer_marks.go), Q-API-560 |
| The bytes of the answer | a token Quader issued (`qdr_`, the length and the checksum of `token.Check`) in an answer of an unmarked operation, also one cut across writes: sent plain, or broken off when compressed bytes left already; the defect logged | `HoldsSecret` of `AnswerStage` |
| The document's own words | an operation whose `Cache-Control` note says its answer holds a secret but that reaches no mark | `TestR_API_017_EveryAnswerTheDocumentSaysHoldsASecretIsMarked` |

A file and an export are never compressed and never searched for a token: they leave as they are stored or written, to who may read them
([Q-API-1160](../spec/api-and-ui.md#q-api-1160--a-file-leaves-as-it-is-stored-and-the-check-for-a-token-sees-across-writes)).

## The bound of a synchronous handler

A handler of `/api/v1/` that has not answered within `api.handler_timeout` (25 s) is cut off with `503 handler_timeout`; its context
is cancelled and its later writes and reads of the body are refused ([bound.go](../../internal/httpserver/bound.go), Q-API-561).
The exports and the UI's content routes are exempt by `x-quader-duration` (Q-API-562); they keep the stall bound of the listener.

## Request bodies

A JSON body is read up to `api.max_request_body_bytes` (1 MiB by default, `413` beyond) and decoded strictly
([decode.go](../../internal/api/v1/decode.go)). The syntax walk that finds duplicate members is iterative and refuses a nesting
deeper than 64 levels (`400 malformed_request`, code `depth`) and any string with U+0000, which the database would refuse as an internal
error (reason `plain_text`, R-API-003), before any decoder runs; it builds a JSON pointer only for the error
it reports, and so does the unknown-member walk. Without the bound, one anonymous `POST /api/v1/tokens/revoke` of 1 MiB of `[`
held a frame and a pointer string per level, memory in proportion to the square of the body's length (Q-API-75;
`TestR_API_017_BodyNesting` refuses that body with less than 1 MiB allocated).

Every string member of a request body has a bound in the document, and a test fails on one without
([request_bounds.go](../../internal/api/v1/request_bounds.go), R-API-017). The body reader refuses, for every operation before the
handler decodes, a string of more than twice its bound: whatever a handler forgets to check, no free text, pattern or key reaches it
longer than that. The exact bound is the handler's validation, which answers it with its own code beside the request's other
violations. Query and path parameters are not part of this: they are bounded by the request line and the header limit
(`server.max_header_bytes`), and a parameter's grammar is its handler's; what a list's filters may hold is the next section.

## Search texts and filters

The database matches a search text as a regular expression several times as long as the text, and compiling one of 50,000 characters lasted
until the statement timeout. So the text is bounded where it is read ([Q-API-640](../spec/api-and-ui.md#q-api-640--a-search-text-holds-at-most-256-characters-in-every-list)):

| Line | Where | Rule |
|---|---|---|
| Every list | `ParseList` and `CheckFilter` ([list.go](../../internal/api/edge/list.go)) | `q` and `keyword` at most 256 characters (`422`); every filter UTF-8 without a NUL (`400`), which the database would refuse as an internal error |
| A VS Code repository's searches | [query.go](../../internal/formats/vsx/query/query.go), [restsearch.go](../../internal/formats/vsx/restsearch.go) | 511 characters a value |
| Every pattern of a text | `textfold.Pattern` ([textfold.go](../../internal/textfold/textfold.go)) | A text above 1,024 code points becomes the pattern that matches nothing, so a search that forgot its bound costs the database nothing |

## The cursors of the lists

A list continues after the last row it read, which may be one the caller is not shown. Its cursor is therefore sealed where every list
writes it ([cursor.go](../../internal/api/edge/cursor.go), [Q-API-2110](../spec/api-and-ui.md#q-api-2110--the-cursor-of-every-list-is-sealed-with-the-installations-key)):

| Property | Mechanism |
|---|---|
| A cursor tells nothing of the row it stands on | AES-256-GCM under a key the ring derives for this purpose; the body filled up to a multiple of 64 bytes |
| A client writes none | Only a text the installation sealed opens; everything else is `400 invalid_cursor` before a query runs |
| A cursor of one list opens in no other, nor with other filters or another sort | The route, the filters and the sort are part of the sealed body |
| It grants nothing | It is not bound to the caller: passed on, it is the place to continue the other caller's own list, filtered by that caller's rights |

A list that was given no keys answers `503` instead of a cursor that no replica opens. The usage lists and the upstream catalogue write
cursors of their own, unsealed: the first name a row the caller was shown, the second the upstream's position.

## Stored outcomes of idempotent requests

`api_idempotency_keys` holds, for `api.idempotency_retention`, the status, a small set of headers and the JSON body of each
outcome, keyed by principal and key. The key is scoped to the authenticated principal, so one caller cannot replay or probe
another caller's key; a replay requires the same method, route, query, `If-Match` and body, the last three by one hash. A replay goes to any
credential of the principal that passes what the operation decides before it looks at the key: the declared permission, and for an added
package owner the right to change the owners. An outcome that contains a secret is
declared by the operation (`Outcome.SecretID`): its body is sent once and never stored, and the table keeps only the secret's
identifier. An outcome that holds a Quader token (`qdr_`, the length and the checksum of `token.Check`) without the declaration is not
stored: `Idempotency.Do` rolls the operation back and answers `500`. Rows are read and written on the request pool and removed hourly by `idempotency-cleanup`.

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-43](../spec/api-and-ui.md#h-43--general-api-rate-limits-are-per-replica): the general rate limits count per replica while Valkey is unavailable, and lose counters in a failover.
- [H-322](../spec/architecture.md#h-322--slow-requests-of-one-client-take-the-memory-slots-of-every-client): slow requests of one client take the memory slots of every client; kept open by decision, because many build agents share one proxy address.
- [H-323](../spec/architecture.md#h-323--a-replica-that-retains-memory-above-the-low-water-mark-refuses-every-request): a replica that retains memory above the low-water mark, beyond the cache budgets the chart checks, refuses every request.
- [H-539](../spec/architecture.md#h-539--a-cache-that-grows-after-a-request-was-admitted-is-outside-the-memory-charges): a cache that grows after a request was admitted is outside the memory charges.
- [H-988](../spec/architecture.md#h-988--where-the-replicas-cgroup-is-not-its-own-the-kernels-memory-is-outside-the-guard): where the replica's cgroup is not its own, the kernel's memory is outside the guard.

### H-3623 · A handler cut off by its bound runs on outside the in-flight limit and the memory guard

Component: `Bound` ([bound.go](../../internal/httpserver/bound.go)). At the bound the request ends and frees its in-flight slot and its
memory charge, while the handler's goroutine runs on until it notices its cancelled context. A handler that waits on the database or an
upstream ends within moments; one that computes without looking at its context keeps its CPU and memory unaccounted until it returns.
Dormant: no handler of `/api/v1/` is known to compute for 30 s without a context check. What makes it real: such a handler, called
repeatedly.

### H-4815 · A process without client endpoints has no memory guard

Component: `startMemoryGuard` ([memory.go](../../internal/app/memory.go)), which builds the guard for a process with client endpoints
only. Live on a worker process that has none: in its mirror passes, background downloads and other jobs a format's charge counts
nothing, and only each reader's own bounds hold (R-ARCH-028). Several large indexes of upstreams read at once can take such a worker to
its memory limit; it restarts and its jobs run again, and no client request is served there. What makes it real: remotes whose
upstreams, by size or on purpose, send indexes near their format's bound, mirrored at the same time.

### H-3624 · A secret that is no Quader token relies on the mark of its property

Component: `AnswerStage` ([answer_marks.go](../../internal/api/v1/answer_marks.go)). The check of an answer's bytes recognises tokens
Quader issued only, and those in their own spelling (`qdr_`), not in the one of the Hugging Face routes; whether an answer of the
management API carries that one was not checked. A secret of another shape in an answer of an operation whose schema does not mark it
would be compressed. Dormant: the one such secret today, the device login's `device_code`, is marked. What makes it real: a new kind of
secret in an answer without `x-quader-secret`.

### H-2543 · The connection cap derives from `max_in_flight`, not from memory

Component: the client listeners' connection cap ([conncap.go](../../internal/httpserver/conncap.go),
[Q-ARCH-1081](../spec/architecture.md#q-arch-1081--a-client-listener-holds-at-most-four-connections-per-request-of-its-in-flight-limit-and-the-oldest-idle-one-makes-room)). Subject: the memory of a replica.
Live for every replica whose container is small for its `max_in_flight`; dormant on the chart's 2 GiB container with the defaults.

The cap is four connections per request of `max_in_flight`, whatever the container holds, and the memory slots do not charge an
open connection. Measured on Linux (Q-ARCH-1081), a connection holds 11.1 KiB (TLS, no byte sent) to 32.8 KiB (TLS, handshake done,
no request); at the cap of 16,384 that is 178 to 525 MiB, at a Bastion's 4,096 at most 131 MiB. On the chart's 2 GiB container the
worst case is about a third of the heap gate's mark (1,393 MiB). On 1 GiB with the default caches full (648 MiB) the TLS cases pass
the Go limit (870 MiB) and can pass the container's.

What makes it real: a client that opens about 1,600 TLS connections a second per replica and sends nothing on them (each is closed
after `server.read_header_timeout`, 10 s), against a replica of about 1 GiB or less with the default `max_in_flight`. Idle kept-alive
connections do not count here: the cap closes them for new ones. Mitigation today: a lower `server.max_in_flight` on a small
container, the heap gate, which refuses requests while the connections hold the heap, and the edge's own connection limits.

### H-111 · The read and write budgets are per class, not per route

Live today for every caller. A route that is expensive (search, an export) shares the `api_read` budget with a cheap one, so a
caller can spend its whole read budget on expensive calls without being limited earlier. The classes of R-API-016 are the
only general limits; a route that needs its own bound registers its own limiter (R-ARCH-034) or is a job.

### H-112 · A counter lost in a Valkey failover restarts, and Valkey write access moves the limits

Live whenever Valkey fails over or is written by someone other than Quader. A failover that loses recent counters admits at
most one extra window of requests per bucket (R-ARCH-034). A party with write access to Valkey (its ACL user, the node, the
network path if Valkey TLS is off) can reset any counter or fill one. The limiter is a fairness and abuse control, not a
credential guard; the local administrator lockout is in PostgreSQL.

### H-113 · The fallback share is approximate

Live while Valkey is unavailable, on every replica. The share `1 ÷ n` uses the number of live replicas from the registry,
refreshed with the heartbeat: for a few seconds after a replica joins or is lost the shares are off. A client whose keep-alive
connection stays on one replica gets `1 ÷ n` of the budget, one that is spread over replicas gets the whole of it; the
bound the acceptance test checks (300 admitted of 1,000 in 2 s with the defaults) holds for a client spread evenly.

### H-114 · Anonymous callers behind one address share one bucket

Live when `server.trusted_proxies` does not name the proxy in front of Quader: every client then has the proxy's address and
the anonymous class (5 requests per second, burst 20 by default) is spent by all of them together. With the proxy trusted, one
NAT in front of many users does the same for those users.

### H-115 · Nothing detects an operation that returns a secret other than a Quader token without declaring it

Dormant: the operations that return a secret return Quader tokens and declare them (`Outcome.SecretID`), and an undeclared Quader token
is refused before it is stored (above). A secret of another kind (a generated password, a key) that a later operation returns behind an
`Idempotency-Key` without the declaration would be stored in plaintext JSON in `api_idempotency_keys` for the retention period. The check
for it is a review item. What makes it real: such an operation.

### H-5052 · A replay does not ask again what the operation asked inside its change

Component: `Idempotency.Do` ([idempotency.go](../../internal/api/v1/idempotency.go)). Subject: the stored answers of one principal.

- **Live, with little to gain:** a narrower token of the same person that knows the key, and passes the operation's declared permission, reads
  the answer the first credential received, also where that answer was shaped by the first credential's rights or a service decided
  further inside the transaction. It changes nothing: a replay runs no operation.
- What makes it real: a person's narrowed token in other hands, together with a key of the last `api.idempotency_retention`. Binding the key to
  the credential would end it and break the retry after a new sign-in
  ([Q-API-1240](../spec/api-and-ui.md#q-api-1240--a-repeated-request-has-the-same-query-and-precondition-too)).

### H-809 · A background writer that does not mark itself is not refused in the read-only mode

Dormant: no known task. The four doors refuse writes in read-only maintenance mode
([Q-OPS-208](../spec/operations-and-observability.md#q-ops-208--the-read-only-mode-is-refused-at-four-places-by-a-default-of-refusal-and-the-banner-write-is-refused-with-the-rest)),
and a route that can write outside them stops start-up (R-OPS-024, `httpserver.CheckDoors`). A new job kind that deletes or rewrites
content without `jobs.TaskSpec.Mutating`, or a background writer that does not ask `sysstate.Store.RefuseWrite`, still runs; tasks that
write their own data (the audit retention, the advisory sync, the sign-in cleanup) continue by design. A review of every new task is the
control. What makes it real: such a task.

### H-273 · A preflight is answered without authentication and is not counted by the rate limits

Live today when `api.cors.allowed_origins` is not empty, for every allowed origin on every API path. The answer is constant and carries
no data, and it opens nothing else; what is not bounded is the number of preflights a client sends, which only the in-flight limit of
the listener stops. What makes it real: an allowed origin, or a script that sets the `Origin` header, sending preflights in a loop. Nothing in the
rate-limit classes counts them; an operator who needs a bound sets one at the ingress.
