# Limits and blocking

Set what a Bastion lets each client address do and draw from the main installation, and what a refused client is told.

![The section Limits of a Bastion's card: a warning, the preset, the mode, the maximum throughput and the replicas' figures now](../shots/bastion-limits.light.webp)

## Two stages

**Who:** `limits:write` changes preset, mode, throughput and figures; `endpoints:write` the addresses and switches
**Where:** main installation, **Admin area › Bastions**, the section **Limits** of a card; the chart `quader-bastion` for the edge

A request passes the coarse limit of HAProxy Ingress (`edgeLimit` of the chart), then the Bastion's own limits per client address. The
Bastion's figures belong to its registration and reach every replica within seconds, without a restart. A replica
that starts without reaching the main installation uses the figures it stored last, or strict defaults.

| Figure | A new registration | What a normal command needs |
|---|---|---|
| Requests without a credential | 50 a second, burst 2,500 | An anonymous `dotnet restore` of 1,000 packages: 2,001 requests within a second |
| Requests with a credential | 200 a second, burst 4,000 | An install of up to 4,000 packages at once |
| Requests that are only asked to sign in | As requests with a credential | NuGet and Docker send a request first without their credential |
| Pages of the web interface | 20 a second, burst 100 | A browser's first visit: 17 to 29 requests |
| Misses (requests that need the main installation) | 2,500 a minute without, 4,000 with a credential | On an empty cache every request is one |
| Blocking | 3,000 refusals in a minute block the address for 15 minutes, doubling up to 24 hours | Only a flood: twice the anonymous rate, or 1.25 times the rate with a credential |
| `edgeLimit.requestsPerSecond`, `edgeLimit.connections` | 2,500 a second, 1,024 at once, refused `429` by the ingress | A warm `dotnet restore` of 1,000 packages: 2,001 in a second; a cold one: 1,000 at once |

Every request counts, a scanner's `/.env` too. The figures
count per address, not per person: list a NAT of many build jobs under **Networks without flood protection** and in
`edgeLimit.exemptCIDRs`. Keep the edge's figure above the figure with a credential. Another ingress
controller ignores the edge's annotations; behind a load balancer that hides client addresses, switch on its proxy protocol.

Without a Valkey of its own each replica holds its share: every figure divided by the replicas, or by `autoscaling.maxReplicas`. With
one, each still holds its part of the slots. Change the number of replicas in the chart, not with `kubectl scale`.

## The anonymous ceiling

All anonymous clients together may send the main installation 100 requests a second, a burst of 2,000 and 36,000 an hour by default.
Cache hits do not count. Above it an anonymous client gets `503` with a time to retry; signed-in clients are served. Where a repository needs a
credential, the first request without one from each address to that repository counts as two, once in five minutes.

## Anonymous clients and remote repositories

An anonymous client never makes a remote repository fetch from its upstream: it gets what the remote holds, and a version nobody
fetched yet answers `403 populate_not_permitted`. For new versions, make the remote a [mirror](../administer/remote-repositories.md#mirror) or give the clients a token.

## The throughput

A Bastion reads at most 200 MB/s from the main installation and the object store together, its anonymous clients a quarter of it, by
default. Set it to its share of the link between the two networks; what it serves from its cache does not cross it.
At the cap running downloads share it. A new one that would wait longer than 5 s gets `503` with `Retry-After`.

## Limits on the card

| Part | What it does |
|---|---|
| Warnings | An ingress figure below a flood figure; an unlisted address the Bastion connects from |
| **Preset** | **Internet** (strict, administrators too; a new registration's), **Partner network** (the installation's profiles), **Internal** (no limits, everything counted). Its dialog names each rule and figure it replaces; **Custom** means one differs |
| **Mode** | **Enforce**, or **Audit**, which counts and refuses nothing by the limits; flood protection, ceiling, slots and throughput still hold. **Switch to Enforce** first shows what this Bastion's own rules would have limited in the last 24 hours |
| **Maximum throughput** | MB/s, empty for unlimited, with a bar of the throughput now |
| **Now** | The last five minutes: cache, hits, callers limited, addresses blocked, which leads to the blocks; [whose they are](run-a-bastion.md#whose-the-figures-are) |
| **Details** | **Hide repositories**, the flood figures per class, the timeout after failed sign-ins, the networks without flood protection, the slots, the anonymous ceiling, the throughput's classes, the addresses, and **Rules of this Bastion** |

Two budgets count a download: this Bastion's rules what the Bastion serves, the installation's
[download limits](../administer/download-limits.md) what the installation serves, the Bastion's fetches included. Audits,
advisory queries and token requests count as requests. A client in several groups with rules here gets the most generous of each figure.

With the preset **Internet** a caller's budget here is the profile **Bastion: anonymous** or **Bastion: signed-in**
([their figures](../administer/download-limits.md#the-built-in-profiles)), changed for every Bastion at once under **Admin area › Identity ›
Download limits › Profiles**. An hourly request figure below what the rate admits ends a loop of builds once it is used up: a build needs
hundreds of requests and the hour gives back a few a second. Lower the rate instead.

A changed rule of this Bastion applies to a client's next request, group rules and members included. A client with a credential
that the installation blocked, or that reached a request figure there, gets nothing from a Bastion's cache once its answers end, within five
minutes by default (`bastion.answers.period`).

## Several deployments

Deployments of one registration heard within three minutes divide some figures equally, rounded down.

| Figure | With two deployments |
|---|---|
| Anonymous ceiling, slots, throughput, each class's hourly volume | Half each |
| Flood figures, a caller's budgets, blocks, cache | Each deployment's own, in full |

A new deployment takes its share at its first handshake; one silent for three minutes leaves it to the others. Once networks are
listed on the card, only deployments from them count: list all. `quader_bastion_deployments` shows the count.

## What a client is told

A refusal of the Bastion's own limits, a block or the timeout after failed sign-ins answers `429` with `Retry-After` and the whole
wait in words, on the ClamAV definitions `503`. NuGet, Ansible and Conan clients are told at most 30 seconds
at a time.

A token the installation rejected is refused by the Bastion itself for five minutes by default (`bastion.answers.period`), at
`docker login` too, also after you enable its owner again. Meanwhile it counts as one failed
sign-in, however many requests a build sends, so colleagues behind the same address keep signing in. A missing or mistyped token, or
an account password, does not count.
With `auth.clients.basic.enabled` off, a Bastion refuses a token sent as a password itself, `401`, within a
minute while it reaches the main installation. That is no failed sign-in, and sent as `Bearer` the token works.

Nothing a client receives names your main installation: no address, no other repository, no request ID, no rule. A write answers
"This address is read-only: it serves downloads and accepts no uploads." An upstream's failure
reaches the client as "The package could not be fetched right now." without the remote's name. A request body without a length is
held in memory, at most four times `bastion.main.max_forwarded_body` per replica, then `503`. The codes are in
[Error codes](../reference/error-codes.md).
