# A Bastion's limits, configuration and throughput

A Bastion is a place of the download limits. Its configuration, its limits, its flood protection and its throughput are set at the main
installation, on its registration. The requirements are R-BAS-089 to R-BAS-099 of
[bastion.md](../spec/bastion.md#limits-configuration-and-throughput-from-the-main-installation),
R-LIM-043 to R-LIM-046 of [usage-and-limits.md](../spec/usage-and-limits.md#a-bastion-as-a-place) and R-UI-240 to R-UI-243 of
[api-and-ui.md](../spec/api-and-ui.md#r-ui-240--a-bastions-card-its-limits-its-throughput-and-its-state). The decision is
[ADR-300](../decisions.md#adr-300--a-bastion-is-a-place-of-the-download-limits-configured-from-the-main-installation-and-names-nothing-of-it);
the security views are [security/bastion.md](../security/bastion.md#what-this-does-not-cover) and
[security/usage-and-limits.md](../security/usage-and-limits.md#what-this-does-not-cover). The measurements behind the figures are in
[What a client's command costs through a Bastion](bastion.md#what-a-clients-command-costs-through-a-bastion-measured-2026-11-26).

## What has to be in your head first

- **The Bastion is configured by the main installation.** The switches, the limits, the flood figures, the slots, the throughput, the
  anonymous ceiling and the egress addresses are members of the registration (R-BAS-093). They reach a Bastion as one member `configuration`
  of the handshake with the registration's revision. A change is the audit event `bastion.configuration.changed`, a `settings` entry of the
  feed, and a handshake of every replica within about 3 s. The chart keeps the cache, the periods, the timeouts, TLS, Valkey and the edge.
- **The Bastion applies a configuration whole**, stores it in its cache backend, and without one starts with a built-in configuration that
  fails closed (Q-BAS-327). A request reads the applied configuration once.
- **Two budgets, two places that count.** What a caller takes through a Bastion counts at the Bastion's place, in the Bastion's memory or
  Valkey; what the Bastion forwards still counts at the main installation (Q-LIM-306). The main installation names the subject key and the
  applying rule of a signed-in caller; the Bastion resolves address and kind rules (Q-LIM-302).
- **Nothing a Bastion answers names the main installation** (R-BAS-099): no host, base URL, request ID, rule, place or version, in any body,
  header or page. The integration scan of R-BAS-099 in `test/integration/bastion` holds it.
- **A member the wire lacks goes into the specification first**, then into [internal/bastion/iface](../../internal/bastion/iface) with its
  surface file `testdata/interface.txt` and a raise of `InterfaceVersion`.
- **The Bastion's code imports no subsystem of the main installation** (R-BAS-001, [archtest/bastion.go](../../internal/archtest/bastion.go)).

## The wire

[internal/bastion/iface](../../internal/bastion/iface) holds `Configuration` and its `Validate` (`configuration.go`), `UsageReport` and
`ReplicaStatus` (`usage.go`), the contact headers (`contact.go`), `SubjectLimits` with `Quader-Bastion-Limits`, and the format table's
`ErrorShape` (five shapes, Q-BAS-337) and `ReadWithBody`. The formats declare the last two in `catalog.Facts.Bastion`, and kit check 19 holds
the declaration to the routes (Q-BAS-353).

## The main installation's side

- **The configuration:** [configuration.go](../../internal/bastionmain/configuration.go) (`Limits`, `PlaceRule`, `Presets`, `DefaultLimits`,
  `EffectivePreset`, `Configuration`, `ValidateLimits`, `SubjectLimits`). The registration service writes the switches, the limits and a
  preset's kind rules in `Update` and records one `bastion.configuration.changed`
  ([registrations.go](../../internal/bastionmain/registrations.go)). The snapshot holds each registration's configuration from one statement
  ([snapshot.go](../../internal/bastionmain/snapshot.go), Q-BAS-440) and is reloaded by the change areas `bastion_handover`, `bastion_egress`,
  `bastion_configuration` and `limits`. The handshake answers `503` on a replica without the configuration's service.
- **The revision** rises with the registration, with a rule of its place and with a profile such a rule names, by triggers in the database
  (Q-BAS-320).
- **The place:** `limits.PlaceBastion`, `BastionPlace` and `Index.ResolveBastion` ([index.go](../../internal/limits/index.go)). The store
  records `bastion.configuration.changed` for a rule of a Bastion's place and for each registration a profile's change reaches
  (`bastionChanged` in [store.go](../../internal/limits/store/store.go), Q-BAS-441). The profiles are `bastion-anonymous` and
  `bastion-signed-in` ([Q-LIM-310](../spec/usage-and-limits.md#q-lim-310--the-bastion-profiles-take-the-measurements-proposal-with-room-for-one-anonymous-restore-of-200-packages-at-once)).
- **The API:** `PATCH /api/v1/bastions/{name}` is declared `authenticated` and decided per member: `limits:write` for `limits`,
  `endpoints:write` for the rest (`bastionPatchAllowed`, Q-BAS-325, Q-BAS-444). `/api/v1/bastions/{name}/limits/assignments` uses the handlers
  of the other places ([limits_api.go](../../internal/api/v1/limits_api.go) `placeAt`); the usage API's `place` is `installation` or
  `bastion:<name>` (Q-LIM-313). A failed-authentication window above 12 hours is refused (`MaxFailedAuthWindowSeconds`).
- **The subject's limits** in the check answer and the marking come from `App.bastionSubjectLimits`
  ([wire_bastion.go](../../internal/app/wire_bastion.go)). It reads no database and names the rules of `Resolution.Chosen` (Q-BAS-555).
- **The intake** stores the usage through the replica's usage buffer and the state in the transient table `bastion_status`
  ([report.go](../../internal/bastionmain/report.go)), after every refusal of the batch was decided. Its body bound is `max_batch` × 10 KiB +
  10,000 × 1,024 bytes + 256 KiB, about 20 MiB; the reporter sends a larger report in several batches (Q-BAS-442, Q-BAS-552).
- **The feed:** `bastion.configuration.changed` maps to `settings`, and to a `rule` entry when a rule of the place was created or deleted
  (`resolveAgain` in [feed.go](../../internal/bastionmain/feed.go), Q-BAS-553).
- **The egress addresses** are a member of the registration: `ParseEgress` ([egress.go](../../internal/bastionmain/egress.go)),
  `Recognition.FromEgress`, and `bastionForwarded` over the request's own registration. The check's `clientAddress` is taken only from these
  networks (Q-BAS-430 to Q-BAS-433); a removal is journaled (`egress_journal.go`).
- **One built-in configuration.** A new registration's configuration is the Bastion's built-in one (`settings.Builtin`, Q-BAS-448).
  `TestR_BAS_093_ANewRegistrationIsTheBuiltInConfiguration` ([builtin_test.go](../../internal/app/builtin_test.go), the one package that may
  import both sides) holds them to one another. `maintest.Configuration` is a copy with the revision 1, held by
  `TestR_BAS_093_TheTestDoubleSendsTheBuiltInConfiguration`.

## The Bastion's side

- **The configuration:** [internal/bastion/settings](../../internal/bastion/settings). `Holder.Apply` applies the handshake's member whole
  (one immutable `Applied`, Q-BAS-446); a request reads it once (`settings.With`, `Holder.For`); `LoadStored` and `Builtin` are the start
  without a main installation. The stored object is `configuration/current.json` (`cache.Cache.StoreConfiguration`), signed in the domain
  `configuration`, sealed with a cache key, and applied by `Server.Start` before the client listener binds. Metrics:
  `quader_bastion_configuration_revision` and `_source`.
- **The flood protection** reads its figures through `Options.Figures` and has the class `gui` (Q-LIM-307). `SlotBudget.Resize` follows the
  slots. The anonymous ceiling `guard.Ceiling` is taken after the slot by every request of the anonymous class, the background refresh
  included (Q-BAS-445, `reason="anonymous_ceiling"`). A Valkey limiter whose figures change is replaced under its name
  (`kv.LimiterSet.SetLimiter`, Q-BAS-449). The chart's `edgeLimit.exemptCIDRs` and the edge figure are the edge's own; every handshake reports
  that figure (Q-BAS-447).
- **The budgets on what it serves:** [internal/bastion/budget](../../internal/bastion/budget/budget.go).
  - `SubjectOf` names the subject: the answer's key and rule, else the users' kind rule under the principal (Q-BAS-470); an anonymous caller
    by its address prefix and the place's address or kind rule.
  - `Charge` has `Request` (a block, the request rate per rule, the hour), `Upstream`, `Transfer` (the hour of its bytes, the day, the lease),
    `Uncached` (the hour of the uncached bytes before the `GET` of a `HEAD`, Q-BAS-546), `Pace`, `Served`, `Refused` (the block of Q-BAS-472)
    and `End`.
  - A lease waits 10 s while the waiting leases hold at most a quarter of `server.max_in_flight`, and counts the previous hour's leases
    ([Q-BAS-550](../spec/bastion.md#q-bas-550--a-bastions-lease-counts-against-the-counters-of-the-current-and-the-previous-hour)). The
    replica's paced transfers hold at most half of it (Q-BAS-551).
  - The pace gives slices of 100 ms of the subject's figure, never below 64 KiB a second per transfer
    ([pace.go](../../internal/bastion/budget/pace.go)).
  - The engine's glue is [engine/budget.go](../../internal/bastion/engine/budget.go): `stepBudget` after `stepCredentials`, `chargeUpstream` in
    `forward` and `forwardWithBody` (Q-BAS-598), `admitTransfer` in `serveSource`, `serveFill` and `passThrough`, `refuseBudget` through the
    format's shape.
  - The counters are `shared.State.Budget`, in Valkey the key family `budget`.
  - Metrics: `quader_bastion_limits_mode`, `quader_bastion_budget_events_total{figure,mode}`, `quader_bastion_refused_total{reason="budget"}`,
    `quader_bastion_blocks_total`.
- **The report** of every flush carries the usage ([usage.go](../../internal/bastion/usage/usage.go), Q-LIM-308) and the replica's state
  ([status.go](../../internal/bastion/server/status.go)): the throughput's live state, the blocks with a reason of the closed list
  (`refusals`, `failed_auth`, `refused_requests`), whose each figure is (Q-BAS-474), and what the replicas that share their state count
  together (Q-BAS-78250).
- **The throughput:** [internal/bastion/throughput](../../internal/bastion/throughput/throughput.go) (`Pacer`, the paced reader) over the
  byte counters `shared.Bytes` ([bytes.go](../../internal/bastion/shared/bytes.go)) and, with Valkey, the key family `throughput`
  ([valkey_bastion_bytes.go](../../internal/cluster/kv/valkey_bastion_bytes.go)). The client of the main installation admits and paces every
  forward in one place (`mainclient.Throughput`, `HTTPClient.Do`); `fill.go` and `forward.go` keep the cap's wait out of the stall bound and
  the floor, `handover.go` paces the direct read. The default is 200 MB/s with an anonymous share of 25 % (Q-BAS-455). A miss at the cap is
  refused at once with the wait until its first bytes (Q-BAS-457).
- **The cache protects what was served twice** (R-BAS-098): `Sweep` and `rankProtected` in
  [core.go](../../internal/bastion/cache/core.go). The access marker is the protection, because a fill writes none (Q-BAS-460); the 80 % are a
  rank in each sweep (Q-BAS-461); on a bucket, served twice is a fill and a serve from the bucket by any replicas (Q-BAS-462). Metric:
  `quader_bastion_cache_protected_bytes{area}`.
- **Anonymous requests without the main installation** (R-BAS-094): `answerAnonymousToken` in
  [registry.go](../../internal/bastion/engine/registry.go) and the anonymous copy in
  [readflow.go](../../internal/bastion/engine/readflow.go) (`fromAnonymousCopy`, judged by `freshFor` in `entries.go`), Q-BAS-435 to Q-BAS-437.
  The Bastion's own token answers count as `quader_bastion_requests_total{class="pass",result="hit"}`, a kept anonymous document as
  `{class="private",result="hit"}`.
- **Writes are refused at the Bastion** (R-BAS-095): `write` in [write.go](../../internal/bastion/engine/write.go) answers `403 read_only`
  before the body or the credential is read. `writeShaped` in [shape.go](../../internal/bastion/engine/shape.go) renders every answer of the
  engine's own in the format's declared shape; `errs.ReadShape` ([shape.go](../../internal/errs/shape.go)) reads each shape as its clients do,
  for the engine's tests and the kit. Ansible Galaxy answers a rate limit `503` (`RateLimitedStatus`), because ansible-galaxy exits 250 on a
  `429` of the version list ([bastion.md](bastion.md#the-galaxy-shape-against-ansible-galaxy-217-measured-2026-11-26)).
- **Nothing of the main installation in an answer** (R-BAS-099): the reader of a request's problems is a mark on its context
  (`errs.WithBastionAnswer`, `errs.WithBastionForward`, read by `errs.ProblemFor`), set by the Bastion's client chain and engine and by the
  Recognize stage ([recognize.go](../../internal/bastionmain/recognize.go)). Every format's error shape renders through `errs.ProblemFor`, and
  kit check 19 holds it (Q-BAS-425 to Q-BAS-428).
- **The registry token's payload version 2** (R-BAS-115): the sealed part is AES-256-GCM under a key derived with the info
  `quader registry token seal v2`, the opaque key ID an HMAC of the ring key's ID under its MAC key (Q-BAS-388). A scan or blob token keeps
  `s` readable (Q-BAS-389).
- **A `HEAD` of a document** is answered from the kept entry or copy; a miss within the memory bound is followed by the `GET` that keeps it
  ([headfill.go](../../internal/bastion/engine/headfill.go), [bastion.md](bastion.md#a-head-of-a-document-answered-from-the-cache), Q-BAS-475 to
  Q-BAS-478). Such a `GET` carries `Quader-Bastion-For-Head`: the main installation records and charges it as the `HEAD`
  (`Recognition.ForHead`, `Absence.NoteRoute`, `limits.Charge.NoDownload`, Q-BAS-479 to Q-BAS-482).

## The screens

The product rules are in [CLAUDE.md](../../CLAUDE.md). The files are in [web/src/app/features/bastions](../../web/src/app/features/bastions).

| File | What it holds |
|---|---|
| `bastion-card.ts`, `bastion-fold.ts` | the card: a head with the hosts (`headHosts`), the server's `state` (`stateBadge`), the mark **Helm configuration**, the acts **Disable…**, **Disable hard…** and **Delete**, and the closed sections **Replicas**, **Tokens** and **Projects**. Every card starts folded; the viewer's choices are in local storage (`BastionFold`); a folded head shows the first of `headWarnings` with "+n" (Q-UI-1665) |
| `bastion-switches.ts` | the rows **Web interface** and **Documentation** (`catalogueNote` of `bastion-state.ts` says what the builder says, [Q-UI-1616](../spec/api-and-ui.md#q-ui-1616--a-bastions-web-interface-is-a-section-of-the-cards-plain-view-not-a-detail-of-its-limits), [Q-UI-1661](../spec/api-and-ui.md#q-ui-1661--a-coloured-line-only-for-what-to-act-on-now-or-what-is-wrong-now-a-standing-fact-goes-behind-the-sign-or-into-the-manual)), and with `part="details"` **Hide repositories** |
| `bastion-handover.ts` | the direct reads from the object store ([bastion-handover.md](bastion-handover.md)) |
| `bastion-limits.ts`, `bastion-limit-details.ts`, `presets.ts` | the warnings and the rows **Preset**, **Mode**, **Maximum throughput** and **Now**; the details' form; the presets' words (the table itself is `GET /api/v1/bastions/presets`, Q-UI-1485). `BastionsApi.configure` sends a merge patch of `switches` and `limits` |
| `bastion-egress.ts` | the egress addresses: warnings on the card, the list in **Details** (R-UI-243) |
| `bastion-state.ts`, `bastion-shared-state.ts` | the state's words, `contactHealth`, `tokenHealth`, and whose each figure is: `deploymentStates` groups the replicas' reports by base URL, `bastionState` takes the shared figure or the highest of one replica with its place, `stateLines` is the sentence under **Now** (Q-UI-85430, Q-UI-85440) |
| `bastion-replicas.ts` | the open **Replicas**, ordered by `outOfStep` and `listOrder`. The server sends `presence`, `behind`, `belowMinimum` and `overNumber`; the browser decides none of them |
| `bastion-projects.ts` | **Projects**: ten rows on the card, pages of fifty on `/admin/bastions/<name>/projects` (Q-UI-1637) |
| `bastion-limits-page.ts` | the page `/admin/bastions/{name}/limits` with the rules (`orderBastionRules` of `limit-rules.ts`) and **Blocks** (`blockReasonText`) |
| [usage-places.ts](../../web/src/app/features/usage/usage-places.ts) | the usage overview's **Place** and a caller's **By place** (R-UI-242) |

Every time on the card and on the blocks' page is judged at the registration's `asOf`, the server's time of the read, never at the browser's
clock (`judgedAt`, Q-UI-1701).

## Tests and what they cost

| Part | Tier | Data | Time, measured |
|---|---|---|---|
| The wire | unit, the interface's surface file | none | 0.13 s |
| The main installation's side | unit; integration `bastionreg`, `limits` | rows | 0.5 s; 3 s; 4 s |
| The configuration at the Bastion | unit; the chart test; integration `bastion`, `bastionshared` | none to bytes | 1 s; 9 s (two cases); 0.2 s |
| The budgets and the usage | unit; integration `bastionshared`, `bastion` | bytes | 2.5 s (the reporter's flush loop 2 s of it); 0.2 s; 3.7 s |
| The throughput | unit with a clock the test drives; integration with Valkey | bytes to 300 KB | 0.35 s; 2.3 s |
| The protection in the cache | unit | none | 0.9 s |
| The screens | Vitest | fixtures | about 2.5 s |
| Anonymous requests | unit; integration `bastion` | bytes | 0.05 s; 7 s with its world |
| Writes refused | unit; kit | bytes | 0.04 s; under 1 ms per format |
| The registry token | unit, the replays' scan | existing | milliseconds |
| A `HEAD` of a document | unit; integration `bastion` | an image of two blobs of 1 KiB | 0.1 s; 3.5 s |

Nothing but the kit's duties grows with the number of formats.

## Not verified

- The volume running full and the eviction of an `emptyDir`.
- How HAProxy Ingress's `limit-rps` behaves over kept-alive connections.
- The main installation's latency under an anonymous flood.
- A real crawl of a Bastion's public pages.
- The capacity of the transfer network and the egress of the object store.
- Whether a route of the main installation answers a forward with an absolute `Location` on its own host (R-BAS-099 row 6).
- Every attack figure on the specification's pages is derived from the defaults, not run.
