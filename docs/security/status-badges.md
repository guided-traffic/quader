# The status badges: an anonymous address another site embeds

Status: built on 2026-12-01 for the main installation ([api-and-ui.md](../spec/api-and-ui.md) R-API-087,
[vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-055, [malware-scanning.md](../spec/malware-scanning.md) R-MAL-043,
[signatures.md](../spec/signatures.md) R-SIG-079). A Bastion's address is not built (package 2).

The perspective of this page is what changes when a public package's state is offered as a picture that any site may load and any script
may read: what the address tells, to whom, what it costs, and what it never reads.

## What it tells, and what it adds

The badge says the grade, the malware scan's word and the signature's word of a version an anonymous caller may read, the same facts the
anonymous reads answer today (R-VULN-019, R-MAL-039, R-SIG-034). New is only that another site may embed it (`Cross-Origin-Resource-Policy:
cross-origin`) and a script of any page may read its document (`Access-Control-Allow-Origin: *`, never credentials).

| Case | What holds it |
|---|---|
| A private, unknown, hidden or gated package | One answer for every refusal: `200`, the **not found** picture, the same headers and `ETag` ([status_badges_api.go](../../internal/api/v1/status_badges_api.go) `keptBadge`, decided on the request's index in memory before any statement). An endpoint closed to anonymous callers answers `401` to everyone (R-EP-010) |
| A viewer signed in to Quader whose browser loads the badge from a sibling host's page | The operation declares `x-quader-credentials: ignored`: the authentication stage reads no token, cookie or certificate on it ([stage.go](../../internal/auth/stage.go) `CredentialsIgnored`), so the answer and its rate-limit class are the anonymous caller's, and an invalid credential is no `401` that would tell it apart |
| A name in the address reaching the picture | Impossible by construction: the renderer takes a state, never a request value ([internal/statusbadge](../../internal/statusbadge/doc.go)); every state's picture parses as XML without script, foreign object, event attribute or outside reference (`TestR_VULN_055_EveryPictureIsAnInertImageOfItsWords`) |
| Cache poisoning before Quader | The answer depends on the URL and the server's state only; no request header changes it, so it sends no `Vary`; the allowed origins' CORS leaves the address alone |
| A search engine | `X-Robots-Tag: noindex` |

## What a request costs

```
 GET …/badges/malware.svg?package=x
   │ chain: anonymous, rate-limit class api_anonymous (5/s, burst 20 per address)
   ├─ decision on the index in memory ──no──▶ 200 "not found" (rendered once per server)
   ├─ replica's cache (status_badge) ──hit──▶ 200, no statement
   ├─ replica's refusals (status_badge_refusal, a minute) ──hit──▶ 200 "not found", no statement
   ├─ its row of status_badge ──found──▶ 200, one statement
   └─ the address's first request: the live read (28 statements for an npm package, 5 for a name that names nothing)
        ├─ names nothing ──▶ keep the refusal a minute ──▶ 200 "not found"
        ├─ read-only maintenance ──▶ 200, kept nowhere
        └─ keep the row ──▶ 200
```

A kept refusal answers the same bytes and headers as a refusal decided in memory: its `max-age` stays 60 whatever is left of its minute, so
the header tells no unknown name from a private one.

## What this does not cover

### H-2491 · An address's first request reads the package live, and an unknown name once a minute per replica

Component: `keptBadge` (R-API-087). Subject: any anonymous caller. Live, narrowed by the status badges' package 2. An address that no one
asked before is read as the anonymous reads answer it, 28 statements for an npm package, once. A name that names nothing public costs 5
statements and keeps no row; each replica keeps its refusal for the minute its **not found** is fresh, in a cache of 16,384 addresses (about
4 MB) apart from the kept pictures, so a walk costs each name once per replica and minute, its memory is the cache's bound, and it pushes
no picture out. What bounds it: the class `api_anonymous` per client address. What makes it real: a caller with many addresses that asks
many distinct names, or more than 16,384 within a minute, which ends the refusals of the first before their minute.

### H-2492 · The kept rows grow with the addresses asked for

Component: the table `status_badge` (00170). Subject: the database's size. Live. Every pinned version anyone asks for of a public package keeps
a row of about 8 KB until it names nothing public any more; nothing evicts a row because no one asks for it. A name that names nothing keeps
none, nor does a first request during read-only maintenance mode. Bounded by the public packages' versions times one. What makes it real: a
caller that walks every version of a large public repository.

### H-2493 · A badge shows a state up to five minutes old, and a change the job does not hear up to an hour

Component: the caching (`max-age=300`) and the job `status-badges` (R-API-087). Subject: every reader of an embedding page. Live. An image
proxy may show a picture for five minutes after Quader changed it; the job runs 5 s after the signals and change areas it hears; a check that
only downloads make overdue (R-MAL-037), and every change while Valkey is unavailable (the signals are lost), wait for the hourly run. A
narrowed level or grant answers **not found** at once at Quader, but not in the proxy's copy. What makes it real: a finding or a release
within those windows.

### H-2494 · An image proxy's requests share one anonymous budget

Component: the rate limit of the class `api_anonymous` ([api-edge.md](api-edge.md#h-114--anonymous-callers-behind-one-address-share-one-bucket)).
Subject: an embedding page behind a proxy that fetches from few addresses (GitHub's). Live. Many badges fetched through one address may be
refused `429` beyond 5 a second, burst 20, which a page shows as a broken picture. What makes it real: a popular page with many badges and
a proxy that does not keep them.

### H-2495 · The job reads every kept address as the default endpoint's anonymous caller

Component: the job's reader ([wire_status_badges.go](../../internal/app/wire_status_badges.go) `badgeReader`). Subject: an installation with
several endpoints whose exposure rules tell one version from another. Dormant: live only with such rules. Each request decides on its own
endpoint whether the package is readable, but the picture it serves was read through the default endpoint (or the endpoint of the address's
first request): the newest version there may be one another endpoint hides. What makes it real: version-level exposure rules that differ
between endpoints.

### H-2496 · A first request's row can be older than the job's last run

Component: `Store.Insert` beside `Store.Apply`. Subject: one address. Live, narrow. An address's first request that read the package just
before a change and writes its row just after the job's run keeps the older state until the next trigger or the hourly run; the insert never
overwrites a row the job wrote. What makes it real: a first request that overlaps a change and its run within milliseconds.

### H-2497 · What GitHub's image proxy does with the answer is not known here

Component: the answer's headers. Subject: an embedding README on GitHub. Not verified: whether the proxy fetches anonymously, honours
`max-age` and the `ETag`, keeps a `200` **not found**, and shows the SVG as served. The address was built from the general behaviour of image
proxies; no request through GitHub was made. What makes it real: a proxy that caches longer, or refuses SVG.
