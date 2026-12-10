# Format readiness · the work before the next formats, and its gate

> **State (2026-12-10, 03:00):** open. Done: step 0 (this machine reached the pins only at 15:15, below), step 2 (Q-ARCH-1083,
> Q-ARCH-1084), step 3 (the kit move, packages 3.1 to 3.13: the seconds each saved are in [test-cost.md](../../developer/test-cost.md)
> sections 8 to 22, a new format no longer adds its download-ahead, ownership, rule and refusal cases), step 4 (48324172976 ran the
> journeys in the format legs, green), step 5 (5.1: every format's leg calls one workflow `e2e-leg.yml` and the test upstreams share
> `test/stubkit`, Q-ARCH-1097, Q-ARCH-1098; 5.2: every step of the format checklist is derived, held by a test that names the file, or
> unheld with its reason, Q-ARCH-1099), 6.2 (R-CI-024 landed whole) and step 7 (the last of it H-2892: an ecosystem the installation
> does not import, and image scanning that is off, are not covered in the report and at the gate alike, Q-VULN-344). Open: step 1's
> proof, three green pushes in a row and two green nightlies in a row. The count started again with the push that carries the claim
> tester's render mock (48408451589, v0.240.0, was red in UI layout part 3: the mock lacked `claimGroups`, which R-CI-024 made part of
> every answer, a cause in the repository); 48421914305 (v0.241.0) is its first green push, 48451818771 (`de8625c42`, v0.242.0) was red
> in UI layout parts 1 to 3 (three docs shots stale after text changes, a cause in the repository), so the count starts again with
> the push that brings the fresh shots. The nightly 48331244665 (`5df1cd1ed`) was
> red in two legs: `e2e (drain-load-e)` (R-HA-059: p99 7.0 s from the first eviction, more than twice the warm-up's 556 ms) ran
> beside four kind legs of Test and Release, the host's CPU pressure at 86.9 % at 19:32:30 inside the drain window, a cause outside
> the repository ([e2e.md](../../developer/e2e.md#reading-a-stall)); `e2e (npm-ha)` (R-HA-057: degraded cleared 16.1 s after Valkey
> returned, bound 15 s) had no kind leg beside it in the fault window, a cause in the repository: the readiness check now runs when
> the Valkey client recovers, and the test reads both ends from the processes' own lines (R-HA-057, landed 2026-12-10); the next
> nightly shows it. 6.1 (W99-S) is built and in work again: its rewrite tool meets code landed since (36 hand edits, an import
> cycle through `httpserver/caller`), so it is applied anew on the current base and then lands alone. New formats start only
> when [the gate](#the-gate) holds, item by item (the owner, 2026-12-08: "Wir verschieben die neuen Formate definitiv wenn die
> vorgelagerten Arbeite nicht korrekt aufgearbeitet sind." — [rules.md](../rules.md#7--pace-nights-and-plan-upkeep)). A step that
> lands is deleted here in the same commit, as in [open.md](../open.md).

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
  without a replica stayed at 0.10 s). Cause and fix: Q-ARCH-1083, done (the shards' times in test-cost.md section 15).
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

Order: W99-S, the last item of step 6, lands alone at a quiet moment, re-applied by its tool on the main of that moment. At most four
builders ([rules.md](../rules.md#2--hard-rules), rule 10).

### Step 0 · The development machine on the pins — done 2026-12-09

The owner's MacBook took Docker, Buildx 0.38.1, Node.js 26.14.0, kubectl 1.37.3, Helm 4.3.3, the amd64 emulation, `web/` and the
browsers, bash 5, trivy, k6, yq, shellcheck ([workstation.md](../../developer/workstation.md)); the pins followed (`85c91df31`,
`e457d5959`, `23727fa38`). This machine still ran Node.js 26.13.0, kubectl 1.37.2, Helm 4.3.2 and Docker Desktop's Buildx 0.28
until a landing gate's `make versions-check` named them on 2026-12-09 at 15:15; Homebrew's packages were upgraded then, and
Buildx comes from Homebrew's `docker-buildx` through `cliPluginsExtraDirs`, because Docker Desktop puts its own back into
`~/.docker/cli-plugins` when it updates.

### Step 1 · A green base — fixes landed 2026-12-09, the proof open

Landed: the shot `search-open` (`06c7661f1`, after `91e5d4264` committed an older render); `e2e (bastion-long)` counted per fixed
clock minute (`e5854ef5f`); `e2e (ci-ha)` waits for every packages replica (`e239921c9`); `e2e (drain-roles)`'s documents' bound at
least 1 s (`d426b18f8`, Q-HA-542); `tools/neighbours` prints the host's pressure peak for `e2e (ha-faults)` (`68e9d6cf0`);
`TestR_LIM_028` waits on the job its 409 names (`f22f8d09a`); the wall-clock bounds of `internal/cluster` and R-BAS-140 wait for
states (`87291e6d9`, `be0bcaa58`); `fetch.sh` without GNU `timeout` (`22140f970`).

**Done when** three pushes in a row and two nightlies in a row are green, counted from the push that carries these commits, or a
red one has a cause outside the repository written down.

### Step 6 · The global work still open (planned beside steps 2 to 5)

| # | What | Plan |
|---|---|---|
| 6.1 | W99-S, the package split of the Bastion binary (closes H-473): `hack/w99-movedecl` first, then the four moves, the archtest entries, the doc links | [w99-plan.md](w99-plan.md), M to L; it rewrites imports across the tree, so it lands at a quiet point, alone |

## The gate

New formats start when every line holds; the development agent checks it line by line and reports it to the owner.

| # | Condition | Shown by |
|---|---|---|
| G1 | `main` green on three pushes in a row, the nightly on two nights in a row, or a red leg's cause outside the repository written down | the run ids |
| G2 | The harness regression fixed or its cause named outside the repository; the case runner decided | the shards' times, the decision block |
| G3 | Packages 3.1 to 3.13 landed | the commits |
| G4 | Every limit of [the table](#why-what-one-more-format-costs-today) has a rule held by a test and room for eight formats | step 4's decisions and a Test and Release run |
| G5 | The onboarding checklist complete, every step derived or guarded, the leg template in use by at least one existing format | step 5's tests |
| G6 | W99-S landed (R-CI-024 landed on 2026-12-09) | the commits |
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
- The projection to 25 formats assumes new formats cost the mean of the five with a client.
</content>
</invoke>
