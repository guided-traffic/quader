# The status badges: an anonymous address another site embeds

Status: built on 2026-12-01 for the main installation ([api-and-ui.md](../spec/api-and-ui.md) R-API-087,
[vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-055, [malware-scanning.md](../spec/malware-scanning.md) R-MAL-043,
[signatures.md](../spec/signatures.md) R-SIG-079), and for a Bastion on the same day (the status badges' package 2).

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
| A name in the address reaching the picture | Impossible by construction: the renderer takes a state, never a request value ([internal/statusbadge](../../internal/statusbadge/doc.go)); every state's picture parses as XML without script, foreign object, event attribute or outside reference, and its one filter blurs the texts' shadows and loads nothing (`TestR_VULN_055_EveryPictureIsAnInertImageOfItsWords`) |
| Cache poisoning before Quader | The answer depends on the URL and the server's state only; no request header changes it, so it sends no `Vary`; the allowed origins' CORS leaves the address alone |
| One endpoint's picture on another | The row, the replica's caches and the job's read are the endpoint's own ([Q-API-20900](../spec/api-and-ui.md#q-api-20900--a-kept-badge-belongs-to-the-endpoint-it-was-asked-on)): an exposure rule that hides the newest version on one endpoint hides its state there |
| A search engine | `X-Robots-Tag: noindex` |

## What a request costs

```
 GET …/badges/malware.svg?package=x
   │ chain: anonymous, rate-limit class api_anonymous (5/s, burst 20 per address)
   ├─ decision on the index in memory ──no──▶ 200 "not found" (rendered once per server)
   ├─ replica's cache (status_badge) ──hit──▶ 200, no statement
   ├─ replica's refusals (status_badge_refusal, a minute) ──hit──▶ 200 "not found", no statement
   ├─ its row of status_badge ──found──▶ 200, one statement
   └─ the address's first request: the live read (29 statements for an npm package, 5 for a generic file or an unknown name)
        ├─ names nothing ──▶ keep the refusal a minute ──▶ 200 "not found"
        ├─ read-only maintenance ──▶ 200, kept nowhere
        └─ keep the row ──▶ 200
```

A kept refusal answers the same bytes and headers as a refusal decided in memory: its `max-age` stays 60 whatever is left of its minute, so
the header tells no unknown name from a private one.

## At a Bastion

The same address below `/ui/data/v1/` ([badges.go](../../internal/bastion/gui/badges.go)), answered from the replica's catalogue, which
holds only what the main installation answers its anonymous caller for the registration's public repositories (R-BAS-106): a Bastion's
badge tells nothing its pages do not.

| Case | What holds it |
|---|---|
| A request reaching the main installation | Impossible by construction: `internal/bastion/gui` imports neither the main installation's client, nor the handover, nor the engine (`CheckBastionGUIImports`); the replica's route test asks a badge and counts no forward and no check |
| The web interface off, a replica without a state, anything the catalogue does not show | The **not found** picture with the main installation's status and headers, no `404` that would tell a switched-off Bastion from an unknown name |
| Another address of the web interface embedded elsewhere | Only the badge's answer carries `Cross-Origin-Resource-Policy: cross-origin` and `Access-Control-Allow-Origin: *`; every other keeps `same-origin` and no CORS (`TestR_API_087_ABastionAnswersABadgeFromItsCatalogueAlone`) |
| A link cut for longer than `stale_after` | The badge withholds the green of a grade and of a check's class, which hold only while the main installation keeps checking (`badgeVouched`) |
| A walk of names | Each name costs reads in memory (lookup, search) and is kept until the next round, at most 4,096 addresses; no store read for a name the catalogue does not hold |

## What GitHub's image proxy does with the answer

Measured once on 2027-01-01, with a Bastion's badge in this repository's README. GitHub loads the picture itself and gives the reader its
own address for it:

- It asks from its own addresses, under the user agent `github-camo`, never from the reader's: Quader sees neither the reader's address nor
  anything of their browser. Whether it sends a credential of its own cannot be told from the request log, and it would change nothing: the
  address reads none (the table above).
- It hands the SVG on byte for byte, so the picture shows as Quader serves it. It puts its own `Content-Security-Policy` in place of Quader's
  and leaves the `ETag` out.
- It keeps a picture for its `max-age` and no longer: a state for 300 seconds, the **not found** picture for 60. After that the next
  reader's request fetches it again, whole, since it asks without the `ETag`.

Not measured: whether each of the proxy's locations keeps a copy of its own. Each that does asks once per `max-age`.

## What this does not cover

### H-2491 · An address's first request reads the package live, and an unknown name once a minute per replica

Component: `keptBadge` (R-API-087). Subject: any anonymous caller. Live, narrowed by the status badges' package 2. An address that no one
asked before is read as the anonymous reads answer it, 29 statements for an npm package, once per endpoint. A name that names nothing public
costs 5 statements and keeps no row; each replica keeps its endpoint's refusal for the minute its **not found** is fresh, in a cache of
16,384 addresses apart from the kept pictures, each by its hash (Q-API-633): about 3.3 MB however long the addresses are. So a walk costs
each name once per replica, endpoint and minute and pushes no picture out. What bounds it: the class `api_anonymous` per client address.
What makes it real: a caller with many addresses that asks many distinct names, or more than 16,384 within a minute, which ends the refusals
of the first before their minute.

### H-2492 · The kept rows grow with the addresses asked for

Component: the table `status_badge` (00170, 00354, 00364, 00391). Subject: the database's size. Live. Every pinned version anyone asks for
of a public package, and every public file asked for, keeps on each endpoint it is asked on a row of about 7 KB and its subject of up to
2,049 bytes until it names nothing public any more; nothing evicts a row because no one asks for it. A name that names nothing keeps none,
nor does a first request during read-only maintenance mode. Bounded by the public packages' versions and the public files. What makes it
real: a caller that walks every version of a large public repository.

### H-2493 · A badge shows a state up to five minutes old, and a change the job does not hear up to an hour

Component: the caching (`max-age=300`) and the job `status-badges` (R-API-087). Subject: every reader of an embedding page. Live. An image
proxy may show a picture for five minutes after Quader changed it; the job runs 5 s after the signals and change areas it hears; a check that
only downloads make overdue (R-MAL-037), every change while Valkey is unavailable (the signals are lost), and the pictures of a release
that draws them otherwise (Q-API-14910) wait for the hourly run. A narrowed level or grant answers **not found** at once at Quader, but
not in the proxy's copy. A Bastion's badge follows its catalogue: a change reaches it with the builder's run and the replica's next round
(R-BAS-105, H-2311, H-2314 of [bastion.md](bastion.md)), and while the link is cut it shows the state of the last round, its green
withheld once that is older than `stale_after`. What makes it real: a finding or a release within those windows.

### H-2494 · An image proxy's requests share one budget per address

Component: the rate limit of the class `api_anonymous` ([api-edge.md](api-edge.md#h-114--anonymous-callers-behind-one-address-share-one-bucket)),
at a Bastion the class `gui` of R-BAS-035. Subject: an embedding page behind a proxy that fetches from few addresses (GitHub's). Live. Many
badges fetched through one address may be refused `429` beyond 5 a second, burst 20, at the main installation, beyond 20 a second, burst
100, at a Bastion, where they also share the class with every page that address reads; a page shows a refused picture as a broken one. A
proxy that fetches at will, ignoring `max-age`, meets the same bound and nothing more: a refused badge costs the door a token and no read.
What makes it real: a popular page with many badges and a proxy that does not keep them.

### H-2496 · A first request's row can be older than the job's last run

Component: `Store.Insert` beside `Store.Apply`. Subject: one address. Live, narrow. An address's first request that read the package just
before a change and writes its row just after the job's run keeps the older state until the next trigger or the hourly run; the insert never
overwrites a row the job wrote. What makes it real: a first request that overlaps a change and its run within milliseconds.
