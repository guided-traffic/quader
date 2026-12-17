# Connection tests in stages

State: planned on 2026-12-17 from the owner's rule of the same day
([R-UI-288](../../spec/api-and-ui.md#r-ui-288--a-connection-test-shows-its-stages), CLAUDE.md "A connection test shows its stages");
built whole the same day (CT-1, then CT-2 and CT-3 side by side on it); no package open. No question for the owner.

## Why

A failed test of the assistant's endpoint said "The endpoint could not be reached." and nothing else; the cause on the owner's
installation was a missing egress rule and an untrusted CA, two stages a staged test names at once. The owner's own tool for his
clusters shows a connection in five stages (kubeconfig, DNS, TCP, TLS, the API server's login and first request); its assistant's
test (`internal/agent/conntest.go` of that repository) runs DNS, TCP, HTTP with the certificate, Auth without and with the key, the
models list and a chat request that offers one harmless tool (`get_time`) and passes on a tool call. Quader's form follows it.

## The tests it covers

| Place | Operation | Today | Package |
|---|---|---|---|
| **Admin area › Settings › Assistant** › **Test connection** (`agent-settings.ts`) | `POST /api/v1/settings/agent/test` | One sentence | CT-1 |
| A remote repository's **Upstream** › **Test connection**, the creation flow's, the repository set's (`upstream-settings.ts`, `repository-set-create.ts`) | `POST …/upstream-tests`, `…/upstream-test` | `quader-upstream-test-result` (Q-UI-1226): a verdict and facts | CT-2 |
| **Admin area › Upstream registries › <registry>** › **Account** › **Test connection** (`upstream-registry.html`) | the same | the same | CT-2 |
| **Admin area › CI** › a new issuer's test (`issuer-form.ts`) | `POST /api/v1/ci/issuers:test` | A verdict | CT-3 |

Not a connection test of the server, so not in the plan: **Settings › Storage › Test link** (the person fetches the link),
`POST /api/v1/bastion/check` (a caller's credential and read shape), the policy and exposure previews.

## The stages

The stages are measured by the client that makes the real connection, never by a second path: the outbound factory's client of the
test's purpose, with its address policy, its proxy choice, its trust store and its client certificate, observed through
`net/http/httptrace` and the dialer. A stage that the connection skips (DNS for an IP address, TCP to the endpoint behind a proxy)
says so and why.

| # | Stage | Learns | Every test |
|---|---|---|---|
| 1 | Address | the URL parsed, the scheme rule (the assistant's https or loopback, Q-AGENT-16), the address policy's verdict on each resolved address, the outbound proxy taken | yes |
| 2 | DNS | the addresses and the time; with a proxy the proxy's name | yes |
| 3 | TCP | the address and port that answered, the time; with a proxy its address and its answer to `CONNECT` | yes |
| 4 | TLS | version, the certificate's names, issuer and end, the trust store that verified it (system roots, `proxy.outbound.tls.ca_files`, a connection's own CA), a client certificate presented | https |
| 5+ | The protocol's stages | below | per test |

| Test | Its stages after TLS |
|---|---|
| Language model (CT-1) | **HTTP**: any answer of the API (401 too: the server is there). **Authentication**: the models list without the key (does the endpoint want one), then with it. **Models**: how many, and whether the chosen model is among them. **Tool call**: a minimal chat completion that offers one harmless tool and asks for it; passes only when the answer is a call of that tool (bounded generously: a local model may load for a minute) |
| Upstream (CT-2) | **HTTP**: the probe's answer. **Credential**: how it was carried (none, basic, bearer, the token service: its host, whether the repository allows it, Q-UI-346, the token's answer). **Format**: the format's probe (`probePath`) read and what it says, the format's hint (`ProbeHinter`) |
| CI issuer (CT-3) | **Discovery**: `/.well-known/openid-configuration`, its issuer equal to the one entered. **Keys**: `jwks_uri` fetched, the number of keys and their algorithms |

A failed stage carries its last request and answer (method, URL, status, the answer's head, the first KiB of the body; never a key,
password or token), every later stage is `not_reached`, and the overall verdict is the first failure's.

## Packages

| Package | What | Depends on | Builder |
|---|---|---|---|
| CT-1 | The stage machinery in `internal/outbound` (one recorder for every test), the shared API schema of a staged result, `<quader-connection-test>` in `web/src/app/shared/ui/` (a row per stage: ✓ passed, ✗ failed, ○ not reached, – skipped; the detail lines; the folded exchange; **Copy report**; `<quader-loading>` while it runs), and the assistant's test on it with the stages above. Decides (a `Q-UI` block) whether the stages arrive as they finish (a streamed answer, as a turn of the assistant streams) or as one answer with bounded stages, by what the internal Ingress and the HAProxy timeouts allow for a tool stage of a minute and more. Spec: R-UI-288's CT-1 part built, R-AGENT-001's test, Q-UI-1228's table brought up to date | — | 1 |
| CT-2 | The upstream tests on the stages: `UpstreamTestResult` replaced by the staged result, `quader-upstream-test-result` replaced by `<quader-connection-test>` in its three places, the token service and the outbound proxy and client certificate of a remote as stages. Tests once at the cheapest tier: the stages of an upstream in unit tests and the integration area `upstream`; nothing per format beyond each format's existing probe test (a format adds a constant) | CT-1 | 1 |
| CT-3 | The CI issuer's test on the stages: discovery and keys as stages, `issuer-form.ts` on the component | CT-1 | 1 |

## Tests and their cost

- The recorder once, in `internal/outbound`, against in-process servers: a refused port, a name that does not resolve (a resolver
  stub), a certificate of an unknown CA, an expired one, a proxy that refuses `CONNECT`, a server that never answers (bounded).
- Each test's protocol stages in its own package's unit tests against `httptest` servers (a model stub that answers with and
  without a tool call; an upstream stub; an issuer stub), one subtest of each operation in its integration area (`agent`, `upstream`,
  `ci`); no new e2e leg, no client image.
- The component in a web unit test; the renders of the three screens with a passed and a failed test, both schemes, wide and narrow.
