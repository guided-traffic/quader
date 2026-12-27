# Decisions #54 onward, screened · base `main` at `25c0b73ec`

> **State (2026-12-10):** every position decided here is built, and of the parked ones #68, #79, #82, #111, #113 and #99's A and
> B are built since, W99-S on 2026-12-10. **Open, parked:** #101 (H-821, H-803), #110 (H-2081), #118 (H-2183) and #127 (H-2200).
> #76 (H-746) landed; the owner pulled #120 (H-891, landed as GAP-99), #125 (H-2120, H-2141, landed as GAP-100) and #126
> (H-2170, landed as GAP-98) on 2026-12-26 ([gaps-plan.md](gaps-plan.md#g--pulled-by-the-owner-on-2026-12-26)). Paths under
> `.dev/` name working files that are not in the repository.

For the orchestrator. This covers every position from #54 to #131 of `docs/projektplan/plans/decisions-queue.md`, section 3: theme 3 (availability), theme 4 (data loss and wrong answers), theme 5 (operator burden) and theme 6 (polish). Each one went through the screen in `.dev/briefs/decisions-54-plus-planner.md`, with its "Override for this run". For each position I re-read the gap's section on its page at `25c0b73ec` and checked the code it names where the entry says so. I then tested it against the owner's rules:

- D11: a remote keeps what it cached, and internal processes must not fail.
- D7: the values file wins.
- The Bastion principles.
- Enterprise defaults, generous.
- Simple by default, with no invented settings.
- His UI rules: no reload, one scrollbar, spinner, tables that stand, errors show all info.
- Tests stay runnable.
- Quality before quantity: large features are parked.

The decisions already written down in the spec also count. That includes the development agent's own `Q-` entries where they set a revisit condition that has not been met.

**Result: 78 positions.**
- **Q (questions for the owner): 0.**
- **D (decided by the rules): 61.** 46 are to build, 13 are kept or not built with a docs line, and 2 are split into a build half and a kept half.
- **P (features to park or build): 14.**
- **C (closed already): 3.**

Since the queue was written (base `1e29a0deb`), these changed:
- **#81 (H-2459)** was decided by the owner and closed by `ba561db5e`.
- **#100 (H-798)** left its page in `63684b3db`.
- **#115** was narrowed by `47da7d4f0`; what is left of it is #131.
- The queue's docs gap on H-389, H-2286, H-2356 and H-2360 is closed: all four now carry their "Narrowed on 2026-11-28" line.
- H-895 is in effect covered by the usage limits built since (`ec7c1f0e6`), which charge a `docs-blob` fetch as a document.

Effort: S = up to half a day, M = up to two days, L = more. Paths are from the repository root.

## Summary

| # | H-ids | Class | One line |
|---|---|---|---|
| 54 | H-322, H-324 | D | One client address (IPv6 per `/64`) holds at most half of a replica's memory slots. A replica's connections are capped, generously, at four times `server.max_in_flight`, and the listener waits at the cap instead of refusing. No new setting. M |
| 55 | H-211 | D | A browser sign-in's flow state moves into a sealed, browser-bound cookie. The pending-flow table and `max_pending_flows` go, so there is no cap left to fill. M |
| 56 | H-2449, H-389, H-456, H-2286, H-2356, H-2360, H-2320 | D | Kept. The owner's rule of 2026-11-28 says "Valkey stays optional for a Bastion", and the card already says "limits per replica". Docs line for H-456 and H-2320. S |
| 57 | H-2270 | D | Kept. Q-BAS-302 reopens (b) only on a measurement, and the excess costs storage until the next sweep, not a pod. Docs line. S |
| 58 | H-2374 | D | The GET a Bastion sends for a cold `HEAD` is charged to the caller's uncached bytes and admitted by that figure, as a GET of its own would be. S |
| 59 | H-2288, H-2368 | D | A transfer's lease counts against the previous hour's counter too, so the hour's turn no longer doubles it. Paced transfers hold at most half of `max_in_flight`, as Q-BAS-329 bounds the waiting leases. S–M |
| 60 | H-2287 | D | Kept. Many addresses are a flood for the edge limit (R-BAS-038), as H-1007 is at the main installation. Docs line. S |
| 61 | H-2369 | D | Kept. It rests on the owner's two budgets (Q-LIM-306, decided by him on 2026-11-26). Docs line. S |
| 62 | H-2284 | D | A changed group rule at a Bastion's place goes out as a feed entry that drops the answers naming it, as a removed member's entry already does (D5: a narrowing holds at once). S–M |
| 63 | H-1381 | D | The Bastion's check consults the subject's block and request figures, so a blocked or limited subject stops reading warm content. Hits stay uncharged. M |
| 64 | H-582 | D | One repository's share of a replica's fetch slots is capped at a quarter of `proxy.max_concurrent_fetches`, and the pre-emption tests take their filler holds first. No new permission split. M |
| 65 | H-583, H-353 | D | The circuit counts a failing path once until a success comes in between, and forwarded searches get a circuit and a small slot budget of their own (Q-ARCH-270 changes). M |
| 66 | H-2354 | D | The Bastion splits its usage report into batches of at most 10,000 rows, and the intake's body bound drops with it. S–M |
| 67 | H-2301 | D | The anonymous version report is cached per version, advisory epoch and configuration revision. Every visitor sees the same answer. M |
| 68 | H-14, H-156, H-506, H-590 | P | Repository quotas (R-STOR-029, `507`), and a cross-replica bound per principal on uploads and staged bytes. Park or build? L |
| 69 | H-609 | D | A manifest's parse is charged to the memory guard at its measured cost (about 25 times its body), not at its body size. S–M |
| 70 | H-563 | D | An avatar decode's estimate is charged to the memory guard before it starts. This uses the same new charge as #69. S–M |
| 71 | H-895, H-896 | D | Kept. A `docs-blob` fetch is a document fill, charged to the caller by R-LIM-006 like any other. The fill jobs are coalesced per version and are system work, bounded by the upstream's versions. Docs line. S |
| 72 | H-2137 | D | Contents reads of every format (Debian and NuGet) move from `default` to a queue of their own, `contents`, with workers in `jobs.workers` like the other queues. S–M |
| 73 | H-1725, H-1841 | D | Kept. Q-CUR-17 and Q-CUR-85 are in force, and their revisit conditions have not been met. Charging bulks to a person would stop cache-building at a developer's limits (against D11). Docs line. S |
| 74 | H-507 | D | Kept. The requests go only to the mirrored upstream, under the window of R-REPO-054, and `maxBytes` bounds what is stored. Docs line. S |
| 75 | H-449 | D | Kept. Q-BAS-82 is revisited only when a client is found that ranges through large objects, and integrity of every byte served comes first. Docs line. S |
| 76 | H-746 | P | A Debian mirror's index step split across pages with a resumable cursor (a rework). Park or build? L |
| 77 | H-751 | D | No second attempt after a connect timeout; the default `connectTimeoutMs` stays at 10 s. S |
| 78 | H-1440 | D | When the scrub or `verify --deep` marks an encrypted pool copy damaged, the next backup copies the blob again from a sound copy. This changes R-BAK-032's "copied once". M |
| 79 | H-555 | P | A scheduled keyless `backup verify --latest` (deferred P1 in the spec). Park or build? S–M |
| 80 | H-1254 | D | A copy released during an outage is recorded and deleted when its connection answers again. `forget-connection` lists the records it leaves behind. M |
| 81 | H-2459 | C | The owner decided on 2026-12-01 at 10:06 that Quader does not start on a database whose text order can change. Closed by `ba561db5e`. |
| 82 | H-580, H-2031, H-1842 | P | Sweep of unused files (R-STOR-045) and retention of untagged manifests, for local content and discarded examinations. D11 keeps a remote's cache out of it. Park or build? L |
| 83 | H-1243 | D | Kept. Q-BAS-174 revisits (b) only when a "Hash Sum mismatch" through a Bastion is reported, and APT recovers at its next update. Docs line. S |
| 84 | H-348 | D | A merge can mark one remote member partial. The virtual NuGet registration leaves that member out instead of answering 502 (D11: a restore must not fail because an upstream fails). M |
| 85 | H-752 | D | An include pattern of a Docker Hub mirror that admits one spelling of a name admits the other too. S |
| 86 | H-336 | D | `RemoteContext` carries the configured `nuget.archive.*` limits, so a remote fill applies what the operator declared (D7). S–M |
| 87 | H-444 | D | The Bastion gives each spooled download event an ID, and the main installation inserts each ID once. This covers the shared bucket and the crash case together. M |
| 88 | H-2161 | D | A NuGet version a restore cached is described by a background job that reads its registration, as npm's describe job does. M |
| 89 | H-2156 | D | A remote collection's version-list fill queues the documentation of its newest version, so the documentation search finds it. S |
| 90 | H-280 | D | After start, each replica resolves every repository's secret references in the background. It warns and sets a gauge, never touching readiness. S–M |
| 91 | H-738 | D | A Debian upstream signature failure met by a job is counted and written like one a client meets, once per hour for the cluster. M |
| 92 | H-2362 | D | Kept. The cost is a refetch, not a wrong answer, and Q-BAS-464 stands. Docs line. S |
| 93 | H-2328, H-2407 | D | H-2328: a generic file's signature report becomes a catalogue document that the Bastion's file page shows (M). H-2407: kept, because the list shows the grade and the version page holds the details ("details on demand"). |
| 94 | H-1480 | D | A Bastion's report carries its handover outcomes per connection, and the card shows each connection's last outcome. M |
| 95 | H-1242, H-1420 | D | The Bastion keeps the token probe's `204` answer as it keeps `403`/`404`, and a `401` to a request without a credential is marked with the anonymous subject and shape `none`. M |
| 96 | H-1395 | D | On a Docker Hub remote without a namespace prefix, both spellings of an official image are one canonical package, together with #85. M |
| 97 | H-464 | D | An investigation: reproduce `Accept-Encoding: gzip` in an in-process Bastion test, then fix the variant that never becomes fresh. S–M |
| 98 | H-455 | D | Kept. The Valkey is the Bastion's own now (R-BAS-136), and the breaker and the edge limit bound it. Docs line. S |
| 99 | H-473 | P | Split `internal/cluster`, `internal/httpserver` and `internal/blob/s3` so that the Bastion's binary carries none of the main installation's packages. Park or build? L |
| 100 | H-798 | C | Closed with the nightly's evidence; the heading left the page in `63684b3db`. |
| 101 | H-821, H-803 | P | A reference environment to measure R-ARCH-027's targets and the sizing profiles (infrastructure). Park or build? L |
| 102 | H-2276, H-2264 | D | Two measurements, run once and written down: the busiest second of `npm ci` and the requests in flight of a large `dotnet restore` through a Bastion; and each format's upstream requests per act against a counting stub. M |
| 103 | H-2269, H-2343 | D | Allowed reads are grouped into units as writes are (Q-OPS-446), and a retention run's removals carry its job ID and are grouped by it. S–M each |
| 104 | H-1390, H-441 | D | Kit check 21 runs over the `Remote` and `Merge` fixtures, and a new kit check covers the marking of `404`s. M |
| 105 | H-714 | D | Before fetching a blob, an OCI remote links a blob it already holds under another name, when the manifest it fetched names that digest. M |
| 106 | H-829, H-980 | D | H-980: a stored grade per package and a server-side sort by grade (M). H-829: kept, measured at 0.41 s with 100,000 tags (docs line). |
| 107 | H-1910, H-2006 | D | `make ui-states` also builds `de` (about +20 s where it runs), and the render seed keeps one CI issuance valid with its token row. S each |
| 108 | H-2240 | D | The server sends its build in a header. When it differs, the window's next navigation loads its target from the server. No notice and no timed reload. S–M |
| 109 | H-1964 | D | A side read that failed is read again on the page's live tick. S, render before landing |
| 110 | H-2081 | P | Show the documentation that OCI, Debian and generic packages carry (README, annotation, long description, doc files). Park or build? M per kind |
| 111 | H-2223 | P | Mark the Used-by dependents whose range holds the version on the page (a range grammar per format). Park or build? M |
| 112 | H-2134 | D | A Debian relation links only to a package of the version's repository, or of the virtual repository it is read through. S–M, render |
| 113 | H-2151 | P | List the principals who may publish under a name (needs R-AUTHZ-024). Park or build? L |
| 114 | H-2173 | D | The version cell wraps between its marks and badges, so the table stands at 1,024 px. S, render |
| 115 | – | C | Narrowed by `47da7d4f0`: the table stands at 1,440 px with the side bar closed. What is left is #131. |
| 116 | H-2191 | D | The ClamAV endpoint's admin page shows freshclam's lines in the shared command panel (R-UI-218) instead of separate address fields. S, render |
| 117 | H-2180 | D | A version page offers "Add signature" where a gate refuses the version for want of one, and the publish dialog shows the field only for a gated repository. M, render |
| 118 | H-2183 | P | SPDX licence check, sanity ignore files and execution-environment files in the Ansible import. Park or build? M |
| 119 | H-860 | D | The upstream test lets the format judge the answer's body. Ansible gives Galaxy's `/api/` hint and NuGet checks for a service index (a contract addition). S–M |
| 120 | H-891 | P | Merge `ansible.builtin` and foreign fragments into generated entries. If built, bundling ansible-core's fragments raises a licence question for the owner. Park or build? M |
| 121 | H-892 | D | The generator warns when `DOCUMENTATION`, `EXAMPLES` or `RETURN` is assigned in a form it does not read. No warning when there is no assignment. S |
| 122 | H-2101 | D | A reference to a collection the reader may read here links to it, and `ansible.builtin` links to the public documentation with its destination shown, as advisory links are. S, render |
| 123 | H-2142 | D | Changelog headings are stored structured and titled by the screen's translations, and a collection's own category titles come from its `changelogs/config.yaml`. S–M, render |
| 124 | H-2143 | D | `metadata.docs` carries a changelog flag, so a version whose documentation state is `none` shows its changelog. S, render |
| 125 | H-2120, H-2141 | P | A remote role's minimum Ansible version, platforms and licence, and its entry points, read from the cached archive. Park or build? M each |
| 126 | H-2170 | P | List a Debian package's maintainer scripts in Package details. Park or build? M |
| 127 | H-2200 | P | Keep a Debian upstream package's long description, homepage and relations in the catalogue (with `Translation-en`). Park or build? M |
| 128 | H-2192 | D | The PowerShell snippet escapes `[` and `]` in `-OutFile`. S |
| 129 | H-766 | D | A holder of `manage` without `repositories:read-config` gets the key and index panels on the repository's consumer page. S, render |
| 130 | H-1238 | D | Under a refused image index, the screen names each platform's decision and says that a passing platform is served by its digest. M, render |
| 131 | R-UI-098 | D | Project and Repository of the search results' packages merge into one "Where" column (`project / repository`, the repository's one-string naming), so the table stands at 1,440 px with the side bar pinned. S, render |

## Q · questions for the owner

None. Every position in themes 3 to 6 follows from a rule he already gave or from a decision already written down, or it is a feature that goes to him as one line of "park or build" (the P list). The four that came closest, and why they are not questions:

- **#54 (H-322):** a cap per address could cut off a company that sits behind one NAT address. At half of the slots, the chart's default container still lets one address hold 1,114 large downloads at once (half of 2,228). The cap protects the rest of the replica exactly as #64's per-repository share does. It does not touch what was cached; it only stops one client from shutting every other client out.
- **#73 (H-1725):** a ceiling on a Maintainer's bulk downloads looks like an operator's protection. But charging bulks to a person was rejected in Q-CUR-17 (b) because it "would stop at a developer's hourly limits". Bulks are cache-building, the very thing D11 says the product is for.
- **#108 (H-2240):** Q-UI-1370 rejected a notice and a timed reload. Its own revisit condition ("when a screen that is open has to follow a new build too") is what his no-reload rule asks for. Loading the target at a navigation the person makes anyway is not a reload in his sense.
- **#131:** "which column gives way" sounds like a matter of taste. But his rules (tables stand, the 2026-12-02 column work) and the spec's existing one-string naming of a repository outside its project (`docs/spec/api-and-ui.md:58`) decide it.

## P · park or build, one line each (to the owner as one list, defaulting to "park")

| # | H-id | Line | Size |
|---|---|---|---|
| 68 | H-14, H-156, H-506, H-590 | Repository quotas with `507` (R-STOR-029, which also gives a mirror its capacity guard), and a cross-replica bound per principal on uploads and staged bytes in flight. | L |
| 76 | H-746 | A Debian mirror's index step split across pages with a resumable cursor. Today the step holds memory and a transaction for minutes and repeats after a drain. | L |
| 79 | H-555 | A scheduled keyless `quader backup verify --latest` that does not trust the run table (deferred P1 in R-BAK). | S–M |
| 82 | H-580, H-2031, H-1842 | The sweep of unused files (R-STOR-045) and retention of untagged manifests for local repositories and discarded examinations. A remote's cache stays out (D11). If built, the digest-pull safety window defaults generously. | L |
| 99 | H-473 | Split three platform packages so that the Bastion's binary carries none of the main installation's code (the smallest-footprint principle). | L |
| 101 | H-821, H-803 | A reference environment to measure R-ARCH-027's P-1 to P-17 and the sizing profiles. | L |
| 110 | H-2081 | Show the documentation that OCI, Debian and generic packages carry (a Helm chart's README, the image description annotation, a Debian long description and doc files), all kinds by "every format". | M per kind |
| 111 | H-2223 | Mark the Used-by dependents whose range holds the version on the page (each format's range grammar at the read). | M |
| 113 | H-2151 | List the principals who may publish under a name (needs the effective-permissions read, R-AUTHZ-024). | L |
| 118 | H-2183 | galaxy-importer's checks in the Ansible import: an SPDX licence (an embedded list kept current), sanity ignore files, execution-environment files. | M |
| 120 | H-891 | Merge `ansible.builtin` and other collections' fragments into generated entries. For `ansible.builtin`, that means bundling ansible-core's fragments, which is a licence question. | M |
| 125 | H-2120, H-2141 | A remote role's minimum Ansible version, platforms and licence, and its argument-spec entry points, read from the cached archive at the fill. | M each |
| 126 | H-2170 | A Debian package's maintainer scripts (`preinst`, `postinst`, `prerm`, `postrm`) named in Package details. | M |
| 127 | H-2200 | A Debian upstream package's long description, homepage and relations kept by the index parse (with `Translation-en`). | M |

## C · closed

- **#81 · H-2459:** the owner chose "refuse at start" on 2026-12-01 at 10:06 (`docs/projektplan/promt.md:775`). Landed as `ba561db5e` ("Quader starts only on a database that orders text by bytes", Q-HA-510), with the gap closed (`promt.md:812-813`).
- **#100 · H-798:** closed on the nightly's evidence (r1, `promt.md:294`). The heading was removed in `63684b3db`, and `grep "### H-798"` finds nothing under `docs/`.
- **#115:** `47da7d4f0` made the search results' packages stand as a table at 1,440 px with the side bar closed, needing about 1,270 px instead of 1,370 (the Q-UI entry at `docs/spec/api-and-ui.md:21937`ff). The case with the side bar pinned is #131.

## D · decided by the rules, what to build

All "kept" and "not built" decisions go into **one docs commit**: #56, #57, #60, #61, #71, #73, #74, #75, #83, #92, #98, H-2407 of #93 and H-829 of #106. Each gap section gets a line with the decision and its rule, and #56 adds the missing "narrowed" line to H-456 and H-2320. No tests; about two hours.

### #54 · H-322, H-324 · a slow client takes every memory slot; connections are uncapped · build, M

- **Decision:**
  - **(H-322)** Step 4 of R-ARCH-005 admits a request only while its client address holds fewer than half of the replica's memory slots. The address is counted as `auth.AddressBucket` counts it: IPv4 per address, IPv6 per `/64`. Above that it answers `503` with `Retry-After`, as the guard does when full.
  - **(H-324)** The client listener accepts at most `4 × server.max_in_flight` connections per replica (16,384 with the defaults). At the cap, `Accept` waits; nothing is refused.
  - No new setting for either.
- **Rules:** availability for every principal; enterprise defaults sized generously (half of 2,228 slots is far beyond what one NAT's clients do); no invented options. It is the same idea as #64's per-repository share.
- **Today (verified):** no per-address bound before authentication and no listener cap. `grep LimitListener|maxConnections` finds only the database and S3 pools. The sections are at `docs/spec/architecture.md:13868-13917`.
- **Tests:** unit tier in `internal/httpserver`: a fake address holding half the slots is refused while a second address is admitted; a listener at its cap blocks the next accept. Seconds, no data.
- **Not verified:** how the client address is resolved behind the chart's ingress. If a request can carry the ingress pod's own address, the share must not apply to that address. Check this before building.

### #55 · H-211 · many addresses fill the pending sign-in flows · build, M

- **Decision:**
  - `StartFlow` stops writing a row. The state, nonce, PKCE verifier, purpose and return path are sealed under the key ring into a cookie that is bound to the browser binding, one per flow (parallel tabs keep working, as R-AUTH-005 asks), and lives 10 minutes.
  - The callback opens and checks the cookie. The provider enforces that a code is used once.
  - The `login_flow` table, `pendingFull` and `auth.rate_limit.max_pending_flows` go.
  - `auth.flow_starts` per address stays.
- **Rules:** availability of sign-in for everyone. A per-address share (Q-AUTH-90 (c)) does nothing against many addresses, and a larger cap only grows linearly. Pre-alpha: no migration. This removes a setting rather than adding one.
- **Today (verified):** `internal/auth/oidc/flow.go:75-104` (the cap check, then `InsertLoginFlow`); `internal/auth/oidc/service.go:328-346`; the default of 100,000 at `internal/config/auth_identity.go:105`. Q-AUTH-90 at `docs/spec/identity-and-authentication.md:5395` names H-211 as its residual.
- **Tests:** unit tier in `internal/auth/oidc`: a callback with a cookie from another binding, an expired cookie and a tampered cookie are each refused; two flows in one browser both complete. Seconds.
- **Not verified:** cookie size with a long `ReturnTo` (it may need a bound); the command-line logins (R-AUTH-034/036, not built), which would need state of their own.

### #56 · H-2449 and the per-replica family · kept, docs S

The owner's addition of 2026-11-28 at 17:20 (`promt.md:3359`) reads: "Valkey stays optional for a Bastion". A chart rule that requires it would reverse that. The setup is visible: `sharedState` in each replica's status, and the card's "limits per replica" (R-BAS-137).

**Verified:** H-389, H-2286, H-2356 and H-2360 now carry the narrowed line. H-456 (`docs/spec/bastion.md:17590`) and H-2320 (`docs/security/bastion.md:1355`) do not yet carry a decision line; the docs commit adds one.

### #57 · H-2270 · a shared bucket can pass `max_bytes` between listings · kept, docs S

Q-BAS-302 (a) (`docs/spec/bastion.md:13414-13436`) reopens (b) only "if a measurement shows the gap matters". A bucket has no fixed size, and the excess lasts until the next sweep. A Valkey-only counter would also give the two setups different bounds.

### #58 · H-2374 · a cold `HEAD` makes the Bastion read up to 64 MiB · build, S

- **Decision:**
  - The GET that `fillForHead` sends is admitted by the caller's uncached-bytes figure, as a GET of its own would be.
  - The bytes it reads are charged to the caller's uncached bytes (R-BAS-096).
  - No lower bound for documents: an npm document of thousands of versions is normal at enterprise scale.
- **Rule:** whoever causes a transfer pays for it (R-LIM-006's leader rule).
- **Today (verified):** `internal/bastion/engine/headfill.go:24-50`. `admitFill` checks the link, the address's miss figure and the upstream requests, and the bytes are charged nowhere.
- **Tests:** unit test in `internal/bastion/engine` with a fake main installation: a `HEAD` of a cold 1 KiB document charges 1 KiB of uncached bytes and is refused when that figure is spent. Seconds.

### #59 · H-2288, H-2368 · paced hits hold slots; the hour's turn doubles leases · build, S–M

- **Decision:**
  - **(H-2368)** `claimLease` counts against the current hour's counter and the previous one together, so transfers that began in the last hour still count after the turn.
  - **(H-2288)** Transfers being paced hold at most half of `max_in_flight`. A new paced hit beyond that waits like a lease (Q-BAS-329) and is then answered `429` with `Retry-After`.
- **Rules:** Q-BAS-329's own pattern; availability for the other callers of a replica.
- **Today (verified):** `internal/bastion/budget/budget.go:495-502`: the lease index is `Now()/hour`, a fresh counter per hour.
- **Tests:** unit tier in `internal/bastion/budget` with a fake clock across the hour's turn; one with paced holders at the bound. Seconds.

### #60 · H-2287 · many addresses are many budgets at a Bastion · kept, docs S

Bounding hits per set of prefixes is DDoS defence. That belongs to the edge (R-BAS-038, the coarse ingress limit) and the network in front, as H-1007 does at the main installation. The ceiling and the throughput's anonymous share already bound what reaches the main installation. Smallest footprint.

### #61 · H-2369 · a new token's first request is charged after the answer · kept, docs S

Q-LIM-306 was decided by the owner on 2026-11-26 (`docs/spec/usage-and-limits.md:3975`): two budgets, one at the Bastion and one at the main installation, and the main installation's budget holds every forward.

### #62 · H-2284 · a tightened group rule waits for the caller's next answer · build, S–M

- **Decision:** a change of a group's rule at a Bastion's place publishes a feed entry naming the rule. The Bastion drops the answers that name that rule ID, so their next request asks again, as a `principal` entry does today. The same applies to a widened membership.
- **Rule:** D5, where a narrowing holds at once.
- **Today:** section text only (`docs/security/usage-and-limits.md:219-226`); the feed's code was not opened.
- **Tests:** unit tier in the Bastion's link and feed: an entry for a rule drops answers that name it and keeps the others. Seconds.
- **Not verified:** whether the feed can carry a rule entry without an interface version.

### #63 · H-1381 · a blocked subject keeps reading warm content through a Bastion · build, M

- **Decision:** the Bastion check (`POST /api/v1/bastion/check`) consults the subject's block (R-LIM-025) and its request figures. A blocked subject, or one at its figure, gets the refusal, and the package answer and shape answer are not renewed. The background `refreshShape` takes the same path. Hits stay uncharged (R-LIM-001 is unchanged).
- **Rule:** a block must hold (the revocation theme, D5). "Without end, as built" is not a bound.
- **Today (verified):** `internal/api/v1/bastion_check_api.go` has no block or limit lookup. The section is at `docs/spec/bastion.md:17911-17924`.
- **Tests:** in-process API integration: a blocked subject's check is refused. One Bastion unit test: a refused renewal ends the package answer. Seconds.

### #64 · H-582 · one remote holds every fetch slot · build, M

- **Decision:**
  - `slots.repoLimit` is capped at `max(1, proxy.max_concurrent_fetches / 4)`, whatever `maxConcurrentFetches` says. That is 64 of 256 with the defaults, which is today's default share.
  - Project Owners keep their settings: the cap makes raising them harmless, and a new permission split would be an invented rule.
  - The pre-emption tests take their filler holds before the cap applies (LHF-5's reason for not landing it).
- **Rule:** availability for the other remotes. Cached content was never affected.
- **Today (verified):** `internal/proxy/slots.go:151-160` (no cap below the replica's limit); LHF-5's note at `promt.md:1362`.
- **Tests:** a unit test of the cap; the pre-emption tests fixed (unit tier, milliseconds).
- **Not verified:** which of the pre-emption tests hung, and why.

### #65 · H-583, H-353 · one caller opens a remote's circuit for everyone; searches share it · build, M

- **Decision:**
  - The circuit's consecutive failures count distinct paths: a path that failed counts again only after a success of another request. Repeating one failing path no longer opens it.
  - Forwarded searches (`queryFetch`) get a circuit and a small slot budget of their own in the engine. A failing search host degrades search, which already falls back to the cache, and leaves downloads alone.
  - A `429` still opens the circuit at once.
  - Q-ARCH-270's contract changes; pre-alpha, so no shim.
- **Rule:** D11. A remote keeps serving, and an internal process must not fail because of one caller or because of the search host.
- **Today (verified):** `internal/proxy/state.go:284` (`circuitFailure` per repository).
- **Tests:** unit tier in `internal/proxy` against a stub: five failures of one path leave the circuit closed, five distinct paths open it, and a failing search leaves the download circuit closed. Seconds.

### #66 · H-2354 · a Bastion's batch of up to 71 MiB is decoded whole · build, S–M

- **Decision:** the Bastion sends its usage report in batches of at most 10,000 rows. The intake's body bound becomes `max_batch × 10 KiB + 10,000 × 640 B + 256 KiB`, about 9 MiB with the defaults. A larger body is refused `413`.
- **Rule:** Bastion principles (a taken-over pod is the threat model); this is an implementation choice, so the agent decides it. A streaming decoder would still have to collect the rows for one insert.
- **Today (verified):** section text at `docs/security/bastion.md:990-999` and Q-BAS-442.
- **Tests:** unit tests on both sides: the Bastion splits 25,000 rows into three batches, and the intake refuses a body above the bound. Seconds, small rows.
- **Not verified:** whether Q-BAS-442's "usage stored after every refusal was decided" depends on a single batch.

### #67 · H-2301 · an anonymous version report costs up to 1,000 findings per holder · build, M

- **Decision:** the report for callers without a credential is cached per (version, advisory epoch, configuration revision) for a short time. Every anonymous caller sees the same repositories, so the answer is the same.
- **Rule:** availability. A rate class of its own would serve visitors less, and the cache costs nothing per caller.
- **Today:** `internal/vuln/report/versions.go` named by the section (`docs/security/vulnerability-scanning.md:384-391`); not opened.
- **Tests:** unit tier: two anonymous reads compute once, and a new epoch computes again. Seconds.

### #69, #70 · H-609, H-563 · work memory a request holds is not charged to the guard · build, S–M (one change)

- **Decision:** the memory guard gets a charge for the request's own work memory beside `Ticket.Settle`, waiting or refusing as at the door.
  - An OCI manifest's parse is charged at its measured cost: 27 to 32 MiB for 1.3 MB, so about 25 times the body.
  - An avatar decode is charged at its header estimate (up to 48 MiB) before it starts.
- **Rule:** the guard exists so that no load passes the replica's limit unseen (Q-ARCH-328). An estimate it cannot see breaks that.
- **Today (verified):** `internal/httpserver/memory.go:280` (`Settle` charges reader buffers, capped at `perSlot` for one reader, `:265-268`). Sections: `docs/spec/formats/oci.md:4645`, `docs/security/user-avatars.md:173`.
- **Tests:** unit tier in `internal/httpserver`: a charge above the free room waits and then refuses. One case per caller. Seconds, no large data (the charge is a number).
- **Not verified:** H-609's own open point, whether admission already bounds pushes in flight.

### #71 · H-895, H-896 · Ansible documentation fetches · kept, docs S

- **(H-895)** A `docs-blob` request goes through `Host.Remote().Metadata` (`internal/formats/ansible/handlers_remote_docs.go:67`). It is a document fill, charged to its caller's uncached bytes and upstream requests by R-LIM-006: `internal/proxy/fetch.go:135-149, 385, 686`, built in `ec7c1f0e6`. The R-LIM-009 Galaxy row lists `docs-blob` as a document. It has the same bounds as an artifact of the same remote.
- **(H-896)** The fill jobs are coalesced per version and are system work. Their number is bounded by the versions the upstream lists; a cap would drop documentation of real versions.

The gap lines get the decision.

### #72 · H-2137 · contents reads fill the queue `default` · build, S–M

- **Decision:** the contents-read kinds of Debian and NuGet move to a new queue `contents`, with its slots in `jobs.workers.contents` (4 by default) like `downloads`, `signatures` and `signing`.
- **Rules:** every format, and the existing pattern of one queue per kind of work, so this is not an invented option. Uploads then delay only other contents reads, never the catalogue or badge jobs.
- **Today (verified):** `internal/formatdata/deb/contents.go:60` and `internal/formatdata/nuget/contents.go:46` use `Queue: "default"`, beside `internal/app/wire_bastion_catalogue.go:125` and `wire_status_badges.go:104`.
- **Tests:** the existing kind registration test; a chart render asserting the value. Seconds.

### #73 · H-1725, H-1841 · a Maintainer's bulks · kept, docs S

Q-CUR-17 (a) and Q-CUR-85 (a) (`docs/spec/remote-curation.md:2458, 4602`) are in force, with revisit conditions that have not been met (bulks exhausting an upstream's quota in practice; an administrator needing the overview to name the person). The person stays in the rows and in the `remote.download.started` event.

### #74 · H-507 · a hostile upstream's feed lists many names · kept, docs S

Each pass's requests go only to that upstream, under the window of R-REPO-054. `maxBytes` and the patterns bound what is stored. A bound on names per pass would be a new limit that every legitimate large mirror would hit.

### #75 · H-449 · a range reads the whole object at a Bastion · kept, docs S

Q-BAS-82 (`docs/spec/bastion.md:10297-10315`) holds that every byte served is verified, and revisits only "if a client was found that ranges through large cached objects". Package clients resume; they do not seek.

### #77 · H-751 · a dropping upstream stalls past Docker's header timeout · build, S

- **Decision:** `retryable` no longer retries a connect timeout. TCP already retransmits its SYN inside the 10 s, so a second attempt only doubles the stall. A DNS error, a refusal and a failed request keep their one retry. The default stays 10 s, which is generous for distant upstreams.
- **Rule:** D11. Internal pulls must not fail through Quader's own retry.
- **Today (verified):** `internal/proxy/fetch.go:449` (`attempt >= 2 || ... || !retryable(err)`); `internal/proxy/classify.go:150-156` retries `CodeTimeout`. Default and range at `internal/repository/validate_remote.go:156, 173`.
- **Tests:** a unit test in `internal/proxy` with a dialer that never connects: one attempt, not two. Seconds.
- **Not verified:** whether `CodeTimeout` separates a connect timeout from a header timeout; it may need its own code.

### #78 · H-1440 · a damaged encrypted copy stops the restore · build, M

- **Decision:** a pool object that the scrub or `verify --deep` marks damaged is no longer inherited. The next backup copies the blob again from a sound connection copy into a new pool object, as the re-pool of R-BAK-032 does when a key departs. R-BAK-032's "copied once" gains this exception.
- **Rule:** availability of what was stored; a backup exists to restore.
- **Today:** section text (`docs/security/backup-and-restore.md:480-491`); `internal/backup/create/copy.go` not opened.
- **Tests:** an integration case in process with a pool object marked damaged and a 1 KiB blob; the next run writes a new pool object. Seconds.

### #80 · H-1254 · deleted content outlives its deletion on an unreachable connection · build, M

- **Decision:**
  - A copy that collection releases during an open circuit is recorded as (connection, key).
  - The record's delete is sent when the connection answers again. A circuit's close triggers a run for it, and the record ends when the delete succeeds.
  - `forget-connection` lists the records it leaves behind, since those objects are then the operator's to delete.
- **Rule:** a deletion holds. A leaked secret uploaded by mistake must go when it is deleted.
- **Today:** section text (`docs/security/object-store-connections.md:122-134`).
- **Tests:** integration in process: a release under an open circuit, then the circuit closes, then the object is gone without the weekly sweep. Seconds, bytes.

### #83 · H-1243 · a Debian remote without by-hash through a Bastion · kept, docs S

Q-BAS-174 (`docs/spec/bastion.md:11967-11986`) revisits (b) only when a "Hash Sum mismatch" through a Bastion is reported. Only upstreams without by-hash and flat repositories are affected, and APT keeps its previous lists until the next update.

### #84 · H-348 · one member's registration page fails the whole NuGet merge · build, M

- **Decision:** the merge contract lets a format mark one member partial. A page that cannot be read, or a member over its share of the merge budget, leaves that member out of the merged registration. This is the partial-merge rule of R-REPO-020 at page level. It changes the frozen contract (ADR-141) with a new ADR; pre-alpha, so no shim.
- **Rule:** D11. A restore must not fail with 502 because an upstream is down while the local member holds the versions.
- **Today (verified):** `internal/formats/nuget/virtual_remote.go:36` (`remoteMemberEntries` returns an error that fails the merge).
- **Tests:** the conformance kit gains a case (a member that fails inside the merge is left out), run per format; one NuGet unit case. Seconds.

### #85 · H-752 · an include pattern names one Docker Hub spelling · build, S

- **Decision:** on a Docker Hub remote without a namespace prefix, a name that an include or exclude pattern admits or refuses is admitted or refused in both spellings (`busybox` and `library/busybox`). This is done together with #96.
- **Rule:** no wrong answers. A pass that stores an image and then answers 404 to its pulls is one.
- **Today (verified):** `internal/formats/oci/remote_handlers.go:59` (`otherSpellingOf` exists for reads, not for patterns).
- **Tests:** unit tier: a pattern of one spelling admits the other. Seconds.

### #86 · H-336 · NuGet remote inspection under the default archive limits · build, S–M

- **Decision:** `formats.RemoteContext` carries the replica's configured archive limits, and NuGet's `InspectFill` uses them. This is an ADR for the contract change.
- **Rules:** D7 (the declared values win) and D11 (a remote must cache what push accepts).
- **Today (verified):** `internal/formats/remote.go:18-27` (no limits in `RemoteContext`).
- **Tests:** unit tier in `internal/formats/nuget`: a raised `max_entries` admits a fill that the default refuses. Seconds, a tiny archive with many entries.

### #87 · H-444 · spooled download events delivered twice · build, M

- **Decision:** the Bastion gives each download event an ID when it spools it, and the main installation inserts each ID once (`ON CONFLICT DO NOTHING`). This covers the shared bucket without Valkey (kept by #56) and the crash between rewrite and delete. The interface changes.
- **Rule:** no wrong answers. An audit trail that counts a download twice is one.
- **Tests:** unit tier on the Bastion (an ID per event, stable across the rewrite) and in-process integration at the intake (the same batch twice gives one row). Seconds.
- **Not verified:** whether the audit table already has a unique event ID column that could take the Bastion's ID.

### #88 · H-2161 · a NuGet version cached by a restore shows no deprecation · build, M

- **Decision:** a fill of a `.nupkg` queues a describe job (the `index` queue, coalesced per package) that reads the registration through the remote and writes the deprecation, as npm's describe job does.
- **Rule:** no wrong answers (the screen says "not deprecated" while it is), and every format follows one pattern.
- **Tests:** unit tier with a stub registration. Seconds.

### #89 · H-2156 · the documentation search misses unopened remote collections · build, S

- **Decision:** a fill of a remote collection's version list queues `ansible-docs-fill` for its newest version (coalesced per version, like the rest).
- **Rule:** no wrong answers. A search that finds nothing in a collection the remote holds is one.
- **Tests:** unit tier of the fill: one job queued for the newest version. Seconds.

### #90 · H-280 · a missing secret reference is found at first use · build, S–M

- **Decision:** after start, each replica resolves every repository's secret references in the background. A failure logs once, sets a gauge per repository and shows in the repository's state. Readiness is never touched, and declared accounts keep Q-REPO-485's "stops nothing". R-REPO-033's line changes from "not at start" to "not before ready".
- **Rule:** errors show all information. An operator learns it from Quader before a client's 502.
- **Tests:** unit tier with a missing reference file: a gauge and one log line, readiness unaffected. Seconds.

### #91 · H-738 · Debian signature failures met by a job go uncounted · build, M

- **Decision:** the job paths (parse, re-verification, the shadowing check's fetch) count `quader_deb_upstream_signature_failures_total` where they get the fill's error. The event is written once an hour per repository and directory for the cluster, not per replica.
- **Rule:** operators who alert on the metric must see it.
- **Tests:** unit tier: a job's failure counts, and two replicas write one event. Seconds.

### #92 · H-2362 · a refill on a shared bucket can stay unprotected · kept, docs S

The cost is a refetch from the main installation, not a wrong answer. Q-BAS-464 stands.

### #93 · H-2328, H-2407 · Bastion signatures and grades · build M + kept

- **(H-2328) Build:** the catalogue gains a document of a file's signature report (`files/<project>/<key>/signatures/<path…>`: signer, anchor, time proof, origin). The Bastion's generic file page shows a Signatures section from it.
  - **Rule:** details on demand. The file page is the details, and today it has none to offer.
  - This changes the interface (R-BAS-103's grammar).
  - **Tests:** a builder unit test and one Bastion page component test. Seconds. Render before landing.
- **(H-2407) Kept:** a list shows the grade, and the version page shows when, by which unit and against which database. That split is the owner's "simple by default, details on demand". Docs line.

### #94 · H-1480 · the Bastions screen shows what the main installation can sign, not what a Bastion reads · build, M

- **Decision:** the Bastion's report (R-BAS-059) carries per connection the last handover outcome and its time, from `quader_bastion_handovers_total{outcome}`. The card shows each connection's line: working, failing with the store's code, or not tried yet. An empty card never reads as "works".
- **Rule:** errors show all information.
- **Tests:** a unit test of the report and a component test of the card. Seconds. Render before landing.

### #95 · H-1242, H-1420 · a pull with a registry token costs requests at the main installation · build, M

- **Decision:**
  - The Bastion keeps a `204 read-with-body` answer of the token probe as it keeps `403` and `404`.
  - A `401` to a request without a credential is marked with the anonymous subject and shape `none` on the repository. The Bastion keeps it for `answers.period` and answers the challenge itself (H-442's own closing).
- **Rule:** D11. A rollout behind one NAT must not hit the miss limit through Quader's own overhead.
- **Tests:** the existing `TestR_BAS_085…` style round-trip counters in `internal/bastion/engine`: one request fewer per Docker pull, none for the anonymous `HEAD`. Seconds.

### #96 · H-1395 · an official Docker Hub image names two packages · build, M

- **Decision:** on a Docker Hub remote without a namespace prefix, the format classifies both spellings into one canonical package (`library/<name>`). A grant on either spelling matches it, and the package answer names one package. Together with #85.
- **Rule:** one upstream image is one package, and no wrong answers. Today a reader needs both spellings anyway.
- **Today (verified):** `internal/formats/oci/remote_handlers.go:59` and the section at `docs/spec/bastion.md:17978-17991`.
- **Tests:** OCI unit tests for classify and authorize, and the Bastion round-trip counter. Seconds.

### #97 · H-464 · `Accept-Encoding: gzip` never hits at a Bastion · investigate, S–M

- **Decision:** reproduce the case in an in-process Bastion test (a Go client with its default gzip, 3 tiny artifacts read twice) and fix the variant key that never becomes fresh. If it does not reproduce in process, write down what was measured and close.
- **Tests:** that reproduction stays as the regression test. Seconds.

### #98 · H-455 · Valkey round trips per request · kept, docs S

The Valkey is the Bastion's own (R-BAS-136). The breaker of R-ARCH-031 runs from memory when it lags, and the ingress limit bounds the rate first.

### #102 · H-2276, H-2264 · measurements · measure once, M

- **Decision:** run once and write the numbers down; they are measurements, not tests.
  - The busiest second of `npm ci` (475 packages) and the requests in flight of a large `dotnet restore` through a Bastion, written on `developer/bastion.md` and compared with `edgeLimit`.
  - One run per format's client through a remote against a counting stub, written into R-LIM-042.
- **Rule:** the owner's "built-in limits sized from what real clients do at scale". The defaults are guesses until this runs.
- **Cost:** none in CI.

### #103 · H-2269, H-2343 · audit rows per request or per package · build, S–M each

- **Decision:**
  - **(H-2269)** Allowed reads carry `details.unit` and are grouped like the writes (Q-OPS-446): the event's unit, `audit.GroupedEvents`, the key's CASE and the index of migration 00144.
  - **(H-2343)** A retention run's removals carry its job ID, and the grouping joins them by it.
- **Rule:** consistency with the owner-visible grouping that already exists for writes.
- **Tests:** the existing grouping tests in process gain a read case and a run case. Seconds.

### #104 · H-1390, H-441 · kit checks over more classes · build, M

- **Decision:** kit check 21 runs over the `Remote` and `Merge` fixtures once their hosts serve a document whole, and a new kit check covers the marking of `404`s.
- **Rule:** tests stay runnable. A behaviour shared by every format is tested once, in the kit.
- **Tests:** unit tier, per format, a few tiny fixtures each. Seconds per format.

### #105 · H-714 · a shared layer is fetched once per image name · build, M

- **Decision:** before fetching a blob from the upstream, an OCI remote checks whether it already holds that digest under another name. If the manifest it fetched for this name names the digest, it links the stored blob instead of fetching.
- **Rule:** enterprise scale. Docker Hub's pull limits count every such fetch.
- **Tests:** unit tier with a counting stub: two images sharing a layer give one blob fetch. Seconds, bytes.
- **Not verified:** whether the store's `<name>/_blobs/<digest>` layout allows a link without a copy.

### #106 · H-829, H-980 · counts and sorting at scale · build (H-980) M + kept (H-829)

- **(H-980) Build:** a stored grade per package, refreshed by the grade job after each advisory import, and a server-side sort by grade over the whole list.
  - **Rule:** enterprise scale. A remote caching more than 1,000 packages is normal, and "the worst may be the 1,001st" defeats the sort. This is Q-UI-373's revisit condition met by the rule.
  - **Tests:** API integration in process with tiny rows. Seconds. Render before landing.
- **(H-829) Kept:** measured at 0.41 s with 100,000 tags (`docs/spec/api-and-ui.md:35189-35192`). A kept count would have to follow every visibility rule (H-1683). Docs line.

### #107 · H-1910, H-2006 · German dialog states; the CI issuance picture · build, S each

- **Decision:** `make ui-states` also builds the `de` locale (about +20 s in the job where it runs; no other leg). The render seed keeps one CI issuance valid through the run, with its token row.
- **Rule:** every UI change is rendered before it lands. The owner reads the UI in German.
- **Cost:** +20 s in that one job. The seed change adds no time.

### #108 · H-2240 · an open window keeps an old build · build, S–M

- **Decision:** every API answer carries the server's build in a header. When the window's build differs, its next navigation loads the target address from the server (Q-UI-1370's `loadGoneScreen` path, used for every screen). No notice and no timed reload.
- **Rule:** the owner's no-reload rule. A corrected screen is seen without pressing F5.
- **Tests:** a unit test of the router guard with a mismatched header. Seconds.

### #109 · H-1964 · a failed side read waits for Retry · build, S

- **Decision:** the side reads of R-UI-216 that failed are read again with the page's `live()` tick.
- **Rule:** no view needs a reload.
- **Tests:** a component test with a read that fails once. Seconds. Render before landing.

### #112 · H-2134 · a Debian relation links anywhere · build, S–M

- **Decision:** a relation's name links only to a package of the version's repository, or of the virtual repository it is read through. Otherwise it is plain text.
- **Rule:** no wrong answers. APT would not find the package there.
- **Tests:** a component test. Render before landing.

### #114 · H-2173 · the version cell puts the table into blocks at 1,024 px · build, S

- **Decision:** the version cell wraps between its marks and badges, as an image's row wraps between tags.
- **Rule:** tables stand (Q-UI-969).
- **Not verified:** whether the column-sharing changes of 2026-12-02 (`a4d93267d`, `31254763f`) moved the threshold. Render first.

### #116 · H-2191 · ClamAV endpoint addresses in fields · build, S

- **Decision:** the admin page of `upstream/clamav` shows freshclam's lines in the shared command panel (R-UI-218), which every client command uses, with one copy button.
- **Rule:** one panel kind for client setup.
- **Today (verified):** the fields are in `web/src/app/features/upstream/upstream-registry.ts`.
- Render before landing.

### #117 · H-2180 · no signature on the screen for a gated repository · build, M

- **Decision:**
  - A version that a gate refuses for want of a detached signature shows "Add signature" on its page. This applies to every format whose gate takes R-SIG-031's detached signature.
  - The publish dialog shows an optional signature field only when the repository's gate is on, so there is no new step for any other repository.
- **Rule:** simple by default. Today a screen publish into a gated repository is a dead end.
- **Tests:** component tests. Render before landing.

### #119 · H-860 · the upstream test gives no API-root hint · build, S–M

- **Decision:** the upstream test of R-REPO-024 passes the answer's body to an optional format hook. Ansible says "the API root of a Galaxy usually ends in `/api/`", and NuGet checks for a service index. It is a contract addition.
- **Rule:** errors show all information.
- **Tests:** unit tier per format with a stub answering an HTML 200. Seconds.

### #121 · H-892 · no warning for documentation in Python form · build, S

- **Decision:** a module-level assignment to `DOCUMENTATION`, `EXAMPLES` or `RETURN` that is not a literal (lexically detectable) gives the warning `docs_not_read`. A plugin with no assignment keeps R-ANS-034's "no docs, no warning".
- **Rule:** errors show all information.
- **Tests:** unit tier with three tiny plugin sources. Seconds.

### #122 · H-2101 · references to other collections are not links · build, S

- **Decision:** `M()`, `P()`, `O()` and `RV()` naming a collection that the reader may read here link to it. `ansible.builtin` links to the public documentation, with its destination shown beside the link as advisory references do. Anything else stays code.
- **Tests:** unit tier of the renderer. Render before landing.

### #123 · H-2142 · English changelog headings · build, S–M

- **Decision:** the server stores a changelog's structure (version, the category keys). The screen titles the headings through its translations, and a collection's own categories take their titles from its `changelogs/config.yaml`.
- **Rule:** the page is translated.
- **Tests:** unit and component. Render both languages before landing.

### #124 · H-2143 · a version in documentation state `none` hides its changelog · build, S

- **Decision:** `metadata.docs` carries `changelog: true/false`, and the tab shows it in every state.
- **Tests:** a unit test and a component test. Render before landing.

### #128 · H-2192 · brackets in PowerShell's `-OutFile` · build, S

- **Decision:** `powershell.install` escapes `[` and `]` with a backtick in the `-OutFile` path.
- **Tests:** a snippet unit test.
- **Not verified:** the behaviour of Windows PowerShell 5.1 and 7 (no Windows host here). Try both before landing.

### #129 · H-766 · `manage` without read-config has no key or index panel · build, S

- **Decision:** the key and index panels also stand on the repository's consumer page for a holder of `manage`, gated by the same page permission check.
- **Rule:** what the API lets a person do, the screen offers.
- **Tests:** a component test. Render before landing.

### #130 · H-1238 · a refused image index names no platform's decision · build, M

- **Decision:** under a refused index the screen lists each platform with its own decision, and says that a passing platform is served by its digest (R-SIG-063).
- **Rule:** errors show all information.
- **Tests:** a component test with a two-platform fixture. Render before landing.

### #131 · R-UI-098 · search results' packages stack with the side bar pinned · build, S

- **Decision:** Project and Repository merge into one "Where" column showing `project / repository`, the spec's one-string naming of a repository outside its project (`docs/spec/api-and-ui.md:58`).
- **Rules:** tables stand; the 2026-12-02 column work.
- **Not verified:** the width the merged column needs against 1,128 px of room. Render at 1,440 px with the side bar pinned, both schemes, before landing.

## Order of the builds (suggested)

1. **Wrong answers to clients:** #84, #85 with #96, #86, #77, #89, #88, #112, #121, #128.
2. **Availability:** #54, #55, #64, #65, #63, #59, #58, #67, #69 with #70, #66, #72, #62.
3. **Data and deletion:** #78, #80, #87, #90, #91.
4. **Bastion load and views:** #95, #97, #105, #94, #93.
5. **Screens:** #108, #109, #114, #131, #116, #117, #129, #130, #119, #122, #123, #124, #106 (H-980).
6. **Audit, kit and measurements:** #103, #104, #107, #102.
7. **The docs commit** of every "kept" line.

None of them adds an e2e leg; #107 adds about 20 s to one job. Screens to render before landing: #93, #94, #106, #109, #112, #114, #116, #117, #122, #123, #124, #129, #130, #131.

### Critical files for implementation
- internal/proxy/fetch.go
- internal/proxy/slots.go
- internal/auth/oidc/flow.go
- internal/httpserver/memory.go
- internal/bastion/budget/budget.go

## Orchestrator's amendment (2026-12-02, ~22:00)

#54, H-322 part, changed from build to **kept**: a cap per client address would cut the main use case of an enterprise installation,
where every build agent can reach Quader through one corporate proxy or NAT address (D11: internal processes must not fail). The main
installation is internal; an internet-facing slow client is the Bastion's case, bounded at its edge. H-324 (the listener cap, waits
instead of refusing) stays a build. Docs line for H-322.
