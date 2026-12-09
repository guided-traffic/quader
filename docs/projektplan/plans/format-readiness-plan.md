# Format readiness · the work before the next formats, and its gate

> **State (2026-12-09, 16:00):** open. Step 0 is done (this machine reached the pins only at 15:15, below); step 2 is done
> (Q-ARCH-1083, Q-ARCH-1084); the fixes of step 1 landed, their proof in CI waits for the coverage job: it ran into its timeout on a
> 403 MB unit profile until the profiles were merged where they are written (2026-12-09, `internal/tools/covermerge`); step 3's packages 3.1 to 3.9 landed, 3.10 is in work from
> `5df1cd1ed`, 3.11 to 3.13 are open; step 4's rows landed, their proof is the format legs' first run of their journeys
> (48324172976); step 5 is open but 5.3, 5.4 and 5.5; 6.2's P1 and P2 landed; of step 7 the stale spec status lines and the
> manual's token examples are corrected, the coverage line is open. New formats start only when [the gate](#the-gate) holds, item by item (the
> owner, 2026-12-08: "Wir verschieben die neuen Formate definitiv wenn die vorgelagerten Arbeite nicht korrekt aufgearbeitet sind." —
> [rules.md](../rules.md#7--pace-nights-and-plan-upkeep)). A step that lands is deleted here in the same commit, as in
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

Order: step 1 first (a red base hides every other result); steps 2, 3 and 6 run beside each other; step 4 after step 2 has landed
(its measurements decide the numbers); step 5 after step 4's workflow changes (both edit `release.yml` and `performance.yml`, so one
builder owns the workflows at a time). At most four builders ([rules.md](../rules.md#2--hard-rules), rule 10).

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

### Step 3 · The kit move: what the formats' areas repeat (about 18 builder-days, packages in parallel)

Landed, seconds per push derived from the CI times of 48059287629 [I]:
- 3.1 (`fa73bffb5`): 29 npm tests and the Valkey-off run of `TestR_NPM_010`, about 104 s on shard a.
- 3.2: 28 NuGet tests, and NuGet's background reclassification of 0.9.0's rows with its two tests
  (Go code, no applied SQL migration, so the pre-alpha rule removed it), about 110 s on shard a.
- 3.5: Debian's repeats to unit cases, the e2e set `deb` and the nightly (`TestR_DEB_026` and `DelayBound`'s Valkey-stopped
  mode under `QUADER_PERF_GATE`), `debvirtual`'s `ready()` through `POST …/reindex`, the imported key bound 55 s before the
  database time: about 79 s on shard a, 11 on c, 233 on d.
- 3.4: 20 OCI tests and the closed-door block of `TestR_OCI_017`; four `ocilocal` data-port tests on the replica-less `oci`
  environment; the integrity event and both spellings of a blocked Docker Hub name got their cover first: about 10 s on a, 5 on b,
  33 on c, 6 on d.
- 3.6: 19 Ansible tests (the import task's failure event moved into the kept list test): about 24 s on a, 5 on c, 20 on d.
- 3.3 and 3.7 (`7d2692cfe` to `5df1cd1ed`): 14 npm remote tests and four subtests of `TestR_REPO_041`, NuGet's 502 case (now one
  `PrepareFill` refusal in `proxy`), the README and upload-token tests of `ansibleremote` and `ansiblevirtual` (now unit tests),
  three `test/ocistub` modes and its quota endpoint; three 2.2 s sleeps gone: about 55 s on a, 1 on c, 1 on d (from 48287923701).
- 3.8 and 3.9 (`331de3970`): check 13 holds every route to its action and to the refusal of a refused decision; check 9 replays a
  removal without a request and reads `LocalDocument`'s revision. The action maps of npm and NuGet went whole, those of OCI, Debian
  and Ansible down to the rows no kit case reaches: about 15 s on a, 0.5 on b. Check 9 replaced no twin: the removal tests read
  `items.version_id` links and audit rows the kit's store does not have.

Each package removes integration tests whose behaviour is already shown once, or adds the kit check that shows it once for every
format and then removes the twins. A package lands alone; its builder reads each test against its cover before it deletes it (the
researches' tables are in the scratch notes of 2026-12-09 and are redone per package, not trusted).

| # | Package | Areas | Kit change | s per push [V/I] | s a new format no longer adds |
|---|---|---|---|---:|---:|
| 3.10 | A "write refusals" check: a refused `Claim`, a refused or unavailable shadow check, in the format's shape | npm, ocivirtual, debvirtual, deblocal, ansible* | new check | 42 | 5 |
| 3.11 | A "version plan" check: what a download ahead or a mirror pass stores for a version, the probe hand-off; the shared queue case takes the `"level":"section"` path, then `ansibleremote`'s `TestR_CUR_010_ASubSectionIsPreviewed…` goes (3.6) | npm, nuget, ociremote, debremote, ansibleremote, mirror | new check + one shared queue case | 25 to 50 | 15 |
| 3.12 | The rest of the kit gaps: lost content (check 17), `onlyAllowed` without an upstream request (check 23, with 3.1's stub count 0 for a tarball a range rule refuses and 3.2's blocked NuGet ID that asks no upstream, then `nuget/remote_test.go`'s `ABlockingRuleKeeps…` goes), a member that cannot be asked (check 5), exposure (with 3.1's virtual/remote document filter on an endpoint with rules; then `npm/exposure_virtual_test.go:19` goes), ownership and auto-claim; from 3.8: kit cases for OCI's upload session and blob delete, Ansible's import task and npm's `unpublish.tarball` (check 13 then reaches them and the OCI action map shrinks), the route-action pins of NuGet's and Ansible's `routes_test` (check 13 holds them), NuGet's `path_patterns_test.go` read against check 13; from 3.7: `test/nugetstub`'s `OmitResources`, which no test sets | npm, nuget, ociremote, ansibleremote | checks 5, 17, 23 extended, one new | 45 | 5 |
| 3.13 | Shared areas as tables: one purger and replay table in `backup`, the importer's runner cases, the mirror's engine repeats, Debian's `querybudget` rows in the shared installation, the vulnerability block in check 17 | backup, importer, mirror, querybudget, vulnblock | check 17 extended | 30 | 50 |

Also in step 3: the checks table of [formats.md](../../developer/formats.md#conformance-kit) names checks 11, 16, 22, 23 and 24
too.

**Done when** the packages have landed and a new format's integration areas hold only what its protocol does differently.

### Step 4 · CI that grows by a rule (about 5 builder-days, one builder on the workflows)

Every row landed: 4.1 and 4.4 to 4.7 before, and on 2026-12-09 4.3 (`d94668e2b`, `8c74c7e54`: the per-format journeys of
`access-long` run in their format's own leg, Q-ARCH-1095) and 4.2 (`9332b8c05`: a push renders each format's budget of screens and
the whole of the formats it changed, every screen in the nightly, Q-ARCH-1096).

Named to the owner, not built here: the self-hosted pool is full with one push; its size is his runners' configuration.

**Done when** every limit of the table above has a rule that grows it with the formats, a test holds the rule, and today's numbers
leave room for at least eight average formats before the next cut.

### Step 5 · A new format is a repeatable phase (about 7 builder-days)

| # | What |
|---|---|
| 5.1 | One template for a format's e2e leg: a reusable workflow or composite action for `release.yml` and `performance.yml`, one generic format block in `deploy/dev/e2e.sh`, one shared package for the test upstreams' common parts (`throttle.go`, `inflight.go`) |
| 5.2 | The hand lists derived from the format registry, or held by a failing test: every **Not held** of [How to add a format](../../developer/formats.md#how-to-add-a-format), which marks each step since 2026-12-09. Held since that day: `e2eFormats` and `FORMATS` of `e2e-legs.sh` by `TestEveryRegisteredFormatHasAnE2ELeg`, the client-image lists read from `client-images.sh`, `coverage-evidence` needing every leg, a format's own files starting only its leg, the nightly's lanes, the web's per-format lists, typed by the generated format enum so that `ng build` fails for a format they do not name (step 9), and the conformance kit and its fuzz target of Match in every format's tests (step 6). Open: the unit tests of the probes and of `CleanupProtector` (step 2), the error-shape constant (step 8). The integration areas stay unheld (a format is tested at the cheapest tier that shows a behaviour; generic and clamav have no area of their own), and so do the tables of the documents. The edge ports need not differ (Q-ARCH-277) |

**Done when** a format added from the checklist misses no step without a test failing, and its leg is one call of the template.

### Step 6 · The global work still open (planned beside steps 2 to 5)

| # | What | Plan |
|---|---|---|
| 6.1 | W99-S, the package split of the Bastion binary (closes H-473): `hack/w99-movedecl` first, then the four moves, the archtest entries, the doc links | [w99-plan.md](w99-plan.md), M to L; it rewrites imports across the tree, so it lands at a quiet point, alone |
| 6.2 | R-CI-024, grants derived from the job's subject (`triggering_user`, `service_accounts`, `groups_from_claim`) | [r-ci-024-plan.md](r-ci-024-plan.md): P1 and P2 landed, P3 and P4 open |

### Step 7 · Plan and the open items that a new format would copy (1 builder-day)

- Before formats, because each new format's screen would copy the gap: the vulnerability coverage line that says "N not covered"
  without the reason ([open.md](../open.md#2--open-work-not-started)).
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
- The projection to 25 formats assumes new formats cost the mean of the five with a client.
</content>
</invoke>
