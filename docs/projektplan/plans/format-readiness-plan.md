# Format readiness · the work before the next formats, and its gate

> **State (2026-12-09):** open. Step 0 is done; steps 1 to 7 are open. New formats start only when [the gate](#the-gate) holds, item by
> item (the owner, 2026-12-08: "Wir verschieben die neuen Formate definitiv wenn die vorgelagerten Arbeite nicht korrekt aufgearbeitet
> sind." — [rules.md](../rules.md#7--pace-nights-and-plan-upkeep)). A step that lands is deleted here in the same commit, as in
> [open.md](../open.md).

Written by the development agent on 2026-12-09 from four researches against `main` at `71c45286c` and the CI runs up to Test and
Release 48101138318 and the nightly 48069772257. Marks: **[V]** read in the code or a CI record; **[I]** computed or inferred. Seconds
are those of Test and Release 48059287629 (green, 2026-12-08) unless a run is named. Builder-days are estimates [I].

## Why: what one more format costs today

| Limit | Today [V] | What a format adds [I] | Hit after |
|---|---|---|---|
| Integration shards (45 min job, cut mark 43.5, [Q-ARCH-565](../../spec/architecture.md)) | green max a 43.0, d 43.1; a and c were cut by the timeout once (47792845800) | about 430 s of package time, 2.3 / 1.9 / 2.5 min on shards a / c / d | c and d about the 4th average format |
| UI render legs (5 legs × 45 min, a leg is added when a render step passes 30 min, Q-ARCH-1071) | medians of parts 2 to 4 32.7 to 33.0, part 3 max 42.8 | about 54 screen-and-user pairs, about 1 min per leg | the 30-min rule is passed now; 45 at about 19 formats |
| Nightly lane 3, a serial chain of the formats' sets (Q-ARCH-545) | ends at 152 to 164 min, lane 1 at 238 to 267 | about 17.8 min of lane | lane 3 becomes the longest after 4 to 6 formats; at 25 formats the night is about 8.6 h |
| Docs screenshots, 6 MiB cap (`internal/manual/illustrations.go:44`) | 4.48 of 6.29 MB | 82 to 119 KB per `setup-<id>` pair | about 10 formats |
| Self-hosted runner pool (24 pods, the owner's runners) | a push is 479 runner-min median and fills the pool in 5 of 8 green runs; two pushes queue 47 min | | now |
| Unit tests (30 min) | 14.7 median | +0.35 min | about 35 formats |

Where the minutes are:
- **A regression of the test harness**: since 2026-11-29 every integration test that starts a replica costs about 2 s more than
  before (median of `ansiblelocal` 0.80 → 2.73 s between `51e0607a5` and `7df934834`; the four shards +1,637 s in one step; tests
  without a replica stayed at 0.10 s). The window `fe490c883..7df934834` changes 51 files, migration 00165 among them; the cause is not
  found and may be on the runners [V for the times, cause open].
- **Repeats in the formats' integration areas**: of 521 tests (2,236 s) in the 14 areas of npm, NuGet, OCI, Debian and Ansible, about
  514 s are removable today because a kit check, a shared area or a unit test already shows them; about 190 s more move with new kit
  checks [V per test, read against its cover].
- **Waits in tests**: `debvirtual`'s `ready()` waits for the virtual index interval in 15 tests (about 150 s [I]); `deblocal`'s
  imported-key test waits about 40 s for a Date rule.
- **Hand-built per-format CI**: about 160 lines of `release.yml` per format leg, a copy in `performance.yml`, about 80 lines of
  `deploy/dev/e2e.sh`, test upstreams that copy each other's files (`throttle.go`, `inflight.go` byte-identical in `test/ansiblestub`
  and `test/debstub`). A format touches about 75 places; [formats.md](../../developer/formats.md#how-to-add-a-format) names under half,
  and 13 of them fail no test when forgotten [V].

## The steps

Order: step 1 first (a red base hides every other result); steps 2, 3 and 6 run beside each other; step 4 after step 2 has landed
(its measurements decide the numbers); step 5 after step 4's workflow changes (both edit `release.yml` and `performance.yml`, so one
builder owns the workflows at a time). At most four builders ([rules.md](../rules.md#2--hard-rules), rule 10).

### Step 0 · The development machine on the pins — done 2026-12-09

The owner's MacBook took Docker, Buildx 0.38.1, Node.js 26.14.0, kubectl 1.37.3, Helm 4.3.3, the amd64 emulation, `web/` and the
browsers ([workstation.md](../../developer/workstation.md)); the pins followed (`85c91df31`, `e457d5959`). Left: `.github/scripts/fetch.sh`
calls GNU `timeout`, which macOS lacks, so `make npm-reference-check` fails on the Mac before it checks anything — fold into step 1.

### Step 1 · A green base (1.5 to 2 builder-days)

| # | What | Cause [V] | Fix |
|---|---|---|---|
| 1.1 | `main` red: `search-field as power` | `91e5d4264` committed an older docs shot `search-open` | landed `06c7661f1`, its run is Test and Release 48244136331 |
| 1.2 | nightly `e2e (bastion-long)`: 5010 misses reached the main installation, want ≤ 5000 | the bound allows two fixed windows, the flood crossed three; the product holds H-474 (at most the limit per window) | count the main installation's requests per fixed clock minute, or allow the budget per window touched |
| 1.3 | nightly `e2e (ci-ha)`: `TestCIHASingleUse` 404 | the test uses a grant 126 ms after it was created, before every replica has it | wait until a probe token answers 200 on every packages replica |
| 1.4 | nightly `e2e (drain-roles)`: document p99 352 ms > 2 × 159 ms | 2 × a warm-up baseline is lowest on a quiet host; the cold-render floor is 352 to 619 ms; red 2 of the last 4 runs | spec change of R-HA-059 / Q-HA-94: an absolute floor for the documents' bound, as argued for NuGet at `ha-and-helm.md:9074` |
| 1.5 | nightly `e2e (ha-faults)`: k6 p99 3.885 s while Valkey was slow | host load1 125 on 32 CPUs, CPU pressure 74 % (neighbours of Test and Release 48093735547) | nothing in the product; `tools/neighbours` prints the host's pressure peak so the next one is read at once |
| 1.6 | flake `TestR_LIM_028_…` 409 from `limits-cleanup/run` | the scheduled run was in flight | wait on the job the 409 names |
| 1.7 | wall-clock bounds that fail under load | `TestFlightLockWait` 1.2 s (47511729847), the ones listed in [open.md](../open.md#3--findings-of-tests-and-ci) | wait for the state they stand for |
| 1.8 | `fetch.sh` needs GNU `timeout` | step 0 | a portable timeout in the script, or `coreutils` in [workstation.md](../../developer/workstation.md) |

**Done when** three pushes in a row and two nightlies in a row are green, or a red one has a cause outside the repository written down.

### Step 2 · The harness regression of 2026-11-29 (1 to 2 builder-days)

Find why a replica's start or stop on a runner costs about 2 s more since `7df934834`. Bisect locally first with `debkeys` (median
0.59 → 2.41 s), then the window `fe490c883..7df934834` (migration 00165, `internal/app`, `internal/limits`, `internal/webui/shared`);
if the local times did not move, the cause is on the runners and is named to the owner. Then measure what is inside the remaining
per-test cost of a replica and cut it, as Q-ARCH-580 to Q-ARCH-582 did for an installation.

**Then decide the case runner** (one installation per area, its cases as subtests): after the fix it saves about 0.3 to 0.5 s per test
[I]. It is built only for areas whose cases share nothing and only if the new per-test floor makes it worth more than its constraints
(shared stub modes, warm caches, unscoped counts of `audit_event` or `job`). The decision is recorded in the spec.

**Done when** the shards' green max falls back by the regression's size (about 400 s each) and the case runner is decided.

### Step 3 · The kit move: what the formats' areas repeat (about 18 builder-days, packages in parallel)

Each package removes integration tests whose behaviour is already shown once, or adds the kit check that shows it once for every
format and then removes the twins. A package lands alone; its builder reads each test against its cover before it deletes it (the
researches' tables are in the scratch notes of 2026-12-09 and are redone per package, not trusted).

| # | Package | Areas | Kit change | s per push [V/I] | s a new format no longer adds |
|---|---|---|---|---:|---:|
| 3.1 | npm local and virtual removals (33 tests and the Valkey-off leg of `TestR_NPM_010`) | npm | none | 118 | |
| 3.2 | NuGet removals (21 tests) | nuget | none | 94 | |
| 3.3 | npm remote removals (9 tests, 4 subtests of `TestR_REPO_041`) | npm | none | 65 | |
| 3.4 | OCI removals (20 tests) and five `ocilocal` data-port tests onto the replica-less environment | registry, ocivirtual, ociremote, ocilocal | none | 55 | |
| 3.5 | Debian: the virtual repeats, a `ready()` that does not wait for the interval, the local repeats, the crafted inputs into `inspectDeb`, `Packages.xz` by hash into e2e `TestDebLocal`, the key test's self-signature nearer the Date rule | debvirtual, deblocal, debremote | `inspectDeb` gets three crafted inputs | about 300 | |
| 3.6 | Ansible removals (24 tests) | ansible* | none | 65 | |
| 3.7 | Small moves: six unit cases, three metric assertions into unit tests, npm's `VerifyAnnouncedDigests` pinned | npm, nuget | none | 38 | |
| 3.8 | Check 13 holds the route's action (the protocol rows of five action maps) | npm, nuget, oci, deblocal, ansiblelocal | check 13 + a fixture list of extra actions | 84 | 7 to 10 |
| 3.9 | Check 9: a removal without a request, and `LocalDocument`'s revision after each change case | npm, nuget, oci, ansible, deb | check 9 extended | 45 | 3 |
| 3.10 | A "write refusals" check: a refused `Claim`, a refused or unavailable shadow check, in the format's shape | npm, ocivirtual, debvirtual, deblocal, ansible* | new check | 42 | 5 |
| 3.11 | A "version plan" check: what a download ahead or a mirror pass stores for a version, the probe hand-off | npm, nuget, ociremote, debremote, ansibleremote, mirror | new check + one shared queue case | 25 to 50 | 15 |
| 3.12 | The rest of the kit gaps: lost content (check 17), `onlyAllowed` without an upstream request (check 23), a member that cannot be asked (check 5), exposure, ownership and auto-claim | npm, nuget, ociremote, ansibleremote | checks 5, 17, 23 extended, one new | 45 | 5 |
| 3.13 | Shared areas as tables: one purger and replay table in `backup`, the importer's runner cases, the mirror's engine repeats, Debian's `querybudget` rows in the shared installation, the vulnerability block in check 17 | backup, importer, mirror, querybudget, vulnblock | check 17 extended | 30 | 50 |

Two items decided by the rules, for their packages:
- `TestR_DEB_026` (49 s, a delay bound over 70,000 paragraphs) and one mode of `TestR_DEB_010_DelayBound` run in the nightly only:
  size and tail latency are what they test, and tail-latency gates are the nightly's (P-13).
- NuGet's `semver2_test.go` (22 s) tests a path for rows that release 0.9.0 stored. Pre-alpha keeps no data migration path
  ([CLAUDE.md](../../../CLAUDE.md)): the read path and its tests go, unless the builder finds it is an applied SQL migration, which stays
  (rule 9).

Also in step 3: the checks table of [formats.md](../../developer/formats.md#conformance-kit) names checks 11, 16, 22, 23 and 24
too.

**Done when** the packages have landed and a new format's integration areas hold only what its protocol does differently.

### Step 4 · CI that grows by a rule (about 5 builder-days, one builder on the workflows)

| # | What | Decision to record |
|---|---|---|
| 4.1 | Integration shards: a second cut rule beyond the area-name suffixes (the suffix rule puts a format's areas in a, c and d and cannot cut further), and a test that a format's areas carry the suffixes | Q-ARCH-565 revised |
| 4.2 | UI renders: a fixed budget of screens per format (setup, settings, package, version: about ten pairs) on every push, the rest of a format's screens when its paths or `web/` change, every screen in the nightly; a sixth leg now, as Q-ARCH-1071's 30-min rule already asks | Q-ARCH-1063 row 5 rewritten (its "60 of 75" is stale since Q-ARCH-1071) |
| 4.3 | The per-format journeys of `access-long` (npm, NuGet, Debian, Ansible) into their format's own leg, as `ansible-docs` already is | |
| 4.4 | Nightly lanes: formats' sets assigned to lanes by a rule with a test, `latency` and `vuln-perf` not waiting for every format's set, and a night budget: the night ends inside the owner's window (rules.md §4) | Q-ARCH-545 revisited |
| 4.5 | The docs screenshots: one `setup-<id>` pair per format inside the 6 MiB cap, or the cap raised with its reason | R-UI-276 |
| 4.6 | The rule written down: shared sets keep npm and NuGet as their carriers; a new format's vulnerability, curation or Bastion case goes into its own set | |
| 4.7 | A dispatch, a branch's first push or a failing `e2e-legs.sh` runs every leg (25 at 25 formats): fail-open runs npm and warns instead | |

Named to the owner, not built here: the self-hosted pool is full with one push; its size is his runners' configuration.

**Done when** every limit of the table above has a rule that grows it with the formats, a test holds the rule, and today's numbers
leave room for at least eight average formats before the next cut.

### Step 5 · A new format is a repeatable phase (about 7 builder-days)

| # | What |
|---|---|
| 5.1 | One template for a format's e2e leg: a reusable workflow or composite action for `release.yml` and `performance.yml`, one generic format block in `deploy/dev/e2e.sh`, one shared package for the test upstreams' common parts (`throttle.go`, `inflight.go`) |
| 5.2 | The hand lists derived from the format registry, or held by a failing test: `e2eFormats` and `FORMATS` of `e2e-legs.sh` (today a forgotten format has no leg and nothing fails), the client-image lists of `caches_test.go:140` and `clientimages_test.go:308`, the needs of `coverage-evidence` and `vuln-perf`, unique edge ports, the snippet-ID format list, the silent row tables (`TestR_CUR_006`, `TestR_AUTHZ_005`, `TestR_UI_052`, backup), `FORMAT_CLIENTS` and the other web lists with silent defaults |
| 5.3 | The format ID `go` (F6): the generic name pattern of `e2e-legs.sh` matches 4,616 of 5,363 files under `internal/` and `cmd/`; an explicit path list for it and a test that a format's pattern matches only its own files |
| 5.4 | One "How to add a format" checklist: [formats.md](../../developer/formats.md#how-to-add-a-format), the second list in `repositories.md:258-276` and `e2e.md:403-411` merged into one, every step marked derived or guarded; the stale lines fixed (`formats.md` step 6, the `api/openapi.yaml` comment that calls the enums generated, `e2e.md`'s `needs`) |
| 5.5 | The budget of a format written down per tier (unit, kit, integration seconds, e2e leg minutes, render pairs, docs-shot bytes, nightly set minutes), so that each format phase says what it costs (CLAUDE.md, "Say what it costs") |

**Done when** a format added from the checklist misses no step without a test failing, and its leg is one call of the template.

### Step 6 · The global work still open (planned beside steps 2 to 5)

| # | What | Plan |
|---|---|---|
| 6.1 | W99-S, the package split of the Bastion binary (closes H-473): `hack/w99-movedecl` first, then the four moves, the archtest entries, the doc links | [w99-plan.md](w99-plan.md), M to L; it rewrites imports across the tree, so it lands at a quiet point, alone |
| 6.2 | R-CI-024, grants derived from the job's subject (`triggering_user`, `service_accounts`, `groups_from_claim`) | not planned yet: a planner first; only what his rules do not answer goes to the owner |

### Step 7 · Plan and the open items that a new format would copy (1 builder-day)

- [FULL.md](../FULL.md) statuses brought up to date: block C's items built 2026-12-06/07 and the part of M12 that T-24 built still read ⚪.
- Before formats, because each new format's page or screen would copy the gap: the manual's examples that put a token on the command
  line ([open.md](../open.md#2--open-work-not-started)), and the vulnerability coverage line that says "N not covered" without the reason.
- Everything else of [open.md](../open.md) sections 2 to 4 is not a precondition of a new format and keeps its place there.

## The gate

New formats start when every line holds; the development agent checks it line by line and reports it to the owner.

| # | Condition | Shown by |
|---|---|---|
| G1 | `main` green on three pushes in a row, the nightly on two nights in a row, or a red leg's cause outside the repository written down | the run ids |
| G2 | The harness regression fixed or its cause named outside the repository; the case runner decided | the shards' times, the decision block |
| G3 | Packages 3.1 to 3.13 landed | the commits |
| G4 | Every limit of [the table](#why-what-one-more-format-costs-today) has a rule held by a test and room for eight formats | step 4's decisions and a Test and Release run |
| G5 | The onboarding checklist complete, every step derived or guarded, the leg template in use by at least one existing format | step 5's tests |
| G6 | W99-S and R-CI-024 landed | the commits |
| G7 | FULL.md and open.md current | the files |

## After the gate: what block L brings first

Not part of the gate, written here so that it is not a surprise: block L's first format, Hugging Face (L1), needs platform work its
own phase plans first ([llm-models.md](../llm-models.md) section 6.6, against the spec of 2026-11-27, not re-checked): model files of tens of
GB against `storage.upload.max_size` (10 GiB) and the spool (50 GiB per replica); weights above 1 GiB that the malware scan cannot
split (`unscannable`), where the meaningful check is a scan of pickle imports; signed links that expire during a long download; range
and resume for every client.

## Not verified

- Every number comes from one green run and three nightlies; the per-test classifications marked [I] in the researches were read at
  header level only and are re-read by each package's builder.
- The cause of the 2026-11-29 regression.
- The projection to 25 formats assumes new formats cost the mean of the five with a client.
</content>
</invoke>
