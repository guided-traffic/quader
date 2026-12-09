# Format readiness · the work before the next formats, and its gate

> **State (2026-12-09):** open. Step 0 is done; the fixes of steps 1 and 2 landed, their proof in CI is open; step 3's packages
> 3.1, 3.2, 3.4, 3.5 and 3.6 landed, 3.3 and 3.7 to 3.13 are open; 6.2 is planned; steps 4, 5 and 7 are open. New formats start only when [the gate](#the-gate) holds, item by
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
  without a replica stayed at 0.10 s). Cause and fix: step 2.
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
`e457d5959`, `23727fa38`).

### Step 1 · A green base — fixes landed 2026-12-09, the proof open

Landed: the shot `search-open` (`06c7661f1`, after `91e5d4264` committed an older render); `e2e (bastion-long)` counted per fixed
clock minute (`e5854ef5f`); `e2e (ci-ha)` waits for every packages replica (`e239921c9`); `e2e (drain-roles)`'s documents' bound at
least 1 s (`d426b18f8`, Q-HA-542); `tools/neighbours` prints the host's pressure peak for `e2e (ha-faults)` (`68e9d6cf0`);
`TestR_LIM_028` waits on the job its 409 names (`f22f8d09a`); the wall-clock bounds of `internal/cluster` and R-BAS-140 wait for
states (`87291e6d9`, `be0bcaa58`); `fetch.sh` without GNU `timeout` (`22140f970`).

**Done when** three pushes in a row and two nightlies in a row are green, counted from the push that carries these commits, or a
red one has a cause outside the repository written down.

### Step 2 · The harness regression of 2026-11-29 — fixed 2026-12-09, the CI numbers and the case runner open

Cause [V]: since `c398d5aae` every harness replica published the documentation's pictures into its new installation's store before
it turned ready, 120 pictures at the end. `81caddb1d` keeps them out of the harness (Q-ARCH-1083; locally `debkeys` 0.70 → 0.28 s
per test). Open:
- the shards' times of the push that carries `81caddb1d` (Test and Release 48266648520 [V]): a 30.1 min, b 21.6, d 25.9,
  against 40.3 / 30.3 / 38.7 in 48059287629 and 31.5 / 32.0 / 37.0 in 48101138318; c was red (two flakes, open.md §3) and
  runs again. One run: the next pushes confirm it;
- then **the case runner** (one installation per area, its cases as subtests), decided on those numbers and recorded in the spec. It
  is built only for areas whose cases share nothing and only if the new per-test floor makes it worth more than its constraints
  (shared stub modes, warm caches, unscoped counts of `audit_event` or `job`). The local estimate after the fix is about 550
  runner-s per push in all [I]; the recommendation is not to build it now.

**Done when** the shards' green max falls back by the regression's size and the case runner is decided.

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

Each package removes integration tests whose behaviour is already shown once, or adds the kit check that shows it once for every
format and then removes the twins. A package lands alone; its builder reads each test against its cover before it deletes it (the
researches' tables are in the scratch notes of 2026-12-09 and are redone per package, not trusted).

| # | Package | Areas | Kit change | s per push [V/I] | s a new format no longer adds |
|---|---|---|---|---:|---:|
| 3.3 | npm remote removals (9 tests, 4 subtests of `TestR_REPO_041`) | npm | none | 65 | |
| 3.7 | Small moves: six unit cases, three metric assertions into unit tests, npm's `VerifyAnnouncedDigests` pinned; from 3.1: the virtual conflicts metric into `handlers_remote_test.go:299` (then `npm/virtual_test.go:158` goes), unit tests of `checkedPath`/`samePackage` in `api/v1` and of `ExposureService.Check` on a package path (then `npm/path_patterns_test.go:77` and `npm/exposure_paths_test.go:18` go), `GET /api/v1/formats` listing a settings schema, `npm-notice` after a connection reset; from 3.2: a proxy-tier case of a document `PrepareFill` refuses (not stored, the next fetch fresh), then `nuget/remote_test.go`'s `AnUpstreamWithoutPackageContentAnswers502OnTheFirstFetch` goes; from 3.6: unit tests of the upstream README's HTML branch (`upstream_readme_api.go:82`, the sanitizer) and of a virtual repository's upload token (`upload_tokens_api.go:85-110`), then `ansibleremote`'s `TestR_CUR_028_ACollectionsReadme…` and `ansiblevirtual`'s `TestR_ANS_061_TheScreensUploadThroughAVirtualRepository…` go; from 3.4: the `test/ocistub` modes no test uses any more (WrongType, Schema1, PullQuota, KindBase/BulkTags), if the e2e image does not need them | npm, nuget | none | 38 + 14 | |
| 3.8 | Check 13 holds the route's action (the protocol rows of five action maps); with `ansiblelocal`'s `TestR_AUTHZ_007_AnsibleActionMap` (3.6) | npm, nuget, oci, deblocal, ansiblelocal | check 13 + a fixture list of extra actions | 84 | 7 to 10 |
| 3.9 | Check 9: a removal without a request, and `LocalDocument`'s revision after each change case | npm, nuget, oci, ansible, deb | check 9 extended | 45 | 3 |
| 3.10 | A "write refusals" check: a refused `Claim`, a refused or unavailable shadow check, in the format's shape | npm, ocivirtual, debvirtual, deblocal, ansible* | new check | 42 | 5 |
| 3.11 | A "version plan" check: what a download ahead or a mirror pass stores for a version, the probe hand-off; the shared queue case takes the `"level":"section"` path, then `ansibleremote`'s `TestR_CUR_010_ASubSectionIsPreviewed…` goes (3.6) | npm, nuget, ociremote, debremote, ansibleremote, mirror | new check + one shared queue case | 25 to 50 | 15 |
| 3.12 | The rest of the kit gaps: lost content (check 17), `onlyAllowed` without an upstream request (check 23, with 3.1's stub count 0 for a tarball a range rule refuses and 3.2's blocked NuGet ID that asks no upstream, then `nuget/remote_test.go`'s `ABlockingRuleKeeps…` goes), a member that cannot be asked (check 5), exposure (with 3.1's virtual/remote document filter on an endpoint with rules; then `npm/exposure_virtual_test.go:19` goes), ownership and auto-claim | npm, nuget, ociremote, ansibleremote | checks 5, 17, 23 extended, one new | 45 | 5 |
| 3.13 | Shared areas as tables: one purger and replay table in `backup`, the importer's runner cases, the mirror's engine repeats, Debian's `querybudget` rows in the shared installation, the vulnerability block in check 17 | backup, importer, mirror, querybudget, vulnblock | check 17 extended | 30 | 50 |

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
| 6.2 | R-CI-024, grants derived from the job's subject (`triggering_user`, `service_accounts`, `groups_from_claim`) | [r-ci-024-plan.md](r-ci-024-plan.md): P1 to P4, about 9 builder-days, no question for the owner |

### Step 7 · Plan and the open items that a new format would copy (1 builder-day)

- The spec pages' status lines that still call built requirements open: `storage.md` l.3-4 (R-STOR-029's thresholds),
  `api-and-ui.md` l.3-7 (R-API-026's properties, R-API-046), `ci-federation.md` l.6 (R-CI-027 for GitHub),
  `developer/built-features.md` l.115-117 (found 2026-12-09 when [FULL.md](../FULL.md) block C was brought up to date).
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
- The projection to 25 formats assumes new formats cost the mean of the five with a client.
</content>
</invoke>
