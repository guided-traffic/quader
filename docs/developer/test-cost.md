# What a format costs in CI today

Measured on 2026-11-20 on two pushes to `main` and one full nightly, as the first step of making the test suite fit about twenty more formats ([CLAUDE.md](../../CLAUDE.md), "Tests stay runnable"). It is a measurement, not a test: it was run once, its numbers stand here, and nothing keeps them current. Nothing was started, re-run or changed for it. The scripts and the raw downloads that produced the numbers were working files and are not kept in the repository; a name in backticks such as `cats.py` or `data/e2e_tests.csv` names one of them, and [section 1](#1-method-repeatable) gives the method to repeat the measurement. "I" in the text is the development agent that measured.

Marks used throughout. **[V]** read directly from a job record, a `go test -json` stream, a Playwright `results.json` or a log. **[I]** computed from [V] values by a stated rule. **[J]** a judgement; the text says what was read to decide it.

## 0. The result in short

All figures are runner minutes (the wall clock of each job, summed) unless stated.

* **Push (run 2, 44693590111, commit 4913688f):** 396.0 runner min in 51.7 min wall [V]. Run 1 (44646960056): 384.9 min in 46.9 min wall [V]. Of run 2: ten e2e legs 172.6, three integration shards 113.3, UI layout 32.7, unit tests 12.3, the other 21 jobs 65.3.
* **Nightly (44625277245, dispatch of all legs):** 682.9 runner min in 299.2 min wall [V]; 25 e2e legs 658.1 [V], plus the four platform-matrix jobs 4.9, the image job 4.0, Latency 9.1 and the vulnerability perf job 6.8 (section 2.2).
* **55 % of every push's e2e minutes are not test bodies** [I]: of the 172.6 e2e min in run 2, 65.9 are set-up steps, 26.6 are `make e2e` outside the listed tests (cluster profile switch, client pods, test upstreams; inferred as step time minus the sum of the top-level tests), 2.7 are teardown and uploads = 95.1 min (unrounded). In the nightly it is 240.6 of 658.1 min (36.6 %). Bringing up the kind cluster and the dev profile alone (`make dev-up`) is 154 to 186 s per leg: 25.8 min per push in 9 legs, 67.5 min per nightly in 25 legs [V].
* **A format costs, per push, 21.2 to 38.0 runner min today** (run 2; mean of the five with a client 28.6, of all six 23.9), and, per nightly, 0 to 99.1 min (mean of six 24.6). Of the 28.6 push minutes of the mean format, 12.6 are infra, 8.7 repeated and only 7.2 client (tables in section 4).
* **The cost does not stay constant:** with the five-format mean a push at 25 formats is about 939 runner min (now 396.0) and the nightly about 1244 (now 682.9); integration shard b, where a new package lands, passes its 45-minute job timeout with the first additional average format (40.9 min now, +6.0 min per format) [I]. Since then the shards are cut by a rule on the area's name, three by Q-ARCH-544 and four by Q-ARCH-565, from the package times of [section 8](#8-integration-shards-on-2026-11-21-run-44948103795).

## 1. Method (repeatable)

1. Run lists and artifact lists: `gh api repos/guided-traffic/quader/actions/runs/<id>/jobs --paginate`, `.../runs/<id>/artifacts --paginate`, `.../runs/<id>` (files `data/jobs_<id>.json`, `art_<id>.json`, `run_<id>.json`). A job's runner minutes are `completed_at - started_at` of the job; a step's are the same on the step; summed over all non-skipped jobs they reproduce the owner's 384 (run 1: 384.9) and 682 (nightly: 682.9) [V]. Queue time (`created_at` to `started_at`) is not counted in runner minutes and is reported separately.
2. Reports: `gh run download <id> -R guided-traffic/quader -p 'test-*' -p 'e2e-*report*' -p 'e2e-report-*' -p 'ui-layout-report*' -p 'oci-conformance-junit' -D artifacts/<id>` (nightly: `e2e-*report*`, `test-performance`, `vuln-perf`); Playwright `results.json` from `e2e-playwright-access-long` and `e2e-vuln-playwright-vuln` of run 2. Nothing had expired. The Go reports are parsed for the `pass`/`fail`/`skip` event of every test (`Elapsed`), top-level tests and their direct subtests (`gotests.py`, `pkgs.py`).
3. Step classes (`split.py`, `cats.py`): **tests** = steps `make e2e SET=...`, `make test*`, `Render every screen...`, `make oci-conformance`, `make s3-conformance`, `make chart-test`, `make web-test`, perf runs; **teardown** = `make dev-down`, `make integration-down`, cluster-state, every `Upload ...`, `Post ...`, `Complete job`; **infra** = every other step plus the seconds between steps (checkout, Go, Buildx, tool pins, disk free, Playwright install, `make dev-up`, `make integration-up`, image loads, client image build/load).
4. Inside the e2e step: step time minus the sum of the top-level test times is the **`make e2e` outside the tests** (`gap`, [I]: `deploy/dev/e2e.sh` builds the driver, starts client pods and test upstreams; `TestMain` switches the profile). Per top-level test, **seconds outside its subtests** = test time minus the sum of its direct subtests, only where the subtests do not overlap [I]; for format tests I read this as set-up inside the test (seeding, waiting for an index to merge), which I confirmed by reading `TestDebVirtual` (`test/e2e/deb_virtual_test.go`, fixture, uploads, a `waitFor` of up to 5 min on the merged index, then four 1-2 s client subtests); for platform tests the remainder can also be real test work, so it is not used as infra there.
5. Classes of a test (**[J]**, rule): **client** = the test's pass condition is a behaviour of one format's own client or content, named by that format's requirement ids (`R-NPM-*`, `R-NUGET-*`, `R-OCI-*`, `R-DEB-*`, `R-ANS-*`, `R-LIM-020` "what the client shows at a refusal"); **repeated** = the pass condition is a format-independent requirement (`R-REPO-*`, `R-ARCH-*`, `R-EP-*`, `R-AUTHZ-*`, `R-HA-*`, the mirror, virtual, replica, drain, failover, pod-crash scenarios), driven by a format's client or as load; **infra** = a smoke test of the client pods; **once** = a platform feature with no format's client as subject, and no copy elsewhere (not a format cost). Each test row carries the note on which the call rests; the rules are in `classify.py`. The format-contract kit (`internal/formats/formattest/kit.go`, checks 1 to 16 incl. merge, authz paths, admission) exists for every format at the unit tier; that is the evidence that e2e virtual and authz cases of a format are the same behaviour.
6. Integration tests (1,645 top-level tests): classes by test name (`integ.py`, [J]): a test whose name carries a generic requirement (`R_AUTHZ`, `R_ARCH`, `R_HA`, `R_STOR`, `R_EP`, `R_BAK`, `R_API`, `Q_REPO`, replica/valkey/switchover/drain words) is repeated, `R_REPO` without a format word is repeated, every other test of a format's package is client. Packages that are not a format's (api, backup, ci, coordination, mirror, proxy, repository, vuln*, bastion* ...) are format-independent and counted once without a per-test call; mirror and proxy contain some format tests (for example `R_ANS_021`), which is not separated (see section 7).
7. Files: `data/e2e_tests.csv` (every top-level e2e test of the three runs with class, owner, note), `data/integration_tests_run2.csv` (every top-level integration test of run 2), `data/format_cost.json`, `data/cats_*.csv`, `data/split_*.csv`.

## 2. What was measured, and what a leg is

| run | id | event / workflow | commit | start (UTC) | wall | result |
|---|---|---|---|---|---:|---|
| run 1 | 44646960056 | push, Test and Release | 072f4949 feat: a client that asks a virtual repository about a version starts its download at the remote member that serves it | 2026-11-20 00:34:35 | 46.9 min | success |
| run 2 | 44693590111 | push, Test and Release | 4913688f docs: the manual says what npm, dotnet, docker, podman, apt-get and ansible-galaxy show when a download limit refuses them | 2026-11-20 07:15:13 | 51.7 min | success |
| nightly | 44625277245 | workflow_dispatch, HA and Performance (all legs) | 2621e9e9 test: the render seed is no longer refused by the write limit on a new database | 2026-11-19 22:05:50 | 299.2 min | failure (e2e backup, npm-ha-soak, drain-load-pooler; the point-in-time step of backup failed too) |

* **Run 2 is "today".** It contains the per-format download-limit cases (`TestNPMLimits`, `TestNuGetLimits`, `TestOCILimits` x3, `TestOCIProbe`, `TestDebLimits`, `TestAnsibleLimits`; the commit that added them is 4913688f, `git log -- test/e2e/npm_limits_test.go`); run 1 does not. Run 1 also ran while the nightly dispatch still held one or two large runners (nightly legs `drain-load-pooler` 00:20 to 00:45, `ha-pooler` 00:35 to 00:59 and `nuget-ha` 00:59 to 01:29 UTC, from the job start times), which is the likely reason that `e2e (npm)` waited 895 s for a runner in run 1 [V: the queue time; I: the cause]. Large-runner legs may be slower in run 1 for the same reason (not measured).
* **A push runs the format legs that its change touches, but both pushes touched everything.** `e2e-oci`, `e2e-deb`, `e2e-ansible`, `e2e-bastion` and `e2e-vuln` start with a step "Does the change touch ...?" (path list in `.github/workflows/release.yml`; `deploy/dev/e2e.sh`, `internal/mirror/`, `internal/httpserver/`, `deploy/helm/quader/` are on every format's list). In both runs oci, deb, ansible and vuln ran ("the change touches ...: the suite runs" in the job logs 135994995908, 136146450866, 136146450889, 136146450821, 135994996089, 136146451003); `e2e (bastion)` did not and still cost 130 s of runner (117 s "Free disk space" on a GitHub-hosted runner) [V]. `e2e-npm`, `e2e-nuget` and `e2e-ci` have no such step and run on every push [V: workflow]. So the push totals below are the cost of a push that touches shared code, not of one that touches a single format [I].
* **Runner classes [V]:** push run 2: large (6 jobs: npm, oci, deb, ansible, push, access-long; 114.9 min), GitHub-hosted ubuntu-24.04 (ci, nuget, bastion, vuln; 57.6 min), self-hosted (26 jobs; 223.5 min). Nightly: large 19 jobs 445.3 min, GitHub-hosted 12 jobs 233.6 min, self-hosted 1 job 4.0 min. A runner minute is not priced here; the three classes differ.
* **Nightly lanes [V: comment block in `.github/workflows/performance.yml`, Q-ARCH-431; I: the sums]:** at most three large legs are active at once. Lane 1: npm-ha, ha-suite, ha-faults, ha-pooler, nuget-ha, drain-load-b, -c, -e, cold-crash = 243.8 min of legs; lane 2: drain-roles, failover, npm-ha-soak, edge, drain-load-pooler = 133.2 min; lane 3: vuln-pooler, backup, oci-long = 52.4 min. The nightly's wall clock (299.2 min) is lane 1 plus queue and the image job (the first lane-1 leg started 16.8 min after the run). The GitHub-hosted legs (alerts 43.8, bastion 39.5, bastion-long 54.2, upgrade 20.6, vuln 17.9, vuln-long 36.1, ci-ha 16.2) run outside the lanes.
* **The nightly measured is a dispatch of all legs.** A scheduled run skips its legs when a dispatch of all legs ended less than 12 hours before (workflow header); `upgrade-release` is left out of the schedule and took 16 s here [V].

<details>
<summary>Every job of the three runs, and where the set-up time of a leg goes (sections 2.1 to 2.3)</summary>

### 2.1 Every job, push runs (seconds; infra / tests / teardown by the step classes of section 1)

| job | runner | run 1: job id | s | infra | tests | teardown | run 2: job id | s | infra | tests | teardown |
|---|---|---|---:|---:|---:|---:|---|---:|---:|---:|---:|
| integration (shard b) | self-hosted | 135992223831 | 2463 | 175 | 2266 | 22 | 136144955342 | 2454 | 185 | 2246 | 23 |
| integration (shard c) | self-hosted | 135992223760 | 2282 | 168 | 2092 | 22 | 136144955308 | 2256 | 187 | 2047 | 22 |
| integration (shard a) | self-hosted | 135992223606 | 2150 | 184 | 1948 | 18 | 136144955369 | 2087 | 182 | 1887 | 18 |
| UI layout checks | self-hosted | 135992223308 | 2116 | 234 | 1868 | 14 | 136144955185 | 1961 | 215 | 1733 | 13 |
| e2e (access-long) | large | 135994996094 | 1553 | 349 | 1190 | 14 | 136146450946 | 1655 | 458 | 1182 | 15 |
| e2e (npm) | large | 135994996091 | 1382 | 289 | 1078 | 15 | 136146450843 | 1428 | 324 | 1087 | 17 |
| e2e (nuget) | gh-hosted | 135994996032 | 1243 | 493 | 718 | 32 | 136146450846 | 1341 | 419 | 898 | 24 |
| e2e (vuln) | gh-hosted | 135994996089 | 1086 | 508 | 545 | 33 | 136146451003 | 1160 | 500 | 633 | 27 |
| e2e (push) | large | 135994996151 | 1150 | 325 | 814 | 11 | 136146450879 | 1148 | 319 | 817 | 12 |
| e2e (ansible) | large | 135994995997 | 821 | 446 | 361 | 14 | 136146450889 | 964 | 567 | 382 | 15 |
| e2e (oci) | large | 135994995908 | 801 | 343 | 443 | 15 | 136146450866 | 961 | 454 | 493 | 14 |
| e2e (ci) | gh-hosted | 135994996065 | 735 | 457 | 269 | 9 | 136146450841 | 827 | 427 | 376 | 24 |
| e2e (deb) | large | 135994995998 | 765 | 364 | 386 | 15 | 136146450821 | 739 | 354 | 373 | 12 |
| unit tests | self-hosted | 135992223595 | 829 | 136 | 665 | 28 | 136144954997 | 737 | 128 | 575 | 34 |
| Combined Coverage Report | self-hosted | 136010308667 | 116 | 112 | 0 | 4 | 136161371063 | 508 | 504 | 0 | 4 |
| chart | self-hosted | 135992223940 | 360 | 97 | 259 | 4 | 136144955294 | 372 | 141 | 228 | 3 |
| Container Scan (Trivy, built image) | self-hosted | 135992223631 | 259 | 246 | 0 | 13 | 136144955424 | 340 | 328 | 0 | 12 |
| web (Angular) | self-hosted | 135992223807 | 356 | 292 | 60 | 4 | 136144955462 | 261 | 213 | 45 | 3 |
| Code Linting | self-hosted | 135992223774 | 251 | 251 | 0 | 0 | 136144954948 | 235 | 235 | 0 | 0 |
| image (host architecture, no push) | self-hosted | 135992223783 | 310 | 287 | 0 | 23 | 136144955256 | 209 | 188 | 0 | 21 |
| S3 conformance | self-hosted | 135992223680 | 169 | 129 | 38 | 2 | 136144955179 | 204 | 166 | 35 | 3 |
| versions | self-hosted | 135992223008 | 283 | 282 | 0 | 1 | 136144954723 | 197 | 197 | 0 | 0 |
| Malware Scan (source code) | self-hosted | 135992223813 | 205 | 203 | 0 | 2 | 136144954886 | 187 | 185 | 0 | 2 |
| generate | self-hosted | 135992223778 | 128 | 127 | 0 | 1 | 136144955106 | 186 | 185 | 0 | 1 |
| GoSec Security Scan | self-hosted | 135992223654 | 318 | 317 | 0 | 1 | 136144954859 | 185 | 184 | 0 | 1 |
| coverage evidence (implemented.txt) | self-hosted | 136011512369 | 98 | 95 | 0 | 3 | 136161371210 | 177 | 173 | 0 | 4 |
| build without Node.js | self-hosted | 135992223611 | 108 | 107 | 0 | 1 | 136144955007 | 169 | 168 | 0 | 1 |
| Vulnerability Check | self-hosted | 135992223684 | 133 | 133 | 0 | 0 | 136144955071 | 142 | 142 | 0 | 0 |
| e2e (bastion) | gh-hosted | 135994996062 | 130 | 130 | 0 | 0 | 136146450996 | 130 | 130 | 0 | 0 |
| coverage generator (links and rules) | self-hosted | 135992223773 | 140 | 139 | 0 | 1 | 136144955463 | 128 | 128 | 0 | 0 |
| Cyclomatic Complexity | self-hosted | 135992224015 | 69 | 68 | 0 | 1 | 136144954974 | 124 | 123 | 0 | 1 |
| Release Tooling | self-hosted | 135992223648 | 93 | 70 | 22 | 1 | 136144955295 | 100 | 81 | 18 | 1 |
| workflow files (actionlint) | self-hosted | 135992224474 | 29 | 28 | 0 | 1 | 136144955613 | 66 | 66 | 0 | 0 |
| nuget vectors | self-hosted | 135992223863 | 66 | 66 | 0 | 0 | 136144955074 | 45 | 45 | 0 | 0 |
| Semantic Release | self-hosted | 135998502449 | 57 | 56 | 0 | 1 | 136149946672 | 43 | 42 | 0 | 1 |
| SBOM generator (pinned syft, test image) | self-hosted | 135992223693 | 41 | 40 | 0 | 1 | 136144955253 | 39 | 38 | 0 | 1 |
| fuzz nuget ${{ matrix.fuzz }} (30 min) | self-hosted | 135992225698 | skipped |  |  |  | 136144957013 | skipped |  |  |  |
| compatibility with the latest release | self-hosted | 135992226392 | skipped |  |  |  | 136144956882 | skipped |  |  |  |
| fuzz npm ${{ matrix.target }} (30 min) | self-hosted | 135992225362 | skipped |  |  |  | 136144956903 | skipped |  |  |  |
| **total** | | | **23095** (384.9 min) | 7746 | 15022 | 327 | | **23765** (396.1 min) | 8381 | 15055 | 329 |

### 2.2 Every job, nightly 44625277245

| job | runner | job id | result | s | infra | tests | teardown |
|---|---|---|---|---:|---:|---:|---:|
| e2e (bastion-long) | gh-hosted | 135919761300 | success | 3255 | 572 | 2648 | 35 |
| e2e (npm-ha) | large | 135919761224 | success | 2954 | 285 | 2653 | 16 |
| e2e (alerts) | gh-hosted | 135919761082 | success | 2628 | 318 | 2295 | 15 |
| e2e (npm-ha-soak) | large | 135949011795 | failure | 2480 | 253 | 2183 | 44 |
| e2e (bastion) | gh-hosted | 135919761110 | success | 2367 | 848 | 1509 | 10 |
| e2e (vuln-long) | gh-hosted | 135919761228 | success | 2169 | 568 | 1567 | 34 |
| e2e (ha-suite) | large | 135919761235 | success | 2140 | 277 | 1849 | 14 |
| e2e (ha-faults) | large | 135919761455 | success | 1951 | 306 | 1621 | 24 |
| e2e (edge) | large | 135970439080 | success | 1787 | 386 | 1384 | 17 |
| e2e (nuget-ha) | large | 136002849245 | success | 1765 | 312 | 1433 | 20 |
| e2e (drain-load-pooler) | large | 135984872568 | failure | 1517 | 524 | 963 | 30 |
| e2e (backup) | large | 135939762897 | failure | 1475 | 267 | 1182 | 26 |
| e2e (ha-pooler) | large | 135919761302 | success | 1450 | 437 | 999 | 14 |
| e2e (drain-load-c) | large | 136002849235 | success | 1258 | 305 | 936 | 17 |
| e2e (drain-load-e) | large | 136002849145 | success | 1248 | 294 | 927 | 27 |
| e2e (drain-roles) | large | 135919761337 | success | 1242 | 260 | 956 | 26 |
| e2e (upgrade) | gh-hosted | 135919761134 | success | 1239 | 781 | 445 | 13 |
| e2e (drain-load-b) | large | 136002849158 | success | 1235 | 302 | 916 | 17 |
| e2e (vuln) | gh-hosted | 135919761372 | success | 1075 | 619 | 442 | 14 |
| e2e (ci-ha) | gh-hosted | 135919761343 | success | 975 | 437 | 529 | 9 |
| e2e (failover) | large | 135919761310 | success | 963 | 322 | 629 | 12 |
| e2e (vuln-pooler) | large | 135919761262 | success | 846 | 442 | 391 | 13 |
| e2e (oci-long) | large | 135952612111 | success | 821 | 349 | 458 | 14 |
| e2e (cold-crash) | large | 136002849164 | success | 630 | 327 | 290 | 13 |
| Latency | large | 136046183602 | success | 548 | 82 | 452 | 14 |
| Vulnerability scanning performance | large | 136049926697 | success | 408 | 79 | 315 | 14 |
| Quader image for the kind legs | self-hosted | 135917312289 | success | 240 | 222 | 0 | 18 |
| Platform matrix (k8s-max-helm3) | gh-hosted | 135917312460 | success | 77 | 30 | 46 | 1 |
| Platform matrix (k8s-min-helm4) | gh-hosted | 135917312618 | success | 74 | 28 | 45 | 1 |
| Platform matrix (k8s-max-helm4) | gh-hosted | 135917312527 | success | 73 | 21 | 51 | 1 |
| Platform matrix (k8s-min-helm3) | gh-hosted | 135917312708 | success | 70 | 20 | 49 | 1 |
| e2e (upgrade-release) | gh-hosted | 135919761207 | success | 16 | 16 | 0 | 0 |
| **total** | | | | **40976** (682.9 min) | 10289 | 30163 | 524 |

### 2.3 Where the infra of the kind legs and shards goes (seconds; step classes of `cats.py`)

The column "test step" is the whole `make e2e` / `make test-integration` / render step, including the `make e2e` overhead outside the listed tests.


**Run 2 (44693590111): kind legs, integration shards, UI layout**

| job | id | wall s | dev-up | kind, helm, charts | Quader image load | client images | Node + Playwright | free disk | integ. stack | checkout, Go, Buildx | other | test step | teardown, uploads |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| UI layout checks | 136144955185 | 1961 | 0 | 0 | 0 | 0 | 110 | 0 | 0 | 91 | 14 | 1733 | 13 |
| integration (shard c) | 136144955308 | 2256 | 0 | 0 | 0 | 0 | 0 | 0 | 55 | 126 | 6 | 2047 | 22 |
| integration (shard b) | 136144955342 | 2454 | 0 | 0 | 0 | 0 | 0 | 0 | 64 | 114 | 7 | 2246 | 23 |
| integration (shard a) | 136144955369 | 2087 | 0 | 0 | 0 | 0 | 0 | 0 | 58 | 118 | 6 | 1887 | 18 |
| e2e (deb) | 136146450821 | 739 | 173 | 19 | 13 | 82 | 0 | 0 | 0 | 61 | 6 | 373 | 12 |
| e2e (ci) | 136146450841 | 827 | 186 | 3 | 4 | 146 | 0 | 55 | 0 | 30 | 3 | 376 | 24 |
| e2e (npm) | 136146450843 | 1428 | 154 | 22 | 14 | 63 | 0 | 0 | 0 | 65 | 6 | 1087 | 17 |
| e2e (nuget) | 136146450846 | 1341 | 178 | 5 | 4 | 107 | 0 | 101 | 0 | 21 | 3 | 898 | 24 |
| e2e (oci) | 136146450866 | 961 | 165 | 9 | 112 | 90 | 0 | 0 | 0 | 72 | 6 | 493 | 14 |
| e2e (push) | 136146450879 | 1148 | 174 | 8 | 67 | 0 | 0 | 0 | 0 | 64 | 6 | 817 | 12 |
| e2e (ansible) | 136146450889 | 964 | 161 | 14 | 109 | 72 | 128 | 0 | 0 | 77 | 6 | 382 | 15 |
| e2e (access-long) | 136146450946 | 1655 | 173 | 26 | 84 | 0 | 110 | 0 | 0 | 58 | 7 | 1182 | 15 |
| e2e (bastion) | 136146450996 | 130 | 0 | 0 | 0 | 0 | 0 | 116 | 0 | 12 | 2 | 0 | 0 |
| e2e (vuln) | 136146451003 | 1160 | 185 | 7 | 7 | 154 | 44 | 57 | 0 | 41 | 5 | 633 | 27 |
| **sum** | | **19111** | **1549** | **113** | **414** | **714** | **392** | **329** | **177** | **950** | **83** | **14154** | **236** |

**Run 1 (44646960056): the same**

| job | id | wall s | dev-up | kind, helm, charts | Quader image load | client images | Node + Playwright | free disk | integ. stack | checkout, Go, Buildx | other | test step | teardown, uploads |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| UI layout checks | 135992223308 | 2116 | 0 | 0 | 0 | 0 | 142 | 0 | 1 | 67 | 24 | 1868 | 14 |
| integration (shard a) | 135992223606 | 2150 | 0 | 0 | 0 | 0 | 0 | 0 | 58 | 120 | 6 | 1948 | 18 |
| integration (shard c) | 135992223760 | 2282 | 0 | 0 | 0 | 0 | 0 | 0 | 47 | 116 | 5 | 2092 | 22 |
| integration (shard b) | 135992223831 | 2463 | 0 | 0 | 0 | 0 | 0 | 0 | 46 | 124 | 5 | 2266 | 22 |
| e2e (oci) | 135994995908 | 801 | 183 | 11 | 16 | 69 | 0 | 0 | 0 | 58 | 6 | 443 | 15 |
| e2e (ansible) | 135994995997 | 821 | 151 | 9 | 21 | 72 | 120 | 0 | 0 | 67 | 6 | 361 | 14 |
| e2e (deb) | 135994995998 | 765 | 168 | 8 | 40 | 70 | 0 | 0 | 0 | 67 | 11 | 386 | 15 |
| e2e (nuget) | 135994996032 | 1243 | 183 | 8 | 7 | 141 | 0 | 108 | 0 | 42 | 4 | 718 | 32 |
| e2e (bastion) | 135994996062 | 130 | 0 | 0 | 0 | 0 | 0 | 117 | 0 | 10 | 3 | 0 | 0 |
| e2e (ci) | 135994996065 | 735 | 167 | 8 | 16 | 124 | 0 | 96 | 0 | 41 | 5 | 269 | 9 |
| e2e (vuln) | 135994996089 | 1086 | 176 | 6 | 4 | 167 | 44 | 70 | 0 | 38 | 3 | 545 | 33 |
| e2e (npm) | 135994996091 | 1382 | 156 | 22 | 14 | 47 | 0 | 0 | 0 | 44 | 6 | 1078 | 15 |
| e2e (access-long) | 135994996094 | 1553 | 163 | 9 | 19 | 0 | 97 | 0 | 0 | 54 | 7 | 1190 | 14 |
| e2e (push) | 135994996151 | 1150 | 163 | 11 | 66 | 0 | 0 | 0 | 0 | 79 | 6 | 814 | 11 |
| **sum** | | **18677** | **1510** | **92** | **203** | **690** | **403** | **391** | **152** | **927** | **97** | **13978** | **234** |

**Nightly (44625277245): kind legs, platform matrix, perf legs**

| job | id | wall s | dev-up | kind, helm, charts | Quader image load | client images | Node + Playwright | free disk | integ. stack | checkout, Go, Buildx | other | test step | teardown, uploads |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Platform matrix (k8s-max-helm3) | 135917312460 | 77 | 0 | 6 | 0 | 0 | 0 | 0 | 0 | 17 | 7 | 46 | 1 |
| Platform matrix (k8s-max-helm4) | 135917312527 | 73 | 0 | 3 | 0 | 0 | 0 | 0 | 0 | 12 | 6 | 51 | 1 |
| Platform matrix (k8s-min-helm4) | 135917312618 | 74 | 0 | 5 | 0 | 0 | 0 | 0 | 0 | 17 | 6 | 45 | 1 |
| Platform matrix (k8s-min-helm3) | 135917312708 | 70 | 0 | 2 | 0 | 0 | 0 | 0 | 0 | 13 | 5 | 49 | 1 |
| e2e (alerts) | 135919761082 | 2628 | 182 | 8 | 4 | 0 | 0 | 97 | 0 | 25 | 2 | 2295 | 15 |
| e2e (bastion) | 135919761110 | 2367 | 159 | 8 | 7 | 48 | 411 | 166 | 0 | 44 | 5 | 1509 | 10 |
| e2e (upgrade) | 135919761134 | 1239 | 165 | 8 | 7 | 48 | 235 | 124 | 0 | 52 | 142 | 445 | 13 |
| e2e (upgrade-release) | 135919761207 | 16 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 13 | 3 | 0 | 0 |
| e2e (npm-ha) | 135919761224 | 2954 | 184 | 9 | 15 | 22 | 0 | 0 | 0 | 50 | 5 | 2653 | 16 |
| e2e (vuln-long) | 135919761228 | 2169 | 204 | 4 | 5 | 69 | 96 | 142 | 0 | 44 | 4 | 1567 | 34 |
| e2e (ha-suite) | 135919761235 | 2140 | 166 | 8 | 15 | 18 | 0 | 0 | 0 | 63 | 7 | 1849 | 14 |
| e2e (vuln-pooler) | 135919761262 | 846 | 184 | 13 | 17 | 164 | 0 | 0 | 0 | 59 | 5 | 391 | 13 |
| e2e (bastion-long) | 135919761300 | 3255 | 202 | 6 | 9 | 73 | 83 | 154 | 0 | 40 | 5 | 2648 | 35 |
| e2e (ha-pooler) | 135919761302 | 1450 | 158 | 19 | 115 | 32 | 0 | 0 | 0 | 107 | 6 | 999 | 14 |
| e2e (failover) | 135919761310 | 963 | 210 | 11 | 17 | 30 | 0 | 0 | 0 | 47 | 7 | 629 | 12 |
| e2e (drain-roles) | 135919761337 | 1242 | 150 | 9 | 17 | 18 | 0 | 0 | 0 | 60 | 6 | 956 | 26 |
| e2e (ci-ha) | 135919761343 | 975 | 171 | 7 | 9 | 97 | 0 | 112 | 0 | 36 | 5 | 529 | 9 |
| e2e (vuln) | 135919761372 | 1075 | 155 | 7 | 8 | 51 | 243 | 110 | 0 | 41 | 4 | 442 | 14 |
| e2e (ha-faults) | 135919761455 | 1951 | 163 | 9 | 17 | 25 | 0 | 0 | 0 | 85 | 7 | 1621 | 24 |
| e2e (backup) | 135939762897 | 1475 | 175 | 8 | 15 | 17 | 0 | 0 | 0 | 46 | 6 | 1182 | 26 |
| e2e (npm-ha-soak) | 135949011795 | 2480 | 149 | 9 | 15 | 22 | 0 | 0 | 0 | 52 | 6 | 2183 | 44 |
| e2e (oci-long) | 135952612111 | 821 | 157 | 9 | 15 | 110 | 0 | 0 | 0 | 53 | 5 | 458 | 14 |
| e2e (edge) | 135970439080 | 1787 | 164 | 12 | 24 | 112 | 0 | 0 | 0 | 65 | 9 | 1384 | 17 |
| e2e (drain-load-pooler) | 135984872568 | 1517 | 186 | 9 | 108 | 112 | 0 | 0 | 0 | 103 | 6 | 963 | 30 |
| e2e (drain-load-e) | 136002849145 | 1248 | 150 | 8 | 14 | 74 | 0 | 0 | 0 | 43 | 5 | 927 | 27 |
| e2e (drain-load-b) | 136002849158 | 1235 | 153 | 8 | 14 | 74 | 0 | 0 | 0 | 46 | 7 | 916 | 17 |
| e2e (cold-crash) | 136002849164 | 630 | 168 | 7 | 16 | 77 | 0 | 0 | 0 | 53 | 6 | 290 | 13 |
| e2e (drain-load-c) | 136002849235 | 1258 | 147 | 8 | 16 | 84 | 0 | 0 | 0 | 44 | 6 | 936 | 17 |
| e2e (nuget-ha) | 136002849245 | 1765 | 151 | 9 | 15 | 78 | 0 | 0 | 0 | 53 | 6 | 1433 | 20 |
| Latency | 136046183602 | 548 | 0 | 0 | 0 | 0 | 0 | 0 | 39 | 38 | 5 | 452 | 14 |
| Vulnerability scanning performance | 136049926697 | 408 | 0 | 0 | 0 | 0 | 0 | 0 | 38 | 36 | 5 | 315 | 14 |
| **sum** | | **40736** | **4053** | **229** | **514** | **1455** | **1068** | **905** | **77** | **1457** | **309** | **30163** | **506** |

Reading, run 2 [I]: of the 318.5 runner min of the 14 jobs in the first table, 235.9 are the test step and 82.6 are not (dev-up 25.8, checkout/Go/Buildx 15.8, client images 11.9, Quader image load 6.9, Node/Playwright 6.5, free disk 5.5, integration stacks 3.0, kind/helm/charts 1.9, other 1.4, teardown 3.9). The three integration shards bring up their stack in 46 to 64 s each; with Go set-up and module download each shard has 182 to 187 s of non-test steps (9.2 min per push in total, 8 % of the shards' 113.3 min).

</details>

## 3. Per test

<details>
<summary>Every test of the e2e legs, the integration shards and the nightly legs (sections 3.1 to 3.7)</summary>


Seconds are the `Elapsed` of the test event in the `go test -json` stream [V]; "seconds outside its subtests" is [I] (section 1, item 4); owner and class are [J] with the note shown. A top-level test with parallel subtests (the npm client matrix) shows its wall time, not the sum of its rows. Subtests of the large tests are in `data/e2e_tests.csv` only for the direct-children sum; the biggest subtests are named where they matter in the notes below.

### 3.1 e2e legs of a push (run 2 first, run 1 for comparison)


#### e2e (npm): run 2 job 136146450843 (1428 s), run 1 job 135994996091 (1382 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestNPMMirror_R-REPO_055_ClientsFirst | 358.9 | 391.2 | npm | repeated | 59.8 | R-REPO-055/059 generic mirror machinery with npm clients |
| TestNPMReplicas | 191.9 | 174.9 | npm | repeated | 0.0 | R-REPO/R-ARCH/R-EP/R-AUTHZ behaviour driven by the npm client |
| TestNPMCollapse | 128.1 | 132.4 | npm | repeated | 0.0 | R-REPO/R-ARCH/R-EP/R-AUTHZ behaviour driven by the npm client |
| TestNPMUpstream | 84.3 | 85.5 | npm | repeated | 0.0 | R-REPO/R-ARCH/R-EP/R-AUTHZ behaviour driven by the npm client |
| TestNPMEndpoint | 79.5 | 73.0 | npm | repeated | 45.1 | R-REPO/R-ARCH/R-EP/R-AUTHZ behaviour driven by the npm client |
| TestNPMMatrix | 48.1 | 47.8 | npm | client | 0.0 | eight real client versions (npm 10-12, pnpm 10-12, yarn 1/4) |
| TestNPMLimits_R-LIM_020_WhatNpmShowsAtARefusal | 17.0 | - | npm | client | 0.0 | what npm prints at a refusal |
| TestNPMProjectPartner | 14.7 | 14.7 | npm | repeated | 5.9 | R-REPO/R-ARCH/R-EP/R-AUTHZ behaviour driven by the npm client |
| TestNPMMirror_R-REPO_059_RestoreWithTheUpstreamStopped | 13.1 | 12.7 | npm | repeated | 0.0 | R-REPO-055/059 generic mirror machinery with npm clients |
| TestNPMExternalUser_R-AUTHZ_030 | 7.6 | 8.1 | npm | repeated | 4.9 | R-REPO/R-ARCH/R-EP/R-AUTHZ behaviour driven by the npm client |
| TestNPMVisibility_R-AUTHZ_034 | 5.7 | 5.6 | npm | repeated | 2.1 | R-REPO/R-ARCH/R-EP/R-AUTHZ behaviour driven by the npm client |
| TestNPMClients | 4.2 | 3.3 | npm | infra | 0.0 | smoke test of the client pods |

Run 2 split of the 1428 s: set-up steps 324, `make e2e` outside the listed tests 134 (inferred: step time minus the sum of the top-level tests), teardown and uploads 17, test classes client 65 / repeated 766 / infra-test 4 / once 0, in-test set-up 118.

Added since: `TestNPMSignatures_R_SIG_028_…`, about 3 s of the leg ([section 42](#42-what-a-local-provenances-npm-audit-signatures-adds-to-npms-leg-py-21-2026-12-13)).

#### e2e (nuget): run 2 job 136146450846 (1341 s), run 1 job 135994996032 (1243 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestNuGetMirror_R-REPO_055_ClientsFirst | 126.6 | 110.8 | nuget | repeated | 0.0 | generic behaviour driven by dotnet |
| TestNuGetCollapse | 69.3 | 53.7 | nuget | repeated | 45.7 | generic behaviour driven by dotnet |
| TestNuGetPushRetry | 54.8 | 34.1 | nuget | client | 0.0 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetEndpoint | 43.2 | 31.2 | nuget | repeated | 25.6 | generic behaviour driven by dotnet |
| TestNuGetProjectPartner | 40.3 | 32.7 | nuget | repeated | 11.5 | generic behaviour driven by dotnet |
| TestNuGetPush | 36.1 | 28.1 | nuget | client | 0.1 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetLimits_R-LIM_020_WhatDotnetShowsAtARefusal | 35.0 | - | nuget | client | 0.0 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetUnlistRelistDelete | 34.1 | 25.0 | nuget | client | 8.7 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetVirtual | 32.9 | 22.6 | nuget | repeated | 1.1 | generic behaviour driven by dotnet |
| TestNuGetRestore | 31.3 | 23.0 | nuget | client | 12.5 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetVisibility_R-AUTHZ_034 | 29.2 | 21.7 | nuget | repeated | 13.5 | generic behaviour driven by dotnet |
| TestNuGetRemote | 25.9 | 19.7 | nuget | client | 1.5 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetExe | 16.7 | 12.5 | nuget | client | 3.4 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetClients | 15.2 | 14.5 | nuget | client | 0.0 | dotnet / nuget.exe behaviour (R-NUGET-*) |
| TestNuGetReplicas | 11.0 | 7.9 | nuget | repeated | 10.5 | generic behaviour driven by dotnet |
| TestNuGetMirror_R-REPO_059_RestoreWithTheUpstreamStopped | 9.1 | 4.3 | nuget | repeated | 0.0 | generic behaviour driven by dotnet |
| TestNuGetSearchClaimTiming | 1.9 | 1.2 | nuget | client | 0.0 | dotnet / nuget.exe behaviour (R-NUGET-*) |

Run 2 split of the 1341 s: set-up steps 419, `make e2e` outside the listed tests 285 (inferred: step time minus the sum of the top-level tests), teardown and uploads 24, test classes client 225 / repeated 254 / infra-test 0 / once 0, in-test set-up 134.

#### e2e (oci): run 2 job 136146450866 (961 s), run 1 job 135994995908 (801 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestOCIMirror_R-REPO_055_APassRunsWhileClientsPull | 174.3 | 175.8 | oci | repeated | 0.0 | generic mirror/virtual machinery driven by docker/podman |
| TestOCIEngineMirror | 41.4 | 48.8 | oci | client | 40.6 | docker/podman/buildx/kubelet behaviour |
| TestOCILimits_R-LIM_020_WhatDockerAndPodmanShowAtARefusal | 21.3 | - | oci | client | 0.0 | docker/podman/buildx/kubelet behaviour |
| TestOCILocal | 20.6 | 21.6 | oci | client | 0.0 | docker/podman/buildx/kubelet behaviour |
| TestOCILimits_R_API_016_APushOfManyTinyLayersMeetsTheWriteClass | 18.2 | - | oci | client | 0.0 | docker/podman/buildx/kubelet behaviour |
| TestOCILimits_F161_SignInsAndPullsFromOneAddressMeetNoAnonymousBudget | 16.9 | - | oci | client | 0.0 | docker/podman/buildx/kubelet behaviour |
| TestOCIRemote | 12.2 | 11.5 | oci | client | 3.3 | docker/podman/buildx/kubelet behaviour |
| TestOCIVirtual | 10.1 | 9.9 | oci | repeated | 2.5 | generic mirror/virtual machinery driven by docker/podman |
| TestOCISnippets | 7.5 | 8.0 | oci | client | 0.0 | docker/podman/buildx/kubelet behaviour |
| TestOCIKubernetes | 6.1 | 6.2 | oci | client | 2.7 | docker/podman/buildx/kubelet behaviour |
| TestOCIRemoteMirror | 5.7 | 5.8 | oci | repeated | 2.6 | generic mirror/virtual machinery driven by docker/podman |
| TestOCIProbe_R-REPO_065_ManifestInspectThroughAVirtualRepositoryDownloadsTheImage | 2.0 | - | oci | client | 0.0 | docker/podman/buildx/kubelet behaviour |
| TestOCIClients | 1.3 | 1.3 | oci | infra | 0.0 | smoke test of the client pods |

Run 2 split of the 961 s: set-up steps 454, `make e2e` outside the listed tests 155 (inferred: step time minus the sum of the top-level tests), teardown and uploads 14, test classes client 100 / repeated 185 / infra-test 1 / once 0, in-test set-up 52.

Added after the measurement (OC-5, 2026-12-13): `TestOCI_R_OCI_060_HelmPushesAndInstallsAChartThroughAVirtualRepository`, class client,
1.91 and 2.29 s in two runs on a local kind cluster after the set's fixture, which `TestOCIKubernetes` paid before it (80.5 and 87.0 s)
[V]. Of the 1.91 s: the three repositories of `upstreamRepos` and the test's key 0.76, `helm registry login` and the first push 0.55, the
signed push 0.30, the manifest's read and `helm install --dry-run=client --verify` 0.30 [V]. Data: archives of 339 and 341 bytes and a
`.prov` of 597 bytes. No client image (the leg installs helm). `e2e (oci)` gains about 2 s, on a push that changes OCI's own paths and in the
nightly's `format-oci`; no other leg gains anything, and with 25 formats it stays one case of the set `oci` [I].

#### e2e (deb): run 2 job 136146450821 (739 s), run 1 job 135994995998 (765 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestDebVirtual | 76.1 | 78.3 | deb | repeated | 64.5 | visibility / mirror / virtual machinery driven by apt |
| TestDebLimits_R-LIM_020_WhatAptShowsAtARefusal | 68.1 | - | deb | client | 45.6 | apt on four distro images, signing, by-hash, rotation |
| TestDebRotation | 60.7 | 67.8 | deb | client | 0.0 | apt on four distro images, signing, by-hash, rotation |
| TestDebLocal | 41.2 | 90.7 | deb | client | 0.8 | apt on four distro images, signing, by-hash, rotation |
| TestDebMirror | 7.7 | 8.0 | deb | repeated | 2.7 | visibility / mirror / virtual machinery driven by apt |
| TestDebAnonymous | 7.0 | 9.9 | deb | repeated | 1.9 | visibility / mirror / virtual machinery driven by apt |
| TestDebRemote | 5.9 | 6.8 | deb | client | 0.4 | apt on four distro images, signing, by-hash, rotation |
| TestDebFlatRoot | 1.9 | 1.9 | deb | client | 0.4 | apt on four distro images, signing, by-hash, rotation |
| TestAPTClients | 1.3 | 1.7 | deb | infra | 0.0 | smoke test of the client pods |

Run 2 split of the 739 s: set-up steps 354, `make e2e` outside the listed tests 103 (inferred: step time minus the sum of the top-level tests), teardown and uploads 12, test classes client 131 / repeated 22 / infra-test 1 / once 0, in-test set-up 116.

#### e2e (ansible): run 2 job 136146450889 (964 s), run 1 job 135994995997 (821 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestAnsibleAuth | 75.7 | 68.6 | ansible | client | 48.5 | ansible-galaxy core 2.17 and 2.21 |
| TestAnsibleLocal | 52.0 | 53.6 | ansible | client | 0.4 | ansible-galaxy core 2.17 and 2.21 |
| TestAnsibleVirtual | 28.5 | 28.0 | ansible | repeated | 5.7 | generic mirror/virtual machinery driven by ansible-galaxy |
| TestAnsibleDocsJourney | 25.9 | 27.3 | ansible | client | 0.0 | collection documentation read from the archive, UI journeys unique to this format |
| TestAnsibleLimits_R-LIM_020_WhatAnsibleGalaxyShowsAtARefusal | 22.3 | - | ansible | client | 0.0 | ansible-galaxy core 2.17 and 2.21 |
| TestAnsibleDocsRemoteScreens | 14.7 | 15.2 | ansible | client | 2.0 | collection documentation read from the archive, UI journeys unique to this format |
| TestAnsibleRemote | 11.7 | 11.4 | ansible | client | 0.5 | ansible-galaxy core 2.17 and 2.21 |
| TestAnsibleMirror | 10.6 | 10.6 | ansible | repeated | 2.6 | generic mirror/virtual machinery driven by ansible-galaxy |
| TestAnsibleSnippets | 8.5 | 7.9 | ansible | client | 0.4 | ansible-galaxy core 2.17 and 2.21 |
| TestAnsibleDocsLocal | 7.2 | 6.9 | ansible | client | 7.0 | collection documentation read from the archive, UI journeys unique to this format |
| TestAnsibleDocsVirtual | 7.0 | 7.3 | ansible | client | 6.9 | collection documentation read from the archive, UI journeys unique to this format |
| TestAnsibleDigest | 6.9 | 6.9 | ansible | client | 0.2 | ansible-galaxy core 2.17 and 2.21 |
| TestAnsibleDocsWiki_R-ANS_046 | 5.5 | 5.0 | ansible | client | 3.5 | collection documentation read from the archive, UI journeys unique to this format |
| TestAnsibleClients | 3.4 | 3.5 | ansible | infra | 0.0 | smoke test of the client pods |
| TestAnsibleDocsRemote | 2.4 | 2.4 | ansible | client | 2.3 | collection documentation read from the archive, UI journeys unique to this format |

Run 2 split of the 964 s: set-up steps 567, `make e2e` outside the listed tests 100 (inferred: step time minus the sum of the top-level tests), teardown and uploads 15, test classes client 168 / repeated 31 / infra-test 3 / once 0, in-test set-up 80.

#### e2e (ci): run 2 job 136146450841 (827 s), run 1 job 135994996065 (735 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestCIPipeline | 70.2 | 53.0 | platform | once | 50.9 | CI OIDC feature; npm and NuGet clients carry it |
| TestCITokens | 37.3 | 34.6 | platform | once | 0.0 | CI OIDC feature; npm and NuGet clients carry it |
| TestCITasks | 0.1 | 2.1 | platform | once | 0.0 | CI OIDC feature; npm and NuGet clients carry it |

Run 2 split of the 827 s: set-up steps 427, `make e2e` outside the listed tests 268 (inferred: step time minus the sum of the top-level tests), teardown and uploads 24, test classes client 0 / repeated 0 / infra-test 0 / once 57, in-test set-up 51.

#### e2e (vuln): run 2 job 136146451003 (1160 s), run 1 job 135994996089 (1086 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestVuln_R-VULN_022_Journeys | 149.8 | 130.6 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_027_AcrossReplicasAndWithoutValkey | 22.1 | 19.8 | platform | once | 0.8 | vulnerability scanning feature |
| TestVuln_R-VULN_015_NPMBlockedInstallInTriage | 19.4 | 12.8 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_017_NPMAuditThroughEveryRepository | 19.3 | 14.0 | npm | client | 19.3 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_011_R-VULN_018_AnAdvisoryAppearsLate | 18.6 | 17.2 | platform | once | 0.4 | vulnerability scanning feature |
| TestVuln_R-VULN_015_NPMBlockedInstallMalicious | 6.4 | 4.2 | npm | client | 6.1 | audit/blocked install wire shape of one client |
| TestVuln_SetupSurvivesABrokenForward | 2.5 | 2.2 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_011_PublishEvaluatesInTheCommit | 1.7 | 1.2 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_018_NuGetVulnerabilityInfoOnTheWire | 0.6 | 0.5 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_017_NPMAuditBody | 0.5 | 0.4 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_015_NuGetBlockedRestoreInTriage | 0.2 | 0.2 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_010_ClaimedNamesAreInternal | 0.1 | 0.1 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_018_NuGetRestoreAudit | 0 | 0 | npm | client | 0.0 | audit/blocked install wire shape of one client |

Run 2 split of the 1160 s: set-up steps 500, `make e2e` outside the listed tests 392 (inferred: step time minus the sum of the top-level tests), teardown and uploads 27, test classes client 21 / repeated 0 / infra-test 0 / once 194, in-test set-up 27.

#### e2e (push): run 2 job 136146450879 (1148 s), run 1 job 135994996151 (1150 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestE14Drain | 191.8 | 178.4 | platform | once | 0.0 | base case of the drain under k6 + generic upload/download |
| TestE12Valkey | 147.5 | 147.7 | platform | once | 0.0 | format-independent platform behaviour |
| TestE1_14Exposure | 125.2 | 118.5 | platform | once | 45.1 | format-independent platform behaviour |
| TestE15TLS | 113.5 | 114.5 | platform | once | 0.0 | format-independent platform behaviour |
| TestE99Scatter | 80 | 81.6 | platform | once | 46.2 | format-independent platform behaviour |
| TestE06Lease | 68.9 | 68.9 | platform | once | 0.2 | format-independent platform behaviour |
| TestE04MigrationFailure | 11.4 | 12.5 | platform | once | 0.0 | format-independent platform behaviour |
| TestE07NetworkPolicy | 10.8 | 12.9 | platform | once | 0.0 | format-independent platform behaviour |
| TestE03Roles | 7.3 | 8.3 | platform | once | 0.0 | format-independent platform behaviour |
| TestE16Endpoint | 4.8 | 5.0 | platform | once | 0.0 | format-independent platform behaviour |
| TestE03DevProfile | 0.6 | 0.5 | platform | once | 0.0 | format-independent platform behaviour |
| TestE07PodSecurity | 0.2 | 0.2 | platform | once | 0.0 | format-independent platform behaviour |

Run 2 split of the 1148 s: set-up steps 319, `make e2e` outside the listed tests 55 (inferred: step time minus the sum of the top-level tests), teardown and uploads 12, test classes client 0 / repeated 0 / infra-test 0 / once 670, in-test set-up 92.

#### e2e (access-long): run 2 job 136146450946 (1655 s), run 1 job 135994996094 (1553 s)

| top-level test | run 2 s | run 1 s | owner | class | seconds in the test outside its subtests | note |
|---|---:|---:|---|---|---:|---|
| TestE1_11Journeys | 333 | 336.0 | platform | once | 0.0 | Playwright journeys (split per spec in the report) |
| TestE1_13Transfers | 291.7 | 281.6 | platform | once | 1.0 | format-independent platform behaviour |
| TestE1_11Scatter | 288.5 | 286.6 | platform | once | 0.1 | format-independent platform behaviour |
| TestE1_01Login | 164.4 | 171.2 | platform | once | 45.6 | format-independent platform behaviour |
| TestExternalUser_R-AUTHZ_030_SeesNothingInternal | 0.9 | 0.8 | platform | once | 0.5 | format-independent platform behaviour |

Run 2 split of the 1655 s: set-up steps 458, `make e2e` outside the listed tests 104 (inferred: step time minus the sum of the top-level tests), teardown and uploads 15, test classes client 0 / repeated 0 / infra-test 0 / once 1031, in-test set-up 47.

Subtests worth naming [V, run 2 unless stated]: `TestNPMMirror_R_REPO_055_ClientsFirst/npm` 288.3 s (run 1) and `/preemption` 34.8 s (run 1); `TestNPMReplicas`: publish on A view on B 34.0, Sentinel failover during the scenario list 49.7, FLUSHALL during the scenario list 49.7, unpublish whose answer the edge drops 32.8 (run 1); `TestNPMUpstream` first publish of a name the upstream serves refused 74.1 (run 1); `TestE12Valkey` two 63.7 s cases (a replica with a wrong password and with a wrong primary name stay not ready), `TestE14Drain` 178.4 (run 1) / 191.8 (run 2), `TestE1_11Scatter` three 55 to 122 s suites (browser logins; FLUSHALL in the middle; Valkey stopped), `TestE1_13Transfers` 137.0 + 74.4 + 68.8 (run 1), `TestE1_11Journeys` 333.0 (45 Playwright journeys, section 3.4).

### 3.2 Integration shards (run 2 job ids; package level; the 1,645 top-level tests are in `data/integration_tests_run2.csv`)


#### integration (shard a): run 2 job 136144955369 (2087 s: set-up 182, tests 1887, teardown 18); run 1 job 135992223606 (2150 s)

| package (test/integration/...) | run 2 s | run 1 s | tests | owner | client s | repeated s | note |
|---|---:|---:|---:|---|---:|---:|---|
| npm | 399.6 | 422.0 | 105 | npm | 229.3 | 170.3 |  |
| ci | 340.7 | 352.7 | 95 | platform | 0.0 | 0.0 | format-independent, once |
| nuget | 272.3 | 251.8 | 93 | nuget | 206.2 | 66.1 |  |
| mirror | 237.1 | 259.6 | 58 | platform | 0.0 | 0.0 | format-independent, once |
| coordination | 232.6 | 237.0 | 28 | platform | 0.0 | 0.0 | format-independent, once |
| proxy | 177.2 | 198.5 | 70 | platform | 0.0 | 0.0 | format-independent, once |
| repository | 170.6 | 174.3 | 37 | platform | 0.0 | 0.0 | format-independent, once |
| **sum** | 1830.0 | 1895.9 | 486 | | | | |

*Since 2026-12-09:* `nuget` lost 30 of its 100 tests, 110.3 s of the package's 354.4 s in run 48059287629 [V]: 28 whose behaviour a unit test, the kit or a shared area shows, and the two of the removed SemVer 2.0.0 recomputation.

#### integration (shard b): run 2 job 136144955342 (2454 s: set-up 185, tests 2246, teardown 23); run 1 job 135992223831 (2463 s)

| package (test/integration/...) | run 2 s | run 1 s | tests | owner | client s | repeated s | note |
|---|---:|---:|---:|---|---:|---:|---|
| backup | 444.1 | 448.4 | 114 | platform | 0.0 | 0.0 | format-independent, once |
| api | 130.3 | 131.9 | 32 | platform | 0.0 | 0.0 | format-independent, once |
| valkey | 126.3 | 134.6 | 13 | platform | 0.0 | 0.0 | format-independent, once |
| files | 101.3 | 100.2 | 57 | platform | 0.0 | 0.0 | format-independent, once |
| limits | 87.4 | 37.8 | 14 | platform | 0.0 | 0.0 | format-independent, once |
| identity | 87.0 | 87.3 | 64 | platform | 0.0 | 0.0 | format-independent, once |
| postgres | 83.1 | 95.7 | 51 | platform | 0.0 | 0.0 | format-independent, once |
| querybudget | 82.8 | 86.7 | 7 | platform | 0.0 | 0.0 | format-independent, once |
| uploads | 79.7 | 80.3 | 18 | platform | 0.0 | 0.0 | format-independent, once |
| authz | 79.0 | 77.8 | 50 | platform | 0.0 | 0.0 | format-independent, once |
| blob | 69.3 | 68.2 | 18 | platform | 0.0 | 0.0 | format-independent, once |
| packages | 63.9 | 69.6 | 18 | platform | 0.0 | 0.0 | format-independent, once |
| ansibleremote | 61.9 | 59.1 | 24 | ansible | 58.8 | 3.1 |  |
| transfer | 60.0 | 67.6 | 14 | platform | 0.0 | 0.0 | format-independent, once |
| projects | 55.7 | 62.4 | 26 | platform | 0.0 | 0.0 | format-independent, once |
| ansiblelocal | 55.5 | 59.3 | 21 | ansible | 49.8 | 5.7 |  |
| server | 48.6 | 48.9 | 4 | platform | 0.0 | 0.0 | format-independent, once |
| login | 48.0 | 50.7 | 23 | platform | 0.0 | 0.0 | format-independent, once |
| importer | 42.1 | 42.0 | 17 | platform | 0.0 | 0.0 | format-independent, once |
| audit | 36.4 | 36.9 | 22 | platform | 0.0 | 0.0 | format-independent, once |
| ansiblevirtual | 34.5 | 33.9 | 14 | ansible | 31.9 | 2.7 |  |
| uiassets | 28.2 | 30.1 | 2 | platform | 0.0 | 0.0 | format-independent, once |
| smoke | 25.0 | 34.0 | 11 | platform | 0.0 | 0.0 | format-independent, once |
| endpoints | 24.0 | 24.0 | 5 | platform | 0.0 | 0.0 | format-independent, once |
| overload | 21.5 | 26.0 | 3 | platform | 0.0 | 0.0 | format-independent, once |
| roles | 20.8 | 22.6 | 6 | platform | 0.0 | 0.0 | format-independent, once |
| mirrorapi | 16.7 | 18.7 | 8 | platform | 0.0 | 0.0 | format-independent, once |
| restoreversions | 14.3 | 14.9 | 4 | platform | 0.0 | 0.0 | format-independent, once |
| search | 11.7 | 12.7 | 5 | platform | 0.0 | 0.0 | format-independent, once |
| tls | 9.4 | 9.5 | 4 | platform | 0.0 | 0.0 | format-independent, once |
| apikey | 7.6 | 8.1 | 3 | platform | 0.0 | 0.0 | format-independent, once |
| virtual | 5.2 | 6.3 | 6 | platform | 0.0 | 0.0 | format-independent, once |
| storageverify | 3.7 | 4.2 | 2 | platform | 0.0 | 0.0 | format-independent, once |
| testenv | 2.0 | 2.0 | 6 | platform | 0.0 | 0.0 | format-independent, once |
| **sum** | 2067.2 | 2092.4 | 686 | | | | |

#### integration (shard c): run 2 job 136144955308 (2256 s: set-up 187, tests 2047, teardown 22); run 1 job 135992223760 (2282 s)

| package (test/integration/...) | run 2 s | run 1 s | tests | owner | client s | repeated s | note |
|---|---:|---:|---:|---|---:|---:|---|
| debvirtual | 263.0 | 265.7 | 14 | deb | 225.0 | 38.0 |  |
| vulnsync | 240.3 | 254.7 | 61 | platform | 0.0 | 0.0 | format-independent, once |
| deblocal | 209.4 | 207.8 | 26 | deb | 176.2 | 33.2 |  |
| debremote | 152.7 | 154.6 | 27 | deb | 137.5 | 15.2 |  |
| bastion | 139.1 | 140.8 | 27 | platform | 0.0 | 0.0 | format-independent, once |
| vulnfindings | 138.7 | 151.9 | 47 | platform | 0.0 | 0.0 | format-independent, once |
| ociremote | 137.6 | 138.5 | 39 | oci | 86.6 | 51.0 |  |
| vulnapi | 120.9 | 130.9 | 29 | platform | 0.0 | 0.0 | format-independent, once |
| vulnblock | 74.6 | 81.5 | 17 | platform | 0.0 | 0.0 | format-independent, once |
| ocilocal | 46.0 | 44.1 | 16 | oci | 46.0 | 0.0 |  |
| registry | 44.5 | 43.6 | 17 | oci | 42.0 | 2.5 |  |
| bastioniface | 39.6 | 37.6 | 35 | platform | 0.0 | 0.0 | format-independent, once |
| ocivirtual | 38.1 | 36.5 | 15 | oci | 38.1 | 0.0 |  |
| bastionreg | 36.7 | 36.1 | 14 | platform | 0.0 | 0.0 | format-independent, once |
| vulnrestore | 33.9 | 35.6 | 8 | platform | 0.0 | 0.0 | format-independent, once |
| debkeys | 32.6 | 34.0 | 14 | deb | 26.1 | 6.5 |  |
| oci | 30.0 | 30.6 | 13 | oci | 21.9 | 8.1 |  |
| vulnimage | 28.3 | 31.3 | 10 | platform | 0.0 | 0.0 | format-independent, once |
| vulnaudit | 24.4 | 26.6 | 10 | platform | 0.0 | 0.0 | format-independent, once |
| itempublish | 19.9 | 20.4 | 9 | platform | 0.0 | 0.0 | format-independent, once |
| bastioncache | 16.2 | 15.7 | 10 | platform | 0.0 | 0.0 | format-independent, once |
| bastionshared | 4.5 | 3.9 | 13 | platform | 0.0 | 0.0 | format-independent, once |
| vulnflow | 4.0 | 4.6 | 1 | platform | 0.0 | 0.0 | format-independent, once |
| bastionsetup | 2.4 | 2.6 | 1 | platform | 0.0 | 0.0 | format-independent, once |
| **sum** | 1877.4 | 1929.4 | 473 | | | | |

The 30 slowest integration tests of run 2:

| test | package | s | owner | class |
|---|---|---:|---|---|
| TestInvalidationAtScale | repository | 116.8 | platform | once |
| TestR_DEB_019_ASuiteTheUpstreamDoesNotHaveIsRecordedAbsent | debremote | 62.5 | deb | client |
| TestR_BAK_021_Resumption | backup | 50.6 | platform | once |
| TestR_BAK_021_KillNine | backup | 50.1 | platform | once |
| TestFlightLockFailover | valkey | 49.0 | platform | once |
| TestFailover | valkey | 48.5 | platform | once |
| TestChangePropagation | coordination | 45.5 | platform | once |
| TestR_DEB_016_AFreshlyBoundImportedKeySignsOnlyAfterItsSelfSignature | deblocal | 45.1 | deb | client |
| TestR_STOR_011_TheSweepRemovesWhatNoSessionStandsFor | uploads | 41.4 | platform | once |
| TestR_AUTHZ_007_DebActionMapOfTheVirtualClass | debvirtual | 38.0 | deb | repeated |
| TestR_DEB_026_TheDelayOfAVirtualBuildOverALargeIndexStaysWithinItsBound | debvirtual | 37.3 | deb | client |
| TestCollapse | proxy | 36.6 | platform | once |
| TestReplicaLostWithDefaults | coordination | 30.7 | platform | once |
| TestR_ARCH_027_ADownloadCostsOneStatement | querybudget | 29.5 | platform | once |
| TestClusterWideRateLimit | api | 28.2 | platform | once |
| TestJobPickup | coordination | 27.8 | platform | once |
| TestR_DEB_028_UploadsGoToTheDeploymentTarget | debvirtual | 26.6 | deb | client |
| TestR_BAK_020_Preconditions | backup | 25.7 | platform | once |
| TestR_VULN_028_TheEvaluationOfAPublishIsMeasured | vulnfindings | 25.1 | platform | once |
| TestR_VULN_020_TheFirstPageAtScale | vulnapi | 24.8 | platform | once |
| TestDatabaseOutageGrace | server | 24.7 | platform | once |
| TestValkeyClientFollowsASentinelFailover | smoke | 24.6 | platform | once |
| TestR_VULN_015_ScanningAddsNoQueryToADownload | vulnblock | 24.3 | platform | once |
| TestR_DEB_010_DelayBound | deblocal | 23.7 | deb | client |
| TestR_REPO_041_NpmAlwaysVerifiesTheAnnouncedIntegrityWhateverTheChecksumPolicySays | npm | 23.2 | npm | client |
| TestR_ARCH_027_ADocumentOfACallerWithPathPatternsCostsOneStatement | querybudget | 22.5 | platform | once |
| TestR_HA_020_SharedUIAssetsWithoutTheObjectStore | uiassets | 21.9 | platform | once |
| TestR_VULN_028_TheFirstPageOfAPatternGrantAtTheShapeOfTheRun | vulnapi | 21.9 | platform | once |
| TestR_STOR_011_SuccessiveSweepRunsProgressThroughTheStagingArea | uploads | 21.4 | platform | once |
| TestR_BAS_004_AdminCommands | bastionreg | 21.1 | platform | once |

Format packages and their calls [J, by name]: the largest client tests are Debian's (`TestR_DEB_016_AFreshlyBoundImportedKey...` 45.1, `TestR_DEB_019_ASuiteTheUpstreamDoesNotHaveIsRecordedAbsent` 62.5, the by-hash, index and signing tests); the largest repeated ones are npm's replica and concurrency tests (`TestR_NPM_010_PublishThenViewOnAnotherReplica` 19.3 s, `TestR_NPM_030_...OnAnotherReplica` 15.2, `TestR_NPM_024_FiftyConcurrentRequestsOverThreeReplicasCauseOneUpstreamRequest` 6.8), NuGet's `TestR_NUGET_031_FiftyConcurrentRestoresOverThreeReplicasCauseBoundedUpstreamRequests` 12.5 and the per-format `...ActionMap` authz tests (`TestR_AUTHZ_007_DebActionMapOfTheVirtualClass` 38.0 s). I read `test/integration/npm/documents_test.go:53-57` (publish then view on another replica, 100 rounds, Valkey up and down) and `test/integration/mirror/preempt_test.go:54` to confirm that two behaviours of the e2e format legs already have an in-process test (section 5).

OCI conformance (external suite, `make oci-conformance` in shard c): 35 s in run 2, 31 s in run 1 [V]; two suites (local and virtual repository) of 80 specs each (4 skipped) in `junit.xml`, 3.2 s of suite time for the local one in the 35 s step.

### 3.3 Unit tests, web, chart (not per test)

`make test` is 665 s (run 1) of the 829 s job and `unit tests` runs 4,000 top-level tests in 234 packages that overlap on one runner, so package times are not additive [V; the overlap is I]. Package wall times of the per-format packages (run 2, upper bounds of what a format adds, summed over its packages): npm 108.0 s, NuGet 82.9 s, Ansible 68.1 s (of which `collection` 47.6), OCI 31.7 s, Debian 30.3 s, generic 2.4 s; the contract kit `formattest` 153.8 s + `formattest/testformat` 104.4 s run once, not per format [V from `test-unit.json`]. How much of the 12.3 min unit job each format adds cannot be derived (section 7).

### 3.4 Browser journeys inside `TestE1_11Journeys` (Playwright `results.json` of `e2e-playwright-access-long`, run 2, artifact 14611581683)

| spec file | journeys | s | format | class (judgement) |
|---|---:|---:|---|---|
| 01-sign-in | 4 | 12.9 | platform | once |
| 02-repository-and-files | 2 | 11.5 | platform | once |
| 03-access | 1 | 15.7 | platform | once |
| 04-tokens | 1 | 6.1 | platform | once |
| 05-exposure | 1 | 8.5 | platform | once |
| 06-audit-and-system | 2 | 15.5 | platform | once |
| 07-german-dark | 1 | 19.4 | platform | once |
| 08-packages | 3 | 23.5 | npm | repeated (settings, creation form and setup snippets read back per format) |
| 09-guides | 1 | 4.5 | platform | once |
| 10-help | 2 | 20.4 | platform | once |
| 11-nuget | 2 | 10.4 | nuget | repeated (settings, creation form and setup snippets read back per format) |
| 12-projects | 1 | 20.9 | platform | once |
| 13-ci | 1 | 57.0 | platform | once |
| 14-mirror | 2 | 16.7 | platform | once |
| 15-avatar | 1 | 3.6 | platform | once |
| 16-backups | 1 | 3.9 | platform | once |
| 17-deb | 4 | 16.0 | deb | mixed: deb signing-key and Indexes panels are format-only (client), form and snippets repeated |
| 18-virtual-members | 1 | 3.3 | platform | once |
| 19-general-settings | 3 | 8.3 | platform | once |
| 20-ansible | 2 | 10.6 | ansible | mixed: import tasks and tombstones are format-only (client), snippets repeated |
| 21-visibility | 4 | 16.7 | platform | once |
| 22-repository-setup | 1 | 9.2 | platform | once |
| 23-search | 4 | 12.0 | platform | once |
| **sum** | 45 | 326.5 | | Playwright wall 331.3 s of TestE1_11Journeys 333.0 s |

*Since the documentation site (2026-11-28):* `10-help` is gone with the help area. It ran 24.2 s and 24.0 s of 374.7 s and 367.3 s of
journeys in runs 46105020416 and 46163949176 (`results.json` of `e2e-playwright-access-long`) [V], which the access-long leg saves.

The access-long leg's Playwright part is per journey [V]; the four format specs are 60.5 s of 326.5 s. The vuln leg's six journeys are 50.2 s [V, `e2e-vuln-playwright-vuln`]. Journeys of the ansible leg (`web/e2e/ansible-docs`, `TestAnsibleDocsJourney` 27.3 s in run 1) have no Playwright report in the artifacts [V: not uploaded in the list], so only the Go test time is known.

*Since the journeys moved to their formats' legs ([Q-ARCH-1095](../spec/architecture.md#q-arch-1095--a-formats-browser-journeys-run-in-its-own-leg-and-the-harness-starts-none)):*
`08-packages`, `11-nuget`, `17-deb` and `20-ansible` run as `web/e2e/formats/<f>/` in the legs npm, nuget, deb and ansible, and every leg
with journeys uploads its Playwright report (`e2e-<f>-playwright-<set>`). The 60.5 s leave `access-long` [I, from this table]; a leg's own
time is not yet measured after the move.

### 3.5 UI layout checks (378 screens, 4,590 shots; run 2 job 136144955185; `ui-layout-report` 14611337061)

The step "Render every screen and check its layout" is 1,733 s in run 2 and 1,868 s in run 1 [V]. The report holds 378 screens (9 anonymous, 90 plain, 115 power, 164 admin) with 6 to 48 shots each (light and dark at three widths, 12 shots for most), 4,590 shots in all, and has **no timings** [V]. A per-screen time is therefore [I]: step time / shots = 0.378 s per shot in run 2 (0.407 in run 1). Screens whose name carries one format: npm 68 screens / 804 shots, oci 53 / 696, ansible 30 / 384, deb 21 / 294, nuget 19 / 252, generic 9 / 72; 178 screens / 2,088 shots name no format (shared screens and admin). Format-named screens are 200 of 378 screens and 2,502 of 4,590 shots (54.5 %), 945 s of the 1,733 s if every shot costs the same [I]. I class a rendered screen of a format as repeated (the same journey walked per format) [J]; the per-shot assumption is not verified (admin screens may cost more than a list).

*The documentation's illustrations (R-UI-276, measured 2026-11-28 on the development machine):* a shot's freshness in a leg is the accessibility snapshot of one region of a screen the leg renders anyway, no picture: milliseconds a shot, so the plan's 0.4 s per shot [I] does not arise. One shot exists (the pilot page); `docs-illustrated` adds 3 states × 2 schemes × 3 widths = 18 pictures, about 7 s at 0.378 s a picture [I]. Locally: `make docs-diagrams` 1.7 s for one diagram, the same bytes twice [V]; `make docs-shots` 2.7 s for the one shot after the global setup of the seed, 60 s with the stack up [V]. The docs test with the page rules stays under a second [V]. *The generated reference (Q-UI-1681, 2026-11-29):* `docs-reference` adds 1 state × 2 schemes × 3 widths = 6 pictures, about 2.3 s at 0.378 s a picture [I]; its unit tests in `internal/tools/refdocs` run in about 1 s, the real sources read once [V]; a new format adds nothing to either. The search (Q-UI-1675): `docs-search` adds 1 state × 2 schemes × 3 widths
= 6 pictures, about 2.3 s [I]; its unit tests in Go and vitest take milliseconds, its case of the `uiassets` integration area about a
second [I].

### 3.5a Dialog states (`make ui-states`, measured 2026-11-25 on the development machine)

The states of the overlays at the component tier ([web-ui.md](web-ui.md#dialog-states), Q-UI-1140): 69 states and the harness's
two proofs, 13 spec files, each state opened twice (390x844 and 1440x900) and measured by `layoutFindings` and `innerScroll` once per window, 138 measurements
[V]. Measured with `/usr/bin/time` on the 20-core development machine at a load of 15 to 27 (other builders' runs beside it) [V]:

| Part | Time |
|---|---|
| The build (the target's esbuild bundle of the specs; warm cache / empty `.angular` and `node_modules/.vite`) | 1.5 to 2.9 s / 5.6 s |
| The 71 tests in the browser (Vitest's `Duration`) | 12.0 to 13.7 s, about 0.18 s per state with both windows (`innerScroll` added nothing measurable) |
| The whole target, wall | 16.6 to 23.4 s; with `UI_STATES_PICTURES=1` (138 pictures) 18.1 s |

Data: no state sends a byte over a network; each renders one dialog or one component against the in-memory fakes. The job `UI
layout checks` gains this step before its stack starts; the browser is the one the job installs already, and the step adds no
download (the provider package is a few hundred kilobytes of the workspace's `npm ci`). The runner's figure is the first CI run's
[I: about 30 to 60 s on the job's runner of the class `self-hosted`, from the development machine's 17 to 23 s]. Per format: 0 (no state is a
format's; a new format's dialog adds its own states once, a fraction of a second each).

The error notice's seven states (R-UI-216, `shared/error-notice.states.spec.ts`) came later: measured on 2026-11-25 at a load of about
17, 8.6 s for the file alone with pictures (`--include`), and the whole target 23.3 s wall with 78 tests [V], within the range above. They
add about 1.5 s of the target's browser time; with `UI_STATES_PICTURES=1` each state also takes its two pictures in the dark scheme.
The eighth, `notice-trying` (Q-UI-1197: the notice kept in place after Retry, "Trying again." and its failures in a row), came with
S9b: about 0.2 s of browser time; the whole target measured 18.9 s wall with 79 tests on 2026-11-25 [V]. S9b's unit cases are
component and unit tests in jsdom without data, milliseconds each: `paged-resource.spec.ts` (two, 0.06 s), one more case each in
`error-notice.spec.ts`, `problem-messages.spec.ts`, `virtual-members.spec.ts`, `groups.spec.ts`, `package-version.spec.ts`,
`session-store.spec.ts`, and the lint rule's case in `lint-rules.test.mjs` (2 ms); together under 1 s of `make web-test`, nothing per
format.

The German pass (`ng run web:states:de`, Q-UI-1141, since 2026-12-03) runs the same 159 tests again with the German texts loaded:
measured once on the development machine at a load of 31 to 43, 48.9 s wall and 29.5 s of Vitest's `Duration`, beside 47.2 s and
28.3 s of the English pass in the same minute [V]; reading `messages.de.xlf` (8,115 units) in the runner file is part of that. On the
job's runner it adds about what the English pass takes there, 0.7 minutes [I: from run 45775689673's step], not the plan's 20 s: the
second pass builds the specs again (the builder takes one locale per build) and measures every state again. No other leg gains time;
per format 0.

### 3.5b The checks of overlays and clipping (Q-UI-1170, measured 2026-11-25 on the development machine)

`overlay-out`, `sideways` in an overlay, `cut` and `separator-start` run inside `layoutFindings`, once per light picture; a state
with an open overlay is no longer grown (Q-UI-1171). Measured on the 20-core development machine at a load of 14 to 19 [V]:

| Part | Cost |
|---|---|
| The fixtures (`make ui-layout-test`, three engines, 2 workers) | +30 tests (10 per engine), +5.3 s of summed test time, +2.8 s wall (34.6 s at eb6481b94, 37.4 s after) |
| The new checks per measured picture (timed inside the page) | Over the whole English set (3,478 measured pictures) about 16 s: median 2 ms, the 95th percentile 12 ms; the downloads panel and the findings lists, the pages with the most separators, about 60 and 25 ms once the separators are measured all at once (4 s and 0.5 s when each was replaced alone) |
| The render step as a whole | Not set against a run of the base commit on the same machine [not measured]. The full English run took 44.0 min on the development machine at a load of 14 to 19, beside other builders. 373 light pictures of an open overlay (and their dark twins) are no longer grown, which saves their rounds of growing and their larger screenshots [I: a few seconds to a minute]; within the budget of +60 s |
| `make ui-states` | 71 states and proofs unchanged at about 21 s wall; one proof case more (a table of 900 px in a dialog), a fraction of a second |

Data: no new picture, no new screen; the fixtures are pages of a few elements. Per format: 0 (the checks measure every picture
the same; a format adds no fixture).

### 3.5c The page and shell states (Q-UI-1232, measured 2026-11-25 on the development machine)

The menus, drawers, closed sections, notices and pages of their own that need the full stack ([web-ui.md](web-ui.md#renders-of-every-screen),
`renders/states.ts`). Measured in one full English run on the 20-core development machine at a load of 10 to 20, 3 workers: 559
screen tests, 7,728 s of summed test time, 43.7 min wall, 7,292 pictures [V].

| Part | Cost |
|---|---|
| 27 new screens (one kind each; 8 of them at 1,440 and 390 px only, `only`) | 285.5 s of summed test time, 206 pictures [V]; the longest an Ansible repository's settings with every section and fold opened (32.5 s), the admin area's lists (21.0 s), a Debian repository's keys (20.1 s), a stored policy (19.1 s); a menu-only screen 2 to 8 s |
| 4 states added to three existing walks (`withStates`: two menus of the tab Upstream for two kinds, **Run a pass now**'s menu, a rule's refused save) | 18 pictures [V]; about 20 s of test time [I: about 1.2 s per state and width, from the walks' own times] |
| Together | about 305 s of 7,728 s, 3.9 % of the set's test time and 3.1 % of its pictures [I from the above]; about 1.7 min of the local run's wall time, and about **2.2 min of the CI step** "Render every screen and check its layout" [I: 3.9 % of its 55 min in run 45617683641] |
| `make ui-states` | 2 states more (`dist-tags.states.spec.ts`, a version's npm tags), 1.9 s for the file alone with its build [V]; under 1 s of the target's browser time |

The plan's budget for these states was 5 to 6 min of the CI step; the per-state widths and schemes (Q-UI-1172), the screens loaded at
two widths (Q-UI-1231) and one kind per state keep it at about 2.2. Data: the walks' answers are a few kilobytes changed in the browser,
the seed adds two policies and two CI mappings through the API (a few requests, well under a second). Per format: 0 (no state is a
format's; the command menus of the three formats without a picture are left out on purpose, H-2005 of api-and-ui.md).

*The question of one issued CI token (2026-12-03):* `admin-lists` asks **Revoke matching tokens** of the seed's one
active CI token and cancels it, one state at 1,440 and 390 px in both schemes, 4 pictures more in one leg [V]; the screen took 24.7 s
with it, 27.1 s without it an hour before at a higher load [V], so the state's own cost is within that noise [I: about 2 s from the
walks' 0.4 to 0.6 s a picture]. The filter drawer's walk names the drawer by the page's own words (`ui()` of `e2e/texts.ts`), so the
same walks run in the German pass. Per format 0.

### 3.5d The parts of the render set (Q-ARCH-1071, 2026-11-26)

The one leg of the layout checks passed its 75 minutes from 2026-11-26 08:00 on. Its step "Render every screen and check its layout" [V,
the steps' times]: 31.1 min on 2026-11-19 (run 44639156621), 30.3 on 11-20, 39.6 on 11-21, 42.4 on 11-22, 45.5 on 11-23, 51.8 on 11-24,
58.8 on 11-25 and 68.0 on 11-26 (run 45775689673, the last green one): 5.8 min a day for a week. The list reporter's line of each test
carries its time, so since that run the time per pair of screen and kind of user is known, not divided out of the step as in 3.5 [V,
job 139758696223]: 662 pairs, 192.7 min of summed test time in 64.9 min of wall with three browsers; by kind anonymous 10 pairs / 0.8
min, plain 208 / 55.8, power 170 / 52.1, admin 246 / 75.0, auditor 28 / 9.1; the longest pairs `package-version-signatures-oci` as plain
276 s, `profile-usage` as power 144 s, `repository-npm-remote-upstream` as admin 126 s. The leg's part that does not depend on the
screens: 4.5 min of setup, 3.0 of the stack's start and the seed, 0.4 of teardown; the fixtures and the dialog states 1.6 more [V].

The set now renders in five legs of every fifth pair ([releasing.md](releasing.md#ci), [web-ui.md](web-ui.md#renders-of-every-screen)).
Their times [I: the run's per-pair times replayed on three workers in the order Playwright hands them out, the 31 pairs added since at the
mean of 17.5 s; the replay of the run's own 662 pairs gives 64.7 min against the 64.9 measured]:

| Legs | Pairs per leg | Rendering per leg (min) | Job per leg (min) | Runner min per push, with the fixtures' job |
|---:|---|---|---|---:|
| 1 (before) | 693 | 67.8 | 77.3 (fixtures and states inside) | 77 |
| 4 | 173 to 174 | 15.4 to 18.5 | 23.3 to 26.4 | 106 |
| **5 (chosen)** | 138 to 139 | 12.5 to 14.5 | 20.4 to 22.4 | **114** |
| 6 | 115 to 116 | 9.7 to 14.4 | 17.6 to 22.3 | 123 |

Measured [V] on the development machine on 2026-11-26 (instance 7, the stack running, other builders' load): the five parts rendered
139, 139, 139, 138 and 138 pairs, 693 together, each once and none failed, in 14.8, 13.7, 13.6, 11.4 and 11.4 min, the seed included.
`make ui-renders-parts-check` (the parts' lists against the whole pass's, nothing rendered) takes about 5 s and runs in the fixtures' job.

*Since the budgets of the formats' screens ([Q-ARCH-1096](../spec/architecture.md#q-arch-1096--a-push-renders-each-formats-screens-up-to-a-budget-and-the-whole-of-the-formats-it-changed), 2026-12-09):*
the set has 969 pairs in six legs, 408 of them a format's [V, `--list`]. A push that changes no format lists 630 (105 a leg), one of
shared code or `web/` 742 (npm's whole), the nightly 969 [V, `--list` with `UI_RENDERS_FORMATS` none, npm and unset]; at 5.8 s a pair
and 8 minutes a leg about 109, 120 and 140 runner minutes [I]. `make ui-renders-parts-check` checks both passes, the lists of a pass side
by side: 4.4 s against 6.4 s before on the development machine [V].

Data: none added; each leg seeds the whole set (the seed is the same for every part) and renders its part's pictures. The cost per push
is about 37 runner minutes more (+48 %), four more stacks of 7.9 min and the fixtures' job of about 6 min; the layout checks end about 22
min after they start instead of 77. A leg grows by about 1.2 min a day at the week's rate and passes the 30 min at which a leg is added in
about 6 days. Per format: a format's screens spread over the five legs; what a format adds to the set (3.5) is divided by five in wall
time and unchanged in runner minutes.

### 3.5e The longest screens of the renders (2026-12-12)

In the renders of Test and Release 48964953064, 138 of the 795 pairs of screen and kind of user took more than 30 s [V, the list
reporter's times]; `admin-usage-caller` as admin 186 s, `profile-usage` 150 to 174 s, `repository-npm-remote-downloads` 102 to 114 s
(174 s in another run, which ran past the screen's 5 minutes once). What the two slowest spent their time on, measured per state on the
development machine (instance 6, other builders' load) [V]:

| Screen | Where the time went | Change |
|---|---|---|
| `admin-usage-caller`, `profile-usage`, `project-usage-caller` | the layout checks of the state `table` at 390 px: 52 s of the screen's 104 s. The usage table of 288 rows stands as blocks there, and the check of the stacked lists measured each of its 1,744 column names alone: a span put in, measured and taken out, two layouts of the page a name | the names of a page measured at once (`nameBoxes` of [layout.ts](../../web/e2e/renders/layout.ts)): 43 s → 85 ms for those names, every box the same to the pixel on the 1,744 names and on the stacked lists of five other screens |
| `repository-npm-remote-downloads` | nothing waits: 11 states at three widths, and each picture that grows the window took five waits of 0.4 s for the page to settle, two of them for the dark picture growing the window again | dark is taken in the window the light picture grew to (`shootSchemes` of [render.spec.ts](../../web/e2e/renders/render.spec.ts)): three waits a state |

Seconds of the screen as one test, three alternating runs of the two screens before and after both changes [V]:

| Screen | Before | After |
|---|---|---|
| `admin-usage-caller` as admin | 102, 108, 108 | 35, 34, 35 |
| `repository-npm-remote-downloads` as plain | 78, 90, 90 | 72, 59, 60 |

The dark picture in the grown window holds the same pictures and checks: on nine screens of 349 pictures, rendered before and after, every
recorded field of every picture (its sideways overflow and regions, the first height's regions, its findings) was the same, and every
dark picture had the size of its light one [V]. The same nine screens, one run each [V]: `admin-upstream-busy` 156 → 96 s,
`admin-settings-storage` 78 → 56, `admin-system` 72 → 58, `profile-usage` as plain 43 → 29, `all-repositories` 35 → 29, `files-many`
32 → 26, `repository-npm-remote-upstream` 114 → 108.

Other screens over 90 s in that run, not changed here [V, J]: `admin-upstream-busy` (156 s), since taken by UT-3 (§41: its held
`PUT …/state` is a held load `settle` knows, 94 → 6 s on the development machine). `repository-npm-remote-upstream` (120 to 162 s, 87 pictures), `admin-settings-malware` (114 s), `admin-system` and
`admin-audit-event` (102 s), `admin-settings-storage-links` (96 s), `repository-npm-upstream-readme` and `admin-settings-storage` (90 s)
were not taken apart; `files-many` (96 s) and `admin-audit` had the same stacked names (390 px: 10.2 s and 6.3 s a state, now 37 ms and
25 ms). Data: none added.

### 3.5f The checks `clipped` and `label-cut` over the whole page (Q-UI-2416, measured 2026-12-19)

The two checks walk every element of the page, not only `main` and the dialogs, and `label-cut` takes a link, an option and a menu
item for a control. In every light picture of a full pass the function before and the one after ran side by side inside the page, once
to warm up and three times timed, alternating [V; development machine, instance 4, three workers, other builders' load of 26 to 39]:

| Per light picture, English pass (10,301 pictures) | `main` and dialogs | The whole page |
|---|---|---|
| Elements walked, mean / median | 448 / 212 | 556 / 330 |
| `layoutFindings`, mean | 13.45 ms | 13.61 ms |
| Summed over the pass | 138.6 s | 140.2 s |

+1.59 s for the English set (+1.15 % of the checks' time): median 0.03 ms a picture, 95th percentile 1.0 ms; single pictures vary by
±30 ms both ways, the largest (+292 ms, one picture of `profile-usage` at 390 px) is a pause of the page, not the walk [I]. Each of the
six legs gains about 0.27 s [I: the set divided by six]. The German pass, with the wider walk before the controls were added: 7,389
pictures, 101.8 → 102.7 s [V]. `make ui-layout-test` gains one case per engine, 0.22 s in Chromium and WebKit, 0.35 s in Firefox [V];
the unit tests gain assertions in cases they have. Data: none added; the fixture is a page of 35 elements. Per format: 0.

### 3.6 Nightly legs, per test


#### e2e (bastion-long): job 135919761300 (3255 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestBastionLong_R-BAS_049_RollingUpgradeMain | 675.6 | platform | once | 0.0 | feature |
| TestBastionLong_R-BAS_049_Drain | 608.5 | platform | once | 0.0 | feature |
| TestBastionLong_R-BAS_049_RollingUpgradeBastion | 424.5 | platform | once | 0.0 | feature |
| TestBastionLong_R-BAS_049_ReplicaLost | 332.6 | platform | once | 147.8 | feature |
| TestBastionLong_R-BAS_049_MainFailover | 177.0 | platform | once | 0.0 | feature |
| TestBastionLong_R-BAS_049_AnonymousMissFlood | 121.9 | platform | once | 0.0 | feature |

Split: set-up steps 572, `make e2e` outside the listed tests 308, teardown 35; classes client 0 / repeated 0 / once 2192 (seconds outside subtests, 148, are inside these).

#### e2e (npm-ha): job 135919761224 (2954 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestNPMHA | 968.0 | npm | repeated | 83.9 | drain A, PG switchover, Valkey failover under npm load; same three in TestNuGetHA, E13/E14, vuln-long |
| TestNPMHA_R-REPO_053_WorkerLostMidMirrorPass | 654.1 | npm | repeated | 53.8 | mirror worker-pool HA (R-REPO-053/054/058), generic machinery on an npm remote; NuGet/OCI have twins |
| TestNPMHA_R-REPO_054_ThrottledUpstreamAcrossAMirrorMove | 366.8 | npm | repeated | 0.0 | mirror worker-pool HA (R-REPO-053/054/058), generic machinery on an npm remote; NuGet/OCI have twins |
| TestNPMHA_R-REPO_058_DrainOfTheNodeOfAMirrorPass | 177.2 | npm | repeated | 0.0 | mirror worker-pool HA (R-REPO-053/054/058), generic machinery on an npm remote; NuGet/OCI have twins |
| TestNPMHA_R-REPO_058_TwoMirrorClaimantsOneJobPerRepository | 129.3 | npm | repeated | 0.0 | mirror worker-pool HA (R-REPO-053/054/058), generic machinery on an npm remote; NuGet/OCI have twins |
| TestNPMHA_R-REPO_053_PostgresSwitchoverAndValkeyFailoverDuringAMirrorPass | 120.4 | npm | repeated | 0.0 | mirror worker-pool HA (R-REPO-053/054/058), generic machinery on an npm remote; NuGet/OCI have twins |
| TestNPMHA_R-REPO_058_ValkeyStoppedForAWholeMirrorPass | 66.5 | npm | repeated | 0.0 | mirror worker-pool HA (R-REPO-053/054/058), generic machinery on an npm remote; NuGet/OCI have twins |
| TestNPMHA_R-REPO_058_MirrorStatusFromEveryReplica | 25.4 | npm | repeated | 0.0 | mirror worker-pool HA (R-REPO-053/054/058), generic machinery on an npm remote; NuGet/OCI have twins |

Split: set-up steps 285, `make e2e` outside the listed tests 145, teardown 16; classes client 0 / repeated 2370 / once 0 (seconds outside subtests, 138, are inside these).

#### e2e (alerts): job 135919761082 (2628 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestAlerts_R-OPS_046_MaintenanceStaysQuiet | 371.1 | platform | once | 137.9 | feature |
| TestAlerts_R-OPS_046_OneReplicaCutOffFromValkey | 361.5 | platform | once | 0.0 | feature |
| TestAlerts_R-OPS_046_RoleBelowTwoReplicas | 348.2 | platform | once | 0.0 | feature |
| TestAlerts_R-OPS_046_ValkeyOutage | 339.7 | platform | once | 339.1 | feature |
| TestAlerts_R-OPS_046_BackupFailedAndStale | 299.0 | platform | once | 17.9 | feature |
| TestAlerts_R-OPS_046_PostgreSQLOutage | 269.5 | platform | once | 0.0 | feature |
| TestAlerts_R-OPS_046_ValkeyFailoverFlapping | 89.5 | platform | once | 51.7 | feature |
| TestAlerts_R-OPS_045_SlowValkey | 13.1 | platform | once | 0.0 | feature |

Split: set-up steps 318, `make e2e` outside the listed tests 203, teardown 15; classes client 0 / repeated 0 / once 1545 (seconds outside subtests, 547, are inside these).

#### e2e (npm-ha-soak): job 135949011795 (2480 s, failure)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestNPMHACrash | 1436.2 | npm | repeated | 86.5 | pod crash under npm load (also ColdCrash, R_REPO_053 pod crash) |
| TestNPMMirror_R-REPO_055_ClientsFirst | 357.9 | npm | repeated | 61.0 | R-REPO-055/059 generic mirror machinery with npm clients |
| TestNPMPerf (FAILED) | 276.2 | npm | client | 54.2 | measurement with npm-shaped k6 scripts, not an assertion that gates |

Split: set-up steps 253, `make e2e` outside the listed tests 113, teardown 44; classes client 222 / repeated 1647 / once 0 (seconds outside subtests, 202, are inside these).

#### e2e (bastion): job 135919761110 (2367 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestBastion_R-BAS_049_InterfaceMismatch | 520.6 | platform | once | 453.7 | feature |
| TestBastion_R-BAS_049_ColdAndWarmCache | 304.9 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_MainUnreachable | 249.4 | platform | once | 172.3 | feature |
| TestBastion_R-BAS_007_Journey | 134.2 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_FloodingAddress | 25.6 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_NetworkPolicy | 25.1 | platform | once | 0.2 | feature |
| TestBastion_R-BAS_049_TokenRevoked | 10.2 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_008_NeverReadsByInternal | 7.6 | platform | once | 7.5 | feature |
| TestBastion_R-BAS_049_ReadOnly | 7.2 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_RoutingByPath | 4.8 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_FailedAuthenticationTimeout | 4.5 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_EdgeLimit | 1.6 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_HiddenContent | 0.9 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_Setup | 0.2 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_ChartRender | 0.1 | platform | once | 0.0 | feature |
| TestBastion_R-BAS_049_Metrics | 0.1 | platform | once | 0.0 | feature |

Split: set-up steps 848, `make e2e` outside the listed tests 212, teardown 10; classes client 0 / repeated 0 / once 663 (seconds outside subtests, 634, are inside these).

#### e2e (vuln-long): job 135919761228 (2169 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestVulnLong_R-VULN_015_BlockHoldsThroughDrainVariants | 402.8 | platform | repeated | 94.2 | drain variants A-E, switchover and failover again, with vuln blocks |
| TestVulnLong_R-VULN_004_FullSyncDrainedMidRun | 254.9 | platform | once | 0.0 | vulnerability scanning feature |
| TestVulnLong_R-VULN_015_BlockHoldsDuringFailures | 183.5 | platform | repeated | 1.9 | drain variants A-E, switchover and failover again, with vuln blocks |
| TestVulnLong_R-VULN_026_RestoreKeepsBlocksAndTriage | 104.3 | platform | once | 95.4 | vulnerability scanning feature |
| TestVulnLong_R-VULN_011_SwitchoverDuringEvaluation | 96.0 | platform | repeated | 94.4 | drain variants A-E, switchover and failover again, with vuln blocks |
| TestVulnLong_R-VULN_027_ClientsWithValkeyStopped | 93.8 | platform | once | 56.9 | vulnerability scanning feature |
| TestVulnLong_R-VULN_004_FullSyncWorkerKilledMidRun | 87.9 | platform | once | 0.0 | vulnerability scanning feature |

Split: set-up steps 568, `make e2e` outside the listed tests 344, teardown 34; classes client 0 / repeated 492 / once 389 (seconds outside subtests, 343, are inside these).

#### e2e (ha-suite): job 135919761235 (2140 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestHASuite_ObjectStoreOutage | 924.7 | carrier | once | 41.9 | unique fault, npm load |
| TestHASuite_NodeLoss | 398.6 | carrier | repeated | 0.0 | fault also in E13/NPMHA/R_REPO_053/ColdCrash |
| TestHASuite_PostgresPrimaryLoss | 182.5 | carrier | repeated | 0.0 | fault also in E13/NPMHA/R_REPO_053/ColdCrash |
| TestHASuite_ValkeyPrimaryLoss | 158.3 | carrier | repeated | 0.0 | fault also in E13/NPMHA/R_REPO_053/ColdCrash |
| TestHASuite_AuditDrain | 72.8 | carrier | once | 47.0 | unique fault, npm load |

Split: set-up steps 277, `make e2e` outside the listed tests 112, teardown 14; classes client 0 / repeated 739 / once 909 (seconds outside subtests, 89, are inside these).

#### e2e (ha-faults): job 135919761455 (1951 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestHAFaults_ValkeySlow | 338.7 | carrier | once | 0.0 | unique fault, npm load |
| TestHAFaults_PostgresOutage | 308.0 | carrier | once | 0.0 | unique fault, npm load |
| TestHAFaults_ValkeySentinelQuorumLoss | 259.5 | carrier | once | 0.0 | unique fault, npm load |
| TestHAFaults_ValkeyPlannedFailover | 241.3 | carrier | repeated | 89.5 | also NPMHA/NuGetHA failover, NPMReplicas+E1_11 FLUSHALL |
| TestHAFaults_ValkeyCredentialMismatch | 206.1 | carrier | once | 0.0 | unique fault, npm load |
| TestHAFaults_ValkeyFlushAll | 152.0 | carrier | repeated | 0.0 | also NPMHA/NuGetHA failover, NPMReplicas+E1_11 FLUSHALL |

Split: set-up steps 306, `make e2e` outside the listed tests 115, teardown 24; classes client 0 / repeated 304 / once 1112 (seconds outside subtests, 90, are inside these).

#### e2e (edge): job 135970439080 (1787 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestEdge_R-HA_039_TransfersThroughTheIngressAndTheGateway | 1202.3 | platform | once | 807.0 | format-independent platform behaviour |

Split: set-up steps 386, `make e2e` outside the listed tests 182, teardown 17; classes client 0 / repeated 0 / once 395 (seconds outside subtests, 807, are inside these).

#### e2e (nuget-ha): job 136002849245 (1765 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestNuGetHA | 1145.0 | nuget | repeated | 108.0 | same scenarios as TestNPMHA with an added NuGet load |
| TestNuGetHA_R-REPO_058_MirrorStatusFromEveryReplica | 114.8 | nuget | repeated | 0.0 | same scenarios as TestNPMHA with an added NuGet load |

Split: set-up steps 312, `make e2e` outside the listed tests 173, teardown 20; classes client 0 / repeated 1152 / once 0 (seconds outside subtests, 108, are inside these).

#### e2e (drain-load-pooler): job 135984872568 (1517 s, failure)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestDrainLoadPooler (FAILED) | 768.5 | carrier | once | 119.3 | drain variants B,C,E,D under npm+NuGet load; vuln-long/-pooler repeat the variants |

Split: set-up steps 524, `make e2e` outside the listed tests 194, teardown 30; classes client 0 / repeated 0 / once 649 (seconds outside subtests, 119, are inside these).

#### e2e (backup): job 135939762897 (1475 s, failure)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestBackupDrain | 329.3 | platform | once | 122.9 | feature |
| TestBackupPITR_R-HA_025_R-HA_023_R-HA_054_PointInTimeRestoreOfThePlatformLayer (FAILED) | 290.7 | platform | once | 0.0 | feature |
| TestBackupDrill | 208.4 | platform | once | 0.0 | feature |
| TestBackupJournal | 131.2 | platform | once | 96.9 | feature |

Split: set-up steps 267, `make e2e` outside the listed tests 222, teardown 26; classes client 0 / repeated 0 / once 740 (seconds outside subtests, 220, are inside these).

#### e2e (ha-pooler): job 135919761302 (1450 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestHAPooler_InstanceLoss | 611.1 | carrier | once | 1.9 | pooler profile fault, npm load |
| TestHAPooler_Switchover | 281.3 | carrier | once | 116.2 | pooler profile fault, npm load |

Split: set-up steps 437, `make e2e` outside the listed tests 107, teardown 14; classes client 0 / repeated 0 / once 774 (seconds outside subtests, 118, are inside these).

#### e2e (drain-load-c): job 136002849235 (1258 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestDrainLoad | 757.4 | carrier | once | 111.9 | drain variants B,C,E,D under npm+NuGet load; vuln-long/-pooler repeat the variants |

Split: set-up steps 305, `make e2e` outside the listed tests 179, teardown 17; classes client 0 / repeated 0 / once 646 (seconds outside subtests, 112, are inside these).

#### e2e (drain-load-e): job 136002849145 (1248 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestDrainLoad | 760.1 | carrier | once | 111.2 | drain variants B,C,E,D under npm+NuGet load; vuln-long/-pooler repeat the variants |

Split: set-up steps 294, `make e2e` outside the listed tests 167, teardown 27; classes client 0 / repeated 0 / once 649 (seconds outside subtests, 111, are inside these).

#### e2e (drain-roles): job 135919761337 (1242 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestDrainRoles | 849.3 | carrier | once | 83.1 | drain per role under npm load (E14 is the k6 base case) |

Split: set-up steps 260, `make e2e` outside the listed tests 107, teardown 26; classes client 0 / repeated 0 / once 766 (seconds outside subtests, 83, are inside these).

#### e2e (upgrade): job 135919761134 (1239 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestUpgrade_R-HA_020_AcrossTwoBundles | 281.5 | platform | once | 276.1 | feature |

Split: set-up steps 781, `make e2e` outside the listed tests 164, teardown 13; classes client 0 / repeated 0 / once 5 (seconds outside subtests, 276, are inside these).

#### e2e (drain-load-b): job 136002849158 (1235 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestDrainLoad | 752.4 | carrier | once | 111.0 | drain variants B,C,E,D under npm+NuGet load; vuln-long/-pooler repeat the variants |

Split: set-up steps 302, `make e2e` outside the listed tests 164, teardown 17; classes client 0 / repeated 0 / once 641 (seconds outside subtests, 111, are inside these).

#### e2e (vuln): job 135919761372 (1075 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestVuln_R-VULN_022_Journeys | 122.3 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_027_AcrossReplicasAndWithoutValkey | 18.9 | platform | once | 0.4 | vulnerability scanning feature |
| TestVuln_R-VULN_011_R-VULN_018_AnAdvisoryAppearsLate | 15.1 | platform | once | 0.2 | vulnerability scanning feature |
| TestVuln_R-VULN_017_NPMAuditThroughEveryRepository | 11.0 | npm | client | 11.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_015_NPMBlockedInstallInTriage | 9.6 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_015_NPMBlockedInstallMalicious | 3.1 | npm | client | 2.9 | audit/blocked install wire shape of one client |
| TestVuln_SetupSurvivesABrokenForward | 1.6 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_011_PublishEvaluatesInTheCommit | 0.9 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_017_NPMAuditBody | 0.3 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_018_NuGetVulnerabilityInfoOnTheWire | 0.3 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_015_NuGetBlockedRestoreInTriage | 0.2 | npm | client | 0.0 | audit/blocked install wire shape of one client |
| TestVuln_R-VULN_010_ClaimedNamesAreInternal | 0.1 | platform | once | 0.0 | vulnerability scanning feature |
| TestVuln_R-VULN_018_NuGetRestoreAudit | 0 | npm | client | 0.0 | audit/blocked install wire shape of one client |

Split: set-up steps 619, `make e2e` outside the listed tests 259, teardown 14; classes client 11 / repeated 0 / once 158 (seconds outside subtests, 14, are inside these).

#### e2e (ci-ha): job 135919761343 (975 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestCIHASingleUse | 150 | platform | once | 0.0 | CI OIDC feature; npm and NuGet clients carry it |
| TestCIHAPodDelete | 108.0 | platform | once | 0.0 | CI OIDC feature; npm and NuGet clients carry it |
| TestCIHADrain | 58.9 | platform | once | 0.0 | CI OIDC feature; npm and NuGet clients carry it |
| TestCIHAValkeyStopped | 36.5 | platform | once | 0.0 | CI OIDC feature; npm and NuGet clients carry it |

Split: set-up steps 437, `make e2e` outside the listed tests 176, teardown 9; classes client 0 / repeated 0 / once 353 (seconds outside subtests, 0, are inside these).

#### e2e (failover): job 135919761310 (963 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestE13Failover | 383.5 | platform | once | 0.0 | base case of PG/Valkey faults under k6 (no format client) |
| TestE1_08RateLimits | 136.3 | platform | once | 48.1 | format-independent platform behaviour |

Split: set-up steps 322, `make e2e` outside the listed tests 109, teardown 12; classes client 0 / repeated 0 / once 472 (seconds outside subtests, 48, are inside these).

#### e2e (vuln-pooler): job 135919761262 (846 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestVulnPooler_R-VULN_015_BlockHoldsThroughDrainVariantD | 256.5 | platform | repeated | 101.7 | drain variants A-E, switchover and failover again, with vuln blocks |

Split: set-up steps 442, `make e2e` outside the listed tests 134, teardown 13; classes client 0 / repeated 155 / once 0 (seconds outside subtests, 102, are inside these).

#### e2e (oci-long): job 135952612111 (821 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestOCILong_R-REPO_058_DrainOfTheNodeOfAMirrorPass | 266.1 | oci | repeated | 0.0 | twin of TestNPMHA_R_REPO_058_DrainOfTheNodeOfAMirrorPass |
| TestOCILong_R-OCI_011_DrainOfThePodThatReceivesAPush | 61.3 | oci | client | 0.0 | drain of the pod that receives a 300 MiB push (OCI upload session) |

Split: set-up steps 349, `make e2e` outside the listed tests 131, teardown 14; classes client 61 / repeated 266 / once 0 (seconds outside subtests, 0, are inside these).

#### e2e (cold-crash): job 136002849164 (630 s, success)

| top-level test | s | owner | class | seconds outside its subtests | note |
|---|---:|---|---|---:|---|
| TestColdCrash | 151.0 | carrier | repeated | 0.0 | pod crash during a cold install, once per format client (npm, NuGet) |

Split: set-up steps 327, `make e2e` outside the listed tests 139, teardown 13; classes client 0 / repeated 151 / once 0 (seconds outside subtests, 0, are inside these).

#### e2e (upgrade-release): job 135919761207 (16 s, success)

No test report in the run (see Not measured).

### 3.7 Perf legs of the nightly (job 136046183602 Latency 548 s; job 136049926697 Vulnerability scanning performance 408 s)

`test-performance.json` [V] has `TestR_DEB_010_DelayBound` 208.0 s (two 104 s runs, with Valkey and with Valkey stopped; the Debian index delay bound: client class, a measurement), `TestChangePropagation` 44.4, `TestJobPickup` 30.1, `TestR_API_055_...` 22.6 + 16.1, `TestIdempotentCreate` 5.5, `TestR_NPM_010_ThousandVersions` 2.5, the rest under 2 s; step 452 s. `test-vuln-perf.json`: `TestR_VULN_028_PerformanceRun` 205.5 s (V-1 import of the npm archive 61.6, V-5 block check on a cached download 54.7, V-2 39.8, V-7 19.9) and `TestR_VULN_028_TheSeededInstallation` 11.7; the perf step is 315 s. Both legs spend 79 to 82 s on infra (stack, Go) of 408 to 548 s.

</details>

## 4. What a format costs today

### 4.1 Which minutes count for a format

For a format F, the cost of a push is the sum of: (a) **its own e2e leg**, whole (the leg exists only because F exists): set-up steps, `make e2e` outside the tests, teardown and in-test set-up are **infra**, the tests are client / repeated; (b) its **integration packages** (client and repeated by test name; `oci` also the 35 s conformance suite); (c) the format-specific **Playwright journeys** in access-long; (d) its **UI screens**, proportional to shots (repeated, [I][J]); (e) the **client image load** of F in shared legs that run F's client (ci, vuln: npm and NuGet; infra); (f) the cases of F inside shared legs (the vuln leg's npm and NuGet cases). Not included: unit tests (not additive), anything in the shared legs that would exist without F. The generic format has no leg and no client; it has 72 shots of UI.

For the nightly the same rule gives: npm = npm-ha + npm-ha-soak + 81 % of cold-crash (the 122.8 s npm subtest of 151 s; the NuGet subtest is 28.2 s; the split of the leg's infra by that ratio is [I]); NuGet = nuget-ha + 19 % of cold-crash; OCI = oci-long; Debian = the `TestR_DEB_010_DelayBound` 208 s of the Latency leg (the leg's own 340 s of other tests and infra is not Debian's); Ansible and generic = none [V: no leg or test of the nightly exists for them].

**The carriers.** Eight nightly legs (ha-suite 35.7 min, ha-faults 32.5, ha-pooler 24.2, drain-roles 20.7, drain-load-b/-c/-e 20.6 / 21.0 / 20.8, drain-load-pooler 25.3 = 200.7 min) inject platform faults under the npm client's load (drain-load: npm and NuGet together). The fault is not a format's, so I do not charge them to npm or NuGet in the tables; the clients are the carrier. They are the reason the answer to "what does a format cost" has a second reading: if each new format is added to the load as NuGet was (section 5, candidate 2), each of these legs also grows (the client image load of two formats is already 74 to 112 s per drain leg).

### 4.2 Per push (minutes of runner time), run 2 = today

| format | infra min | client min | repeated min | total min |
|---|---:|---:|---:|---:|
| npm | 11.3 | 5.7 | 21.1 | **38.0** |
| nuget | 18.0 | 7.2 | 7.1 | **32.3** |
| oci | 11.3 | 6.2 | 8.5 | **25.9** |
| deb | 9.8 | 11.7 | 3.9 | **25.4** |
| ansible | 12.8 | 5.3 | 3.2 | **21.2** |
| generic | 0.0 | 0.0 | 0.5 | **0.5** |
| **sum of six** | 63.1 | 36.0 | 44.2 | **143.3** |
| **mean of six** | 10.5 | 6.0 | 7.4 | **23.9** |
| **mean of the five with a client** (without generic) | 12.6 | 7.2 | 8.7 | **28.6** |

Composition of the six rows (min; the parts are `fcost.py` output, run 2) [I]:

| format | own e2e leg wall | of which infra | client | repeated | integration client / repeated | Playwright journeys (client / repeated) | UI (shots) | client images in ci + vuln | vuln leg cases | oci conformance |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| npm | 23.8 | 9.9 | 1.1 | 12.8 | 3.8 / 2.8 | 0.0 / 0.4 | 5.1 (804) | 1.3 | 0.8 | 0.0 |
| nuget | 22.4 | 14.4 | 3.7 | 4.2 | 3.4 / 1.1 | 0.0 / 0.2 | 1.6 (252) | 3.7 | 0.0 | 0.0 |
| oci | 16.0 | 11.3 | 1.7 | 3.1 | 3.9 / 1.0 | 0.0 / 0.0 | 4.4 (696) | 0.0 | 0.0 | 0.6 |
| deb | 12.3 | 9.8 | 2.2 | 0.4 | 9.4 / 1.6 | 0.1 / 0.1 | 1.9 (294) | 0.0 | 0.0 | 0.0 |
| ansible | 16.1 | 12.8 | 2.8 | 0.5 | 2.3 / 0.2 | 0.1 / 0.1 | 2.4 (384) | 0.0 | 0.0 | 0.0 |
| generic | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 / 0.0 | 0.0 / 0.0 | 0.5 (72) | 0.0 | 0.0 | 0.0 |

The infra figure of the own leg includes set-up steps, `make e2e` outside the tests, teardown, the in-test set-up (seconds outside subtests) and the smoke test of the client pods. "Client images" are the npm and NuGet client image loads in the ci and vuln legs. The vuln column is the format's own cases in the vuln leg.

Run 1 (44646960056, without the limits cases, with queue contention of the nightly), for the spread:

| format | infra min | client min | repeated min | total min |
|---|---:|---:|---:|---:|
| npm | 10.4 | 5.4 | 21.8 | **37.6** |
| nuget | 18.7 | 5.5 | 6.3 | **30.5** |
| oci | 9.5 | 5.1 | 8.9 | **23.5** |
| deb | 10.4 | 11.6 | 4.0 | **26.0** |
| ansible | 10.7 | 4.9 | 3.4 | **19.0** |
| generic | 0.0 | 0.0 | 0.5 | **0.5** |
| **sum of six** | 59.7 | 32.5 | 44.9 | **137.1** |
| **mean of six** | 10.0 | 5.4 | 7.5 | **22.9** |
| **mean of the five with a client** (without generic) | 11.9 | 6.5 | 8.9 | **27.3** |

Run 1 vs run 2 per format leg (own leg wall, s): npm 1382 / 1428, nuget 1243 / 1341, oci 801 / 961, deb 765 / 739, ansible 821 / 964 [V]; run 2 adds the limits cases (npm 17.0, NuGet 35.0, OCI 56.4 over three tests, Debian 68.1, Ansible 22.3 s) and the OCI probe 2.0 s.

What each leg is made of, run 2, in seconds [V for the steps and tests, I for the gap and the in-test set-up]: **npm** 1428 = set-up steps 324 + `make e2e` outside the tests 134 + teardown 17 + in-test set-up 118 + client tests 65 (matrix 48.1, limits 17.0) + repeated 766 + smoke 4; **nuget** 1341 = 419 + 285 + 24 + 134 + client 225 (push 36.1, push retry 54.8, limits 35.0, restore, remote, unlist/relist/delete, clients, exe) + repeated 254; **oci** 961 = 454 + 155 + 14 + 52 + client 100 + repeated 185 (mirror pass with clients 174.3) + smoke 1; **deb** 739 = 354 + 103 + 12 + 116 + client 131 (local 90.7, rotation 60.7, limits 68.1, before taking out their in-test set-up) + repeated 22 + smoke 1; **ansible** 964 = 567 + 100 + 15 + 80 + client 168 + repeated 31 + smoke 3. The Ansible leg also installs Node and the Playwright browser (120 s) for its docs journey, the NuGet leg frees disk (108 s) and loads a 107 s client image.

### 4.3 Per nightly (44625277245)

| format | infra min | client min | repeated min | total min |
|---|---:|---:|---:|---:|
| npm | 26.4 | 3.7 | 69.0 | **99.1** |
| nuget | 11.7 | 0.0 | 19.7 | **31.4** |
| oci | 8.2 | 1.0 | 4.4 | **13.7** |
| deb | 0.0 | 3.5 | 0.0 | **3.5** |
| ansible | 0.0 | 0.0 | 0.0 | **0.0** |
| generic | 0.0 | 0.0 | 0.0 | **0.0** |
| **sum of six** | 46.4 | 8.2 | 93.1 | **147.6** |
| **mean of six** | 7.7 | 1.4 | 15.5 | **24.6** |
| **mean of the five with a client** (without generic) | 9.3 | 1.6 | 18.6 | **29.5** |

| format | legs (job ids) | wall min |
|---|---|---:|
| npm | e2e (npm-ha) 135919761224; e2e (npm-ha-soak) 135949011795 (red: `TestNPMPerf` failed); 81 % of e2e (cold-crash) 136002849164 | 49.2 + 41.3 + 8.5 = 99.1 |
| nuget | e2e (nuget-ha) 136002849245; 19 % of e2e (cold-crash) | 29.4 + 2.0 = 31.4 |
| oci | e2e (oci-long) 135952612111 | 13.7 |
| deb | the DelayBound test of Latency 136046183602 | 3.5 |
| ansible, generic | none | 0 |

npm and NuGet have no client-class test in these legs except `TestNPMPerf` (276 s, red, npm-shaped k6 scripts; client by my call) and none at all for NuGet: everything else in their nightly legs is drain, switchover, failover, pod crash and mirror HA with the client as load (repeated). Of the 99.1 npm minutes, 26.4 are infra (set-up steps, `make e2e` outside the tests, teardown, in-test set-up; cold-crash's share included).

### 4.4 Mean and projection to 25 formats under today's structure

Model [I]: total(25) = total(now) + 19 x mean, with the mean of the five formats that have a client as the main line (generic has no leg and no client and is not what a new registry type looks like) and the mean of six as the lower line. Today's structure means: every format gets one leg of its own in the push, its integration packages in shard b (the Makefile rule: a new package lands in b), its UI screens in the layout job, and no nightly leg unless it copies npm, NuGet or OCI.

| quantity | now | at 25 formats, mean of five | at 25 formats, mean of six |
|---|---:|---:|---:|
| runner min per push | 396.0 | 939 | 850 |
| runner min per nightly (if new formats follow the mean of what exists) | 682.9 | 1244 | 1150 |
| runner min per nightly if every new format has Debian's or Ansible's shape (no nightly leg) | 682.9 | 683 | 683 |
| runner min per nightly if every new format copies OCI's (oci-long, 13.7) | 682.9 | 943 | |
| runner min per nightly if every new format copies npm's (99.1) | 682.9 | 2566 | |

The push mean of five is 12.6 infra + 7.2 client + 8.7 repeated min. Assumptions to check: the mean carries over to the new formats (the five formats range 21.2 to 38.0 min); legs for the new formats are not skipped by the path filter (both measured pushes touched shared code); the per-shot UI time is uniform; unit tests add nothing.

**Wall clock if the legs keep their shape** [I]:

* **Push e2e legs run in parallel** and each is 12.3 to 23.8 min, so they do not lengthen the push by themselves, but they need runners: a push already holds 6 large and 4 GitHub-hosted legs at once; at 25 formats it is 25 format legs + 5 shared ones. The large pool is the unknown: it served 5 to 6 concurrent legs in the two pushes, queued `e2e (npm)` 895 s in run 1 while the nightly held it, and in the nightly runs three at a time by design (Q-ARCH-431). Not measured: the pool size.
* **Integration shard b is the critical path today** (run 2: 41.1 min, then the coverage jobs to 51.7 min). One average format adds 362.6 s (mean of the five; client+repeated of its packages, `oci` incl. conformance) = 6.0 min, shard b has 45 min of job timeout and 40.9 min of run: the first additional format of average size crosses it; 19 more formats make shard b about 156 min and the push about 166 min wall (shard b ends, then 10.6 min of coverage jobs, as in run 2) unless the shards are cut again. (Deb alone is 658 s, Ansible 152 s: the spread is large.)
* **UI layout** is 32.7 min as a job (run 2; the render step 28.9) with a 75-min job timeout; one format adds 486 shots x 0.378 s = 183 s on average; the job passes 75 min after about 14 more formats and is about 91 min at +19 [I]. It passed 75 min on 2026-11-26 with screens of the existing formats alone and renders in five legs since ([3.5d](#35d-the-parts-of-the-render-set-q-arch-1071-2026-11-26)): a format's 183 s are about 37 s of each leg's wall time.
* **Nightly:** the wall clock is lane 1 (243.8 min of legs, 299.2 min observed). If the new formats' nightly legs are spread over the three lanes the lanes grow by (19 x 29.5)/3 = 187 min each in the mean-of-five case, so the wall goes from 299 to about 486 min; if every new format follows OCI's shape it is +87 min.

## 5. The largest candidates

Ranked by the larger of the push and nightly minutes at stake: the measured minutes of the thing that would move. What is saved depends on the replacement tier, which I did not design or measure. "True" = what would have to be true to move it to a cheaper tier.

| # | candidate | per push (min) | per nightly (min) | evidence | what would have to be true |
|---|---|---:|---:|---|---|
| 1 | **Fixed cost of every kind leg**: set-up steps, `make e2e` outside the tests, teardown (contains `make dev-up`, image loads, client images, Go modules, Playwright install, free disk) | 95.1 of 172.6 e2e min; `dev-up` alone 25.8; mean 596 s per format leg | 240.6 of 658.1; `dev-up` alone 67.5 | section 2.3, `cats_*.csv`; the five format legs spend 469 to 728 s in fixed steps = 33 to 71 % of their wall (OCI 623 of 961 s, Ansible 682 of 964 s, npm 475 of 1428 s) | a format's tests must not need a cluster bring-up of 2.5 to 3.5 min of their own, or sets of several formats must share a cluster without one format's leg growing with another's (the rule "a format adds a constant and nothing to another format's leg"); or the cases of a format move to a tier without a cluster |
| 2 | **Drain, switchover, failover, pod crash under a client load, repeated across 12 legs** (npm-ha, nuget-ha, drain-load-b/-c/-e/-pooler, ha-suite, ha-faults, ha-pooler, drain-roles, cold-crash, npm-ha-soak) | | 331.2 (of which fixed steps 97.6, tests I class repeated 106.0) | drain variant A in `TestE14Drain` 191.8 s (the k6 base case, push), `TestNPMHA` 588.5, `TestNuGetHA` 637.0, `TestDrainRoles` 766.2, `TestVulnLong...DuringFailures` 85.8, `TestCIHADrain` 58.9; the PostgreSQL switchover in `TestE13Failover` 50.0, `TestNPMHA` 152.7, `TestNuGetHA` 184.5, `TestHAPooler_Switchover` 165.2, `TestVulnLong...` 53.9, `TestNPMHA_R_REPO_053...` 120.4; the Valkey failover in `TestNPMHA` 143.0, `TestNuGetHA` 215.4, `TestHAFaults_...PlannedFailover` 151.8, `TestVulnLong...` 41.9, `TestNPMReplicas` 49.7, `TestAlerts...Flapping` 89.5; the header of `test/e2e/nuget_ha_test.go`: "The scenarios are those of TestNPMHA, and so are their pass conditions; the shared harness (drainVariantA, runLoadFault) is in npm_ha_test.go" | one platform leg runs each scenario once with one load; a format's client contributes a one-client case (like the R-LIM-020 cases, 17 to 68 s) |
| 2a | of which **drain-load-b / -c / -e / -pooler**: the same `drainUnderLoad` flow, a different victim, npm and NuGet load, four clusters | | 87.6 (20.6 + 21.0 + 20.8 + 25.3); fixed steps of b, c, e: 482.6 / 500.6 / 487.9 s | test times 752.4, 757.4, 760.1, 768.5 s; `make e2e SET=drain-load` already runs b, c and e in one cluster for local runs (`deploy/dev/e2e.sh`); vuln-long repeats variants B, C, E (96.5 + 123.6 + 88.4 s) and vuln-pooler variant D (154.8 s) with vuln blocks | one cluster for b, c, e would save at most 2 x 490 s = 16.3 min (CI cut it into three legs after the runner of the single leg was lost three times, Q-HA-242, comment in `e2e.sh`) |
| 2b | of which **npm-ha + nuget-ha**: the same three scenarios twice | | 78.6 (49.2 + 29.4) | nuget-ha tests I class repeated 1151.7 s of 1765 s: drain A 637.0, Valkey failover 215.4, switchover 184.5, mirror status 114.8; npm-ha 2370 s, among them seven mirror-pool tests 1539.7 s (R-REPO-053/054/058; OCI has a twin, `TestOCILong_R_REPO_058...` 266.1 s) | R-ARCH-024's criterion is a drain "during 100 npm ci, 20 npm publish, 100 dotnet restore and 20 dotnet nuget push" (`nuget_ha_test.go`): that load can be one platform test, and NuGet's own case shrinks to its client |
| 2c | of which **npm-ha-soak** | | 41.3 | `TestNPMHACrash` 1436.2 s (ten force-deletes over 20 min), `TestNPMMirror_..._ClientsFirst` 357.9 s again, `TestNPMPerf` 276.2 s (red) | pod crash is a platform scenario (also `R_REPO_053` pod crash 189.8 s, `TestColdCrash` 151.0 s); a soak is time-based by design |
| 3 | **Format-independent behaviour inside the five format e2e legs** (class repeated) | 21.0 (npm 12.8, NuGet 4.2, OCI 3.1, Ansible 0.5, Debian 0.4) plus 8.3 of in-test set-up in those legs | the mirror clients-first again in npm-ha-soak 6.0 | `TestNPMMirror_..._ClientsFirst` 358.9 + NuGet 126.6 + OCI 174.3 = 659.8 s (11.0 min) per push; the same behaviour exists in process: `test/integration/mirror/preempt_test.go:54` `TestR_REPO_055_AClientFetchThatHasToWaitPreemptsThePassOfAnotherProcess` 7.7 s; replicas: `TestNPMReplicas` 191.9 s vs `TestR_NPM_010_PublishThenViewOnAnotherReplica` 19.3 s (`documents_test.go:53`, 100 rounds, Valkey up and down) + `TestR_ARCH_012_ReadYourWritesAcrossReplicas` 7.7 s; collapse: `TestNPMCollapse` 128.1 s vs `TestR_NPM_024_FiftyConcurrentRequestsOverThreeReplicasCauseOneUpstreamRequest` 6.8 s + `proxy/TestCollapse` 37.1 s + `TestR_NUGET_031_...` 12.5 s | the in-process or kit case asserts the same thing without a client, and the e2e keeps the one case only a client can show |
| 4 | **Integration packages of the formats**, in the three shards | 30.2 (client 23.5 + repeated 6.7; Debian 658 s, npm 399.6, NuGet 272.3, OCI 331.6, Ansible 151.9 s) | | section 3.2; shard b 40.9 of its 45 min | Debian's index and signing tests are format-only and stay; the repeated ones (action maps, `TestR_AUTHZ_007_DebActionMapOfTheVirtualClass` 38.0 s; replica and concurrency tests) are what the kit (check 13 authz paths, check 5 merge) already runs per format at the unit tier |
| 5 | **UI render set** | 32.7 (the render step 28.9; format-named screens 15.7, 54.5 % of the shots) | | section 3.5 | the render per format covers what the format's page adds (setup, settings, package page); layout of shared components is walked once |
| 6 | **vuln-long + vuln-pooler**: the blocks through drain variants A to E and the failovers, two legs | | 50.2 (36.1 + 14.1); the repeated tests 938.8 s = 15.6 | `TestVulnLong_..._BlockHoldsThroughDrainVariants` 402.8 s, `...DuringFailures` 183.5, `...SwitchoverDuringEvaluation` 96.0, `TestVulnPooler...` 256.5 | the block is asserted at a cheaper tier and the drain is not repeated per feature |
| 7 | **Client images loaded per leg** (`Load or build the ... clients image`) | 11.9 (ci 146 s, vuln 154 s of it) | 24.2 (npm 7.1, NuGet 15.3, OCI 1.8) | cats; NuGet 36 to 146 s per leg | no leg loads an image of a format it does not test; the NuGet image dominates |
| 8 | **Alerts leg** (not format-driven): fault injection again for the alert rules | | 43.8 | `TestAlerts_R_OPS_046_*` 90 to 372 s each | outside this question, listed for completeness |
| 9 | **A skipped leg still runs a runner**: `e2e (bastion)` when the change does not touch the Bastion | 2.2 (130 s, 117 s of it freeing disk on a GitHub-hosted runner) | | run 1 job 135994996062, run 2 job 136146450996 | the "does it apply" check runs before the runner is taken |
| 10 | **Three integration stacks** (a suspect) | 3.0 for `make integration-up`; 9.2 with every non-test step of the shards | | section 2.3 | refuted as a large cost: not worth moving |

### 5.1 The known suspects, confirmed or refuted

* **"The load legs repeat the same drain, failover and switchover scenario with npm and with NuGet": confirmed.** `nuget-ha` (29.4 min) runs the three scenarios of `npm-ha` (49.2 min) with a NuGet load added; the code header says so and the harness is shared (`drainVariantA`, `runLoadFault`). The four drain-load legs differ in the victim, not the load (test times 752.4 to 768.5 s); variants B, C, E and D are repeated again in vuln-long (402.8 s) and vuln-pooler (256.5 s).
* **"Every kind leg brings up its own cluster with the whole dev profile and loads its client images": confirmed.** `make dev-up` is 154 to 186 s in each of the 9 push legs and 147 to 210 s in each nightly leg (25.8 and 67.5 min); client images are 11.9 min per push and 24.2 per nightly; all fixed steps are 55 % of the e2e minutes of a push (37 % of the nightly's).
* **"Each of the three integration shards brings up the stack": true, and not large.** 46 to 64 s of stack per shard (3.0 min of the shards' 113.3 per push); all non-test steps of a shard are 182 to 187 s. The shards' real issue is that b is at 40.9 of 45 min.
* **"The UI render set grows with every screen and every format": confirmed as an inference.** 1,733 s in the render step (run 2); format-named screens are 54.5 % of the shots; one average format adds 183 s; the per-shot time is not measured.

## 6. What a format's own leg is made of, one line each [V/I]

* **npm** (23.8 min): the matrix of 8 client versions (48 s) and the limits case (17 s) are the only client tests; 766 s repeated (mirror clients-first 359 s, replicas 192 s, collapse 128 s, upstream 84 s, endpoint 80 s); infra 10.0 min.
* **NuGet** (22.4 min): client 225 s (push, push retry, limits, restore, remote, unlist/relist/delete), repeated 254 s (mirror 127 s, collapse 69 s, endpoint 43 s, partner 40 s); infra 14.4 min with a 107 s client image and 108 s of disk freeing on the GitHub-hosted runner.
* **OCI** (16.0 min): client 100 s (limits 56, engine mirror 41, local 21), repeated 185 s of which the mirror pass with clients 174 s; infra 11.3 min with the 90 s OCI client images.
* **Debian** (12.3 min): client 131 s (local 91, rotation 61, limits 68), repeated 22 s (virtual 76 s of which about 64 s is seeding and waiting for the index merge); infra 9.8 min.
* **Ansible** (16.1 min): client 168 s (auth 69, local 54, docs 27 + 7 + 15 + 7 + 5), repeated 31 s; infra 12.8 min including Node and Playwright 120 s.

## 7. Not measured

* **Unit tests per format.** `unit tests` is one job of 12.3 min (run 2); 234 packages overlap, so package times do not add; only the package wall times of section 3.3 are known (upper bounds). The share of the unit job that is a format's was not measured. Measured since, from a later run: [section 14](#14-the-three-measurements-section-7-left-open-from-the-runs-of-2026-11-20-to-2026-11-23-read-on-2026-11-24).
* **UI layout per screen.** The report has no timings; the per-screen time is step time divided by shots. Admin vs list screens could differ. Measured since from the job's log, per pair of screen and kind ([3.5d](#35d-the-parts-of-the-render-set-q-arch-1071-2026-11-26)).
* **Playwright per spec** for every leg except access-long and vuln (run 2); the Playwright journeys of the ansible-docs, bastion and upgrade legs are inside their Go test times only; run 1 has no Playwright report downloaded.
* **Integration classes** are by test name for the 14 format packages only (`npm`, `nuget`, `ansible*`, `deb*`, `oci*`, `registry`); I did not read the 1,645 tests. I read two to confirm the e2e duplicates (`documents_test.go:53`, `preempt_test.go:54`). Format tests inside platform packages (`mirror`, `proxy`, `virtual`, `itempublish`, `vuln*`) are counted as platform. The `registry` package is counted as OCI by its name and by the Makefile shard rule (oci%, registry), not by reading it.
* **Class calls of e2e tests** are by rule and by test name with reading of the code only for `TestDebVirtual`, `TestNPMReplicas` (head), `TestNPMUpstream` (subtest names), `TestNuGetHA` (header), the limits tests (`limits_clients_env_test.go`, `oci_limits_test.go` headers) and `e2e.sh`. Mixed tests (npm replicas: ETag/validator parts are npm-document specific, the replica and Valkey parts are not) are called by their larger part; I did not split a test.
* **Subtests** beyond the first level are not summed; a few 100+ s subtests are named in the notes.
* **Skipped legs:** `fuzz npm`, `fuzz nuget` (30 min each) and `compatibility with the latest release` were skipped in both pushes (0 s) and are not in the nightly; their cost when they run is unknown. `upgrade-release` took 16 s because the schedule leaves it out.
* **Billing and runner size.** Minutes are wall time; large, GitHub-hosted and self-hosted minutes are counted alike. CPU, memory and cost per class were not measured.
* **Queues and pool size.** Queue time per job is in the job records but I did not derive the size of the large pool; the nightly's is three by design, the push's is between 5 and 6 concurrent in the two samples.
* **One nightly sample, two push samples.** The nightly was red on `e2e (backup)` (including its point-in-time step), `e2e (npm-ha-soak)` and `e2e (drain-load-pooler)`; their durations are counted as measured, and a green run could be shorter or longer. The nightly is a dispatch of all legs; a scheduled night may skip legs. Spread between the two pushes: e2e legs +11.5 min (161.1 to 172.6); the added limits cases and the OCI probe are 200.8 s (3.3 min) of test time; the rest (and the effect of the nightly dispatch that shared the large runners during run 1) was not isolated [I].
* **A push that touches one format** (computed from the parts of later runs in [section 14](#14-the-three-measurements-section-7-left-open-from-the-runs-of-2026-11-20-to-2026-11-23-read-on-2026-11-24), with a second and a third nightly). Both pushes touched shared code and ran every leg they started (none of the e2e legs gates the release, Q-ARCH-457); the cost of a push that touches only one format's files is not measured. Under the rule of [Q-ARCH-540](../spec/architecture.md#q-arch-540--a-formats-e2e-leg-runs-on-a-push-only-when-that-formats-own-code-changed) such a push runs that format's leg and `push`, `access-long` and `ci`, which run on every change; npm's leg runs for npm's own paths or shared code, and NuGet's is scoped like the others since 08d6f014b ([which e2e legs a change runs](releasing.md#which-e2e-legs-a-change-runs)).
* **Generic format.** No leg, no client; its UI screens (72 shots) are the only cost I can attribute to it, and the `files` integration package is counted as platform.
* **Per-format cost of the carrier legs** is not charged to a format (section 4.1); if one charges drain, failure and pod-crash legs to the client that loads them, npm would carry 99.1 + (ha-suite, ha-faults, ha-pooler, drain-roles) 113.1 = 212.2 min and NuGet would add half of four drain-load legs; I did not compute that variant as a table.
* **Playwright and other artifacts not opened:** the `e2e-ansible-artifacts-ansible`, `e2e-*-artifacts-*` and `profile-*` artifacts (logs, cluster evidence, coverage profiles); the job logs were read only to confirm the path-filter decision of eight legs.
* **Wall-clock projections** rest on three assumptions I could not check: the large pool grows with the number of legs, the per-format test time of a new format equals the mean, and a new format's integration package lands in shard b (Makefile comment, not a test).

## 8. Integration shards on 2026-11-21 (run 44948103795)

Measured once on 2026-11-21 for [Q-ARCH-565](../spec/architecture.md#q-arch-565--the-integration-tests-run-in-four-shards-the-fourth-takes-the-virtual-areas-and-the-security-checks), the cut of the fourth shard, from Test and Release 44948103795 (push of `452cd31f`, the day's last whole run, green). Sources: the job and step records (`gh api repos/guided-traffic/quader/actions/runs/44948103795/jobs --paginate`, `.../actions/jobs/<id>`) and the `go test -json` streams of the artifacts `test-integration-a`, `-b` and `-c`; a package's seconds are the `Elapsed` of its package-level `pass` event, its tests the top-level tests with an end event [V]. The three shards ran by the rule of Q-ARCH-544; "shard now" is where the rule of Q-ARCH-565 puts the area. Nothing was re-run for it.

### 8.1 The jobs, and the part of a shard that does not depend on its packages (seconds)

| shard | job id | runner class | job | job set-up | checkout | Go | Go modules | tools, Compose, Docker login | `make integration-up` | test step | of it: build of the test binaries to the first event | packages | between packages | OCI conformance with its upload | uploads | `make integration-down` | post steps and gaps |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| a | 136979786150 | self-hosted | 2291 | 2 | 7 | 21 | 59 | 1 | 48 | 2129 | 43.4 | 2064.3 | 21.3 | 0 | 7 | 11 | 6 |
| b | 136979786248 | self-hosted | 2601 | 3 | 2 | 31 | 81 | 2 | 53 | 2403 | 97.5 | 2205.7 | 99.8 | 0 | 10 | 11 | 5 |
| c | 136979786105 | self-hosted | 2525 | 3 | 8 | 26 | 78 | 2 | 41 | 2314 | 46.3 | 2218.5 | 49.2 | 29 | 8 | 10 | 6 |

* **The jobs [V]:** a 38.2, b 43.4 and c 42.1 minutes of their 45, 123.6 runner minutes; b stood six seconds under the 43.5 minutes at which the plan cuts a shard (the plan's rule of 2026-11-20). All three ran on the `self-hosted` class (`wds18-small-runner-*`) and started 15 s after the run.
* **The steps outside `make test-integration` [V]:** 162, 198 and 182 s (a, b, c; c without the 29 s of the OCI conformance suite and its upload): checkout and Go with its modules 87 to 114 s, the stack's start 41 to 53 s, uploads 7 to 10 s (b's coverage profile is the largest, 32 MB), teardown 10 to 11 s.
* **Inside the test step [I]:** from the step's start to the first event of the JSON stream is the build of the test binaries with `-coverpkg=./...` and the start of the first package (43 to 98 s, larger with more packages); between the end of one package and the start of the next are 21 to 100 s, about 2.4 s per package.
* **A model [I]:** job ≈ 210 s + 3.7 s per package + the packages' seconds (+ 27 s for the OCI conformance suite on c). It gives 2308, 2575 and 2530 s against the measured 2291, 2601 and 2525 (within 26 s). The 210 s are the steps outside the test step (about 180 s) and the part of the build that does not grow with the packages (about 30 s, fitted from a and b); the 3.7 s per package are its share of the build and its start.
* **What a fourth shard costs per push [I]:** its fixed part, about 210 s = 3.5 runner minutes on the `self-hosted` class; the packages' seconds and the 3.7 s per package do not change with the number of shards. The four shards below hold about 127.0 runner minutes against the model's 123.5 for three. The shards run side by side, so the wall time of the integration tier falls from b's 43.4 to the longest of the four, about 33 minutes; in that run `UI layout checks` ended at 42.2 minutes, so the push's wall time would fall by about a minute and the coverage jobs, which need the shards, could start about ten minutes earlier.

### 8.2 The four shards of Q-ARCH-565, from these package times [I]

| shard | what the rule gives it | packages | packages' seconds | expected job (min) |
|---|---|---:|---:|---:|
| a | every `<format>local`; `coordination`, `mirror`, `npm`, `nuget`, `proxy` | 8 | 1694 | 32.2 |
| b | every other area, every new platform area among them | 32 | 1518 | 30.8 |
| c | every `<format>remote`; `api`, `backup*`, `restore*`, `storage*`, `postgres`, `blob`, `valkey`, `bastion*`; the OCI conformance suite | 16 | 1666 | 32.7 |
| d | every `<format>virtual` (the platform area `virtual` among them); `ci`, `vuln*`, `malware*`, `sign*` | 16 | 1611 | 31.3 |

Every shard keeps 12 to 14 minutes below its limit of 45 and about 11 to 13 below the mark of 43.5. A new format adds one area to each of a, c and d; a new security check adds to d; every other new platform area adds to b.

### 8.3 Every package (seconds of the package-level event)

<details>
<summary>The 72 integration packages of run 44948103795 by their shard then, with their shard now</summary>

| area (test/integration/...) | shard then | s | top-level tests | shard now |
|---|---|---:|---:|---|
| npm | a | 415.4 | 107 | a |
| ci | a | 370.7 | 95 | d |
| mirror | a | 268.5 | 58 | a |
| nuget | a | 255.7 | 93 | a |
| coordination | a | 243.1 | 29 | a |
| deblocal | a | 211.2 | 26 | a |
| proxy | a | 190.3 | 70 | a |
| ansiblelocal | a | 57.1 | 22 | a |
| ocilocal | a | 52.4 | 18 | a |
| **sum of shard a** | | **2064.3** | **518** | |
| debvirtual | b | 271.3 | 14 | d |
| repository | b | 176.2 | 38 | b |
| limits | b | 126.2 | 18 | b |
| files | b | 115.8 | 57 | b |
| postgres | b | 102.6 | 51 | c |
| identity | b | 101.8 | 64 | b |
| querybudget | b | 85.7 | 7 | b |
| malware | b | 80.9 | 19 | d |
| authz | b | 80.1 | 50 | b |
| uploads | b | 78.0 | 18 | b |
| blob | b | 72.8 | 18 | c |
| packages | b | 71.2 | 18 | b |
| transfer | b | 65.6 | 14 | b |
| projects | b | 64.8 | 26 | b |
| login | b | 55.7 | 23 | b |
| server | b | 53.0 | 4 | b |
| ansiblevirtual | b | 46.5 | 14 | d |
| importer | b | 46.0 | 17 | b |
| registry | b | 44.7 | 17 | b |
| ocivirtual | b | 44.5 | 16 | d |
| oci | b | 39.2 | 13 | b |
| audit | b | 38.6 | 22 | b |
| debkeys | b | 38.0 | 14 | b |
| smoke | b | 35.0 | 11 | b |
| signatures | b | 29.3 | 7 | d |
| uiassets | b | 28.7 | 2 | b |
| endpoints | b | 28.0 | 5 | b |
| overload | b | 26.6 | 3 | b |
| itempublish | b | 24.0 | 9 | b |
| roles | b | 21.8 | 6 | b |
| mirrorapi | b | 21.0 | 8 | b |
| restoreversions | b | 17.7 | 4 | c |
| upstream | b | 15.1 | 6 | b |
| tls | b | 13.2 | 4 | b |
| search | b | 12.5 | 5 | b |
| signing | b | 11.8 | 2 | d |
| apikey | b | 9.5 | 3 | b |
| virtual | b | 5.7 | 6 | d |
| storageverify | b | 4.4 | 2 | c |
| testenv | b | 2.2 | 7 | b |
| cmd/seed | b | 0.2 | 0 | b |
| idapi | b | 0.1 | 0 | b |
| stack | b | 0.1 | 0 | b |
| **sum of shard b** | | **2205.7** | **642** | |
| backup | c | 540.6 | 116 | c |
| vulnsync | c | 249.8 | 62 | d |
| ociremote | c | 157.3 | 40 | c |
| debremote | c | 156.3 | 27 | c |
| bastion | c | 154.1 | 28 | c |
| vulnfindings | c | 149.7 | 47 | d |
| api | c | 141.0 | 32 | c |
| valkey | c | 135.0 | 15 | c |
| vulnapi | c | 123.2 | 29 | d |
| vulnimage | c | 82.9 | 20 | d |
| vulnblock | c | 78.9 | 17 | d |
| ansibleremote | c | 61.8 | 24 | c |
| bastioniface | c | 48.2 | 35 | c |
| bastionreg | c | 46.4 | 14 | c |
| vulnrestore | c | 35.4 | 8 | d |
| vulnaudit | c | 25.6 | 10 | d |
| bastioncache | c | 17.6 | 10 | c |
| bastionshared | c | 6.4 | 13 | c |
| vulnflow | c | 4.9 | 1 | d |
| bastionsetup | c | 3.5 | 1 | c |
| **sum of shard c** | | **2218.5** | **549** | |

</details>

Not measured here: the real minutes of the four shards (the pipeline's first run with them shows them); whether the `self-hosted` pool starts a fourth integration job at once beside the other jobs of a push (in this run every job started within 15 s of the run's start); a second sample of the package times (one run, so a package's spread between runs is not known here; the two runs of section 3.2 differ per package by up to about 15 %, more where tests changed between them).

## 9. A case added after the measurement: an image through a Bastion (2026-11-22)

Measured once, locally, not on a runner: the case `TestOCI_R_BAS_051_ThroughABastion` of the set `oci`
([R-BAS-060](../spec/bastion.md#r-bas-060--tests-of-the-feature-and-what-they-cost), [e2e.md](e2e.md#the-bastion-case-of-the-set-oci)), on a kind cluster of the dev
profile on an arm64 workstation (Docker Desktop, 20 CPUs), run alone twice in a row (`QUADER_E2E_RUN`) and once inside a run of the whole set, [V] from the test's own log line and the `go test -json` report.

| Leg | What it adds | Seconds the leg gains [V] | Data |
|---|---|---:|---|
| `e2e (oci)` | one Bastion release (one replica, the volume backend on an emptyDir, installed beside the build and push of the image), `docker login`, a cold and a warm `docker pull`, a `podman pull`, a Kubernetes pod's pull | 16.7 and 16.4 alone (the release ready after 5.6 and 5.5); 16.7 inside a run of the whole set | an image of two files of 3 and 5 KiB |
| every other leg | nothing: no further client image, no further Bastion, no profile switch (the set's own switch installs the profile `oci`) | 0 | none |

The planner's estimate was about 100 s, 60 of them the release [J in R-BAS-060]. Not measured: the seconds on a runner of the `large` class, where the release and
the pulls may take longer than on the workstation; the first run of the leg in CI shows them.

## 10. Cases removed after the measurement: the formats' repeated integration tests, first step (2026-11-23)

The first step of moving what the formats' integration areas repeat into the format contract's kit removes the integration tests whose
behaviour an existing kit check, a shared area or a unit test already shows once, and adds no kit check. Each test was read against its
cover before it went; a test that asserted something more stayed. Measured once, locally on the developer workstation (20 CPUs, load 4 to
43 while other work ran), [V] from `go test -json`: the removed tests on the commit before the change, each area whole after it.

| Area (shard) | Removed or shortened | Seconds the removed part took [V] | The area after [V] |
|---|---|---:|---:|
| `npm` (a) | the raw delete through `/files/` (check 9, `TestR_NPM_017_RawDeleteOfATarballUnpublishesTheVersion`), the re-decision at commit (`internal/formathost`, `transfer`), the raw deploy (the unit test below) | 6.3 | 399.6 |
| `nuget` (a) | the raw delete and the raw deploy, three engine tests of R-NUGET-015 (`proxy`, NuGet's unit tests of its validator), the planner's two (`virtual`), the auditor (`packages`); R-NUGET-031 keeps its leg with Valkey stopped, where up to three fills commit NuGet's rows at once | 37.3 | 199.2 |
| `mirror` (a) | the byte bound of Debian and of OCI (`TestR_REPO_052_*` of the same area) | 5.9 | 247.1 |
| `registry` (b) | the per-image decision of a scoped token, the tag hidden in the package API (check 13, `path_grants_test.go`) | 5.0 | 57.2 |
| `files` (b) | the path of an OCI session start (`TestR_AUTHZ_005_EveryDecisionOfAnUploadRouteNamesAPathOfThePackage`) | 1.3 | 106.0 |
| `querybudget` (b) | the two `.nupkg` routes of a virtual repository in the statement count, NuGet's two cases of the concurrent cold requests (npm's virtual routes hold the walk) | 24.9 | 194.1 |
| `ociremote` (c) | the negative cache of a tag (`proxy/TestNegativeCache`) | 2.1 | 173.1 |
| `debremote` (c) | `TestR_DEB_019_ASuiteTheUpstreamDoesNotHaveIsRecordedAbsent` waits for a not-found period of 2 s instead of 60 s (64.3 s before, 3.8 after) | 60.4 | 77.4 |
| `ansiblevirtual` (d) | the claim and the planner (`virtual`, Ansible's unit tests), the version hidden by a path grant (Ansible's unit test, `internal/authz`); the environment no longer makes the two callers they used | 8.1 | 25.5 |

Per shard: a 49.5 s, b 31.2 s, c 62.6 s, d 8.1 s, 151 s in all. Added: one unit test, `TestR_STOR_007_NoFormatWithAProtocolOfItsOwnTakesARawDeploy`
(`internal/formats/all`, milliseconds, no data), which holds the refusal of a raw deploy for every registered format. Not measured: the same on a
runner; the seconds every `ansiblevirtual` test saves by the smaller environment.

## 11. An integration test's own installation, before and after the harness's three changes (2026-11-23)

Almost every integration test builds an installation of its own (`testenv.NewStack`). The plan of the installation cost measured on the
same morning, with a probe in an area's package, where its time went [V, that plan's runs on the developer workstation, one replica, no
built UI]: about **1.83 s** an installation, of which the response validator's parse of the API document 0.60 s, the migration's steps
into a new database 0.57 to 0.69 s, the replica's start 0.27 s, its stop 0.22 s (0.199 s of it the harness's drain delay of 200 ms) and
seed, first request and cleanup about 0.1 s. Its split for a runner, computed from the per-test minima of two pipeline runs [I]: about
**2.5 s**, of which the validator about 1.25 s, the migration about 0.55 s and start, stop, seed and a small body 0.55 to 0.7 s. A run
from the main checkout paid 1.73 to 1.78 s more per installation for publishing the locally built UI (375 files) [V].

The three changes take those pieces away without touching a test: the validator's document is parsed once per test binary
([Q-ARCH-580](../spec/architecture.md#q-arch-580--a-test-process-parses-the-api-document-for-its-response-validators-once)), every stack is
a clone of a migrated template with identity rows of its own
([Q-ARCH-581](../spec/architecture.md#q-arch-581--every-stack-of-the-in-process-harness-is-a-clone-of-a-migrated-template-with-identity-rows-of-its-own)),
and a replica of the harness drains for no time and serves the committed placeholder UI
([Q-ARCH-582](../spec/architecture.md#q-arch-582--a-replica-of-the-in-process-harness-drains-for-no-time-and-serves-the-placeholder-ui-unless-its-test-says-otherwise)).

Measured once each, locally, from a worktree (so without a built UI either time), with `test/integration/run.sh -json`, one area per
call, on the developer workstation (20 CPUs) while three other builders ran their own tests: before the first change on instance 2
(06:19 to 06:31, load 4 to 55 over one minute), after the third on instance 1 (06:35 to 06:41, load 10 to 24; the template existed, so no
run paid its one migration). [V] from the `go test -json` streams; "least" is the fastest top-level test of the area, and every top-level
test of these four areas builds an installation.

| Area (shard) | Area before [V] s | Area after [V] s | Least test before [V] s | Least test after [V] s | Median test before / after [V] s |
|---|---:|---:|---:|---:|---:|
| `ansiblelocal` (a) | 56.6 | 20.1 | 1.80 | 0.55 | 2.44 / 0.69 |
| `endpoints` (b) | 29.5 | 16.0 | 2.05 | 0.66 | 2.13 / 1.29 |
| `api` (c) | 210.7 | 101.7 | 1.91 | 0.44 | 3.31 / 1.46 |
| `ci` (d) | 399.2 | 175.3 | 1.89 | 0.43 | 2.74 / 0.90 |
| **sum** | **696.0** | **313.1** | | | |

The same test before and after: `TestR_ANS_012_TheReindexOfAnotherFormatIsNotApplicable` 1.80 → 0.55 s, `TestR_EP_019_TheCacheFillPolicyOfAnEndpoint`
2.05 → 0.66 s, `TestR_API_015_ANarrowedTokenCancelsItsOwnersJobsOnlyWithSettingsWrite` 1.91 → 0.61 s, `TestR_CI_009_ADisabledMappingIsNotEvaluated`
1.89 → 0.51 s: 1.25 to 1.39 s less per installation, as the plan's local split predicts (0.60 + 0.57 to 0.69 + 0.2). The median test of each
area saved 1.41 to 1.70 s [I]. The before run of `api` ended at a load of 55 and one of its tests (`TestKeyRingStatus`, which waits up to 15 s for
the replicas' rings to agree) took 7.1 s after against 3.1 before, so the area figures carry the noise of a shared machine; the per-test
minima carry less of it.

**What the change itself adds** (CLAUDE.md, "Say what it costs"): unit tests of milliseconds (`internal/api/v1/apitest`, the template's name and the
refusal to drop a foreign database in `test/integration/testenv`, no data); in the area `testenv` (shard b) `TestStacksAreClonesOfTheTemplate`
(four stacks, 0.4 to 1.2 s), `TestTemplateFollowsTheMigrations` (two template migrations, one of a step added during development by two
sessions at once and the embedded one again for the next stack, and a failing one-step migration; 2.4 s at a load of 25) and
`TestReplicaOfTheHarness` (three stacks, four replicas, 2.8 to 4.3 s); data: none beyond the template of about 17 MB (17.4 million bytes) that each instance's PostgreSQL keeps between runs. The template's one
migration per day and change of a migration file is paid by the first stack of a run that finds none (about 1 s locally).

**Computed for the pipeline [I]**: with the plan's counts of tests that build an installation per shard (a 257, b 171, c 216, d 354, a
name-matching estimate) and its runner split of 1.95 s less per installation (validator 1.25, migration 0.5, drain 0.2, one stop per test), the
shard jobs of Test and Release 45109360386 (a 34.8, b 30.2, c 33.0, d 34.9 minutes) would take about a 26.4, b 24.6, c 26.0, d 23.4 minutes;
with the 1.3 s measured here per installation as the floor, about 29.2, 26.5, 28.3 and 27.2.

**The areas run on the final tree** (the three changes and the replica's document parsed once per process,
[Q-ARCH-583](../spec/architecture.md#q-arch-583--a-process-parses-the-management-api-document-once-whatever-number-of-apps-it-runs)), once each as
the change's gates, 06:46 to 07:19 at a load of 5 to 56 [V]; every one passed, no test changed. For orientation only, the same area's seconds
in the pipeline run 45109360386 before the change (a runner, coverage on, so not comparable one to one):

| Area (shard) | Local, after [V] s | Pipeline, before [V] s | Area (shard) | Local, after [V] s | Pipeline, before [V] s |
|---|---:|---:|---|---:|---:|
| `testenv` (b) | 30.8 | 2.4 | `bastion` (c) | 119.3 | 184.8 |
| `ansiblelocal` (a) | 37.8 | 65.8 | `postgres` (c) | 111.0 | 97.6 |
| `endpoints` (b) | 15.6 | 28.2 | `uiassets` (b) | 26.2 | 25.5 |
| `api` (c) | 71.1 | 162.8 | `authz` (b) | 68.8 | 78.3 |
| `ci` (d) | 259.3 | 411.5 | `npm` (a) | 209.8 | 475.0 |
| `backup` (c) | 513.1 | 467.3 | `mirror` (a) | 161.3 | 285.2 |
| `nuget` (a) | 84.7 | 271.1 | `malware` (d) | 45.1 | 85.6 |
| `vulnsync` (d) | 133.3 | 278.3 | | | |

`testenv` grew by the harness's own tests: 23.5 s of its 30.8 were `TestTemplateFollowsTheMigrations` at a load near 50, then with three
template migrations; cut to two, the area took 9.0 s and the test 2.4 s at a load of 25; `postgres` keeps databases of its own and does not use the template, and `backup` uses it in its 54 tests on the harness and restores into databases of its own; `uiassets` passes its own UI trees. NuGet's data-port
test `TestR_API_029_TheDataPortReadsTheViewFromPostgreSQL`, which builds an installation without a replica, took 1.36 s locally from a
worktree before the change (the kit move's first builder's run, 2026-11-23) and 0.27 s on the final tree [V].

**The prediction made before the change landed:** the fastest data-port test, which builds an
installation without a replica (`oci`'s data port, NuGet's `TestR_API_029_TheDataPortReadsTheViewFromPostgreSQL`), falls from about 1.9 s to about 0.7 s. If it falls much less,
the runner split of the validator (1.25 s, computed from minima and not separated from the object store's cleanup) was wrong.

**What the first pipeline run after the change showed** (Test and Release 45133371730 of 2026-11-23 beside 45126854432, the run before it;
read from the four shards' `go test -json` records, top-level tests only) [V]: the fastest test of `oci`'s data port fell from 1.89 s
(`TestExistingItemsAreTheLiveFilesOfTheRepository`) to 0.10 s (`TestAManifestWithoutAnnotationsOrSubjectStoresNull`; the first of the two
took 0.11 s), and NuGet's `TestR_API_029_TheDataPortReadsTheViewFromPostgreSQL` from 2.28 s to 0.26 s. It fell further than predicted: what stays of an installation on a runner
(start, stop, seed, a small body) is about 0.1 to 0.3 s, not the 0.55 to 0.7 s of the split above [I]. Of the run's 1,721 tests, 472 took
less than 0.7 s; of the 1,716 of the run before, 96 did. No test failed in either. The shard jobs, with their test step in brackets, in
minutes and seconds [V], beside the minutes computed above [I]:

| Shard | Before | After | Computed before the change |
|---|---|---|---|
| a | 35:04 (31:43) | 22:27 (19:06) | 26.4 |
| b | 31:43 (28:21) | 22:55 (19:51) | 24.6 |
| c | 32:11 (28:52) | 24:48 (20:58) | 26.0 |
| d | 35:08 (31:56) | 20:31 (17:40) | 23.4 |

Each shard now keeps 20 to 24 minutes below its limit of 45; before the change it kept 10 to 13. One run each, on runners whose
neighbours differ between runs.

Not measured: the clone under a runner's load apart from the shards' times above; a run from the main checkout with the
built UI after the change (it pays neither the UI's 1.7 s nor the drain, by construction); any other area before and after.

## 12. The million of R-REPO-045, measured once (2026-11-23)

R-REPO-045's first criterion, an invalidation with an empty path that returns within one second over 1,000,000 cached metadata
entries, is a measurement, not a test
([Q-REPO-481](../spec/repositories-and-proxy.md#q-repo-481--the-million-entries-of-r-repo-045s-criterion-are-a-measurement-the-test-holds-the-invalidations-shape-with-2000)).
Run once with `QUADER_TEST_INVALIDATION_ENTRIES=1000000 test/integration/run.sh -run TestInvalidationAtScale -v ./test/integration/repository/`
on the developer workstation (20 CPUs, instance 2 of the integration stack, 15:18 to 15:20, host load 12 to 18, the cap of 6 cores) [V]:

| Step | Time |
|---|---:|
| Seed 1,000,000 entries (one `INSERT … SELECT generate_series`) and `VACUUM (ANALYZE)` | 15.8 s |
| `Invalidate` with an empty path: one row, one count | **46 ms** (the bound is 1 s) |
| The fold with the product's batch of 5,000 (200 batches), every entry expired, the row folded | 70 s |
| The test in all | 86.4 s |

The same test in the pipeline before the change: 116.8 s (section 3.2, shard b). On 2026-11-23, at a host load of 30 to 110, the
seeding took 74 s and the fold met the statement timeout after 207 s. As a test it now holds the shape with 2,000 entries and a fold
batch of 250: 0.5 to 0.9 s [V]. Not measured: the call on PostgreSQL of the reference environment, and the fold beside a cache that
serves requests meanwhile.

## 13. What the repairs of the tests that depended on the host cost (2026-11-23)

The tests a loaded host broke on 2026-11-23 were repaired
([Q-ARCH-702](../spec/architecture.md#q-arch-702--a-test-waits-for-the-state-it-stands-for-and-does-not-depend-on-the-hosts-speed);
the list is in [build-and-test.md](build-and-test.md#tests-that-hold-on-a-loaded-host)). The same selection of tests, run once before
(the base revision 829bd5d0e, 15:20 to 15:25) and once after (15:25 to 15:28), one after the other on instance 2 of the integration
stack, the cap of 6 cores, host load 11 to 16 [V], seconds of the `go test -json` events. No data changed; no test was added.

| Area (shard) | Test | Before | After |
|---|---|---:|---:|
| `identity` (b) | `TestR_AUTH_038_E1_8_ThrottleAcrossThreeReplicas` / `…RevocationByValueCountsInTheFlowStartBudget` | 2.5 / 2.5 | 1.8 / 0.5 |
| `bastion` (c) | `ColdAndWarmCache` (four Bastions) | 17.8 | 5.2 |
| `bastion` (c) | `EveryCallerIsAnsweredAsTheMainInstallationAnswers` / `NegativeCacheOnlyForFullReaders` | 14.0 / 2.8 | 8.9 / 1.4 |
| `blob` (c) | `TestGCKilledAtRandomPoints` / `TestGarbageCollection` | 19.7 / 13.4 | 15.3 / 6.3 |
| `files` (b) | `TestR_HA_011_UploadsDuringARolloutRestart` / `TestR_STOR_017_ADeployHoldsEveryAncestorOfItsPath` | 9.4 / 2.0 | 8.0 / 1.3 |
| `nuget` (a) | `TestR_NUGET_004_AWorkerRecomputesTheSemVer2Flag…` | 11.8 | 10.8 |
| `repository` (b) | `TestInvalidationNegativeRetention` | 1.3 | 0.7 |
| `repository` (b) | `TestInvalidationAtScale` (not in the run: the million, section 12) | 86.4 (116.8 in the pipeline) | 0.5 to 0.9 |
| `querybudget` (b) | the whole area | 81.0 | 29.1 |
| `ci` (d) | `TestR_CI_003_ARotationCausesOneFetchAndRandomKidsCauseNone` / `…AFetchHolds…` / `…StaleAndUnreachable` | 9.2 / 8.2 / 12.0 | 2.8 / 7.8 / 12.0 |
| `coordination` (a) | `TestJobs` | 15.4 | 12.1 |
| **sum of the run** | nine areas, without the million | **235.1** | **135.3** |

Where the time went: the querybudget windows waited 1.3 s each and the Debian case for the first orphan sweep (Q-ARCH-700); the
key reads waited for four flushes of the table's statistics (10 s); `ColdAndWarmCache` slept 3.2 s in each of four Bastions; the
component areas' databases were migrated (0.6 s each), now cloned. What each shard gains, computed from the table [I]: shard b about
52 s (`querybudget`) and 85 to 115 s (`TestInvalidationAtScale`), shard c about 19 s, shards a and d about 3 to 7 s each. Bounds that
are longer now than before and cost nothing on a host that keeps up: the Bastion's link bounds, the commit grace of one case, the waits
of `TestR_MAL_014` and `TestR_NUGET_004`; they are reached only on a host that would have failed before.

## 14. The three measurements section 7 left open, from the runs of 2026-11-20 to 2026-11-23 (read on 2026-11-24)

Read from the Actions API and the artifacts of runs that had already run (the jobs of every Test and Release run on `main` from
2026-11-20 12:00 to 2026-11-23 23:53 UTC, 71 runs; the nightlies 44828435420 and 45008950010; the report `test-unit` of run
45283317395); nothing was started or re-run for them. What they decided is [Q-ARCH-1060](../spec/architecture.md#q-arch-1060--a-push-that-touches-one-format-runs-that-formats-leg-and-the-tiers-below-it-whole).

**A push that touches one format.** None of the 71 pushes did: each started npm's leg (shared code) or no format's leg [V: the
`e2e (<format>)` jobs that ran or were skipped]. Of the 682 commits on `main` since 2026-11-20, classified one by one with
`.github/scripts/e2e-legs.sh --classify` (every changed path; `release.yml` and `versions.env` counted as shared), 464 start no
format's leg (documents, tests, `web/`), 209 are shared code and 9 touch one format alone (Ansible 4, Debian 3, npm 2) [V]. So the
cost is computed from parts [I]: a push that starts no format's leg costs 273 runner minutes (45277825413: the 25 other jobs 125.2,
the four integration shards 92.1, `push` 18.7, `access-long` 25.7, `ci` 10.5, the clients images' lookups 1.2) [V]; a push of one
format adds that format's leg and its clients images' row: Debian 10.8, Ansible 13.1, OCI 19.9, NuGet 19.6, npm 24.2 (45179000559)
plus about half a minute of lookup, so 284 to 298 runner minutes; a push of shared code with npm's leg costs 300 to 330
(45212749706: 302) and one that starts every leg 444 to 453 (45179000559, 45187733127, with clients images built) [V]. A second
format adds nothing to the first's push.

**The unit tests per format** (run 45283317395, `make test` 509 s of wall [V]): 296 packages report 2,308.8 s of package time, so the
run keeps about 4.5 packages busy at once [I]. The packages of the five formats (by the paths of `e2elegs`' lists: the format's
packages, its data port, its stub and its signature scheme) are 478.9 s of it, 20.7 % [V]: npm 152.9 s in 15 packages, NuGet 101.3 in
17, Ansible 78.2 in 13, OCI 76.4 in 11, Debian 70.3 in 14; the format contract's kit (`formattest` 164.2, `testformat` 118.9) runs
once. At the run's parallelism a format is about 21 s of the job's wall (mean 95.8 s / 4.5) [I]; with 25 formats the job would be
about 7 minutes longer than its 8.9 to 15.3 minutes over the 83 runs read (mean 11.6), inside its limit of 30. The slowest package is
no longer `internal/api/v1` (110.8 s in this run, 476 to 585 s on 2026-11-21).

**A second and a third nightly** (each a run of all legs) [V]:

| Nightly | Runner minutes | large / GitHub-hosted / self-hosted | e2e legs | The formats' own sets (Q-ARCH-545) | Wall | Red legs |
|---|---:|---|---|---:|---:|---|
| 44625277245 (2026-11-19, section 2) | 682.9 | 445 / 233 / 4 | 25 = 658 | none yet | 299 min | backup, npm-ha-soak, drain-load-pooler |
| 44828435420 (2026-11-20) | 747 | 496 / 248 / 2 | 30 = 724 | 79.8 (npm 22.7, NuGet 20.9, OCI 12.3, Debian 11.7, Ansible 12.2) | 272 min | drain-roles, ha-faults, ha-pooler, ansible, drain-load-e, the four platform rows |
| 45008950010 (2026-11-22) | 764 | 510 / 250 / 2 | 30 = 739 | 89.3 (npm 23.4, NuGet 22.7, OCI 18.5, Debian 11.6, Ansible 13.1) | 284 min | vuln-pooler, ha-faults, backup, nuget-ha |

Without the formats' sets the night is 667 and 675 runner minutes, within 2 % of the first; the sets added since are the whole
difference. A format's own set costs 11.6 to 23.4 minutes a night (mean 17.9), its whole nightly cost when it has no load leg of its
own. With 25 formats the night would be about 764 + 19 × 17.9 ≈ 1,104 runner minutes [I], and lane 3, which takes the formats' sets
of the `large` class one after the other (Q-ARCH-545), would grow by about 19 × 15 ≈ 285 minutes and become the longest lane, about
6.8 hours of wall instead of lane 1's 4 [I]. That is the next limit of the nightly; it is a revisit condition of Q-ARCH-545, not built.

**Who ran beside the nightly's legs** (45008950010, a scheduled run that GitHub started at 09:43 UTC on a Sunday of landings): 21 of
its 23 `large` legs had kind legs of Test and Release beside them, among them the red ones: `ha-faults` 6 kind legs (78 runner minutes
inside its 28), `backup` 4 (89 inside 31), `nuget-ha` 5 (45 inside 28) [V: the job times of both workflows; computed as the record of
[Q-ARCH-1062](../spec/architecture.md#q-arch-1062--a-nightly-leg-records-the-jobs-of-test-and-release-that-ran-beside-it-and-nothing-holds-a-push)
computes it]. Each leg now writes this itself.

## 15. The harness regression of 2026-11-29 (2026-12-09)

Since 2026-11-29 every integration test that starts a replica took 0.5 to 1.5 s more in the pipeline; tests without one did not move.
Measured once to find the cause and to show the fix, [Q-ARCH-1083](../spec/architecture.md#q-arch-1083--a-replica-of-the-in-process-harness-publishes-no-documentation-files-unless-its-test-names-them).

**The pipeline** [V], Test and Release 46220007751 (`fe490c883`) beside 46233367081 (`7df934834`), the four shards' `go test -json`
records: package seconds a 1,472 → 1,950, b 1,105 → 1,427, c 1,557 → 1,936, d 1,252 → 1,686. Medians `ansiblelocal` 1.26 → 2.73 s, `debkeys`
1.05 → 1.85, `npm` 1.74 → 3.13, `repository` 0.87 → 2.21. Unchanged: the areas that build no replica through `app.New` (`authz`, `files`,
`identity`, `oci`'s data port, `valkey`) and the tests of those that do without one. In the tests with subtests the time before the
first subtest grew from 0.90–1.02 s to 1.27–1.66 (median per shard) and the time after the last from 0.04–0.25 to 0.07–0.59: the start
and the end of an installation. The runner, its image, the stack's images (pinned by digest) and the Go toolchain were the same in both.

**Locally** [V], `test/integration/run.sh -json` per area on a stack instance of its own (instance 7), the commits exported with
`git archive`; MacBook (Apple M5 Pro, 18 CPUs) while another builder ran, at the one-minute load given; `-covermode=atomic
-coverpkg=./...` changed nothing (`debkeys` 0.59 s at `7df934834`). Median per test, package seconds in brackets:

| Tree | Screenshots | `debkeys`, load 1.5 to 4.3 | `debkeys`, load 10 to 12 | `ansiblelocal`, load 2 to 4 | `ansiblelocal`, load 10 to 15 |
|---|---:|---|---|---|---|
| `51e0607a5` | 0 | 0.27 / 0.32 s (5.0 / 6.8) | | | |
| `fe490c883` | 18 | 0.33 / 0.33 / 0.34 s (6.7 / 6.4 / 6.6) | | | 0.61 / 0.62 s (29.3 / 26.9) |
| `7df934834` | 90 | 0.57 / 0.58 / 0.59 s (9.9 / 10.1 / 10.7) | | 0.69 s (28.6, with coverage) | 1.42 / 0.98 s (46.4 / 36.7) |
| `e457d5959`, before this change | 120 | 0.70 / 0.71 s (12.8 / 13.8) | 0.93 s (16.7) | 0.87 s (32.7) | 1.15 s (44.0) |
| this change | 120, not published | 0.28 / 0.29 s (6.8 / 6.8) | 0.36 s (8.3) | 0.54 s (21.5) | 0.67 s (26.3) |

**The mechanism** [V]: a CPU profile of `debkeys` at both commits put the new work under `App.wireUIAssets` → `Keeper.PublishAtStart` →
`Store.Publish` → `blob.Store.CommitAll`. The documentation's screenshots (`docs/manual/shots`, embedded) are hashed files of the site
since `c398d5aae`, and every stack's first replica uploaded all of them before it turned ready; the stack's cleanup deleted them
again. The docs pages of `f28cbc493` to `f0ef56ada` took them from 18 to 90.

**What an installation costs now** [V], a probe of 12 stacks with one replica each (not committed), medians: `NewStack` 0.030 s, the
start 0.119 s (role `web`) or 0.138 s (role `all`), the first request 0.001 s, stop and cleanup 0.027 s, so about 0.2 s. Of one start
of the role `all`, the steps of 2 ms or more: the object store's start check (R-STOR-035, 35 requests) 40 ms, PostgreSQL 16, the
format ports 14, the key ring 11, authorization 10, sign-in 4.6, signing 3.8, download limits 3.8, the UI's store 2.8, audit 2.5. The
replica's CPU per start is about 15 ms. Nothing of it is a timer or a wait for a background job; the start check is a requirement of
every replica's first readiness and stays.

**Computed for the pipeline** [I]: the shards should fall back by at least the 1,614 package seconds of `7df934834` (120 instead of 90
pictures today), about 400 s each. A runner paid about three times the local seconds at `fe490c883` (`debkeys`: median 1.05 against
0.33 s, least test 0.86 against 0.25), so an installation is about 0.6 s there; the load column shows how the pictures' cost grew with a
busy host, as on a runner with neighbours.

**After the fix** [V], the shards' wall minutes a / b / c / d: before the regression 29.8 / 24.6 / 31.2 / 26.7 (46220007751, c and d
red); with it 40.3 / 30.3 / 34.2 / 38.7 (48059287629) and 31.5 / 32.0 / 40.4 / 37.0 (48101138318); after it 25.1 / 28.4 / 34.6 / 23.2
(48280380299) and 25.2 / 22.4 / 34.9 / 19.1 (48284849502). Shard c's package seconds went from 1,557 at `fe490c883` to 1,750: the
areas that start replicas fell (`ociremote` −15 s, `api` −12, `bastion` −12, `debremote` −8, `ansibleremote` −7) and the ones the
regression did not touch grew with their tests (`postgres` +89 s, `blob` +40, `backup` +36, `bastionreg` +21, `oci` +20 since it moved
into the shard). The case runner this section's numbers would have paid for is not built,
[Q-ARCH-1084](../spec/architecture.md#q-arch-1084--the-integration-areas-keep-one-installation-per-test-no-case-runner).

## 16. Cases removed after the measurement: the OCI areas (2026-12-09)

The OCI areas' integration tests whose behaviour a unit test, the format contract's kit or the shared `oci` area already shows once are
gone, each read against its cover; the data port's list and replay tests moved from `ocilocal` to `oci`, which opens the data port without
a replica. CI seconds [V] are the removed tests' own in Test and Release 48059287629; local seconds [V] are `test/integration/run.sh -json`
of the five areas on the commit before and after, back to back on the developer workstation at a load of 11 to 16.

| Area (shard) | Removed or moved | Tests | CI seconds of them [V] | Area locally, before → after [V] |
|---|---|---:|---:|---:|
| `registry` (b) | the push and pull (`oci`'s `TestProtocol`), the version check with Basic (`TestProtocol`, `registry_test.go`), the closed door of `/v2/_catalog` (`internal/app` unit) | 2 and a block | 4.1 and ≈ 2 [I] | 11.4 → 8.0 |
| `ocivirtual` (d) | the delete and the write without a deploy target (`internal/formats/oci` and `internal/authz` units) | 2 | 5.5 | 10.2 → 8.9 |
| `ociremote` (c) | adapter and engine behaviour shown by units of `internal/formats/oci`, `internal/proxy` and `internal/proxy/upstream`; the integrity event moved into the kept wrong-digest test (+0.7 s locally) | 16 | 35.5 | 112.0 → 102.8 |
| `ocilocal` (a) → `oci` (b) | the tags list pages, the referrers, the catalog page, the journal replay's report | 4 | 10.0 in a | 21.0 → 18.4; `oci` 15.7 → 16.1 (the four 0.4 s) |

Per shard per push [I]: a −10.0 s, b about −5.5, c about −33, d −5.5; about 54 s in all. Added: two cases of the unit test
`TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage` (the tags list and the layer of both spellings; milliseconds, no data). Not
measured: the four moved tests and the longer wrong-digest test on a runner.

## 17. What a format costs, per tier (2026-12-09)

The budget a new format's phase states its own numbers against (CLAUDE.md, "Say what it costs"): the five formats with clients today,
read once from the records of the pipeline. A format's phase writes its row here; a tier above today's largest says why.

| Tier | npm | NuGet | OCI | Debian | Ansible | Mean | Hugging Face | Ollama | PyPI | Helm | Go | RPM | apk | conda | Cargo | Source |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| Unit, package seconds (race and coverage) | 135 | 115 | 50 | 47 | 95 | 88 | 1.7 | 1.8 | 6.8 | 6.8 | 9.7 | 14.6 | 21 | 15 | 13.8 | [V] the job `unit tests` of Test and Release 48284849502: `internal/formats/<f>/...` and `internal/formatdata/<f>` |
| Kit, its plain run (R-ARCH-028's bounds) | 0.5 | 0.5 | 0.1 | 0.8 | 0.6 | 0.5 | 0.04 | 0.04 | 0.12 | 0.06 | 0.13 | 0.28 | 0.5 | 2.0 | 0.45 | [V] the same job, `go test -run TestR_ARCH_010 ./internal/formats/...` |
| Integration, package seconds | 261 | 108 | 221 | 307 | 101 | 200 | 15 | 23 | 7.3 | 4.8 | 30 | 58 [I] | 46 | 13 to 22 | 26 | [V] the four shards of the same run: the format's areas (`npm`; `nuget`; `oci`, `ocilocal`, `ociremote`, `ocivirtual`; `debkeys`, `deblocal`, `debremote`, `debvirtual`; `ansiblelocal`, `ansibleremote`, `ansiblevirtual`) |
| e2e leg, minutes (median) | 24 | 18 | 22 | 12.5 | 14 | 18 | 9 [I] | 9 [I] | 9 [I] | 9 [I] | 9 [I] | 10 [I] | 9 [I] | 9 [I] | 9 [I] | [V] the green legs of the last 25 runs of Test and Release on `main` (18, 6, 2, 3 and 2 of them) |
| Render tests (a screen as a kind of user, light and dark at three widths) | 123 | 37 | 100 | 49 | 71 | 76 | 0 | 0 | 0 | 0 | 0 | not counted | – | not counted | – | [V] `playwright test --list` of `playwright.renders.config.ts`, screens whose name holds the format's ID as a word; [I] screens of shared views that show a format are not counted |
| Render runner minutes | 20 | 6 | 16 | 8 | 12 | 13 | 0 | 0 | 0 | 0 | 0 | not counted | – | not counted | – | [I] about 9.7 s a render test: the five screen parts of 48284849502 took 156.5 minutes for 969 tests |
| Manual screenshots, bytes | 174,023 | 91,926 | 86,597 | 119,309 | 84,075 | 111,186 | 0 | 0 | 0 | 0 | 0 | 133,082 | – | 112,120 | – | [V] `docs/manual/shots`: the setup shot's pair as PNG (npm two pairs), outside the manual's 6 MiB bound (R-UI-276); as lossless WebP since 2026-12-21 a pair takes 56,085 on average (Q-UI-2548) |
| Nightly set, minutes | 24 | 20 | 20 | 11 | 15 | 18 | 9 [I] | 9 [I] | 9 [I] | 9 [I] | 9 [I] | 11 [I] | 10 [I] | 10 [I] | 9 [I] | [V] the nightlies 47638922542 and 48069772257 (`format-nuget` GitHub-hosted, outside the lanes; [Q-ARCH-545](../spec/architecture.md#q-arch-545--the-formats-sets-run-in-lane-3-of-the-nightly-and-nuget-outside-the-lanes)) |

The Hugging Face column (HF-5, 2026-12-11) is not in the mean: it is measured on the development machine (`darwin/arm64`) [V] unless
marked [I] (the integration seconds are HF-3's, section 29), and its CI numbers come with its first runs on `main` ([section 30](#30-what-the-hugging-face-formats-e2e-leg-adds-hf-5-2026-12-11)).
Its leg and its nightly set are format-terraform's push leg, the leg of the same shape (7.1 to 8.7 minutes on `main` on 2026-12-11 [V]);
locally the leg took 3.8 to 4.7 minutes. Its screens come with HF-4.

The Ollama column (OL-6, 2026-12-12) is not in the mean either: its unit and kit seconds are measured on the development machine
(`darwin/arm64`) [V], its integration seconds are the three areas' (`ollamaremote` 9 to 10 s, section 32; `ollamavirtual` 4 s, section 34;
`ollamalocal` about 9 s, [ollama.md](ollama.md#tests)). Its leg and its nightly set are `e2e (huggingface)`'s, the leg of the same shape
(7.2 to 8.6 minutes in five runs on `main` on 2026-12-11 and 12 [V]); locally the set's step took 34 to 38 s after a `make dev-up` of
about 3.5 minutes ([section 35](#35-what-the-ollama-formats-e2e-leg-adds-ol-6-2026-12-12)). Its screens come with OL-5.

The PyPI column (PY-2, 2026-12-12) is not in the mean either: the class local with its upload, measured on the development machine
(`darwin/arm64`) [V]: the unit seconds of `go test -race -cover ./internal/formats/pypi/... ./internal/formatdata/pypi` (the format 3.0,
its leaves 3.8), the kit's run of `TestR_PYPI_001_R_PYPI_024_Conformance`, and the area `pypilocal` of [pypi.md](pypi.md#tests). Its leg and its
nightly set (PY-9) are `format-ollama`'s, the leg of the same shape, until a run on `main` writes their own; locally the set's step took
79 s after a `make dev-up` of 4.6 minutes ([section 38](#38-what-the-pypi-formats-e2e-leg-adds-py-9-2026-12-12)). Its render rows are
not counted yet.

The Helm column (HELM-2, 2026-12-12) is not in the mean either: the class local with its upload, measured on the development machine
(`darwin/arm64`) [V]: the unit seconds of `go test -race -cover ./internal/formats/helm/... ./internal/formatdata/helm` (the format 1.7,
its leaves 5.1), the kit's run of `TestR_HELM_001_Conformance`, and the area `helmlocal` of [helm.md](helm.md#tests) on a warm stack (the
first run of a stack took 17 s more for its start). Its leg and its nightly set (HELM-9) are `format-pypi`'s, the leg of the same shape
without a client pod, until a run on `main` writes their own; locally the set's step took 38 s after a `make dev-up` of 3.4 minutes
([section 40](#40-what-the-helm-formats-e2e-leg-adds-helm-9-2026-12-12)). Its screens come with HELM-8.

The Go column (GO-10, 2026-12-13) is not in the mean either, measured on the development machine (`darwin/arm64`) [V]: the unit seconds
of `go test -race -cover ./internal/formats/go/... ./internal/formatdata/go`, the kit's run of `TestR_GO_001_R_GO_022_Conformance`, and the areas
`golocal`, `goremote` and `govirtual` as [go.md](go.md#tests) records them (about 13, 10 and 7 s). Its leg and its nightly set are
`format-helm`'s, the leg of the same shape, until a run on `main` writes their own; locally the set's step took 26 to 46 s after a
`make dev-up` of 3.5 minutes ([section 44](#44-what-the-go-formats-e2e-leg-adds-go-10-2026-12-13)). Its screens come with GO-9.

The RPM column (RPM-12, 2026-12-18) is not in the mean either, measured on the development machine (`darwin/arm64`) [V] at a load average
above 30: the unit seconds of `go test -race -cover ./internal/formats/rpm/... ./internal/formatdata/rpm`, the kit's run of
`TestR_RPM_001_Conformance`, and the areas `rpmlocal`, `rpmremote` and `rpmvirtual` (`rpmremote` 15.5 s and `rpmvirtual` 10.5 s [V]; `rpmlocal` about 32 s by the numbers of [rpm.md](rpm.md#tests) [I], since its run beside that load failed on the client timeouts of its fifty parallel uploads). Its leg and its nightly set are
derived [I] until a run on `main` writes their own; locally the set's step took 134 s on a running cluster
([section 53](#53-what-the-rpm-formats-e2e-leg-adds-rpm-12-2026-12-18)). Its render tests were not counted: the worktree had no
`web/node_modules` for `playwright test --list`.

The apk column (APK-10, 2026-12-18) is not in the mean either, measured on the development machine (`darwin/arm64`, beside other
sessions' runs) [V]: the unit seconds of `go test -race -cover ./internal/formats/apk/... ./internal/formatdata/apk` (the format 6.1, its
leaves 14.6, `version`'s 200 pairs 3.8 of them), the kit's run of `TestR_APK_001_R_APK_026_Conformance`, and the areas `apklocal` (about 14 s,
[apk.md](apk.md#tests)), `apkremote` 23.7 s and `apkvirtual` 8.3 s. Its leg and its nightly set are `format-maven`'s estimate, the leg of
the same shape, until a run on `main` writes their own; locally the set's step took 72 s on a running cluster
([section 54](#54-what-the-apk-formats-e2e-leg-adds-apk-10-2026-12-18)). Its render rows are not counted here.

The conda column (CONDA-13, 2026-12-18) is not in the mean either, measured on the development machine (`darwin/arm64`, at a load average
of 30 to 40 beside other sessions' clusters and stacks) [V]: the unit seconds of `go test -race -cover ./internal/formats/conda/...
./internal/formatdata/conda` (the format 8.3, its leaves 5.6, the data port 1.5), the kit's run of `TestR_CONDA_001_R_CONDA_002_Conformance`
at that load, the areas `condalocal`, `condaremote` and `condavirtual` as [conda.md](conda.md#tests) records their earlier local runs (13 to 22 s together;
this change's run at a load average of 40 took 42.3, 95.8 and 9.8 s), and the pair of the manual's setup shot. Its leg and its
nightly set are derived [I] until a run on `main` writes their own; locally the set's step took 65 and 103 s on a running cluster
([section 55](#55-what-the-conda-formats-e2e-leg-adds-conda-13-2026-12-18)). Its render tests were not counted: the worktree had no
`web/node_modules` for `playwright test --list`.

The Cargo column (CARGO-10, 2026-12-18) is not in the mean either, measured on the development machine (`darwin/arm64`, beside other
sessions' runs at a load average above 30) [V]: the unit seconds of `go test -race -cover ./internal/formats/cargo/... ./internal/formatdata/cargo`
(the format 6.0, its leaves 6.4, the data port 1.5), the kit's run of `TestR_CARGO_001_Conformance`, and the areas `cargolocal` 7.6 s,
`cargoremote` 8.6 s and `cargovirtual` 5.1 to 11.1 s as [formats/cargo.md](../spec/formats/cargo.md#r-cargo-027--test-suites-and-their-cost)
records them (26 with the longer). Its leg and its nightly set are `format-pypi`'s, the leg of the same shape with one client image,
until a run on `main` writes their own ([section 56](#56-what-the-cargo-formats-e2e-leg-adds-cargo-10-2026-12-18)). Its render rows are
not counted here.

What a mean format adds to each push [I]: the unit job ran 3,108 package seconds in 12.2 minutes (about 4.3 at once), so 88 package
seconds are about 20 s of its wall time; 200 seconds to the shards its areas go into by
[Q-ARCH-565](../spec/architecture.md#q-arch-565--the-integration-tests-run-in-four-shards-the-fourth-takes-the-virtual-areas-and-the-security-checks);
its leg's 18 minutes only to a push that changes it; about 13 runner minutes of renders, spread over the six screen parts; 18 minutes to
the nightly, in a lane that ends before lane 1. Not measured: the share of a format in the render time of screens that every format
shows.

## 18. Cases removed after the measurement: the action maps, and check 9's removal without a request (2026-12-09)

Check 13 of the kit holds every protocol route to the action of its row of R-AUTHZ-007 and to the refusal of it
([authorization.md](../spec/authorization.md) Q-AUTHZ-425); check 9 replays a route's removal without a request and reads
`LocalDocument`'s revision ([architecture.md](../spec/architecture.md) Q-ARCH-1090). The action maps' rows of the protocol routes are
gone, each read against the kit's check and the unit tests named in R-AUTHZ-007; npm's and NuGet's tests went whole. CI seconds [V] are
the removed tests' and subtests' own in Test and Release 48287923701; local seconds [V] are `test/integration/run.sh -json -run` of the
five tests on the commit before and after, back to back on the developer workstation.

| Area (shard) | Removed | CI seconds of them [V] | The test locally, before → after [V] |
|---|---|---:|---:|
| `npm` (a) | `TestR_AUTHZ_007_NPMActionMap` | 5.84 | 6.70 → 0 |
| `nuget` (a) | `TestR_AUTHZ_007_NuGetActionMap` | 8.87 | 6.83 → 0 |
| `deblocal` (a) | five rows: the release documents and the signing key, a download, two uploads, a deletion; the 409 that `local_test.go` holds | 0.46 | 7.39 → 6.97 |
| `ansiblelocal` (a) | two rows: the reads, the publish | 0.17 | 2.24 → 2.22 |
| `oci` (b) | the pull, the manifest push, the tag's and the manifest's delete (the blob's stays) | 0.49 | subtests 1.03 → 0.74; the test 3.67 → 10.01, its two replicas' start |

Per shard per push [I]: a about −15.3 s, b about −0.5. Added at the unit tier [V]: seven defects of the test format (1.6 s, each runs the
whole kit) and two fixture tests (0.1 s), a deprecation case in npm's kit and a second-suite upload in Debian's; checks 9 and 13 took
no measurable time more on any format's kit (five runs each, below 0.03 s). Kept, with the reason: the removals without a request of
npm, NuGet, OCI, `ocilocal`, Ansible and Debian and the virtual freshness tests `TestR_NPM_030_…` (18.8 s) and `TestR_NUGET_017_…`
read the database's links of files to versions, the audit events of a system actor and the store's `rev_seq`, which the kit's twin
does not.
## 19. Cases removed after the measurement: npm's remote and the small moves (2026-12-09)

The npm area's remote tests whose behaviour a unit test, the format contract's kit or the engine's own area (`proxy`) already shows once are
gone, each read against its cover, and with them one NuGet, one `ansibleremote` and one `ansiblevirtual` test whose cover is a new unit
test. Three npm remote tests that stay no longer wait for the clock: `everyRequest` (a metadata TTL of 0) revalidates every request, where
they slept 2.2 s for a TTL of 2 s; the fourth asserts what happens within the period and keeps its sleep. CI seconds [V] are the removed
tests' own and the areas' package seconds in Test and Release 48287923701; the area after [V] is `test/integration/run.sh -json` on the
developer workstation at a load of 13 to 33 while other work ran, so the two area columns are not a difference: the saving is the CI seconds
of what went.

| Area (shard) | Removed or changed | Tests | CI seconds of them [V] | Area in CI before [V] | Area locally after [V] |
|---|---|---:|---:|---:|---:|
| `npm` (a) | the remote's engine behaviour (collapse, conditional revalidation, a lost upstream, a refused document, a lockfile install, a deleted package), the tarball addresses, the integrity checks, the path rules, the virtual conflict; four policy subtests of `TestR_REPO_041_NpmAlwaysVerifies…`; the counters three tests read (now unit tests); three kept tests without their sleep | 13 and 4 subtests | 37.1 + 12.7, the sleeps about 6.6 [I] | 246.9 | 289.8, before the third sleep went |
| `nuget` (a) | `AnUpstreamWithoutPackageContentAnswers502OnTheFirstFetch` (NuGet's unit test and `proxy`'s `TestFillRefusal`) | 1 | 0.8 | 101.2 | 106.1 |
| `proxy` (a) | added `TestFillRefusal`: a document `PrepareFill` refuses is 502 and not stored, the next request asks again, a refused refresh serves the stored copy | +1 | +1.7 alone locally | 319.0 | 355.8 |
| `ansibleremote` (c) | `TestR_CUR_028_ACollectionsReadme…` (the README unit test of `api/v1`) | 1 | 1.1 | 40.3 | 33.1 |
| `ansiblevirtual` (d) | `TestR_ANS_061_TheScreensUploadThroughAVirtualRepository…` (the upload token's unit test of `api/v1`) | 1 | 1.3 | 19.1 | 8.0 |

Per shard per push [I]: a about −55 s, c −1.1, d −1.3; about 58 s in all. Added unit tests, milliseconds each and bytes of data: the
counters of a stale, a superseded and a dropping fill, of the gate's revalidation and of the withheld audit names (`internal/formats/npm`,
read with `counted`), the acknowledged publish retry with its `npm-notice` (`publish_retry_test.go`), npm's pin of `VerifyAnnouncedDigests`,
each announced digest compared on its own (`internal/proxy`), the settings schema of `GET /api/v1/formats`, a permission check that names a
path and `check-exposure` on a package path (`api/v1`, `internal/authz`), NuGet's service index without the package content, the upstream
README of either markup and a virtual repository's upload token (`api/v1`). `test/ocistub` lost the modes `schema1`, `wrong_type` and
`pull_quota`, which no test set since section 16. Not measured: the same on a runner, and the areas locally before the change.

## 20. The write refusals in the kit, and what of the areas it covers (2026-12-09)

Check 27 of the kit refuses, on the in-memory host, the claim, the early check and the shadowing check each change case asked, and holds
the request that met the refusal to the declared error shape and to storing nothing
([architecture.md](../spec/architecture.md#q-arch-1091--check-27-refuses-what-a-change-case-asked-and-holds-the-answer-to-the-declared-shape-and-the-hosts-state)
Q-ARCH-1091). The ownership and shadowing tests of the seven areas the step named were read against it one by one: two rows of one table
went, the rest stay for what the in-memory host does not hold. CI seconds [V] are the tests' own in Test and Release 48324172976 (shards a
and d); local seconds [V] are `test/integration/run.sh -json` on the developer workstation at a load of 20 to 31 while other work ran.

| Area (shard) | Test | Decision | Cover, or what only the area shows | CI seconds [V] |
|---|---|---|---|---:|
| `npm` (a) | `TestR_NPM_016_DistTagWrites`, the two rows of "the refusals" for a deployer who does not own the name | removed | check 27's "a dist-tag set" and "a dist-tag removed" with the claim refused at the commit ([conformance_test.go](../../internal/formats/npm/conformance_test.go)); the rule's refusal of a non-owner, `TestR_AUTHZ_018_OwnershipAtPublish` | about 0.01 of the subtest's 0.06 [I] |
| `npm` (a) | `TestR_AUTHZ_018_OwnershipAtPublish` | kept | two replicas, two concurrent first publishes, the early check before the body is read (S-4) | 2.07 |
| `npm` (a) | `TestR_AUTHZ_018_RawRemovalsAskOwnership`, `TestR_STOR_018_ARawRemovalAboveTheSyncLimit…` | kept | removals of `/files/` and its job: the core's, no change case of a format | 1.04, 3.54 |
| `npm` (a) | `TestR_NPM_030_ALocalNameThatAClaimCovers…`, `TestR_REPO_048_TheShadowingCheckWhileTheUpstreamCannotBeAsked` | kept | the audit events (`repository.remote_package_shadowed`, `shadowCheck: undetermined`) and the stub's requests | 0.88, 0.82 |
| `ocivirtual` (d) | `TestAFirstPushOfANameARemoteMemberServesNeedsTheShadowingDecision` | kept | a push through the virtual repository decides on its deployment target's request (R-OCI-028); the kit's change cases push to a local one | 0.82 |
| `debvirtual` (d) | `TestR_DEB_029_ALocalMemberCannotShadowTheNamesOfItsRemoteMember` | kept | Debian's answer from the remote member's index rows in PostgreSQL (`ServesName`, Q-REPO-270) and the wait until they exist | 5.45 |
| `deblocal` (a) | `TestR_AUTHZ_018_OwnershipHoldsForUploadAndCoordinates` | kept | the coordinates of the management API, which no route of the format writes | 1.34 |
| `ansiblelocal` (a) | `TestR_ANS_007_OwnershipOfAName` | kept, removed in section 22 | the area's one test with ownership enforced: the first publish's `FirstVersion` lets a deployer claim, which no unit test of Galaxy held until check 27 held every format's ownership calls | 1.54 |
| `ansiblevirtual` (d) | `TestR_ANS_024_AFirstPublishOfANameARemoteMemberServesIsRefusedWithoutManage` | kept | a publish through the virtual repository, a holder of manage passes, a name no remote member serves passes | 0.92 |
| `ansibleremote` (c) | none | | no write of a remote asks a claim or the shadowing check | |

Locally [V], the package seconds of the seven areas on the commit before: `npm` 189.4, `ocivirtual` 24.2, `debvirtual` 98.9, `deblocal`
142.1, `ansiblelocal` 46.6, `ansibleremote` 55.3, `ansiblevirtual` 14.6, all passing; `npm` after: 277.0, passing, while the unit tests ran
beside it at a load of 25 to 37, so the two are not a difference; "the refusals" 0.05 → 0.05 s. The other six areas build nothing this step
changed, so their run before is their run after.

Per shard per push [I]: a about −0.01 s. Added at the unit tier [V]: check 27 in every format's kit, at most 0.02 s a format in five runs
each (npm 0.01, NuGet 0.00, OCI 0.00, Debian 0.02, Ansible 0.01, generic and the ClamAV definitions skip it; Go's 10 ms resolution), with
bytes of data; `TestR_AUTHZ_018_KitCheck27` of the test format (eleven subtests, six defects that run every check but 6): 0.2 to 0.9 s
plain, 1.0 s under the race detector. With 25 formats [I]: about 10 ms a kit, a quarter of a second in all. The mutation proof, run once
and not a test: npm's dist-tag set without its claim, NuGet's first push past a refusing check, OCI's push past a failing check, Debian's
refused claim answered `409`, Ansible's publish without its claim each failed check 27 and no other check.

## 21. The version plan in the kit, and the download-ahead tests of the areas (2026-12-09)

Check 28 of the kit runs each format's download ahead and, where it mirrors, its mirror pass for one version of the Delivery fixture on the
in-memory host, stores the plan through the format's own fill path, downloads the version again with the upstream's files out of reach and
sends every declared probe ([architecture.md](../spec/architecture.md#q-arch-1092--check-28-stores-a-versions-plan-on-the-in-memory-host-as-the-engine-stores-it)
Q-ARCH-1092, Q-ARCH-1093). The download-ahead and probe tests of the six areas the step named were read against it one by one. The shared
queue case, npm's `TestR_CUR_010_ADownloadAheadOfOneVersionAndOfAPackage`, took the `"level":"section"` path over a remote of the public
registry whose names the replica connects to the stub, and the one branch only Galaxy's case showed (the level's count an upstream tells)
became a unit test of `api/v1`. CI seconds [V] are the tests' own in Test and Release 48324172976 attempt 1; local seconds [V] are
`test/integration/run.sh -json` of the six areas on the developer workstation, before and after, back to back.

| Area (shard) | Test | Decision | Cover, or what only the area shows | CI seconds [V] |
|---|---|---|---|---:|
| `nuget` (a) | `TestR_CUR_010_ADownloadAheadOfAVersionStoresItsPackage` | removed | check 28 of NuGet ([conformance_test.go](../../internal/formats/nuget/conformance_test.go): the `.nupkg` of 2.0.0 planned, stored through the gate and `OnCommit`, the version listed, a later download from what was stored); the row's run, outcome and count, npm's shared case | 1.30 |
| `ociremote` (c) | `TestR_CUR_010_ADownloadAheadOfATagStoresTheImageOfTheListedPlatforms` | removed | check 28 of OCI (the tag's manifest, its config and its layer, `Fixture.Download`); the platforms of `oci.platforms`, `TestR_REPO_065_TheContentOfAProbedVersion` ([probe_test.go](../../internal/formats/oci/probe_test.go)) and the engine's run of them, `TestR_REPO_065_AProbeOfATagDownloadsTheImageOfTheListedPlatformsInTheBackground`; the row, npm's shared case | 1.15 |
| `ansibleremote` (c) | `TestR_CUR_010_ADownloadAheadOfAVersionStoresItsArchive` | removed | check 28 of Ansible Galaxy (the archive of 2.0.0 through the gate that reads the version document's digest); the row, npm's shared case | 1.56 |
| `ansibleremote` (c) | `TestR_CUR_010_ASubSectionIsPreviewedAndDownloadedThroughTheCatalogue` | removed | the sub-section of npm's shared case (the preview, the bulk through the catalogue's level and lookup, the rows done); the count a Galaxy namespace tells, `TestR_CUR_010_TheSectionPreviewCountsWhatTheUpstreamTells` (`api/v1`); Galaxy's levels, kit check 22 | 3.39 |
| `npm` (a) | `TestR_CUR_010_ADownloadAheadOfOneVersionAndOfAPackage` | kept, one subtest added | the shared queue case: the rows, the charge, the bulk, the range, now the sub-section | 3.64 before |
| `debremote` (c) | `TestR_CUR_010_ADownloadAheadOfAVersionStoresTheFilesTheParsedIndexesList` | kept | Debian's plan reads the parsed indexes' rows in PostgreSQL whatever the mirror scope (`AnyIndex`), which the kit's twin does not hold | 1.32 |
| `ociremote` (c) | `TestR_CUR_010_ABulkOfADockerHubRemoteReadsTheTagsWhereTheCatalogueReadsThem` | kept | a bulk of a Docker Hub remote reads the tags on the catalogue's API host, not on the registry: the engine's dial, no version's plan | 2.95 |
| `ociremote` (c) | the four `TestR_REPO_065_*` | kept | the engine's handling of a probe: the row it queues, the listing after the background download, a virtual repository's member, the switch and the rules | 1.38 to 7.51 |
| `ociremote` (c) | the two `TestR_LIM_037_*` of probes | kept | whose upstream budget a probe's background download is charged to | 5.55, 7.53 |
| `npm` (a) | `TestR_REPO_065_TheVersionDocumentOfAVirtualRepositoryDownloadsTheTarballAtTheRemoteMember` | kept | a probe through a virtual repository at its remote member, charged at the virtual repository; check 28 runs a remote repository | 5.90 |
| `mirror` (a) | none | | the passes' discovery, bounds, waits, takeovers and serving after a pass, none of which one version's plan shows | |

Locally [V], the six areas whole, all passing, package seconds before → after: npm 364.0 → 437.4, NuGet 103.7 → 80.6, ociremote
139.5 → 126.1, debremote 50.8 → 49.8, ansibleremote 38.9 → 33.3, mirror 424.6 → 427.5 (a run of its own: in the first, at a load
average of about 100, two passes waited past their 90 s on a `mirror-dispatch` job queued behind the one worker of the queue
`maintenance`, and the area ran into its 30 minutes). The two runs overlapped (the after-run's npm beside the before-run's mirror, at a
load average of 50 to 70), so the package seconds move with the load by more than the removed tests weigh; the tests' own seconds are the
measure: removed locally NuGet 1.21, ociremote 0.93, ansibleremote 0.97 and 3.26; npm's shared case 3.71 → 5.65 under that load, its
sub-section 0.52, and 0.33 in a run of the case alone.

Per shard per push [I]: a about −0.9 s (NuGet's 1.30 out, the sub-section's 0.3 to 0.5 in), c about −6.1 s; about −7 s in all, against the
25 to 50 s the plan estimated from the names. A new format no longer adds a download-ahead case (about 1.3 s) nor, where its catalogue has
levels, a sub-section case (about 3.4 s). Added at the unit tier [V]: check 28 in every format's kit, no measurable time (five runs each:
the whole kit before → after npm 0.17 → 0.17 s, NuGet 0.14 → 0.14, OCI 0.05 → 0.05, Debian 0.56 → 0.56, Ansible 0.27 → 0.26, the check's
subtest 0.00; Go's 10 ms resolution; generic and the ClamAV definitions skip it), with bytes to a few kilobytes of data;
`TestR_CUR_011_KitCheck28` of the test format (seven subtests, four defects that run every check but 6): 0.15 to 0.17 s plain, 1.5 s under
the race detector; `TestR_CUR_010_TheSectionPreviewCountsWhatTheUpstreamTells`: microseconds. With 25 formats [I]: about 10 ms a kit. The
mutation proof, run once and not a test: npm's `ProbeContent` naming no file, NuGet's `.nuspec` handed over as a probe's content, OCI's plan
without the image's config, Debian's GET of a pool file handed over as a probe, Ansible's `VersionProbe` that reads no version document each
failed check 28 and no other check; OCI's failed it only once `Fixture.Download` named the config (Q-ARCH-1093).

## 22. The rest of the kit gaps, and the integration twins they cover (2026-12-09)

Checks 5, 17, 23 and 27 of the kit grew by what the areas showed one format at a time: a virtual repository's member that cannot be asked
(check 5), a lost stored object (check 17), mode `onlyAllowed` and no upstream request for what the rules refuse (check 23), and every
case's ownership calls, the auto-claim and an undetermined shadowing check without a refusal of its own (check 27)
([architecture.md](../spec/architecture.md#q-arch-1100--check-23-holds-mode-onlyallowed-and-asks-the-upstream-nothing-for-what-the-rules-refuse)
Q-ARCH-1100 to Q-ARCH-1102). Content cases of OCI's upload session and blob delete, npm's unpublish of a tarball and Ansible's import
task let check 13 reach those routes. The tests the step named were read against the checks one by one. CI seconds [V] are the tests' own
in Test and Release 48339223206 attempt 1; local seconds [V] are `test/integration/run.sh -json` of the seven areas on the developer
workstation, before and after.

| Area (shard) | Test | Decision | Cover, or what only the area shows | CI seconds [V] |
|---|---|---|---|---:|
| `nuget` (a) | `TestR_NUGET_015_ABlockingRuleKeepsAnIDAwayFromTheUpstreamAndLeavesTheServiceIndex` | removed | check 23 of NuGet with no rule and with the package refused, no upstream request ([conformance_test.go](../../internal/formats/nuget/conformance_test.go)); a section's block and the search guard, `TestR_CUR_001_ThePackagesDecision` and `TestR_CUR_002_TheSearchGuard` ([rules_test.go](../../internal/remotecuration/rules/rules_test.go)); the service index the name promised was never asserted | 0.77 |
| `nuget` (a) | `TestR_CUR_003_ANuGetRemoteInModeOnlyAllowedDeliversTheAllowedVersionOnly` | removed | check 23 of NuGet in mode `onlyAllowed` (the version list, the kept `.nupkg`, the refused one unasked, an ID without a rule); the warning header, `TestR_NUGET_035_AnIDWithoutADeliveredVersionAnswersTheRefusal` ([delivery_test.go](../../internal/formats/nuget/delivery_test.go)) | 1.16 |
| `ansibleremote` (c) | `TestR_CUR_003_AnAnsibleRemoteInModeOnlyAllowedDeliversTheAllowedVersionOnly` | removed | check 23 of Ansible Galaxy in mode `onlyAllowed`; Galaxy's refusal, `TestR_ANS_047_ACollectionWithoutADeliveredVersionIsRefused` ([delivery_test.go](../../internal/formats/ansible/delivery_test.go)) | 6.24 |
| `ociremote` (c) | `TestR_CUR_003_AnOCIRemoteInModeOnlyAllowedDeliversTheAllowedTagOnly`, the tags list, the allowed tag's manifest, the refused tag and the image without a rule | removed; the test is `TestR_OCI_038_AnAllowedTagsManifestIsServedByItsDigestAndAReferrersTagFollowsItsSubject` | check 23 of OCI in mode `onlyAllowed`; `DENIED`, `TestR_OCI_038_AManifestByDigestFollowsTheTagsThatNameIt` ([delivery_test.go](../../internal/formats/oci/delivery_test.go)); the manifest by digest and the referrers tag read the stored tags in PostgreSQL and stay | about 0.2 of 1.0 |
| `npm` (a) | `TestR_CUR_003_…` | kept | step 5a of a running installation, once for every format | |
| `ansiblelocal` (a) | `TestR_ANS_007_OwnershipOfAName` | removed | check 27's ownership calls over Ansible's "a first publish" and "a later version" ([conformance_test.go](../../internal/formats/ansible/conformance_test.go)); the claim in PostgreSQL and its enforcement, `TestR_AUTHZ_018_OwnershipAtPublish` (area `npm`) | 1.10 |
| `ansiblelocal` (a) | `TestR_AUTHZ_007_AnsibleActionMap`, "the import task: read" | removed | check 13 over Ansible's content case "an import task" | 0.08 |
| `oci` (b) | `TestR_AUTHZ_007_OCIActionMap`, "delete: a blob" and the refusals of the upload session to a caller without `deploy` | removed | check 13 over OCI's content cases of the session's start, state, chunk and cancel and of a blob's delete; the route's action before the handler, the enforcement point's walk (`TestTheEnforcementPointThroughTheWholeHandler`) and the dispatcher's coarse check ([dispatcher_test.go](../../internal/api/dispatch/dispatcher_test.go)) | 0.07 and about 0.1 of 0.19 |
| `oci` (b) | the rest of `TestR_AUTHZ_007_OCIActionMap`'s upload subtest | kept | a session belongs to its starter (the host's session port), its finish, the token service's `push` | |
| `nuget` (a) | `TestR_AUTHZ_005_PathPatternsDecideTheNuGetProtocolOnCanonicalPaths` | kept | check 13 holds the handler's half (each read and the push named at its canonical path); a pattern stored in PostgreSQL reaching the protocol, the search's count and the token API's refusal are the area's; the subtests with a unit twin weigh about 0.1 of the test's 1.6 | 1.60 |
| `ansiblevirtual` (d) | `TestR_ANS_023_…` | kept | the one partial merge through a running stack; check 5 holds `Merge` and the `Cache-Status` | |
| `npm`, `nuget` (a) | the `remote_lost` tests | kept | the lost marks and refills in PostgreSQL; check 17 holds the answer | |
| `npm` (a) | `TestR_EP_018_ACustomersEndpointOnAVirtualRepositoryWithARemoteMember` ([exposure_virtual_test.go](../../test/integration/npm/exposure_virtual_test.go)) | kept | no exposure check was built: only npm and NuGet narrow a document's versions, and the test also shows the endpoint's refused cache fill and its URLs | 1.17 |

Locally [V], the seven areas whole, all passing, package seconds before → after: npm 186.2 → 190.6, NuGet 89.4 → 81.0, ociremote
124.8 → 133.5, ansibleremote 39.9 → 27.7, ansiblevirtual 10.5 → 8.1, ansiblelocal 38.4 → 32.6, oci 31.0 → 28.4; the after-run at a
load average of about 14 to 23, the before-run's load not recorded; npm and ansiblevirtual changed nothing, so their difference is the
load's. The removed tests' own seconds
locally: NuGet 0.87 and 0.81, ansibleremote 1.87, ansiblelocal 0.90 and 0.06, oci 0.06 and the upload subtest 0.20 → 0.14, ociremote's
kept test 0.73 → 0.66.

Per shard per push [I]: a about −3.1 s, b about −0.2, c about −6.4; about 9.7 s in all, against the 45 s the plan estimated from the
names. A new remote format adds no `onlyAllowed` case to its area (about 1.2 to 6.2 s). Added at the unit tier [V]: the extended checks
in every format's kit, no measurable time (five runs each, the whole kit before → after: npm 0.17 → 0.18 s, NuGet 0.14 → 0.14, OCI
0.05 → 0.05, Debian 0.60 → 0.58, Ansible 0.31 → 0.31; Go's 10 ms resolution), with bytes of data; the test format's
`TestR_CUR_003_KitCheck23` 0.05 to 0.06 s, `TestR_STOR_012_KitCheck17LostContent` 0.03 to 0.10 s,
`TestR_REPO_020_KitCheck5AMemberThatCannotBeAsked` 0.05 to 0.06 s, and `TestR_AUTHZ_018_KitCheck27` 0.15 to 0.23 → 0.28 to 0.31 s
(four defects more); under the race detector 0.4, 1.1, 0.4 and 2.2 s. With 25 formats [I]: a few milliseconds a kit. The mutation proof, run once and not a test: npm's version view that
delivers a refused version, OCI's tags query before its rules, NuGet's lost copy answered `404` (check 23 as well), Ansible's lost object answered `404`, the
nil `Refusal`'s fallback removed from Ansible, npm's later version claimed as a first, NuGet's first push without its auto-claim, Ansible's
merge without its `Cache-Status`, NuGet's `Merge` that needs every member, npm's unpublish of a tarball decided with `deploy`, Ansible's
import task with `deploy`, OCI's upload start decided with `read` and OCI's blob delete past its refusal each failed the extended check; Debian's
download ahead without the version filter its `VersionProbe` dropped failed check 28.

## 23. Shared areas as tables, and the refusals checks 13 and 17 hold (2026-12-09)

The importer, the download budget and the backup area's purgers run their formats as rows of one installation each
([architecture.md](../spec/architecture.md#q-arch-1104--three-tables-of-format-rows-share-one-installation-each-the-importer-the-download-budget-and-the-purgers)
Q-ARCH-1104). Check 13 reaches a case path's query and a route's stated refusal status, and asks a content case again on a fresh, seeded
host (Q-ARCH-1103); check 17 reads the vulnerability block's two refusals in the declared error shape (Q-ARCH-1105). The mirror's engine
repeats are not part of this step. CI seconds [V] are the tests' own in Test and Release 48339223206 attempt 1; local seconds [V] are
`test/integration/run.sh -json` on the developer workstation, before and after.

| Area (shard) | Test | Decision | Cover, or what only the area shows | CI seconds [V] |
|---|---|---|---|---:|
| `importer` (b) | the 17 tests of npm, NuGet and Galaxy (`TestR_IMP_003_…` to `TestR_IMP_007_…`, `TestR_ANS_027_…`) | merged into `TestR_IMP_004_EveryFormatIsImportedThroughItsPublishRoad`, a row per format ([runner_test.go](../../test/integration/importer/runner_test.go)) | every row runs the runner's cases: the full import with the source's digests, the rerun, a digest the file does not have, a token without the publish right, a conflict where the source can hold one; npm's unknown token, resume and search, NuGet's listing and `deleteMode`, Galaxy's search, dry run and preflight are cases of their row | 19.55 |
| `importer` (b) | `TestR_IMP_007_ANuGetRunThatWasCutShortResumes` | removed | the state file is the runner's, not the format's: npm's resume case and `TestR_IMP_007_TheStateFileKeepsWhatIsDoneSurvivesACutLineAndBelongsToOneImport` ([importer_test.go](../../internal/importer/importer_test.go)); NuGet's rerun skip | 1.15 of the 19.55 |
| `querybudget` (b) | `TestR_ARCH_027_ADebianDownloadCostsOneStatement` | its four routes are rows of `TestR_ARCH_027_ADownloadCostsOneStatement`, on a replica of the role `all` in the same installation, counted last so that the index build runs while the other rows are counted ([deb_test.go](../../test/integration/querybudget/deb_test.go)) | the same four routes and budgets | 4.83 |
| `vulnblock` (d) | `TestR_VULN_016_ANuGetPackageIsRefusedWithOnePlainLine` | removed, with the area's NuGet repository | check 17 of NuGet: both refusals' code and text in the shape `text`; the finding in PostgreSQL, the audit event and the metric stay once on npm | 0.96 |
| `oci` (b) | `TestR_AUTHZ_007_OCIActionMap`, the finish of an upload session | removed | OCI's content case "an upload session's finish" in check 13, refusal stated as `404 BLOB_UPLOAD_UNKNOWN`; the host's `deploy` on the path it commits, `TestR_STOR_011_FinalizeDecidesDeployOnThePathItCommits` ([uploads_test.go](../../internal/formathost/uploads_test.go)) | about 0.03 of 0.19 |
| `backup` (c) | `TestR_BAK_008_TheNPMPurgerEmpties…`, `TestR_BAK_008_TheNuGetPurgerEmpties…` | merged into `TestR_BAK_008_EveryPurgerEmptiesTheRemoteCachesAndLeavesLocalRepositoriesAlone`, a row per format ([formats_remote_test.go](../../test/integration/backup/formats_remote_test.go)) | the same assertions per row; NuGet's row gains the second purge npm's test had | 1.21, 1.06 |
| `ociremote`, `ansibleremote`, `debremote` (c) | their purger tests | kept | each needs its area's upstream (the token service and realm hosts, Galaxy's TLS dial, the keyring and the parse on a replica of the role `all`); a row in `backup` would copy that fixture to save one installation | 2.68, 1.74, 1.45 |
| `backup` (c) | a replay table | not built | each format's replay test is a table of its own outcomes already, and the steps differ per format (npm's integrity and tags, NuGet's push and delete, OCI's layers, Debian's coordinates) | |

Locally [V], package seconds before → after, all passing. The workstation's load moved between 16 and 68 during the runs, so each area's
unchanged neighbour is given as the measure of it:

| Area | Before | After | Load average | Nearly unchanged neighbour in the same runs |
|---|---:|---:|---|---|
| `importer` | 34.7, 34.7 | 12.4, 6.1 | 30 to 68 before, 21 to 28 after | `vulnblock` 56.2, 64.7 → 35.3, 35.2 (one test fewer); `oci` 53.1, 119.2 → 37.4, 35.5 (one row fewer) |
| `querybudget`, back to back | 27.7 | 24.5 | about 22 | the Debian test and the download budget together 10.7, 13.8 → 7.5, 7.3 (two more pairs); the other tests 18.0 → 16.4 |
| `backup` | 482.1 | 624.5 | 16 to 34 before, 25 to 30 after | the purger tests 2.25 → 1.9; the area's long tests follow the load |

The first before-run of `querybudget` failed under a load average of 18 to 68 with `503 database_unavailable` in tests this step does not
touch; run again it passed. Debian's rows come last in the download budget: counted first, they waited for the index build, and the shared
test took as long as the two tests before it (10.3 and 11.8 against 9.9 and 10.4 s), since the build's delay of at least 1 s stood alone
on the path.

Per shard per push [I], from the CI seconds by the rule "an installation costs about 0.6 s on a runner"
([architecture.md](../spec/architecture.md#q-arch-1084--the-integration-areas-keep-one-installation-per-test-no-case-runner) Q-ARCH-1084):
b about −13 s (`importer` about −10 of 19.6: 16 installations, and NuGet's resume case; `querybudget` −3 of 11.0: the Debian test's 4.8
less its rows' 1.7 and the upload; `oci` 0), c about −0.6, d about −1.0; about 15 s in all, against the plan's 30 with the mirror. With 25
formats [I]: a new format adds a row to the importer (0.3 to 0.9 s locally for Galaxy's and NuGet's in the faster run, against four to
seven tests of about 1 s on a runner each), four budget routes of about 0.3 s each without an installation (about 5 s as a test of its
own), a purger row of about 0.6 s, and nothing to `vulnblock` (about 1 s before).

Added at the unit tier [V]: check 13's fresh, seeded host for every refused request of a content case costs 0.1 to 0.2 s a format (each
format's kit, two runs before → after at a load of about 28: npm 0.21, 0.26 → 0.44, 0.40 s; NuGet 0.17, 0.20 → 0.31, 0.33; OCI 0.06, 0.07
→ 0.17, 0.11; Debian 0.60, 0.69 → 0.75, 0.77; Ansible 0.39, 0.45 → 0.58, 0.56), with bytes of data; the test format's
`TestR_AUTHZ_005_Check13AsksAContentCaseAgainOnAFreshHost` 0.01 s, `TestR_VULN_016_KitCheck17RefusalsOfTheVulnerabilityBlock` 0.03 s and
`TestR_AUTHZ_007_Check13HoldsFixtureActionsToTheRoutes` 0.08 → 0.10 s. The mutation proof, run once and not a test: OCI's finish that
answers a refused `deploy` with the decision point's `403`, OCI's finish past its refusal (`201` and the blob written) and OCI's blob
delete past its refusal each failed check 13; NuGet's refusal that prints the problem's title in place of the gate's text failed check 17,
and the check 17 of the step before passed it.
## 24. The mirror area's dispatch queue and its repeated engine tests, npm's virtual freshness (2026-12-09)

Three changes of shard a, measured on the developer workstation (20 CPUs, other work running; the load average is named per run) [V]:
each side's test binary compiled once and run through `test/integration/locked.sh`, seconds from `go test -json` (the mirror area
before) and `--- PASS` lines (every other run).

**The dispatch's own queue** ([architecture.md](../spec/architecture.md#q-arch-1106--the-tasks-that-queue-other-queues-work-have-a-queue-of-their-own)
Q-ARCH-1106). The mirror's rig runs one worker that claimed `mirror` and `maintenance`; a fresh database's first scheduler tick queues
the orphan sweep there, and every `mirror-dispatch` a test enqueued waited behind it. At a load of about 100 it waited past the passes'
90 s (section 20); at normal load it cost every test that dispatches a few seconds. Six tests of the area, the base commit's binary and
this one alternately, the same test source in both, at a load falling from 41 to 24: 28.6 and 30.9 s before, 13.6 and 15.0 after, about
2.5 s a test (`TestR_REPO_051_NpmPublicRegistryFeed` 5.0 and 6.6 → 2.1 and 2.1, the failing upstream's test 5.1 and 4.6 → 1.8 and 1.8).
The whole area: 220.1 s summed over its tests before (a load of 13 at the start), 174.7 after at 14 to 16 (60 tests each).

**The engine's repeats** (format-readiness plan 3.13, the mirror's part). Each removed or merged test was read against what holds it now.
Seconds: the previous change's binary and this one alternately, twice each, the tests of a group in one run, at a load of 19 to 24.

| Test | Decision | What holds it now | Seconds [V] |
|---|---|---|---:|
| `TestR_REPO_053_AShutdownReleasesTheJobAndASecondEngineEndsThePass` (`lifecycle_test.go`, the fake upstream) | removed | `TestR_REPO_053_AShutdownReleasesThePassAndASecondProcessFetchesEveryTarballOnce` (`bound_test.go`): the job queued again with its attempt unchanged, the pass kept, no failure counted, a second process ends it, the job succeeded, and the stub's count of every tarball (once, twice only for those in flight), which the fake's "stored once" could not show; it took over the fake's one other assertion, the running job's attempt 1 before the stop. The release itself is also `TestR_REPO_053_AReleasedAttemptLeavesThePassForAnotherProcess` (`internal/mirror`, unit) | 4.97, 4.22 → 0 |
| `TestR_REPO_053_AShutdownReleasesThePassAndASecondProcessFetchesEveryTarballOnce` | kept; 80 packages, the stop after 20 (200 and 50 before) | its assertions unchanged; R-REPO-053's acceptance criterion names the new sizes | 21.82, 22.38 → 10.52, 11.71 |
| `TestR_REPO_053_AFailingUpstreamBacksOffAndARecoveryResetsTheCount` (`pass_test.go`, a fake lister) | removed | `TestR_REPO_053_AnUpstreamThatFailsEveryDiscoveryRequestBacksOffAndTheNextPassAfterItsRecoveryCompletes` (`failure_test.go`, the stub down), which took over its assertions: `next_pass_at` 60, 120 and 240 s ±20 % after `last_error_at`, the pass kept, `discovery_failed` recorded without a URL, no pass left running, three `mirror.pass_failed`, the recovery; the back-off's numbers are also `policy_test.go` (unit) | 2.90, 2.80 → 0 |
| `TestR_REPO_053_AnUpstreamThatFails…` | kept, the fake's assertions added | the audit's count waits for the writer and 1.5 s more, which the removed test paid too | 3.45, 3.51 → 5.91, 4.69 |
| `TestR_REPO_054_RetryAfterAsAnHTTPDate`, `TestR_REPO_054_AQuotaHeaderNamesTheWait` | merged | the two rows of `TestR_REPO_054_AWaitNamedAsADateOrAQuotaResetPausesThePassForThatLong`, every assertion kept; the date's row also holds the reason `too_many_requests`. The header parsing is also `TestParseRetryAfter` and `TestRateLimitOf` (`internal/proxy/upstream`, unit) | 5.66 + 5.39, 6.17 + 5.22 → 10.97, 10.96 |

The three groups: 44.2 and 44.3 s before, 27.4 and 27.4 after, about −17 s, nearly all of it the shutdown's smaller stub and the fake's
removed twin. The merge of the named waits saves no time (each row starts a rig of its own, and the waits are what the test costs); it
removes the repeated steps.

Kept, with the reason: the byte bound's two tests (the fake host announces sizes, the npm stub does not, Q-NPM-74), the throttle forms
in seconds, SlowDown and the long wait (each asserts its own clock and metric), Ansible's and OCI's rate limits (their listers' class of
request), the pause, the lost lease and the mode switch (only the fake host stops a fill at one path).

**npm's virtual freshness.** R-NPM-030's 100 runs of a publish read through a virtual repository on another replica, with and without
Valkey (`TestR_NPM_030_APublishToTheTarget…`, 18.8 s by the first section 18; 30.2 s here at a load of 29 to 38) run in the nightly only
(`make test-performance`, `QUADER_PERF_GATE=1`). Per change: `TestR_ARCH_015_AnotherReplicaReadsTheRevisionAndTheDocumentOfAPublishAtOnce`
(npm, store tier: another pool reads the raised `rev_seq` and the document of that revision after each of two publishes; 0.63 s) and
`TestR_NPM_030_AVirtualDocumentAnotherReplicaHasCachedShowsAPublishAtOnce` (four publishes of a few bytes, Valkey stopped; 1.25 s).

Per shard per push [I]: a about −17 s from npm (18.8 out, 1.9 in), about −17 s from the engine's repeats and about −2.5 s for each test
of the mirror area that dispatches a pass (the area's sum 220.1 → 174.7 s above); the nightly's `test-performance` gains the npm test's
19 to 30 s. Nothing here grows with the number of formats: the mirror area is format-independent, and the npm case is one format's.

The grant index's build in four round trips ([authorization.md](../spec/authorization.md) R-AUTHZ-028) shows in no area's time at normal
load: `ci` 211 → 234 s and `authz` 182 → 217 s whole, on one instance at a load of 26 to 31, per test ±3 to 7 s both ways [V]; what it
changes shows only with the database throttled. The `ci` area's PostgreSQL and PgBouncer at 0.02 CPU, four changes of a grant mapping,
the index of epoch 2 awaited on two replicas [V]: before, nineteen round trips of 0.3 to 2.4 s each, the index 15.1 and 16.5 s after the
change and a replica that failed its start past the build's 10 s deadline; after, at a load of 17 to 24, sixteen builds of 0.5 to 2.9 s
(median 1.4 s), the index 0.8 to 3.0 s after the change on both replicas, every round settled. A measurement, run once; no test.

## 25. What the Terraform format's local modules add (TF-3, 2026-12-10)

The first package of the format adds no e2e leg and no render screen; its client set and its screens come with TF-5. Measured once on
the development machine [V]; the CI seconds come with the first run on `main`.

| Tier | What | Run time [V] | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/terraform/...` and `internal/formatdata/terraform` | grammars, route table, byte-exact documents, crafted archives, the kit, the reindex's path rule | 1.4 s plain, 3.0 s with race and coverage (the five formats' mean is 88 s, section 17) | 2.3 KB of fixture archives | the job `unit tests`: about 3 s |
| Kit | `TestR_ARCH_010_Conformance` | 0.22 s | the same fixtures | inside the line above |
| Integration, `terraformlocal` (shard a) | publish, 200, 409, 422, 403, discovery by path and on a bound endpoint of the same replica, the documents, both archives through the grant of `X-Terraform-Get` without a header and refused after the revocation, an anonymous read of a public repository, delete with tombstone, reindex twice | 4.4 s of three tests, 5.4 s for the package | the two fixture archives, under 1 KB | shard a: about 5.5 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) |
| Unit, shared lists | one row in each enumerating test (`internal/formats/all`, `api/v1`, `ciworkflows`, `bastion/maintest`) | unchanged | none | nothing measurable |

## 26. What the Terraform format's client surface adds (TF-5, 2026-12-10)

The format's leg, its three client images, the snippets of a bound host and the CI snippet. Measured once on the development machine
(`linux/arm64`) [V] unless marked [I]; the CI seconds come with the first run on `main`.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats`, `internal/httpserver`, `internal/api/v1`, `internal/ci` | the token variable of a host, the host an endpoint binds, the API's setup of a Terraform repository bound, with a port, anonymous and unbound and of a class's guide, the snippet IDs with and without a bound host, the CI snippet of four cases in three kinds | under 10 ms each [V] | none | the job `unit tests`: nothing measurable |
| Kit | every format's setup templates and guide sections render with no bound host, a host and a host with a port (three times instead of once) | not measured apart; the whole kit of a format takes 0.16 s (OCI) to 0.97 s (Debian), Terraform's 0.26 s [V] | none | inside the line above |
| Integration, `terraformlocal` (shard a) | `TestR_TF_009_ACITokenReadsThroughTheGrant`: a CI token's read of a module through the grant, refused after the revocation | 3.3 s alone, 6.4 s in a run of the area beside its three other tests [V] | one archive under 1 KB | shard a: 3 to 6 s |
| e2e, set `terraform` | `TestTerraformClients` (3 pods) and `TestTerraformModules` (one publish, two modules installed by each of three clients) | go test 6.7 s, the step 52 s with the driver and the pods [V] | under 2 KB | no other leg: the leg `e2e (terraform)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the client images, the step | locally 4.0 min with the images built (dev-up 2 min 48 s, the set 1 min 14 s) [V]; the three images 1 min 18 s cold [V], in CI from the clients-images cache | 193, 250 and 235 MB of images, never pushed | the nightly's lane 2: 11 min for `format-terraform` [I: format-deb's, the leg of the same shape] |
| Renders, the format's budget | 5 screens, 7 pairs of screen and kind of user, 84 pictures | about 32 s at 0.378 s a picture (section 3.5) [I]; `make ui-renders GREP=terraform` (7 screens, 9 pairs, 114 pictures, with the seed and the start of the servers) 3 min 50 s [V] | two module versions of about 200 bytes in the seed | the job `ui-layout`: about 32 s [I] |

With 25 formats the leg stays one of its own, started by its format's files alone; what the snippets of a bound host share with other
formats (the kit's three hosts) is tested once per format in the kit, without a client.

## 27. What the Terraform format's providers add to the client surface (TF-5, 2026-12-11)

The signing-key panel, a provider version's page, the provider's snippets, the bound host in the repository's read, and the set's provider
and limits cases. Measured once on the development machine (`linux/arm64`, beside other sessions' lint runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/terraform`, `internal/api/v1`, `internal/formats/formattest` | a version's details of both kinds, the token section's heading per client, the setup with the provider's snippets and a version page's install by kind, the tag of a read with a bound host, kit check 8's `<package-leaf>` defect | under 10 ms each [V] | none | the job `unit tests`: nothing measurable |
| Unit, `web` | the key panel (2 cases), the host in the header, the host as the setup's address, a provider's facts and platforms, the prompt of a loop | milliseconds each [V] | fakes | the job `web`: nothing measurable |
| Integration, `endpoints` | `TestR_TF_013_TheReadOfARepositoryNamesTheHostItsEndpointBinds`: a replica of role `api` with two endpoints | 2.7 s [V] | two repositories, no file | its shard: about 3 s |
| Integration, `terraformlocal` | the version's details read on the api replica, inside the provider test | under 0.1 s more [V]; the package 11.1 s | none beyond the test's publish | nothing measurable |
| e2e, set `terraform` | `TestTerraformProviders` (one publish of two zips and a manifest, three `init`), `TestTerraformLimits_…` (a repository with a rule, two rounds of the charge buffer, three refused `init`); each test makes its repository | go test 15.4 and 16.4 s in two runs against 6.7 s before (providers 3.3 and 4.2 s, limits 6.3 and 7.0 s, of it 2.1 s for the charge buffer); the step 57 and 69 s against 52 s [V] | under 3 KB | only the leg `e2e (terraform)`, which starts on the format's own files |
| Renders | `repository-terraform-details` and `package-version-terraform-provider` in the budget (9 pairs against 7), `setup-terraform-bound` one step more | about 16 s more in the job `ui-layout` (42 pictures at 0.378 s, section 3.5) [I] | a provider of two zips of about 200 bytes in the seed | the job `ui-layout`: about 16 s [I] |

The limits case is the format's one case of R-LIM-039 and needs no client of another format; with 25 formats it stays in this leg.

## 28. What a remote Terraform repository's providers add (TF-6, 2026-12-11)

The remote class for providers: the verification, the network mirror, the purger, the remote's setup, a stub registry for the
integration area and the e2e case. Measured once on the development machine (`linux/arm64`, beside other sessions' runs) [V] unless
marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/terraform` | `verifyRelease` signed, unsigned and six refusals, the download answer's zip, the two mirror documents, a version that does not verify answering `502` through the kit's host, the origin address | under 10 ms each [V]; the package 1.5 s against 1.2 s | a generated release of a few hundred bytes, the fixture key and one generated stray key | the job `unit tests`: nothing measurable |
| Kit | the remote, delivery, catalogue and discovery checks of the remote class against the in-memory upstream | `TestR_ARCH_010_Conformance` 0.53 s against 0.26 s [V] | the same release | inside the line above |
| Unit, `internal/api/v1` | the setup of an OpenTofu remote: the mirror's snippets, none of a local's | under 10 ms [V] | none | nothing measurable |
| Unit, `web` | the remote's upstream offers both registries and the terms of the Terraform Registry | milliseconds [V] | fakes | the job `web`: nothing measurable |
| Integration, `terraformremote` (shard c) | six tests: a version verified and fetched once; four refusals that store nothing (altered zip, altered `SHA256SUMS`, an unknown key, no keys asked for); a held version after the upstream dropped it; a `HEAD` of a zip that downloads in the background; the token to the registry and to no release host; the purger | 10.95 s for the package, about 28 s with the start of the stack's lock [V] | the stub of `test/terraformstub` in process: one provider, two platforms, zips of a few hundred bytes | shard c: about 11 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) [I] |
| e2e, set `terraform` | `TestTerraformMirror`: one remote, two `init` through the mirror (newest Terraform and OpenTofu), the stub's count of zips | go test 2.1 s; the stub's image and its start 38 s; the step 88 s against 57 to 69 s [V] | one zip of a few hundred bytes and the stub's documents | only the leg `e2e (terraform)`, which starts on the format's own files |
| Renders | `new-terraform-remote` and `setup-terraform-remote`, outside the budget: they render on a change of the format and in the nightly | 24 pictures (18 of the form in three states, 6 of the setup); locally 24.4 s and 8.2 s for the two screens [V], about 9 s in the job `ui-layout` at 0.378 s a picture [I] | the seed's remote `terraform-registry`, no file | nothing on a push that leaves the format alone |

The verification and the refusals are each tested once, in process, at the integration tier; the e2e case shows only what a client does
differently through a mirror. With 25 formats the case stays in this leg, and the stub starts only for the set `terraform`.

## 29. What the Hugging Face test upstream and integration area add (HF-3, 2026-12-11)

The Hub stub `test/hfstub` and the integration area of a Hugging Face remote. Measured once on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/hfstub` | six tests: listings and files agree, a tree of three pages, the redirects and Xet signals, the 49 GB file, the Hub's refusals, a moved branch and the control API | the package 0.25 to 0.37 s, 1.5 s with `-race` [V] | six generated models of a few KB | the job `unit tests`: under a second |
| Unit, `internal/formats/huggingface` | an anonymous 401 without a code, a 401 of a bad credential, an unknown model asked by a revision, the policy `require` refused | under 1 ms each; the package 0.26 to 0.31 s as before [V] | fixtures of a few hundred bytes | nothing measurable |
| Integration, `huggingfaceremote` (shard c) | ten tests: the formats list; a branch names one commit, a dropped model answers its last; three listing pages in one; a file through the 307 and 302 with the token to the Hub alone, a range from the store; one wrong byte stored never; no Xet signal; a private model by the remote's token; the recorded `transformers` and gated sequences; the 49 GB file admitted, refused by the spool and by the artifact limit | 14.6 and 15.7 s for the package in two runs, 21.9 and 19.8 s with the start of the stack's lock [V]; the two TTL cases 2.0 to 3.5 s, the rest under 1.3 s each | the stub in process; files of bytes to KB, one declared size of 49 GB of which 128 KiB stream | shard c: about 15 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) [I] |

Each criterion of R-HF-004 to R-HF-011 is tested once, in process; the client sequence of `transformers` is replayed as recorded, with
no framework image. With 25 formats the area stays one package of shard c and the stub starts in it alone.

## 30. What the Hugging Face format's e2e leg adds (HF-5, 2026-12-11)

The format's leg, its two client images, the Hub test upstream in the cluster and the nightly's `format-huggingface`. Measured once on the
development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface/...` and `internal/formatdata/huggingface` | unchanged by HF-5 but for the guide's text | 1.7 s with race and coverage [V] (the five formats' mean is 88 s, section 17) | fixtures of a few hundred bytes | nothing |
| Kit | `TestR_ARCH_010_Conformance` | 0.04 s [V] | the same fixtures | nothing |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats`, its paths, its jobs, its minutes in the lanes | no measurable change [V] | none | nothing measurable |
| e2e, set `huggingface` | `TestHuggingFaceClients` (2 pods), `TestHuggingFace_R_HF_001_…` (three `hf download`), `TestHuggingFace_R_HF_006_…` (one `llama-cli -hf`) | go test 10.1 and 9.3 s in two runs; the stub's image, its start and the check of the client images 26 and 65 s; the step 58 s and 1 min 50 s [V] | four files of 1.5 KB in all, a GGUF of 112 bytes | no other leg: `e2e (huggingface)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the client images, the step | locally 3.8 to 4.7 min (dev-up 2 min 51 s, the step 58 s to 1 min 50 s) with the images built [V]; the two images 39 s [V], in CI from the client-images cache; in CI about 9 min [I: format-terraform's push leg, 7.1 to 8.7 min] | 222 and 886 MB of images, never pushed; the bases 54 and 315 MB compressed (`linux/amd64`) | a push that changes the format: about 9 runner minutes [I]; on such a push the job `client-images` has one row more, which builds the two images on a cache miss |
| Nightly, `format-huggingface` | the same leg in lane 2 after `format-terraform` | 9 min [I] in `nightlyMinutes` then; 7.5 min in nightly 49350391071 [V] | as above | lane 2: 141 to 150 minutes, still below lane 1's 260 |

With 25 formats the leg stays one of its own, started by its format's files alone, and loads only its two client images; what the remote
does between a client and the Hub is tested once, in process, in the area `huggingfaceremote` (section 29).

## 31. What the Hugging Face model card adds (HF-7, 2026-12-11)

The model card of R-HF-018 and R-HF-019. Measured once on the development machine (`darwin/arm64`, beside other sessions' runs) [V]
unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | four tests: the front matter stripped, its facts and their refusals, the card on a probe and its bound, a stored commit's README; the catalogue's card of a model not held against a fake upstream | under 10 ms together; the package 0.39 to 0.45 s [V] | two cards recorded once from the Hub (4.9 and 17 KB), crafted texts of bytes to 64 KiB | the job `unit tests`: nothing measurable |
| Integration, `huggingfaceremote` (shard c) | one test of three cases: a card stored with its commit, its README and facts; no card for a commit without one; a corrupt card not stored, the client's file served | 2.8 to 3.0 s, its stack's start included; the cases 0.2 to 0.4 s each [V] | the stub in process; three files and two cards of a few hundred bytes | shard c: about 3 s [I] |
| Web unit | three tests of the model page and the version page with a card | milliseconds each [I] | the fake's model | nothing measurable |

The card is a property of the format, tested once per tier; no e2e case and no other format's leg changes.

## 32. What the Ollama test upstream and the Ollama remote add (OL-3, 2026-12-12)

The stub `test/ollamastub`, the remote class and its integration area. Measured once on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/ollamastub` | seven tests: the challenge and the signed token request with its four refusals, the signature against `x/crypto/ssh`, manifests and a list as registry.ollama.ai serves them, blobs through the object store, the Hub's Ollama view, the CONNECT proxy, the control API | the package 0.34 to 0.39 s, 1.6 s with `-race` [V] | four generated models; GGUFs of 128 bytes, text layers of bytes | the job `unit tests`: under a second |
| Unit and kit, `internal/formats/ollama` | the remote: the signed token request and its refusals, the type of a fetched manifest, the lookup of a name with ollama.com's tags page and a cloud model (2 to 6 KB pages, under 0.01 s each), the probes; kit checks 4, 22, 23, 24 and 28 on the remote's twin | the package 0.45 s with the remote's tests, each of them under 0.01 s, the kit's run 0.03 s [V] | the stub's recorded manifests; two tags of a few bytes | the job `unit tests`: about 0.1 s |
| Unit, `internal/api/v1`, `internal/proxy` | the API's answer of the remote's public key; a signing format's token key without its nonce and time | under 0.01 s and 0.02 s [V] | a generated key | none measurable |
| Integration, `ollamaremote` (shard c) | four tests: the remote's key answered and sealed, written at its first use for a remote migrate wrote, the signed token request and its one token for a manifest and a blob, a realm on another host refused, no push; a manifest labelled JSON stored with its type, a list's child, a tag moved after a period of 2 s; a blob through the 307 without a credential and served while the upstream is down, one wrong byte never stored, a blob above the limit refused; a pull through the Hub's view | the package 9.0 to 10.2 s in four runs, 15.7 s beside the area conventions with the stack's lock [V]; the tag's period case 2.5 s, the rest 1.1 to 2.5 s per test, each test's stack start included | the stub in process; GGUFs of 128 bytes, text layers of bytes | shard c: about 10 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) [I] |

The area is the format's own and runs in shard c beside the other remotes' areas: with 25 formats it stays one area of about 10 s, and no
other format's leg or set gains anything [I].

## 33. What the model clients add to the OCI format (OM-4, OM-5, 2026-12-12)

The four model clients' snippets and the version's commands (R-OCI-050), Model Runner in the set `oci` and the closing run's Docker Hub
models (R-OCI-052). Measured once on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside
other sessions' runs at a load average of 30 to 48 on 20 cores) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/oci` | `TestR_OCI_050_TheModelClientsSnippets`: the four clients' snippets on a host, a bound host and a Bastion, Model Runner's mirror snippet | under 10 ms; the package 0.37 s [V] | none | the job `unit tests`: nothing measurable |
| Unit, `internal/api/registry` | `TestR_OCI_050_TheRealmIsOnTheAuthorityTheRequestArrivedOn`: the realm's authority on an endpoint and a bound host | under 10 ms; the package 0.48 s [V] | none | nothing measurable |
| Kit | check 8 reads the guide's part "Models" | no measurable change [V] | the guide's text | nothing |
| Integration, `oci` | `TestR_OCI_047_…` reads `modelPackaging` from the package list and the version list | the test 4.5 s alone [V], its two new reads milliseconds [I]; the area 100 s [V] | the models the test pushes already | nothing measurable |
| Web unit | `clients.spec.ts` and `version-command.spec.ts`: the clients of each packaging, `oras` for an attachment | the two files 9 and 3 ms (35 and 8 tests) [V] | the fakes' rows | nothing measurable |
| e2e, set `oci` | `TestOCI_R_OCI_052_ModelRunnerPushesAndPullsAModel`: `dmr serve`, the three snippets, one push and one pull of each packaging, `dmr list` | 3.45 s in the set (the subtests 1.18 and 0.89 s) [V], against the plan's 45 s; alone 178 s, of which 175 s are the set's fixture, which the set pays once | the 112-byte GGUF twice, two manifests and configs of a few hundred bytes | `e2e (oci)`: about 5 s, the case and the copy of `dmr` to the node (0.8 s) [V] |
| e2e, the leg as a whole | `make e2e SET=oci`, 73 tests and subtests | 19 min 54 s, go test 1016 s [V] (the run before, with the case failing at 2.4 s: 18 min 57 s, go test 929 s); `TestOCIMirror_R_REPO_055_…` alone 519 s against 174 s in CI | as before | as the row above; CI ran the leg in 801 and 961 s (section 2) |
| Client image | `quader-e2e-ociclients-dmr`: `dmr` built from the module's source by `build.sh` | 53 s with a cold build cache, 3 s with a warm one [V]; in CI only when the key of the set `oci` changes, about 1 to 2 min [I] | 28.3 MB, never pushed; the module and its dependencies from the Go module proxy | the job `clients images`, row `oci`: about 1 to 2 min on a cache miss [I]; the leg loads 28 MB more |
| Closing run | `TestOCIClosingModels`: the manifests and configs of `ai/smollm2:latest` and `:360m` through a Docker Hub remote whose download on a probe is off | the subtests 12.2 and 9.8 s; the case 62 s alone, about 40 s of it the fixture the closing run pays once [V] | four anonymous requests of a few KB to Docker Hub, no layer | only the closing dispatch's `e2e (oci-closing)` |

What every format does with a model is tested once, in process (`TestR_OCI_047_…`); the e2e case shows only what Model Runner does
differently on the wire, and `kit`, `modctl` and `oras` are proven by their fixtures. With 25 formats the case stays in the set `oci`,
and no other format's leg loads `dmr`.

## 34. What the Ollama virtual class adds (OL-4, 2026-12-12)

The class `virtual` of the Ollama format and its integration area. Measured once on the development machine (`darwin/arm64`, beside other
sessions' runs, load average about 25) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/ollama` | the probe through a virtual repository; the shadowing probe's upstream request; the kit's checks over the virtual adapter | the package 0.26 to 0.34 s, the two tests under 0.01 s each | recorded manifests of `test/ollamastub` | none measurable |
| Unit, `internal/formats/formattest` | check 5 may be skipped by a virtual adapter that merges no path of its format | 0.01 s | none | none measurable |
| Integration, `ollamavirtual` (shard d) | one test of five cases: a push through the virtual repository lands in the deploy target and is pulled back; the GGUF's `Location` on its host, read in parts; a model of the remote's upstream pulled; the shadowing check refuses a writer and admits a manager, the blobs linked from the remote; no deploy target refuses a push | the test 3.1 s, the package 4.1 s with its stack's start (120 s at load 72) | a model of 1 KiB, one of 256 B, the stub's model of 128 B and text layers of bytes | shard d gains about 4 s |

The area is the format's own: with 25 formats it stays one area of about 4 s, and no other format's leg or set gains anything [I].

## 35. What the Ollama format's e2e leg adds (OL-6, 2026-12-12)

The format's leg, its client image, the Ollama test upstream and its CONNECT proxy in the cluster and the nightly's `format-ollama`.
Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, at a load average of about 20 on
20 cores, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats`, its paths, two push cases (the key's reader starts the leg; `test/ollamaclient`, which only the integration tier imports, starts none), `TestClientImagesASetWithoutTheForwarderDoesNotReadIt`, its minutes in the lanes | the new test 0.23 s; the package 22 to 25 s as before [V] | none | the job `unit tests`: under a second |
| e2e, set `ollama` | `TestR_OLL_021_OllamaClient`, `TestR_OLL_021_PullPushPull` (a pull through the remote, `cp` and a push to the local repository, a pull through the virtual repository) | go test 5.7 and 5.3 s in two runs; the driver, the stub's image and start and the pod 18 to 19 s; the step 34 to 38 s [V] | one model of about 2 KB (a GGUF of 128 bytes, four text layers, a config, the manifest), pulled twice, pushed once | no other leg: `e2e (ollama)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the client image, the step | locally about 4 minutes (`make dev-up` about 3.5 minutes, the step 34 to 38 s) [V]; in CI about 9 min [I: `e2e (huggingface)`, 7.2 to 8.6 min on `main`] | the client image of 144 MB, never pushed | a push that changes the format: about 9 runner minutes [I] |
| Client image | `quader-e2e-ollamaclients-ollama`: `bin/ollama` of the release's archive, checked against its SHA-256 pin | 67 s cold, 62 s of it the fetch stage (1.7 GB downloaded in about 40 s), 2 s warm [V]; in CI only when the key of the set `ollama` changes (a pin, the Dockerfile, the scripts it mounts; not the npm clients' forwarder, which the image does not carry) [I: 1 to 2 min, the download of 1.68 GB for `linux/amd64`] | 1.7 GB downloaded on a cache miss, 144 MB kept | the job `clients images`, row `ollama`: a lookup of about a minute on a hit (the `huggingface` row 0.75 to 1.1 min [V]), only on a run whose leg runs |
| Test upstream image | `quader-e2e-ollamastub` with the proxy's `-proxy-to` | 2 to 6 s [V], built by `e2e.sh` in the leg | the stub's corpus, generated in code | `e2e (ollama)` only |
| Nightly, `format-ollama` | the same leg in lane 2 after `format-huggingface` | 9 min [I] in `nightlyMinutes` then; 7.5 min in nightly 49350391071 [V] | as above | lane 2: 150 to 159 minutes, still below lane 1's 260 |

With 25 formats the leg stays one of its own, started by its format's files alone, and loads only its one client image; what the remote,
the push and the virtual repository do between the client and the upstream is tested once, in process, in the format's three integration
areas (sections 32 and 34). The image's cache miss costs a download of 1.7 GB, which is why its key leaves out the forwarder every other
set's image carries.

## 36. What the generic remote adds (GN-1, GN-P4b, 2026-12-12)

The remote class of the generic format, its name that moves, its rules by path and its integration area. Measured once on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/generic` | the route, the preset, the names a redirect gives (the chain, the question, the stored name), the probe, Quader's checksum text; the kit's route and remote checks on the remote (checks 22 and 28 skipped: no package names; check 23's path variant runs, GN-P4b) | the package 0.49 to 0.82 s, the kit's two runs 0.25 s (0.13 s with check 23 in a later run), every other test under 0.01 s [V] | files of a few dozen bytes | the job `unit tests`: about 0.4 s |
| Unit, `internal/outbound`, `internal/repository`, `internal/formats/formattest` | the redirect rule of a name's question; a sync, an examination's two settings and a mirror's scope refused for a remote without package names (GN-P4b), its default `examineOnRequest: false`; the kit's skips of a format served at `/files/` | 0.01 s, under 0.01 s, under 0.01 s [V] | none | none measurable |
| Integration, `genericremote` (shard c) | nine tests: a file fetched once without the query, an escaped segment, `PUT` refused; an immutable file, a remembered 404, an error page refused and allowed, the type kept; a name that moves within the period and without it; 20 clients of one file, one fetch; a `HEAD` downloads in the background; the upstream's checksum file and Quader's; the purger; a section rule on two remotes, one path served and one refused unasked, and the `422` of a package rule, a request and a download ahead (GN-P4b) | the package 11.4 s with the purger (8.6 to 8.8 s in two runs without it), 10.4 s with GN-P4b's two in a later run; each test 0.9 to 2.8 s, its stack's start included, GN-P4b's 1.0 s and 0.5 s; the process's first test pays about 1.1 s more; one run beside three other lint runs and a race run took 45.9 s [V] | a stub in process on two hosts; files of 64 bytes to 4 KiB | shard c: about 12 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) [I] |

The area is the format's own and runs in shard c beside the other remotes' areas: with 25 formats it stays one area of about 12 s, and no
other format's leg or set gains anything [I].

## 37. What the generic virtual class adds (GN-2, 2026-12-12)

The virtual class of the generic format, the item information and the folder redirect through a virtual repository, and the integration
area `genericvirtual`. Measured once on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/files` | the item through a virtual repository (tiers a and b, a hidden member, a member of another format, a folder, the root, a virtual of another format); `Folder` in ten cases | each test under 0.01 s; the package 0.40 s [V] | fakes, no bodies | none measurable |
| Unit, `internal/api/dispatch`, `internal/formathost` | the `301` after the route's `404`, never after a `403`; a remote member of the `/files/` protocol filled by its route, another format's through the engine | under 0.01 s each [V] | in memory, no bodies | none measurable |
| Unit and kit, `internal/formats/generic` | the class virtual of the route and its adapter; the kit over the virtual class | the package 0.81 s [V] | in memory | none measurable |
| Integration, `genericvirtual` (shard d) | one test, nine cases on one stack and one replica: each member serves its file, a local member wins in either order, the npm grant, the write to the target and its refusals, the merged folder and its pages, the redirect without the slash, the checksum files, the item information, a `HEAD` of a moving name | the test 3.06 s, the package 4.0 s with the stack's start, two runs [V] | a stub in process on one host; files of 64 bytes, two npm tarballs of a few hundred bytes | shard d: about 4 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) [I] |

The area is the format's own and runs in shard d beside the other virtual areas: with 25 formats it stays one area of about 4 s, and no
other format's leg or set gains anything [I]. Its npm member is a local repository filled by a `PUT`: no npm client and no npm stub.

## 38. What the PyPI format's e2e leg adds (PY-9, 2026-12-12)

The format's leg, its client image with four clients, the Python package index test upstream in the cluster and the nightly's
`format-pypi`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside other
sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/pypistub` | `TestStubOfTheE2ESet`: the stub's configured hosts, its control API and its corpus | 0.01 s, the package 0.25 s [V] | two wheels of 1.2 KB built in code | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg, its paths, its pins, its job, its minutes in the lanes; the client image's fetches through `fetch.sh` | no new test; the package 33 to 40 s beside other sessions' runs, the format's share not separable [V] | none | the job `unit tests`: under a second [I] |
| e2e, set `pypi` | `TestR_PYPI_019_PyPIClients` (the pins, the edge, a clean home), `TestR_PYPI_019_FourClients` (Twine, Poetry, uv, pip, one case each) | go test 26.3 and 23.8 s in two runs (the four cases 2 to 9 s each, the installation 2 to 3 s); the driver, the stub and the pod 30 s with the client image cached; the step 79 s, 109 s when the image was rebuilt [V] | the stub's two wheels and six files of 311 bytes to 1.2 KB, about 8 KB | no other leg: `e2e (pypi)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the client image, the step | locally about 6 minutes (`make dev-up` 4.6 minutes, the step 79 s) [V]; in CI 7.2 min (`e2e (pypi)` of run 49034072626, 2026-12-12) [V] | the client image of 323 MB, never pushed | a push that changes the format: about 7 runner minutes [V] |
| Client image | `quader-e2e-pypiclients-python`: pip, uv, Poetry and Twine of their pins and 53 pinned packages on the pinned Python 3.15 image, with the forwarder | 42 s with the base present [V]; in CI only when the key of the set `pypi` changes (a pin, the Dockerfile, the constraints, the scripts it mounts, the forwarder) [I: 1 to 2 min, the base of 54 MB compressed for `linux/amd64` as HF-5 measured it, and the four clients with their dependencies from pypi.org] | 323 MB kept | the job `clients images`, row `pypi`: a lookup of about a minute on a hit (the `huggingface` row 0.75 to 1.1 min [V]), only on a run whose leg runs |
| Test upstream image | `quader-e2e-pypistub`: the stub as its own process, the corpus generated in code | 2 s to build [V], built by `e2e.sh` in the leg; its start with the client pod 13 s [V] | 9.4 MB | `e2e (pypi)` only |
| Nightly, `format-pypi` | the same leg in lane 3 after `format-npm` | 9 min [I] in `nightlyMinutes` then; 8.6 min in nightly 49350391071 [V] | as above | lane 3: 151 to 160 minutes, still below lane 1's 260 |

With 25 formats the leg stays one of its own, started by its format's files alone, and loads only its one client image: the four clients
share one image and one pod, so a fifth Python client adds a case and no image. What the upload, the pages, the remote and the virtual
repository do between a client and the upstream is tested once, in process, in the format's three integration areas.
## 39. The integration shards on 2026-12-12 (run 48988237580)

Read once on 2026-12-12 for [Q-ARCH-1198](../spec/architecture.md#q-arch-1198--the-bastions-integration-areas-run-in-shard-d), from the
package lines (`ok <package> <s>`) of the four shard jobs of Test and Release 48988237580, the last run of main with all four green [V].
In the two runs after it shard c was stopped by its limit of 45 minutes, with four runs of main sharing two thirds of the runners.

| shard | packages | packages' seconds | job (min) | with the Bastion's areas in d: packages | packages' seconds |
|---|---:|---:|---:|---:|---:|
| a | 11 | 1389 | 30 | 11 | 1389 |
| b | 33 | 1726 | 39 | 33 | 1726 |
| c | 21 | 1948 | 41 | 15 | 1484 |
| d | 19 | 1263 | 29 | 25 | 1726 |

The jobs ran 8 to 10 minutes longer than their packages (the stack, the test binaries' build, c's OCI conformance suite); section 8's
model of 210 s and 3.7 s per package now gives 3 to 4.5 minutes less than the jobs took. c's heaviest packages: `backup` 628 s,
`bastion` 231, `postgres` 183, `valkey` 135, `ociremote` 126, `blob` 107, `bastionreg` 102, `bastioniface` 95, `api` 86, `debremote` 76.

<details>
<summary>Every package of run 48988237580, by its shard then and now</summary>

| area (test/integration/...) | shard then | s | shard now |
|---|---|---:|---|
| proxy | a | 361.9 | a |
| npm | a | 240.6 | a |
| coordination | a | 221.2 | a |
| mirror | a | 187.5 | a |
| deblocal | a | 131.6 | a |
| nuget | a | 124.0 | a |
| ansiblelocal | a | 48.0 | a |
| ocilocal | a | 33.8 | a |
| terraformlocal | a | 20.7 | a |
| pypilocal | a | 10.4 | a |
| ollamalocal | a | 9.8 | a |
| login | b | 200.9 | b |
| authz | b | 145.9 | b |
| limits | b | 131.3 | b |
| identity | b | 127.7 | b |
| projects | b | 107.8 | b |
| server | b | 91.6 | b |
| files | b | 90.1 | b |
| audit | b | 89.2 | b |
| packages | b | 79.6 | b |
| transfer | b | 65.9 | b |
| tfprovider | b | 51.4 | b |
| oci | b | 48.3 | b |
| overload | b | 47.9 | b |
| repository | b | 47.2 | b |
| querybudget | b | 39.0 | b |
| smoke | b | 34.3 | b |
| uiassets | b | 32.0 | b |
| uploads | b | 32.0 | b |
| search | b | 29.5 | b |
| upstream | b | 27.6 | b |
| roles | b | 25.7 | b |
| tls | b | 24.1 | b |
| endpoints | b | 21.2 | b |
| registry | b | 21.0 | b |
| itempublish | b | 19.4 | b |
| debkeys | b | 18.7 | b |
| testenv | b | 15.0 | b |
| importer | b | 14.4 | b |
| cleanup | b | 14.2 | b |
| quota | b | 11.4 | b |
| apikey | b | 11.4 | b |
| mirrorapi | b | 10.1 | b |
| conventions | b | 0.8 | b |
| backup | c | 627.5 | c |
| bastion | c | 230.8 | d |
| postgres | c | 183.1 | c |
| valkey | c | 135.3 | c |
| ociremote | c | 125.9 | c |
| blob | c | 107.1 | c |
| bastionreg | c | 101.6 | d |
| bastioniface | c | 94.6 | d |
| api | c | 86.3 | c |
| debremote | c | 76.4 | c |
| ansibleremote | c | 41.7 | c |
| bastioncache | c | 23.7 | d |
| huggingfaceremote | c | 22.0 | c |
| restoreversions | c | 20.9 | c |
| oci | c | 16.3 | c |
| genericremote | c | 14.2 | c |
| terraformremote | c | 11.8 | c |
| ollamaremote | c | 11.6 | c |
| bastionshared | c | 6.6 | d |
| bastionsetup | c | 6.2 | d |
| storageverify | c | 4.2 | c |
| ci | d | 204.2 | d |
| vulnapi | d | 169.9 | d |
| vulnsync | d | 169.0 | d |
| vulnfindings | d | 131.8 | d |
| debvirtual | d | 129.3 | d |
| vulnimage | d | 113.8 | d |
| malware | d | 79.2 | d |
| vulnblock | d | 61.7 | d |
| vulnrestore | d | 33.0 | d |
| signatures | d | 30.8 | d |
| vulnaudit | d | 28.6 | d |
| signing | d | 27.5 | d |
| virtual | d | 21.1 | d |
| ocivirtual | d | 19.2 | d |
| ansiblevirtual | d | 13.8 | d |
| vulnflow | d | 9.8 | d |
| terraformvirtual | d | 9.6 | d |
| ollamavirtual | d | 5.6 | d |
| genericvirtual | d | 5.1 | d |

</details>

## 40. What the Helm format's e2e leg adds (HELM-9, 2026-12-12)

The format's leg without a client image (`helm` of the runner and the push plugin of its pin), the Helm chart repository test upstream in
the cluster and the nightly's `format-helm`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests
`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/helmstub` | `TestStubOfTheE2ESet`: the stub's two hosts on 443, the CDN URL in its index, the throttled archive's `429`, its control API and counters | the package 0.25 s [V] | three charts of about 400 bytes built in code | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg, its paths (`test/helmstub` moved from the shared files), its pin, its job, its minutes in the lanes | no new test; the package 23 s, the format's share not separable [V] | none | the job `unit tests`: under a second [I] |
| e2e, set `helm` | `TestR_HELM_019_R_HELM_024_HelmAndThePushPlugin`: the local, the remote and the virtual case, and what helm prints on `403` and `503` | go test 5.1 and 5.3 s in two runs (the installation about 3 s, the cases 0.3 to 0.8 s each); the driver, the stub and the plugin 13 s with the images built; the step 33 s, 38 s on a fresh cluster [V] | the stub's three charts and the test's three of about 400 bytes, one `.prov` of about 600 bytes, about 3 KB | no other leg: `e2e (helm)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step | locally 4 min 9 s (`make dev-up` 3 min 22 s, the step 38 s, `make dev-down` 8 s) [V]; in CI 6.4 and 8.5 min (`e2e (helm)` of runs 49027831456 and 49034072626, 2026-12-12) [V] | no client image | a push that changes the format: 6 to 9 runner minutes [V] |
| The push plugin | `make helm-push`: the release archive of the pin, checked against the release's checksums file | once per runner, then kept in `.bin` [V: "Nothing to be done" on the second run] | the archive 10.7 MB, the binary 31.7 MB | `e2e (helm)` only |
| Test upstream image | `quader-e2e-helmstub`: the stub as its own process, the corpus generated in code | about 2 s to build [V], built by `e2e.sh` in the leg | 9.3 MB | `e2e (helm)` only |
| Nightly, `format-helm` | the same leg in lane 2 after `format-ollama` | 9 min [I] in `nightlyMinutes` then; 8.2 min in nightly 49350391071 [V] | as above | lane 2: 159 to 168 minutes, still below lane 1's 260 |

With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, no client image and nothing
loaded into another format's leg; the only shared thing the leg adds to the template is that `clients` may be empty. What the upload,
the index, the remote and the virtual repository do between helm and the upstream is tested once, in process, in the format's three
integration areas.

## 41. The backup area's time (2026-12-12)

`backup` took 628 s of shard c in run 48988237580 (section 39). Run alone on the development machine (instance 2, other builders' load
of 37 to 46), `test/integration/run.sh -json ./test/integration/backup/` took 14.5 min, 813.5 s in 123 tests [V]. Its time is work more
than waiting: most tests start a stack, seed and export a source and restore it into a fresh destination, about 3 s a restore, of
which the 252 schema steps take about 1.5 s [V, a scratch test timing the phases].

| Test | s [V] | Where the time goes |
|---|---:|---|
| `TestR_BAK_021_KillNine` | 89.6 | a source of 300 blobs and 250,000 extra audit events (their seed 4.3 s, their load 1.85 s a restore), a reference restore and three killed restores, each resumed |
| `TestR_BAK_021_Resumption` | 80.0 | eleven points of interruption, each a restore of its own, interrupted and resumed (6 to 11 s each) |
| `TestR_BAK_029_ConsistencyUnderLoad` | 45.6 | 300 seed uploads one after the other (about 19 s), the backup with a copy concurrency of 1 so that the load runs during it, the restore |
| `TestR_BAK_025_RestoreOntoAnExistingBlobStore` | 40.5 | its two restores wait in the writer check on the store's clock, which counts in seconds (13.7 and 22.9 s) |
| `TestR_BAK_013_TheCommandExitCodes` | 26.6 | the first test to run the binary: the package's build of `cmd/quader`, which `TestR_NPM_047_AdminNPMReinstateCommand` did a second time (about 11 s of its 13.1) |
| `TestR_BAK_026_TargetSSE` | 12.6 | the stack's store answers a write with SSE-S3 with 500, and the target tries five times with backoff (5.5 s alone) |

What changed, each test run with `-run` through `run.sh`, three alternating runs before and after, seconds of the test [V]:

| Test | Change | Before | After |
|---|---|---|---|
| `TestR_BAK_021_KillNine` | 60,000 extra audit events: the COPY of the load stays in `pg_stat_activity` about 0.4 s, forty polls of the kill during step 4; step 2 copies at the default concurrency (it is killed before the copy) | 45.7, 49.4, 68.2 | 32.7, 47.6, 34.6 |
| `TestR_BAK_029_ConsistencyUnderLoad` | the 300 seed uploads eight at a time (`uploadAll`) | 53.4, 26.1, 27.5 | 38.8, 16.8, 22.3 |
| `TestR_NPM_047_AdminNPMReinstateCommand`, run after `TestR_BAK_013_TheCommandExitCodes` as in the package | the package's one build of the binary (`quaderBinary`) | 13.9, 13.7, 27.4 | 2.9, 17.9, 2.4 |

The medians are 15, 5 and 11 s less, about 31 s of shard c [I]; the load of the machine moves single runs by more than that. Each
change is held by a mutation that fails [V]: the kill of step 4 three seconds after the COPY was seen ("no rows" of
`restore_in_progress`), the kill of step 2 after every schema step ("all 252 steps applied before the kill"), every seed upload to
one path (the unique live path, reported by `uploadAll`), and the npm command's output line changed in `cmd/quader` (the shared
binary is built from the tree under test).

Left as they are [J]: `Resumption` needs a restore per point of interruption; the waits of `RestoreOntoAnExistingBlobStore` and the
retries of `TargetSSE` are the product's (a retry setting of the backup target would be a product change);
`TestR_BAK_029_IncrementalAndRetention` waits 1.1 s twice for the next second of a backup ID, which a run here already outlasts, so
no mutation could hold a shorter wait. Data: none added; the KillNine source is 190,000 rows smaller. The retries of `TargetSSE`
went the next day without a product change: the refusal is tested at the unit tier with a status the client does not retry, and the
area asks the store once ([build-and-test.md](build-and-test.md#a-job-a-feed-a-pool-and-a-retry-instead-of-a-clock)).

## 42. What a local provenance's `npm audit signatures` adds to npm's leg (PY-21, 2026-12-13)

Measured on the development machine (the cluster `linux/arm64` in kind, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/job` | `TestR_SIG_028_TheTrustStepFollowsTheHeldProvenancesOncePerEpoch`: the held provenances followed once per anchor epoch | milliseconds [V] | none | the job `unit tests`: nothing measurable |
| Integration, area `npm` | `TestR_SIG_028_ALocalDocumentNamesTheProvenanceTheEndpointServes` gains a step: the same bundle held in `npm-claims`, named, and no longer named after the block | the test 2.83 s in all [V], PY-20 wrote 2 to 3 s; the step one publish and the reads of a third document, about 0.1 s [I] | the tarball of 208 bytes and the bundle of 6.4 KB published once more | the shard of the area `npm`: about 0.1 s [I] |
| e2e, set `npm` | `TestNPMSignatures_R_SIG_028_NpmAuditSignaturesVerifiesALocalProvenance`: a PUT of abbrev@3.0.1 with its provenance, the wait for the document, one `npm install` and one `npm audit signatures` of npm 12 | the case 2.5 s after R-SIG-050's case and 2.8 s alone on the same installation (409 on the rerun), `npm audit signatures` 0.79 and 1.25 s of it; alone the test took 46.9 s, the rest the set's fixture, which a run of the set builds once [V] | a tarball of 2.4 KB and a bundle of 10 KB, committed | `e2e (npm)` and the nightly's `format-npm`: about 3 s each; no other leg, no client image |

npm verifies a provenance only against the public Sigstore, so the case needs the client pod's way to its TUF repository, which the
set's R-SIG-050 case already needs. With 25 formats it stays one case of npm's own set.

## 43. The integration shards cut by their areas' seconds (2026-12-13)

For [Q-ARCH-1219](../spec/architecture.md#q-arch-1219--the-integration-shards-are-cut-by-the-seconds-their-areas-took-in-ci). Read
from the job steps and the `test-integration-<shard>.json` of Test and Release 49034072626 (all four shards green) and 49027831456
[V]; measured on the development machine against instance 1 of the stack, beside other sessions (load 20 to 67) [V]; derived [I].

**Before, run 49034072626 [V].** The seconds of each part of the job:

| shard | job (min) | before the tests | of it the stack | the test binaries' build | packages | their seconds | pauses between them | after them |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| a | 31.7 | 200 | 66 | 209 | 12 | 1423 | 48 | 22 |
| b | 40.0 | 168 | 51 | 218 | 36 | 1783 | 206 | 24 |
| c | 34.2 | 136 | 63 | 214 | 16 | 1571 | 67 | 68, the OCI conformance suite 44 |
| d | 41.4 | 81 | 38 | 84 | 27 | 2109 | 187 | 24 |

In 49027831456 d was stopped at 45.1 minutes after a build of its binaries of 466 s; in 49045599019 it was stopped in `vulnimage`,
and `vulnimage`'s and `malware`'s failures showed only as "cancelled" [V].

**The work done twice, measured locally [V]:**

| What | Before | After | How |
|---|---|---|---|
| the pause between two packages of the run | 37.3 and 33.5 s over 11 pauses | 0.3 and 0.1 s | 12 packages, two rounds alternating: `go test -c` then `go test -p 1` as the Makefile ran them, against `go test -o` with the build's flags, stripped; `go test -x` shows no link in the run |
| the build of those 12 binaries, warm cache | 16.4 and 22.4 s, 1.9 GB | 7.8 and 9.8 s, 1.4 GB | the same rounds |
| a cold build of 27 binaries (`GOMAXPROCS=8`) | 80.1 s, 688 CPU s (load 19) | 76.3 s, 452 CPU s with quader beside it (load 58) | an empty `GOCACHE` each |
| quader for the tests | each area a link of its own (3.3 s) or a compile of the module (14.4 s, 70 CPU s) | one build beside the test binaries (16.3 s, 96 CPU s); each area's check 0.67 s | `go build` into a fresh directory, and into the same file again |

In CI the first build of quader in a shard took most of a test [V, 49034072626]: `identity`'s
`TestR_AUTH_015_TheTokenCommandNamesAProjectAccount` 74.7 s (b), `bastionreg`'s `TestR_BAS_004_AdminCommands` 76.3 s (d),
`backup`'s `TestR_BAK_013_TheCommandExitCodes` 43.8 s and `restoreversions`' `TestMain` 43.2 s (c, built again with
`CGO_ENABLED=0`). About 290 s over the shards [I].

**The areas that run quader, after [V].** `test/integration/locked.sh make test-integration` with the ten areas, through
`integration-bin` (30 s for the ten binaries and quader, warm cache), all ten green in 1734 s; CI's before beside it, another machine:

| area | test, or the `TestMain` before the first test | CI before (s) | local after (s) |
|---|---|---:|---:|
| identity | `TestR_AUTH_015_TheTokenCommandNamesAProjectAccount` | 74.7 | 21.7 |
| bastionreg | `TestR_BAS_004_AdminCommands` | 76.3 | 4.4 |
| restoreversions | `TestMain` | 43.2 | 2.3 |
| server | `TestMain` | 16.6 | 4.0 |
| overload | `TestMain` | 14.1 | 2.5 |
| tls | `TestMain` | 9.6 | 3.9 |
| postgres | `TestMigrateCommand`, `TestR_AUTHZ_010_MigrateCommandAppliesTheDeclaredBindings` | 12.2, 11.8 | 4.7, 4.1 |
| login | `TestR_AUTH_015_IdentityCommands`, `TestR_AUTH_014_BreakGlass` | 11.0, 13.7 | 4.5, 11.2 |
| backup | `TestR_BAK_013_TheCommandExitCodes`, `TestR_NPM_047_AdminNPMReinstateCommand` | 43.8, 8.2 | 15.0, 1.3 |

**After, per shard [I].** The plan of `weights.txt` (`make integration-shards`), the fixed parts of 49034072626, pauses of 10 s a
shard; the range is the build as long as it took then, and at the 452/688 of its CPU measured above:

| shard | packages | their seconds by the weights | job (min) | before (min) | the leg gains (min) |
|---|---:|---:|---:|---:|---:|
| a | 22 | 1684 | 33.1 to 34.3 | 31.7 | −1.4 to −2.6: it takes packages of b and d |
| b | 23 | 1684 | 33.0 to 34.2 | 40.0 | 5.8 to 7.0 |
| c | 24 | 1624, and 60 for the conformance suite | 31.9 to 33.1 | 34.2 | 1.1 to 2.3 |
| d | 22 | 1683 | 30.2 to 30.7 | 41.4 | 10.7 to 11.2 |

A push: 147.4 runner minutes before, 128 to 132 after [I]. Besides the packages each leg gains the pauses (a 38, b 196, c 57, d 177 s),
the stack's start beside the build (66, 51, 63, 38 s) and a third of the links' CPU. The weights still hold the 290 s of quader's
builds, so the shards' packages run shorter than the plan says until `weights.sh` reads the first runs of this change. The run's
own number per shard is CI's first run after the push; nothing here was run in CI.

**Tests added.** All in `internal/tools/ciworkflows`, the job `unit tests` gains about 1.5 s:

| Test | Tier | Run time | Data |
|---|---|---|---|
| `TestTheShardPlanPlacesTheHeaviestAreaIntoTheLightestShard` | unit, runs `shards.sh` | 10 ms | seven package names, a weights file of six lines |
| `TestTheWeightsNameIntegrationAreas` | unit | 1 ms | the committed `weights.txt` |
| `TestTheReportNamesWhatARunLeftRedOrUnfinished` | unit, runs `report.sh` | 30 ms | a report of 12 events |
| `TestTheIntegrationRunTakesTheBinariesItsBuildLinked` | unit, `make -n` | 1.0 to 1.5 s | none |

Each is held by a mutation that fails [V]: the lightest shard chosen with `<=` (ties to the last) and equal weights sorted backwards;
an area of `weights.txt` renamed; the stopped package left out of `report.sh`; the run's `go test` without the build's `-ldflags`,
quader built without `CGO_ENABLED=0`, and `testenv.QuaderBinaryPath` moved.

## 44. What the Go format's e2e leg adds (GO-10, 2026-12-13)

The format's leg without a client image (the runner's go command of `go.mod`), the Go module proxy test upstream with its checksum
database in the cluster and the nightly's `format-go`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit
tests `darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/gostub` | `TestStubOfTheE2ESet`: the Services' hosts, a redirect without the port 443, the database signed with the key the stub makes, its verifier from the control API, the counters | 0.01 s, the package 0.24 s [V] | the corpus of one-file modules | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; five push cases (Go's package, a `gomod` file of a shared package, its stub and e2e test start `go`; a shared file named `go` starts npm alone; a screen named after Go starts none) and one screens case; its job and its minutes in the lanes | the five push cases about 0.6 s of `TestE2ELegsOfAPush`'s 5.6 s, the screens case about 0.13 s [I: the test's time over its cases]; the package 18.5 s [V] | none | the job `unit tests`: under a second [I] |
| e2e, set `go` | `TestR_GO_017_R_GO_023_TheGoCommand`: `go get` through the virtual with the relay, and the `401` without a `.netrc` | go test 2.6, 2.7 and 2.9 s in three runs (the installation about 2 s, the cases 0.6 to 0.7 s and 0.1 s); the driver and the stub's image and start 11 to 26 s; the step 26, 29 and 46 s, the last with the driver and the stub's image built anew [V] | two modules of one `go.mod`, zips of about 200 bytes | no other leg: `e2e (go)` starts only on a change of Go's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | locally about 4 min 5 s to 4 min 25 s (`make dev-up` 3 min 30 s, the step 26 to 46 s, `make dev-down` 9 s, each measured on its own) [V]; in CI about 8 runner minutes [I: `e2e (helm)`'s 6.4 and 8.5, the leg of the same shape] | no client image | a push that changes the format: about 8 runner minutes [I] |
| Test upstream image | `quader-e2e-gostub`: the stub as its own process, the corpus generated in code | about 3 s to build [V], built by `e2e.sh` in the leg | 9.7 MB | `e2e (go)` only |
| Nightly, `format-go` | the same leg in lane 3 after `format-pypi` | 9 min [I] in `nightlyMinutes` then; 5.8 min in nightly 49350391071 [V] | as above | lane 3: 160 to 169 minutes, still below lane 1's 260 |

Each case failed first (a remote without `checksumDatabase`; the `.netrc` in the second case), and the leg's new push cases failed when
the `gomod` pattern was dropped or widened to `go` [V]. With 25 formats the cost stays a constant of the format's own: one leg started by
its own files alone, no client image and nothing loaded into another format's leg. What the upload, the remote, the database's checks and
the virtual repository do between the go command and the upstream is tested once, in process, in the format's three integration areas.

## 45. What the Maven format's e2e leg adds (MVN-11, 2026-12-13)

The format's leg with one client image for Maven and Gradle, the Maven repository test upstream in the cluster and the nightly's
`format-maven`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside other
sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/mavenstub` | `TestR_MVN_026_TheStubServesTheE2ECorpusOnItsOwnHost`: the corpus on the stub's own host only, each file with its `.sha1`, the control API behind its token and out of the counters | 0.01 to 0.03 s, the package 0.25 to 0.28 s [V] | five POMs, four JARs of about 400 bytes built in code, one document | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; six push cases (Maven's package, a shared file named `maven`, its stub, e2e test, clients and manifests start `maven`; a screen named after Maven starts none; Gradle's pin and a line of the Maven job start `maven`) and one screens case; its job and its minutes in the lanes | the six push cases about 1.3 s of `TestE2ELegsOfAPush`'s 11.4 s, the screens case about 0.2 s [I: the test's time over its cases]; the package 15.7 to 17.3 s [V] | none | the job `unit tests`: under two seconds [I] |
| e2e, set `maven` | `TestR_MVN_026_MavenClients` (the pins, the truststore, the edge), `TestR_MVN_026_MavenAndGradle` (Maven's deploy and strict resolve, a snapshot twice, a release again, Gradle's publish and `1.+`) | go test 41.7 and 42.1 s in two green runs (the smoke test 3.2 to 4.3 s, the installation 1.5 to 1.9 s, the cases 4.7 to 17.3 s each); the driver, the stub and the pod 25 s on a running cluster, 54 s on a fresh one with the client image loaded into kind; the step 80 and 108 s [V] | under 10 KB | no other leg: `e2e (maven)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | locally 4 min 45 s (`make dev-up` 2 min 51 s, the step 108 s, `make dev-down` 5 s) [V]; in CI about 9 runner minutes [I: `e2e (pypi)`'s 7.2 minutes, the leg of the same shape, and a larger image to restore and load] | the client image of 674 MB | a push that changes the format: about 9 runner minutes [I] |
| Client image | `quader-e2e-mavenclients-jdk21`: Temurin's JDK 21, Maven 3.10.3, Gradle 9.9.4, the deploy and dependency plugins in a read-only repository, with the forwarder | 24 s without the build cache, the base present [V]; in CI only when the key of the set `maven` changes (a pin, the Dockerfile, the scripts it mounts, the forwarder) [I: 1 to 2 min with the base's pull] | 674 MB, 387 MB as `docker save` through `gzip -1` [V] | the job `clients images`, row `maven`: a lookup of about a minute on a hit [I: the `huggingface` row's 0.75 to 1.1 min], only on a run whose leg runs |
| Test upstream image | `quader-e2e-mavenstub`: the stub as its own process, the corpus generated in code | about 5 s to build [V], built by `e2e.sh` in the leg | 9.3 MB | `e2e (maven)` only |
| Nightly, `format-maven` | the same leg in lane 2 after `format-helm` | 10 min [I] in `nightlyMinutes` then; 13.8 min in nightly 49350391071 [V] | as above | lane 2: 168 to 178 minutes, still below lane 1's 260 |

Each case failed first, in one run with four changes of the test (a resolve through the local repository alone, the builds in the other
order, the second release with the first's bytes, Gradle's module metadata off) [V]. With 25 formats the cost stays a constant of the
format's own: one leg started by its own files alone, one client image for both clients and nothing loaded into another format's leg. What
the deploy, the documents, the remote and the virtual repository do between the clients and the upstream is tested once, in process, in
the format's three integration areas.

## 46. What the class local of Hugging Face adds (FC-11, 2026-12-14)

A local Hugging Face repository's commit rows, its read routes and the declared route table of L3. Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_020_LocalReadsAnswerFromTheCommitRows` (info, tree, paths-info, refs, `resolve` by branch, tag and commit, the git and LFS digests against `git hash-object`), `TestR_HF_021_WriteRoutesServeTheClassesLocalAndVirtual` (16 write routes of a model, none 501, a dataset's 13, each 501 until HFDS-3, `create_pr`, the pages), `TestR_HF_036_ACommitIsRemovedWholeAndNotWhileNamed` | under 5 ms each; the package 0.35 s (0.26 to 0.45 s before) [V] | the kit's twin; files of 2 to 127 bytes | the job `unit tests`: nothing measurable |
| Kit, `TestR_ARCH_010_Conformance` | the class local beside remote: 12 content cases, three change cases (a commit, its removal, the next commit), the write refusals | 0.10 s [V] | as above | nothing measurable |
| Integration, `huggingfacelocal` | `TestR_HF_020_TheReadRoutesAnswerFromLocalCommits`: two commits seeded through the item store, a tag, every read route over HTTP | the package 3.4 and 6.8 s in two runs [V]; weight 7 s in `weights.txt` | four files of a few dozen bytes | its shard: about 7 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) [I] |

No e2e: the writes a client makes come with FC-12, whose case runs in the format's own set. With 25 formats the cost stays the format's
own: one small area and nothing in another format's leg.

## 47. What Hugging Face's Xet downloads add (FC-16 and FC-17, 2026-12-14)

The Xet signals of `HEAD`, the read token, the reconstruction and the xorbs of both classes. Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I]. The integration areas set the threshold to its floor, 1 MiB, so a
file of 2 MiB is read by Xet.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_033_AFileAboveTheThresholdSignalsXet`, `TestR_HF_006_AGetsAnswerCarriesTheLinkedHeadersOfItsHead`, `TestR_HF_029_TheXetReadTokenAnswersBothForms`, `TestR_HF_034_TheReconstructionIsArithmetic`, `TestR_HF_034_AXorbsBytesDecodeToTheFile`, `TestR_HF_034_AStoredFileIsReadByXet` | 0.00 to 0.01 s each [V] | the kit's small weights file with the threshold set just below and above its size; the reconstruction from sizes alone; one xorb of 70,000 bytes generated on the fly and never held | the job `unit tests`: nothing measurable |
| Unit, `internal/auth`, `internal/auth/registrytoken`, `internal/api/dispatch` | `TestR_HF_029_AXetTokenIsARegistryTokenOfItsOwnKind`, `TestR_HF_029_AXetTokenOutsideItsRuleIsRefused`, `TestR_HF_029_AXetTokenIsAcceptedOnAXetRouteAlone`, `TestR_HF_034_AnExpiredXorbLinkAnswers403`, `TestR_HF_029_TheXetReadRoutesTakeTheXetToken` | under 5 ms each [V] | tokens and paths only | nothing measurable |
| Unit, `internal/formathost` | `TestR_HF_034_AXorbMeetsTheDownloadLimits`: a ranged read is admitted as a transfer, refused when the budget is used up | 0.00 s [V] | an item of a few bytes in memory | nothing measurable |
| Kit, `TestR_ARCH_010_Conformance` | nine Xet content cases of the two classes (token, reconstruction, v2, an unknown hash, xorb 0 and 1, a remote's file not stored) | 0.16 s, before 0.10 s [V] | the kit's twin | nothing measurable |
| Integration, `huggingfaceremote` | `TestR_HF_034_ARemotesFileIsReadByXet`: the signals at 2 MiB and none at 512 KiB, a stored file and a file not stored read by Xet, an expired link | the test 4.16 and 4.05 s in two runs, 2.5 s of it the wait for a token's expiry; the package 31.1 and 26.4 s [V] | a model of 2 MiB and 512 KiB the test upstream generates at its start, stored once | its shard: about 4 s [I] |
| Integration, `huggingfacelocal` | `TestR_HF_034_ALocalFileIsReadByXet`: a commit of 2 MiB and 512 KiB, the signals, the read, an expired link | the test 4.30 s, 2.5 s of it the wait; the package 9.6 s (3.4 and 6.8 s before) [V] | 2.5 MiB committed once | its shard: about 4 s [I] |

Each integration test waits 2.5 s for a token's expiry, the one way to see an expired grant against the stack. No e2e: what `hf` with
hf_xet does with these answers is the client's own; the arithmetic and the bytes are proved at the unit tier and over HTTP in process.
With 25 formats the cost stays the format's own.

## 48. What the class virtual of Hugging Face adds (FC-18, 2026-12-14)

The resolution of a model to one member, the writes on the deployment target and the shadowing check of `create_repo`. Measured on the
development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_035_AModelResolvesToOneMember`, `TestR_HF_035_AClaimThatPinsAModelToTheRemote`, `TestR_HF_035_AWriteThroughTheVirtualRunsOnTheDeploymentTarget`, `TestR_HF_022_TheFirstCreateOfAModelIsCheckedForShadowing`, `TestR_REPO_065_WhatAProbeOfHuggingFaceIsThroughAVirtualRepository` | 0.00 s each; the package 0.9 to 1.1 s, beside other sessions' runs [V] | the kit's twin and its test upstream; empty commits | the job `unit tests`: nothing measurable |
| Unit, `internal/formathost` | `TestR_EP_023_AXetTokensRequestThroughAVirtualRepositoryGrantsLinksBelowIt` | 0.00 s [V] | a token and a URL | nothing measurable |
| Integration, `huggingfacevirtual` (new) | `TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers`: a commit through the virtual lands in the target and names the virtual, a remote member's model read through it, a create a remote serves refused to `deploy`, created and audited for `manage` | the test 2.73 s (the cases 0.07 to 0.30 s, the rest the stack's three repositories and the stub's start); the package 3.7 s; `make integration-run` 27 s with the stack's lock and build [V]; weight 5 s in `weights.txt` [I] | `hfstub` in process with its small corpus; one committed file of a few bytes | its shard: about 5 s plus the package's share of the fixed cost (3.7 s per package, section 8.1) [I] |

The areas the change touched ran green beside it: `huggingfacelocal` 11.7 s, `huggingfaceremote` 44.6 s, `projects` 48.0 s, `transfer`
39.5 s, `conventions` 1.2 s for the package [V]. No e2e: what a client does through a virtual is what it does against a local or remote
repository, which the format's set shows; the routing is proved in process. With 25 formats the cost stays the format's own: one area of a
few seconds and nothing in another format's leg.

## 49. What L3's client cases add (FC-20, 2026-12-14)

`hf` writes into a local Hugging Face repository by both write paths, makes a branch and a tag, reads a file by Xet and reads through a
virtual repository. Measured on the development machine (`darwin/arm64`, beside other sessions' runs, `make e2e SET=huggingface` on a
fresh `make dev-up` of the worktree's own cluster) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| e2e, set `huggingface` | `TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual`: five steps of one `kubectl exec` each, seven `hf` commands; three repositories, one writer | the test 11.5 and 10.9 s in two runs (setup 1.1 s, the steps 1.1 to 2.8 s); the set's go test 21.4 and 20.6 s, 10.1 s before [V] | files of 0.1 to 4 KiB and one of 2 MiB written in the pod; the stub's `t/tiny` `config.json` | `e2e (huggingface)`: about 12 s locally, 15 to 20 s on a runner [I]; no other leg |

The dev profile's `huggingface.xet_read_threshold: 1MiB` costs nothing: no other set holds a Hugging Face file above 1 MiB. With 25 formats
the cost stays the format's own: one test in its own set, started only by its own files and in the nightly.

## 50. The release's critical path, and the kit's bounds out of the unit job (UT-14, 2026-12-14)

For [Q-ARCH-1277](../spec/architecture.md#q-arch-1277--a-stack-schedules-no-sync-of-an-advisory-source-or-a-scanners-database) and
[Q-ARCH-1278](../spec/architecture.md#q-arch-1278--the-conformance-kits-time-bounds-run-after-the-plain-build-not-after-the-unit-run).
Read with `gh` from Test and Release 49366659482 (chain 18) and 49375386632 (chain 19) on main [V]; measured on the development
machine (`GOMAXPROCS=8`, beside other builders, load 49 to 59) [V]; derived [I].

**The jobs Semantic Release needs [V].** Eighteen, none of which needs another, all on the small runners (`self-hosted`); "waited" is
from the push to the job's start (for Semantic Release from its queueing), "ended" from the push. Run 18 / run 19, seconds:

| Job | Waited | Ran | Ended |
|---|---:|---:|---:|
| unit tests | 155 / 410 | 919 / 770 | 1074 / 1180 |
| Code Linting | 102 / 632 | 799 / 532 | 901 / 1164 |
| Container Scan (Trivy, built image) | 155 / 183 | 787 / 632 | 942 / 815 |
| coverage generator (links and rules) | 954 / 904 | 695 / 69 (its checkout 627 s in run 18) | 1649 / 973 |
| web (Angular) | 679 / 170 | 554 / 654 | 1233 / 824 |
| GoSec Security Scan | 155 / 103 | 495 / 228 | 650 / 331 |
| image (host architecture, no push) | 306 / 18 | 465 / 365 | 771 / 383 |
| the eleven others | 13 to 702 | 37 to 349 | 90 to 891 |
| Semantic Release | 197 / 582 | 88 / 80 | 1935 / 1842 |

**The critical path [V].** Run 18: the coverage generator waited 954 s for a runner and ran 695 s, Semantic Release waited 197 s and
ran 88 s: the release 32.3 min after the push, 1151 s of it waiting for runners. Run 19: the unit job waited 410 s and ran 770 s,
Semantic Release waited 582 s and ran 80 s: 30.7 min, 992 s of it waiting. The longest jobs of the runs gate nothing: `e2e (npm)`
1845 s and integration shards c and a 1803 and 1670 s in run 18; integration c, d and a 1731, 1675 and 1574 s in run 19. Of the jobs
that gate, the unit job is the longest in both runs.

**The biggest cost on that path is the wait for a runner, not a test.** Each push ran 37 and 39 jobs on the small runners (four integration
shards and six layout legs of 20 to 30 minutes among them), and a gating job or Semantic Release queues behind them and behind the run
before, whose legs still ran. That is the runner classes' question, the owner's (open in the report of UT-14), and nothing measured here
cuts it. The next is the unit job. Its `make test` [V]:

| Part of `make test` | Run 18 (s) | Run 19 (s) |
|---|---:|---:|
| the build until the first package starts | 257 | 145 |
| the packages under the race detector (445; the sum of their seconds 2758 and 2599) | 494 | 490 |
| `covermerge` | 3 | 4 |
| the kit again without the race detector (`-run TestR_ARCH_010 ./internal/formats/...`) | 47 | 60 |
| `make test` whole | 802 | 699 |

The build has no cache to start from (Q-ARCH-523), and the packages' window is bound by the runner's CPUs ([the unit run's time](build-and-test.md#the-unit-runs-time)). The kit's second run is a serial tail: it compiled the formats' packages a second time without the race detector,
after the race run. It moved to the job `build-no-node`, after its `make build`, with the build's flags (`make test-kit-bounds`).
Measured locally, two alternating rounds, each from an empty build cache as a new runner has [V]:

| What | Round 1 | Round 2 |
|---|---|---|
| before: the kit's run at the end of the unit job (nothing of it compiled) | 41.7 s, 296 CPU s | 51.1 s, 304 CPU s |
| `make build` (the step `build-no-node` runs anyway) | 38.4 s, 229 CPU s | 65.7 s, 246 CPU s |
| after: `make test-kit-bounds` behind that build | 22.3 s, 141 CPU s | 23.7 s, 145 CPU s |

What CI gains [I]: the unit job 47 to 60 s, the push's runner time about 20 to 30 s (the build's packages are not compiled twice), and
the release the same 47 to 60 s whenever the unit job is the last gating job, as in run 19; `build-no-node` about 25 to 30 s longer
(the local 22 to 24 s at the ratio of the kit's run in CI and here), and it ended at 378 and 391 s, long before the unit job. Not run on
a runner yet.

**The integration shards' weights [V, I].** Refreshed from run 19, all four shards green (`weights.sh`): 99 areas (`govirtual`,
`mavenremote`, `mavenvirtual` new), 5488 s in all against 6085 (UT-7's to UT-12's gains: `backup` 559 → 352, `proxy` 359 → 174,
`authz` 138 → 57, `bastioniface` 102 → 41, `login` 132 → 74). The shards' packages took 1336, 1262, 1406 and 1438 s in run 19 (a, b, c,
d) under the old plan; the new plan at run 19's seconds is 1376, 1377, 1315 (and the conformance suite's 60) and 1375 s: the slowest
shard's packages about 60 s shorter, the spread 176 s → 62 s [I].

**The stack's first tick [V].** A new stack's worker logged 29 WARN and ERROR lines in its first 6 s, 21 of them the failed syncs (8
egress-denied WARN, 9 `advisory sync failed`, the image scanner database's among them, and 4 `job failed`), and its first tick left 4
failed jobs; after Q-ARCH-1277 8 lines (readiness, Valkey, the schema owner) and every job of the first tick succeeded. No time is claimed: the
refusals cost milliseconds.

**Tests added.**

| Test | Tier | Run time | Data |
|---|---|---|---|
| `TestR_ARCH_028_TheKitsTimeBoundsRunWithoutTheRaceDetectorInAGatingJob` (`internal/tools/ciworkflows`) | unit, two `make -n` | 0.3 to 0.5 s | the Makefile and the parsed workflows |
| `TestATestsTaskListIsMergedOverTheStacks` (`test/integration/testenv`) | unit | under 1 ms | a seven-task list |

Each fails on a mutation [V]: the kit's run with `-race`, the step left out of the workflow; `mergeTasks` keeping only the last list.
The unit job gains about 1 s of tests for them.

## 51. What UT-1, UT-2 and UT-8 to UT-10 gained in CI, measured (2026-12-16)

Their gains were derived when they landed (on 2026-12-12 and 2026-12-13); these are the jobs of Test and Release that ran since. Read
with `gh api …/actions/runs/<id>/jobs` on 2026-12-16 from the 156 push runs on main of 2026-12-07 02:51 to 2026-12-16 02:57 UTC [V]: the
median of each job's successful runs (start to end), before and after the landing, cut by the run's creation at 17:00 UTC on 2026-12-12
(UT-1, UT-2) and 19:00 UTC on 2026-12-13 (UT-8 to UT-10) [I]. The small runners changed on 2026-12-14 (flux-runner 88a6df1), so the after
window is also split at 12:00 UTC that day.

| Job | Derived at the landing | Before | After | After, before / since the runners changed | Measured gain |
|---|---|---:|---:|---:|---|
| unit tests (UT-1, UT-2) | at most about 100 s | 15.7 min, n=73 | 15.3 min, n=65 | 15.4 / 15.3 min | about 25 s |
| e2e (bastion) (UT-8) | about 6.5 of 33 min | 35.4 min, n=25 | 25.4 min, n=18 | 25.1 / 27.7 min | about 10 min |
| e2e (access-long) (UT-9, UT-10) | about 3.3 min and 165 s | 26.3 min, n=87 | 22.0 min, n=44 | 21.5 / 22.1 min | about 4.3 min |
| e2e (push) (UT-9) | about 2.8 min | 19.1 min, n=93 | 18.6 min, n=47 | 19.1 / 18.6 min | none before the runners changed; 0.5 min after |

The Bastion leg gained more than derived and access-long about what was derived, both already before the runners changed. The unit
job's 25 s are a quarter of the bound, and the push leg's gain is not seen: its median moved only with the runners [I].

## 52. The image scan's memory, Code Linting's minutes and the layout legs' seed, measured (LO-102, 2026-12-16)

Read on 2026-12-16 with `gh api …/actions/runs/<id>/jobs` from the 126 push runs of Test and Release on main of 2026-12-10 01:51 to
2026-12-16 05:09 UTC, and the logs of their lint jobs and layout legs (`…/actions/jobs/<id>/logs`) [V]. A median is over the green jobs.

**The runners changed twice in the window** [V]: the node `k8s-runner-delta` has been `NotReady` since 2026-12-12 12:32:39 UTC (its
`Ready` condition, read on the runner cluster), so the small runners share two nodes instead of three; and on 2026-12-14
the small class got two CPUs requested and its Docker containers moved into the pod's budget (flux-runner 88a6df1, committed 07:43 UTC).

### 50.1 Container Scan (Trivy, built image)

The two reds of 2026-12-15 (job 152348345001 of run 49488284809, job 152361953014 of run 49492381159) ended in the web stage's
`npm run build:embed` with `exit code: 1` and no other word, 123 s and 58 s after build-embed began [V]. Both ran on commits before 2cf97d136,
which makes build-embed run `ng` as its direct child and name the signal that ended it. The 14 runs of the job that carry 2cf97d136
(49500328376 to 49717852459) are all green [V], so no red has named a signal yet and the OOM stays unproven: job median 13.6 min
(11.5 to 18.1), its `make image` step 386 s (289 to 651) [V].

The job's last step now prints, also on a red run, the `memory.peak` of the job's Docker containers (the daemon's cgroup parent,
BuildKit's build steps inside it) and of the runner pod, beside the pod's `memory.max`. The first number comes with the first run
that carries the step; a red with the pod's peak at its 10 GiB limit names the OOM, one well below it rules it out.

### 50.2 Code Linting: the rise came with the lost node, not with the lint's settings

Each window's green jobs, the job (start to end) and the `make lint` step [V]; the golangci-lint run over the root module (the log's
line of that command to the next command's line, [I]); GoSec (n = 47, 29, 12, 36) and Container Scan (47, 29, 12, 33) as controls [V]. The runners' change of 12-14 falls inside C.

| Window (start of the job, UTC) | Code Linting job | `make lint` | its golangci-lint run | GoSec `make gosec` | Container Scan job |
|---|---:|---:|---:|---:|---:|
| A: 2026-12-10 to 12-12 11:00, three nodes, no cache, the node's 32 cores as `--concurrency` | 6.4 min, n=47 | 257 s | — (another log form) | 114 s | 7.4 min |
| B: 12-12 13:00 to 12-14 00:00, delta lost | 16.2 min, n=22 | 767 s | 649 s, n=17 | 227 s | 14.4 min |
| C: 12-14 00:00 to 11:41, the lint's cache (7b4d045ce) | 15.1 min, n=10 | 648 s | 479 s | 237 s | 14.0 min |
| D: since 12-14 12:30, `--concurrency 8` (f41676b18), `GOMEMLIMIT=7GiB` (e6032ba64) | 13.7 min, n=35 | 574 s | 402 s | 334 s | 13.2 min |

- The rise is at the node's loss: between run 48964953064 (10:46 UTC, `make lint` 461 s) and run 48979027687 (13:19 UTC, 503 s, then
  630 to 1152 s), and Container Scan and GoSec doubled with it. The plan's 9.5 → 13.5 min cut at 2026-12-14 12:00 put runs of window
  A and B into one "before" [I].
- `GOMEMLIMIT` and the two-CPU request do not explain it: from C to D the lint's job, step and run all fell [V]. The one run with
  `--concurrency 8` and no memory limit (49277950023) ran out of its 25 minutes with the heap at the pod's limit (Q15).
- GoSec's step rose from C to D (237 → 334 s) under the same two settings, without a cache. Not by `GOMEMLIMIT` [I]: a cold `make gosec`
  on the development machine (`GOMAXPROCS=8`, `--concurrency 8`, no limit, run once) peaked at 3.5 GiB resident, half the limit, so the
  limit never acts on it; with a warm build cache it took 11 s with the limit, without it and with `--concurrency 32` alike. What is left, the concurrency or the nodes' load, is not separated.
- **Where the minutes are: the Go build cache** [V on the development machine, run once each]. Until Q-ARCH-1303, CI restored golangci-lint's own
  cache (about 7 MB compressed, job 152158537547) but no Go build cache (`setup-go` with `cache: false`). On the development machine, each
  run once with `GOMAXPROCS=8` and `--concurrency 8`, at a load of 17 to 43:

  | `golangci-lint run` | Go build cache | golangci-lint's cache | Wall | Peak resident |
  |---|---|---|---:|---:|
  | `--enable-only=gosec`, no limit | cold | cold | 67 s | 3.5 GiB |
  | `--enable-only=gosec`, no limit | warm | cold | 11 s | 3.7 GiB |
  | full run, `GOMEMLIMIT=7GiB` | cold | cold | 130 s | 7.2 GiB |
  | full run, `GOMEMLIMIT=7GiB` | cold | warm, of the same tree | 105 s | 6.9 GiB |
  | full run, `GOMEMLIMIT=7GiB` | warm | warm | 4.5 s | 0.24 GiB |

  With a cold build cache golangci-lint's own cache saves a fifth (130 → 105 s; in CI, B → C, a quarter), and the run still holds
  7 GiB; with both warm it takes 4.5 s and 0.24 GiB.

  **Built since: the Go build cache of the day** ([Q-ARCH-1303](../spec/architecture.md#q-arch-1303--the-lint-and-gosec-jobs-share-a-go-build-cache-of-the-day),
  [go-build-cache](../../.github/actions/go-build-cache/action.yml)). The lint and GoSec jobs restore one entry of the day; the first
  lint of a day without it trims the build cache to the files it used and saves it. In a Linux container the trim kept 299 of 1,423
  files after one of two programs was built again, and that program then compiled nothing, the other 140 packages [V, run once].

  What it costs in the Actions cache [V, `gh api …/actions/cache/usage` and `…/caches` on 2026-12-16]: 10.35 GB in 50 entries, at
  the 10 GB limit, of which 4.55 GB were read since 2026-12-15 and 5.80 GB wait for eviction (clients images of older inputs, earlier
  module keys, the daily ClamAV, Trivy and lint entries of 1.14 GB). One entry of about 0.8 to 1 GB a day [I: 0.8 GB zstd for the root
  module's run, plus `go vet` and `cmd/quader-grype`] raises the working set to about 5.5 GB, 6.5 GB while the day before's entry is not
  yet evicted: a new entry evicts stale entries, not the module cache or a clients image, which every run reads [I].

  What the jobs are expected to gain [I, from the medians of window D and the development machine's ratios]: of the lint step's 574 s,
  the three loads of the tree (402 s golangci-lint, 63 s `cmd/quader-grype`, 52 s `go vet`) are what the build cache serves; the step
  is expected to fall to one or two minutes and the restore to add one to three and a half, so the job falls from 13.7 to about 9 to
  11 min, and its heap from 7 GiB to well under the limit on a run with few changes. GoSec's step (334 s; 67 → 11 s locally) is expected
  to fall to about one minute plus the restore, its job from 7.8 to about 5 to 7 min. The first lint of a day pays the save, about one to
  three and a half minutes. The first CI runs that carry it measure all of it: the log names the restored key, the trim's sizes and the
  saved entry's size.

### 50.3 The layout legs: new screens did not eat UT-10 and UT-11's gain, the seed grew more with the runners' change

Every green leg of `UI layout checks (screens, part i of 6)`, by the run's commit [V]: before UT-10 (57bc469bc) from 2026-12-12 13:00,
after UT-11's seed change (c0bca0e17), and that split at the runners' change. From each leg's log [V]: the screens Playwright ran (the
push's selection changes how many, Q-ARCH-1096), each screen's own seconds, and the step's phases: up to Playwright's start (services,
backend, Bastion, dev server; the end of the run less its reported duration), the seed (Playwright's start to `Running N tests`, the global
set-up) and the screens (`Running` to `N passed`, three workers) [I].

| Window | Legs (runs) | Screens a leg | Seconds a screen | Start | Seed | Screens | Step | Job |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Before UT-10, from 2026-12-12 13:00 | 97 (21) | 138 | 15.0 s | 213 s | 177 s | 959 s | 1379 s | 27.3 min |
| After UT-11, before 2026-12-14 08:00 | 61 (11) | 159 | 13.2 s | 172 s | 146 s | 916 s | 1278 s | 25.4 min |
| After UT-11, since 2026-12-14 08:00 | 214 (39) | 151 | 12.3 s | 172 s | 265 s | 863 s | 1299 s | 25.6 min |

- UT-10 and UT-11 took 72 s a leg from the start and the seed (390 → 318 s), about the 65 s derived [I].
- New screens did not eat it: a leg ran 21 more screens and its screens phase still fell (959 → 916 s); a screen took 13.2 s
  instead of 15.0 [I].
- The seed grew by 119 s at the runners' change (146 → 265 s): run 49239408281 (07:57 UTC) is the last of 143 to 159 s, run 49248946080
  (08:58 UTC) the first of 257 to 274 s, and no commit between them touches `web/e2e/renders/` [V]. The seed writes through Quader into the
  profile's PostgreSQL, Valkey and SeaweedFS, which since then run inside the pod's two requested CPUs [I]. The step is back where UT-11
  left it (1299 s) only because the screens phase fell further (863 s).
- **Which part of the seed grew is not measured.** The legs' logs carry no time of the seed's steps: between the line that starts the
  profile's Bastion and `Running N tests` they print nothing, in the fast leg (job 151482614703: 3 min 10 s) as in the slow one (job
  151514406257: 5 min 9 s), and the backend's log is printed only on a failure. The same two legs show the backend's start grew too
  (61 → 145 s from its start to the Bastion's). What would show it: one leg run with a time printed at each of the seed's phases
  (`web/e2e/renders/setup.ts`: the users and projects, `seedContent`'s files and image layers, the links' downloads), or the backend's
  log of a green leg kept as an artifact, read once beside a leg of before 2026-12-14 08:00.

## 53. What the RPM format's e2e leg adds (RPM-12, 2026-12-18)

The format's leg with three client images (dnf 4.20 of AlmaLinux 10, dnf5 of Fedora, zypper of openSUSE Leap 16), the RPM tree test
upstream in the cluster and the nightly's `format-rpm`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit
tests `darwin/arm64`, beside other sessions' runs at a load average above 30) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/rpmstub` | `TestTheE2EStubServesItsPackageAndItsControl`: the root with the key a, the package's bytes, the control API behind its token (the key a, the signature off, the counters reset); `TestTheIntegrationStubHasNoControl` | the package 0.3 s [V] | the embedded package of 6.6 KB, the stub's metadata | none measurable |
| Unit, `internal/formats/rpm` | the snippets' goldens: zypper's key folder (Q-RPM-78) and its `repo_gpgcheck` of a remote without keys (Q-RPM-79) | no time more: the 13 goldens existed [V] | the goldens | none |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; push cases (RPM's package, its queries and a migration, the stub, e2e test, clients and manifests start `rpm`; a shared key file starts npm alone; Fedora's pin and a line of the RPM job start `rpm`) and one screens case; its job and its minutes in the lanes | a share of `TestE2ELegsOfAPush`'s 9.6 s [I]; the package 29 s [V] | none | the job `unit tests`: under two seconds [I] |
| e2e, set `rpm` | `TestR_RPM_032_RPMClients` (the pins, the CA, the edge), `TestR_RPM_032_R_RPM_023_R_RPM_024_TheClients` (dnf 4.20 installs, dnf 4.20's `401`, dnf5 installs, zypper installs) | go test 24.6 s with fresh pods, 19.1 and 32.5 s with reused ones (the smoke test 2.6 s, the installation, the upload and the merge about 9.7 s, the cases 1.1 to 3.7 s each); the driver 12 s, the stub 4 s, the three client images built, loaded into kind and started 74 s; the step 134 s on a running cluster [V] | two packages of 6.6 KB, the stub's metadata about 2 KB | no other leg: `e2e (rpm)` starts only on a change of RPM's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | not measured as one: `make dev-up` of a reused cluster 79 s [V]; in CI about 10 runner minutes [I: `e2e (maven)`'s about 9, the leg of the same shape, three images of 541 MB in place of one of 674 MB, and a longer step] | the client images of 541 MB | a push that changes the format: about 10 runner minutes [I] |
| Client images | `quader-e2e-rpmclients-almalinux10`, `-fedora`, `-leap16`: the official images by digest with the forwarder, a `sudo` and the entrypoint, nothing installed | a few seconds each with the bases present [I]; in CI only when the key of the set `rpm` changes (a pin, the Dockerfile, the scripts, the forwarder) | 208, 206 and 127 MB [V] | the job `clients images`, row `rpm`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-rpmstub`: the stub as its own process, the two packages embedded | about 2 s to build [V], built by `e2e.sh` in the leg | 11 MB | `e2e (rpm)` only |
| Nightly, `format-rpm` | the same leg in lane 3 after `docs-search-index` | 11 min [I] in `nightlyMinutes` (`format-deb`'s); lane 3 from 178 to 189 minutes, below lane 1's 260 | as above | none on a push |

The zypper case failed first, on the snippet's key folder (Q-RPM-78) [V]; the cases' failure without what they prove was not run for the
other three. With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, three client images
loaded into that leg alone and nothing into another format's leg. What the upload, the metadata, the remote, the merge and the keys do
between the clients and the upstream is tested once, in process, in the format's three integration areas.

## 54. What the apk format's e2e leg adds (APK-10, 2026-12-18)

The format's leg with three client images (Alpine 3.25, Alpine 3.22, OpenWrt 25.12), the apk tree test upstream in the cluster and the
nightly's `format-apk`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside
other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/apkstub` | `TestTheStubServesAlpinesTreeForAnotherArchitecture`: `NewFor("aarch64")` serves the tree, its indexes and packages under `aarch64` | the package 0.67 s [V] | the stub's three packages | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; three push cases (apk's stub, e2e test, clients and manifests start `apk`; `wire_condapkg.go` starts npm alone; OpenWrt's pin starts `apk`) and one screens case; its job and its minutes in the lanes | the package 49 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| e2e, set `apk` | `TestR_APK_020_ApkClients` (the pins, the apk-tools, the edge), `TestR_APK_020_FiveClientCases` (the five cases of R-APK-026) | go test 22.9 s (the smoke test 1.9 s; the installation 11.6 s; the cases 0.5 to 4.5 s); the step 72 s on a running cluster, 2 min 47 s with the driver, the stub and the client images built and loaded first [V] | three packages of 300 to 600 bytes, the stub's tree under 4 KB | no other leg: `e2e (apk)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 1 min 24 s on the cluster a failed first attempt had made [V]; in CI about 9 runner minutes [I: `e2e (pypi)`'s 7.2 minutes, the leg of the same shape, and three small images] | the client images of 13.4 to 16.3 MB | a push that changes the format: about 9 runner minutes [I] |
| Client images | `quader-e2e-apkclients-{alpine325,alpine322,openwrt2512}`: the official images with the forwarder and the entrypoint, nothing installed | about 11 s for the three, the bases present [V]; in CI only when the key of the set `apk` changes [I] | 13.5, 13.4 and 16.3 MB [V] | the job `clients images`, row `apk`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-apkstub`: the stub as its own process | about 3 s to build with the cache [V], built by `e2e.sh` in the leg | 9.8 MB | `e2e (apk)` only |
| Nightly, `format-apk` | the same leg in lane 2 after `format-maven`, the lane that ended first once `format-rpm` had joined lane 3 | 10 min [I] in `nightlyMinutes` | as above | lane 2: 179 to 189 minutes, still below lane 1's 260 |

With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, three images of about 15 MB that
no other leg loads, and one job in the nightly's lane that ended first. The integration areas `apkremote` and `apkvirtual` took 23.7 and 8.3 s
with the stub's `NewFor` [V], unchanged in what they test. Not measured: the leg on an amd64 runner, where the OpenWrt pod runs the
`x86-64` image.

## 55. What the conda format's e2e leg adds (CONDA-13, 2026-12-18)

The format's leg with one client image (conda and mamba of Miniforge, pixi), the conda channel test upstream in the cluster and the
nightly's `format-conda`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, at a load
average of 24 to 40 beside other sessions' clusters and stacks) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; three push cases (conda's stub, e2e test, clients and manifests start `conda`; its settings and a migration in the shared packages start `conda`; pixi's pin starts `conda`) and one screens case; its job and its minutes in the lanes | the package 22.7 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| e2e, set `conda` | `TestR_CONDA_025_CondaClients` (the pins, the empty `.condarc`, both CA bundles), `TestR_CONDA_025_FiveClientCases` (the five cases of R-CONDA-025) | go test 11.7 and 28.8 s in two runs in a row (the smoke test 1.0 and 5.7 s; the installation and the upload 1.8 and 5.8 s; the cases 0.8 to 7.8 s); the step 65 and 103 s on a running cluster, 89 s with the driver, the stub and the client image built from the cache and loaded first [V] | `acme-hello` of 1,138 bytes, the stub's two packages of 1,110 bytes, indexes and shards under 1 KiB | no other leg: `e2e (conda)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 4 min 0 s [V]; in CI about 9 runner minutes [I: `e2e (pypi)`'s 7.2 minutes, the leg of the same shape, and a minute more for loading an image of 669 MB] | the client image | a push that changes the format: about 9 runner minutes [I] |
| Client image | `quader-e2e-condaclients-miniforge`: Miniforge's image with pixi's archive fetched and checked, the forwarder and the entrypoint | 40 s, the base present [V]; in CI only when the key of the set `conda` changes [I] | 669 MB on `linux/arm64` [V] | the job `clients images`, row `conda`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-condastub`: the stub as its own process | 2 to 10 s to build with the cache [V], built by `e2e.sh` in the leg | 10.3 MB | `e2e (conda)` only |
| Nightly, `format-conda` | the same leg in lane 2 after `format-apk`: lanes 2 and 3 both ended at 189 minutes, and lane 2's hold 10 minutes not yet measured against lane 3's 23 | 10 min [I] in `nightlyMinutes` | as above | lane 2: 189 to 199 minutes, still below lane 1's 260 |

With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, one image that no other leg loads,
and one job in the nightly's lane that ended first. The packages of the stub and of the set carry `info/paths.json` (`condatest.Spec.Paths`),
about 130 bytes each; every other test's packages are unchanged, byte for byte. Not measured: the leg on an amd64 runner, where pixi's
`x86_64` archive is unpacked.

## 56. What the Cargo format's e2e leg adds (CARGO-10, 2026-12-18)

The format's leg with one client image (cargo and rustc of the official Rust image), the Cargo registry test upstream in the cluster and
the nightly's `format-cargo`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`,
beside other sessions' runs at a load average of 21 to 60) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/cargostub` | `TestTheE2EStubNamesItsConfiguredHosts`: `NewE2E` behind Services on 443 names its hosts without a port in `config.json`, serves its crate's line with the `.crate`'s SHA-256 and the `.crate` on the files' host | the package 0.24 s [V] | a crate of about 300 bytes | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; four push cases (Cargo's stub, e2e test, clients and manifests start `cargo`; its files of the shared packages start `cargo`; its pin starts `cargo`) and one screens case; its job and its minutes in the lanes | the package 33 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| e2e, set `cargo` | `TestR_CARGO_021_CargoClients` (the pin's release, the edge), `TestR_CARGO_021_CargoCases` (publish, build, lock, yank and a locked build; a revoked token), `TestR_CARGO_021_R_STOR_071_CargoChecksALink` (a link and its altered bytes) | go test 10.2 s (the smoke test 1.1 s; the installation about 2.4 s; the cases 2.7 and 0.8 s; the link case 2.8 s); the step 58 s on a running cluster with the images built, 1 min 56 s on a new cluster, the client image loaded into it first [V] | crates of one line under 1 KB: one published from the pod, one from the test for the link, the stub's of about 300 bytes | no other leg: `e2e (cargo)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 4 min 42 s on a new cluster [V]; in CI about 9 runner minutes [I: `e2e (pypi)`'s 7.2 minutes, the leg of the same shape with one client image, and a pull of 338 MB on a miss of the image cache] | the client image of 877 MB unpacked | a push that changes the format: about 9 runner minutes [I] |
| Client image | `quader-e2e-cargoclients-rust`: the official image by digest with the forwarder and the entrypoint, nothing installed | 6.5 s to build with the base present, about 45 s to load into a new cluster's node [V]; in CI only when the key of the set `cargo` changes [I] | 877 MB on `linux/arm64` [V], 338 MB compressed for amd64 | the job `clients images`, row `cargo`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-cargostub`: the stub as its own process | 2 to 8 s to build and load [V], built by `e2e.sh` in the leg | 9.3 MB | `e2e (cargo)` only |
| Nightly, `format-cargo` | the same leg in lane 3 after `format-rpm`: lane 3 ended at 189 minutes, lane 2 at about 199 with `format-conda` (Q-ARCH-545) | 9 min [I] in `nightlyMinutes` (`format-pypi`'s) | as above | lane 3: 189 to 198 minutes, still below lane 1's 260 |

With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, one image that no other leg loads,
and one job in the nightly's lane that ended first. Every case runs in a `CARGO_HOME` of its own, so no case reads another's registry
cache; the crates are built from one line of `lib.rs`, and the only compile of size is the consumer's three crates. Not measured: the leg
on an amd64 runner.

## 57. What the NuGet v2 cases add to NuGet's leg (NV2-8, 2026-12-19)

Three cases of the v2 feed's clients in the set `nuget` (R-NUGET-052, Q-NUGET-231): no new set, leg or cluster. Measured on the development
machine (the cluster `linux/arm64` in kind, Chocolatey's amd64 image emulated, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/nugetstub` | `TestR_NUGET_052_TheStubServesAPowerShellModule`: a module through the control API, its archive, its tag and a search by tag | 0.01 s [V] | two archives of about 1 KiB | the job `unit tests`: none measurable |
| Unit, `internal/bastion/engine` | `TestR_BAS_003_TheNuGetV2FeedPassesAsSent`: eight v2 addresses reach the main installation once, as sent | 0.01 s [V] | none | none measurable |
| e2e, set `nuget` | `TestNuGetV2PSResourceGet` (7 subtests), `TestNuGetV2PowerShellGet` (2), `TestNuGetV2Chocolatey` (6) | in two runs of the whole set 10.0 and 12.7 s, 14.5 and 18.3 s, 65.5 and 50.3 s, together 81 to 90 s of the set's 565 and 664 s; alone 58.1, 15.6 and 47.5 s, because the first case of a run waits for the fixture's repositories [V] | modules of one function, about 2 KiB; Chocolatey packages of a `.nuspec` and one script line, about 1 KiB; one module on the stub | `e2e (nuget)` only |
| Client pod | `quader-e2e-chocolatey`: the official image by digest, pulled by `e2e.sh` and loaded into the control-plane node | the pod ready in 3 s with the image loaded [V]; the pull of 342 MB and the load of 916 MB on a GitHub-hosted runner about 40 to 60 s [I] | 916 MB unpacked, amd64 only | `e2e (nuget)` only: not in the `nuget` tar of `client-images.sh`, which the legs `e2e (ci)`, bastion and vuln load |
| Nightly, `format-nuget` | the same set | as `e2e (nuget)` | as above | GitHub-hosted, outside the three lanes: no lane grows |

`e2e (nuget)` took 1,341 s in push run 2 of § 2.1; it grows by about 2.5 minutes [I: the 81 to 90 s of the cases plus the pull and load],
and only on a push that changes NuGet's own paths (`e2e-legs.sh`, which now counts `deploy/dev/chocolatey-client.yaml` among them).
With 25 formats nothing of this reaches another format's leg. Not measured: the leg on an amd64 runner, where the image runs natively.

## 58. What sbt's case adds to the Maven leg (SBT-5, 2026-12-19)

sbt 1 in the Maven client image and one case in the set `maven` ([R-MVN-031](../spec/formats/maven.md#r-mvn-031--sbts-tests-and-what-they-cost),
[Q-MVN-61](../spec/formats/maven.md#q-mvn-61--sbts-case-runs-in-the-set-maven-with-sbt-in-the-maven-client-image)): no new leg, no image in
another leg. Measured on the development machine (the cluster `linux/arm64` in kind, beside other sessions' runs at a load average of 20 to
32) [V] unless marked [I]; the Maven leg before it is [section 45](#45-what-the-maven-formats-e2e-leg-adds-mvn-11-2026-12-13).

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/mavenstub` | `TestR_MVN_026_TheStubServesTheE2ECorpusOnItsOwnHost` also reads the sbt plugin by its legacy name and its Maven-valid name's `404` | the package 0.26 s [V] | one POM and one JAR of about 750 bytes | none measurable |
| Unit, `hack/pins` | `fill-checksums.test.mjs`: sbt's pin among the moved versions | 0.11 s for the file [V] | strings | `make pins-test`: none measurable |
| e2e, set `maven` | `TestR_MVN_031_Sbt`: two publishes of a snapshot through the virtual, a second project that resolves build 2 past a resolver of its own and an sbt plugin by its legacy names; `TestR_MVN_026_MavenClients` reads sbt's runner version | the case 48.0, 52.5, 49.3 and 63.2 s in four green runs under a load of 20 to 35 (the first publish about 20 s: sbt boots from the image's repository and compiles the compiler bridge; the second about 8 s; the second project 10 to 18 s); the smoke test unchanged at 2.9 to 4.5 s; the set's go test 85.6 to 118.3 s against 41.7 to 42.1 s before; the step 127 to 171 s on a running cluster against 80 s before, 207 s with the client image rebuilt and loaded [V] | about 12 KB of bodies: per publish a POM, a JAR, a sources and an empty javadoc JAR of 3.1 KB with their checksum files, the resolve's POM and JAR and the plugin's | `e2e (maven)` alone: about one runner minute more [I: the case's 50 to 63 s and the load of a 9 % larger image] |
| Client image | `quader-e2e-mavenclients-jdk21` with sbt's runner and launcher (4.9 MB) and `/opt/sbt/repository` (59.1 MB) | 96 s without the build cache, of it sbt's two layers 48 s (the archive 6 s, the repository's publish and run against Maven Central 42 s) [V]; a load into a kind node 26 to 43 s for the image before and after alike, the difference lost in the machine's load [V], about 9 % more bytes [I] | 738 MB, 446 MB as `docker save` through `gzip -1`, against 674 and 387 MB [V] | the job `clients images`, row `maven`: a rebuild only when the key of the set changes, about 45 s longer [I] |
| Nightly, `format-maven` | the same leg in lane 2 | 15 min [I: the 14 measured and the case's minute] in `nightlyMinutes` | as above | lane 2: one minute more, still below lane 1's 260 |

The plan's estimate of 150 MB more image was the sbt image's boot folder and cache; the case boots sbt from a Maven layout of 59 MB and
fills the boot folder in the case's home (76 MB in `/tmp` of the pod, removed with the home). With 25 formats nothing changes: sbt is a
client of the format `maven`, its case runs only in Maven's leg, which starts on Maven's own files alone. Not measured: the leg in CI on
an amd64 runner, and the nightly's new length.

## 59. What the Composer format's e2e leg adds (COMPOSER-10, 2026-12-19)

The format's leg with one client image (Composer, PHP and curl of the official Composer image), the Composer repository test upstream in
the cluster and the nightly's `format-composer`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests
`darwin/arm64`, beside other sessions' runs at a load average of about 40) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/composerstub` | `TestTheE2EStubNamesItsConfiguredHosts`: `NewE2E` behind Services on 443 names its hosts without a port, states its package's SHA-1, answers the archive's address with a `302` to the files host and serves the archive there | the package 0.23 s [V] | an archive of a few hundred bytes | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; three push cases (Composer's stub, e2e test, clients and manifests start `composer`; its files of the shared packages start `composer`; its pin starts `composer`) and one screens case; its job and its minutes in the lanes | the package 26.6 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| e2e, set `composer` | `TestR_COMPOSER_023_ComposerClients` (the pin's release, the edge), `TestR_COMPOSER_023_ComposerCases` (upload, require, lock, `304`, a locked install; a revoked token), `TestR_COMPOSER_023_R_STOR_071_ComposerChecksALink` (a link and its altered bytes) | go test 11.3 s (the smoke test 0.9 s; the installation about 2.1 s; the cases 2.5 and 1.0 s; the link case 4.2 s); the step 76 s on a running cluster with the client image built and loaded first [V] | archives of one PHP line under 1 KB: one built by Composer in the pod (314 bytes), the link case's from the test, the stub's | no other leg: `e2e (composer)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 4 min 20 s on a new cluster [V]; in CI about 8 runner minutes [I: `e2e (cargo)`'s about 9 with a client image a quarter of its size] | the client image of 223 MB unpacked | a push that changes the format: about 8 runner minutes [I] |
| Client image | `quader-e2e-composerclients-composer`: the official image by digest with the forwarder and the entrypoint, nothing installed | about 31 s to build and load into the running cluster's node [V]; in CI only when the key of the set `composer` changes [I] | 223 MB on `linux/arm64` [V], 78,955,719 bytes compressed for amd64 [V-live] | the job `clients images`, row `composer`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-composerstub`: the stub as its own process | 2 to 3 s to build and load [V], built by `e2e.sh` in the leg | 9.3 MB | `e2e (composer)` only |
| Nightly, `format-composer` | the same leg in lane 3 after `format-cargo`: lane 3 ended at 198 minutes, lane 2 at 199 (Q-ARCH-545) | 8 min [I] in `nightlyMinutes` | as above | lane 3: 198 to 206 minutes, still below lane 1's 260 |

With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, one image that no other leg loads,
and one job in the nightly's lane that ended first. Every case runs in a `COMPOSER_HOME` and a cache of its own, so no case reads another's
documents. The updates of case 1 do not depend on the number of packages replicas, which share a document's date (section 450). Not
measured: the leg on an amd64 runner.

## 60. What the RubyGems format's e2e leg adds (GEMS-11, 2026-12-19)

The format's leg with one client image (Ruby with gem and Bundler of the official Ruby image), the RubyGems test upstream in the cluster
and the nightly's `format-rubygems`. Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests
`darwin/arm64`, beside other sessions' runs at a load average of 13 to 21) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/rubygemsstub` | `TestTheE2EStubServesItsGemOnOneHost`: `NewE2E` on one host answers `versions`, `info`, the `.gem` and its `.rz`; the versions line names the info's MD5, the info states the gem's SHA-256, the gem holds `lib/e2e-hello.rb` | the package 0.24 s [V] | one gem of 4,096 bytes | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; three push cases (RubyGems' stub, e2e test, clients and manifests start `rubygems`; its files of the shared packages start `rubygems`; its pin starts `rubygems`) and one screens case; its job and its minutes in the lanes | the package 20.2 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| e2e, set `rubygems` | `TestR_GEMS_022_RubyGemsClients` (the pin's release, the edge), `TestR_GEMS_022_RubyGemsCases` (push of a pure and a native gem, `gem search` and `gem install` of the native gem through the virtual, `bundle install` and the lock, `304`, yank and a locked install; a revoked token) | go test 7.7 s (the smoke test 0.65 s; the cases 3.9 and 1.0 s); the step 49 s on a running cluster with the client image built and loaded first [V] | gems of one Ruby line, 4,096 bytes each (the floor of a gem's tar of three entries): three built by gem in the pod, the stub's one | no other leg: `e2e (rubygems)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 2 min 48 s on a new cluster [V]; in CI about 8 runner minutes [I: `e2e (composer)`'s estimate, a client image of the same size] | the client image of 205 MB unpacked | a push that changes the format: about 8 runner minutes [I] |
| Client image | `quader-e2e-rubygemsclients-ruby`: the official image by digest with the forwarder and the entrypoint, nothing installed | built and loaded by `make e2e SET=rubygems` within its step [V]; in CI only when the key of the set `rubygems` changes [I] | 205 MB on `linux/arm64` [V], 80,919,864 bytes compressed for amd64 [V-live] | the job `clients images`, row `rubygems`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-rubygemsstub`: the stub as its own process | seconds to build and load [V], built by `e2e.sh` in the leg | 10 MB | `e2e (rubygems)` only |
| Nightly, `format-rubygems` | the same leg in lane 2 after `format-conda`: lane 2 ended at 200 minutes, lane 3 at 206, lane 1 at 260 (Q-ARCH-545) | 8 min [I] in `nightlyMinutes` | as above | lane 2: 200 to 208 minutes, still below lane 1's 260 |

With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, one image that no other leg loads,
and one job in the nightly's lane that ended first. Every case runs in a `HOME` and a `GEM_HOME` of its own, so no case reads another's
caches. The virtual's built index is written without the yanked gem's name by the reindex call after the yank (H-5156); the compact index answers showed no effect of the replicas.
Not measured: the leg on an amd64 runner, its minutes in CI.

## 61. What a Hugging Face dataset's names and routes add (HFDS-1, 2026-12-19)

A dataset's package `datasets/{id}`, its paths and the 25 twins of the model routes. Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_041_ADatasetsNamesPathsAndUpstreamURLs` (the grammar, the stored paths, the upstream's URLs, the folders, the pages a screen renews, the cleanup), `TestR_HF_042_EveryModelRouteHasADatasetTwin` (25 twins, each example matching its twin alone), `TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins` (info, tree, paths-info, refs, `HEAD` and `GET` of a file, the 404 rows, the pages, the gated message) | under 5 ms each [V] | one dataset of three files of 26 to 79 bytes beside the kit's model | the job `unit tests`: nothing measurable |
| Kit, `TestR_ARCH_010_R_HF_003_Conformance` | 13 content cases of the twins (one per route that serves content), the twins in the Rejects, paths and names | 0.17 s, 0.15 to 0.16 s before (three runs each) [V] | as above | the job `unit tests`: about 0.02 s |

The twins doubled the routes a `Match` searches, and `Routes` built them on every call: `Match` took 26 µs, 8 µs before [V, a local
benchmark not committed]. `New` now builds the routes once, and `Match` takes 1.5 µs; the kit runs on `New`. No integration test was
added: the three Hugging Face areas and `bastion` ran unchanged and green (37 s, 15 s, 4 s and 267 s [V]). With 25 formats the cost stays
the format's own: the twins are routes of one format, and no other format's leg runs them.

## 62. What a Hugging Face remote's datasets add (HFDS-2, 2026-12-19)

The test upstream's two datasets and a model of the dataset's ID, the probe of a dataset's info, and the cases of `huggingfaceremote`.
Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_REPO_065_WhatAProbeOfHuggingFaceIs` with the dataset's twins: the info, a revision and a `HEAD` of a commit hand over the card alone, whatever `downloadFiles` says; a `HEAD` of a data file the file and the card; a commit without a card nothing | 0.01 s [V] | the fixture's dataset of three files | the job `unit tests`: nothing measurable |
| Unit, `test/hfstub` | `TestR_HF_051_TheStubsDatasets`: the info's members, the tree, every file with its commit, digest and redirect, the convert ref by its encoded revision, the refs' `converts`, the gated dataset's answers, a model of the same ID | 0.04 s; the package 0.42 to 0.45 s (three runs) [V] | two Parquet files of 825 and 777 bytes, the convert's two, cards of a few hundred bytes | the job `unit tests`: well under a second [I] |
| Integration, `huggingfaceremote` | `TestR_HF_043_RecordedDatasetSequencesReplay` (six replays of `hf download`, `load_dataset` and `HfFileSystem`: by `main`, again from the cache, streaming by ranges, by `refs/convert/parquet`), `TestR_HF_043_ARemoteServesTheHubsDatasets` (a model and a dataset of one ID, the refs' filter, the gated dataset, the probe and the version page's card read from its copy beside an older one without it, 0.35 s) | 2.1 and 3.3 s run alone, 2.6 and 4.9 s in the area's run of 47.1 s (28.3 s in the run before, without `-v`) [V]; of each, the stack's start about 0.8 s and, for the first test of a run, 1.5 s | the stub's datasets: files of 46 to 825 bytes | the shard of `huggingfaceremote`: 5.4 to 7.5 s |

The Parquet bytes are a constant of the corpus, made once with pyarrow 26.0.1 in the e2e image's Python, so no test needs pyarrow. A
change of `test/hfstub` starts the leg `e2e (huggingface)` on a push (`e2e-legs.sh`), as every change of the stub did before; its cases
are unchanged, and the stub's two datasets add nothing it reads [I]. `huggingfacevirtual` (4.1 s) and the Bastion's model case (20.8 s)
ran unchanged and green [V]. With 25 formats the cost stays the format's own: the cases are in the format's area, and no other format's
leg runs them.

## 63. What a Hugging Face local repository's datasets add (HFDS-3, 2026-12-19)

A dataset created, committed by LFS and by Xet, and removed in a local repository beside the model of its ID. Measured on the development
machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_045_CreateRepoAndDeleteRepoByType`, `TestR_HF_045_ADatasetsWritesAnswerWithItsAddresses`, `TestR_HF_045_WhatAModelHoldsOpensNoDatasetOfItsID`; `TestR_HF_021` and `TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins` with the dataset's writes and Xet reads | under 5 ms each [V] | one LFS file of 64 bytes beside the fixture's model | the job `unit tests`: nothing measurable |
| Unit, `internal/api/dispatch` | `TestR_HF_029_TheXetRoutesTakeTheXetToken`: a model's Xet token on its dataset's ten Xet routes | 0.02 s with the test's model cases [V] | none | nothing measurable |
| Kit, `TestR_ARCH_010_R_HF_003_Conformance` | the class local over a dataset: six change cases (create, a commit, a branch and a tag created and deleted, delete), 11 content cases; a remote's dataset's Xet token and reconstruction | 0.23 to 0.26 s, 0.23 to 0.64 s before (three runs each) [V] | as above | nothing measurable |
| Integration, `huggingfacelocal` | `TestR_HF_045_ALocalDatasetIsWrittenBesideTheModelOfItsID`: create, a text file inline and 1 KiB by LFS, the recorded xorb and shard by Xet, every file read by branch and by commit, the model's Xet token refused in the dataset's session, the rows by package, `delete_repo` leaving the model | 3.1 and 3.8 s alone, 3.1 s in the area's run of 51.2 s [V] | 1 KiB by LFS; the recorded xorb of 51 KiB and shard of 1 KiB, two files of 185 KiB read back | the shard of `huggingfacelocal`: about 3 s; its weight in `weights.txt` 21 to 24 |

The migration renames a column of two tables that hold no rows of a running installation (pre-alpha) and adds no test. `huggingfaceremote`
(29.8 s) and `huggingfacevirtual` (3.7 s) ran unchanged and green [V]. With 25 formats the cost stays the format's own: the cases are in
the format's area, and no other format's leg runs them.

## 64. What a Hugging Face virtual repository's datasets and the catalogue's add (HFDS-4, 2026-12-19)

A dataset resolved through a virtual repository and written to its target, and the catalogue's lookup, search, versions and card of a
dataset. Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_046_ADatasetResolvesToOneMemberByItsPackageName`, `TestR_HF_046_ADatasetsWritesThroughTheVirtualRunOnTheDeploymentTarget`, `TestR_REPO_065_WhatAProbeOfHuggingFaceIsThroughAVirtualRepository` with two dataset rows; `TestR_HF_048_AHuggingFaceLookupReadsADatasetsTexts`, `TestR_HF_048_ASearchPageListsModelsThenDatasets`, `TestR_HF_048_ADatasetsVersionsProbeAndCardAreReadUpstream` | under 5 ms each; the package 0.59 to 0.98 s (four runs) [V] | the fixture's dataset; the recorded searches for `imdb` (four pages, 3.5 KB) | the job `unit tests`: nothing measurable |
| Kit, `TestR_ARCH_010_R_HF_003_Conformance` | check 22 over the recorded searches of both kinds, which replace the model search for `tiny-random-gpt2` (2.1 KB) | 0.22 s with every other check [V] | as above | nothing measurable |
| Integration, `huggingfacevirtual` | three subtests in `TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers` ([datasets_test.go](../../test/integration/huggingfacevirtual/datasets_test.go)): a dataset's create and commit through the virtual beside the model of its ID, a remote member's dataset, the shadowing check by `api/datasets/{id}` | 0.46 s of the test's 3.3 s; the area 4.8 s [V] | a file of 8 bytes; the stub's card of a few hundred | the shard of `huggingfacevirtual`: about half a second; no stack start of its own |

`huggingfacelocal` (33.6 s) and `huggingfaceremote` (37.6 s) ran with the renamed restore code and green [V]. The plan estimated 0.2 unit
and 1.5 integration seconds; the integration cases cost a third of that because they share the area's installation [I]. With 25 formats
the cost stays the format's own.

## 65. What check 30's cases of an encoded "/" add (KIT-ENCODED, 2026-12-19)

The kit's request keeps an encoded "/" as a client sends it, so check 30 judges a Hugging Face revision and an npm scoped name as they
are asked. Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Kit, `TestR_ARCH_010_R_HF_003_Conformance` | two content cases answered 404: a local model's `revision/refs%2Fpr%2F1`, a local dataset's `revision/refs%2Fconvert%2Fparquet` | 0.22 s, 0.20 s before (the least of five runs each) [V] | the fixture's seed | nothing measurable |
| Kit, npm's `TestR_ARCH_010_Conformance` | a local scoped package document asked as `@acme%2fui` | 0.42 s before and after (the least of five) [V] | one publish of the fixture's size | nothing measurable |
| Unit, `internal/formats/formattest/testformat` | a subtest of `TestR_AUTHZ_016_KitCheck30`: check 30 alone on `NamesRequestedPath` over the shared fixture's `@scope%2Fname` | under 5 ms [V] | the shared fixture | nothing measurable |

Every format's kit run summed 15.1 s before and 15.8 s after (per test the least of three runs), inside the noise of the loaded machine
[V]. With 25 formats the cost stays each format's own.

## 66. What a version page's borrowed description and a copy of a cached npm version add (CARD-FOLLOW and NPM-COPY, 2026-12-19)

A version a remote cached is described by another copy of its tarball while its row is missing (api-and-ui.md Q-UI-2413), stores its
README's text, and is copied into a local repository with it (formats/npm.md Q-NPM-131). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/npm` | `TestR_NPM_051_ACachedVersionStoresItsREADMEAsAPublishDoes`: the text and its cut at 64 KiB, an empty README, a tarball not read | under 5 ms [V] | a string of 70 KiB | the job `unit tests`: nothing measurable |
| Unit, `internal/formats/npm/tarball` | `TestR_NPM_051_TheREADMEIsReadFromTheTarballByItsInstallPath` removed with the reader it tested | | | nothing measurable |
| Integration, `npm` | `TestR_NPM_050_ACachedVersionIsDescribedByItsEntryInTheStoredDocument`, extended by CARD-FOLLOW (the page of the version without its row borrows a local publish's README and facts) and by NPM-COPY (the copy without the row refused, the README stored in the remote's row, a copy into a local repository read by a reader of that repository alone: its page, its README and its package document) | 4.30 s alone with CARD-FOLLOW's part (CARD-FOLLOW's figure); 5.9 s on the base and 9.0 s with the fix, alone, each with NPM-COPY's steps [V]; the area 220.2 s [V] | the cached tarball of about 1 KB, published once and copied twice | the shard of `npm`: about a second [I], no stack start of its own |

The two copies and the reads share the test's installation, so the area gains no stack. With 25 formats the cost stays npm's own.

## 67. What a copy refused for a source without its row adds (COPY-WORDS, 2026-12-19)

A copy of a remote's npm version or Debian file whose description has not written its row queues that description again; a PyPI or
Ansible Galaxy source without its row is refused without a promise (formats/npm.md Q-NPM-132). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/npm` | `TestR_NPM_008_ACopyOfAnUndescribedVersionSaysWhatBringsItsRow`: a remote's and a local source | 40 ms | one tarball of bytes | the job `unit tests`: nothing measurable |
| Unit, `internal/formatdata/npm`, `internal/formatdata/deb` | `TestR_NPM_050_…` and `TestR_DEB_037_ARefusedCopyQueuesTheDescriptionInATransactionOfItsOwn`: the job, its key, and no job from a queue without a transaction of its own | under 5 ms each | none | nothing measurable |
| Unit, `internal/formats/deb` | a case of `TestR_DEB_006_ACopyIsRefusedWhatAnUploadOfItsBytesIsRefused`, the sentences and the queueing of `TestR_DEB_006_ARemotesFilesAreCopiedToTheirCanonicalPoolPaths` | under 5 ms | a generated package of about a kilobyte | nothing measurable |
| Unit, `internal/formats/pypi`, `internal/formats/ansible` | `TestR_PYPI_012_AFileTheSourceHoldsNoLiveRowOfIsNotCopied`, a case of `TestR_ANS_012_ACopyIsRefusedWhatAPublishOfItsArchiveIsRefused` | under 5 ms each | an archive of a few hundred bytes | nothing measurable |

No integration case: each hop is shown at the unit tier, and `*jobs.Queue` is held to the queue the ports need at compile time. With 25
formats the cost stays each format's own.

## 68. What the Hugging Face datasets' client case adds (HFDS-7, 2026-12-19)

`hf` and `HfFileSystem` read the test upstream's dataset through a remote, and `hf` uploads a dataset into a local repository and reads it
through a virtual one. Measured on the development machine (`make e2e SET=huggingface` on a fresh `make dev-up` of the worktree's own
cluster, `linux/arm64` in kind, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| e2e, set `huggingface` | `TestHuggingFace_R_HF_051_HfReadsADatasetAndUploadsOne`: six steps of one `kubectl exec` each, three repositories, the writer | the test 9.0 s (setup 1.6 s, the steps 1.0 to 1.4 s), the set's go test 28.3 s, 22.2 s before; two more runs at a load average of 45 to 50, in which every test of the set ran slower: the test 11.8 and 18.1 s, the set 43.8 and 47.9 s [V] | the stub's dataset of four files of 46 to 825 bytes and its conversion's three; one file of 1 KiB written in the pod | `e2e (huggingface)` and the nightly's `format-huggingface`: about 9 s, under load up to 18 s [V locally]; no other leg |
| Client images | unchanged: `hf` brings `HfFileSystem` and fsspec; no image gains `datasets` (Q-HF-149) | — | 222 MB | nothing |

The plan estimated about 10 s. The L3 case makes its three repositories through the same helper, which now waits for the replicas once
for the three and also reads the remote's setup: 10.8 s, 11.9 s before [V], inside the noise. With 25 formats the cost stays
the format's own: one test in its own set, started only by its own files and in the nightly.

## 69. What a copy refused until the remote has described the version adds (COPY-CODE, 2026-12-19)

The refusal of section 67 answers `not_described_yet` (formats/npm.md Q-NPM-133), and the copy dialog offers the copy again for it
(api-and-ui.md Q-UI-2414). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/npm`, `internal/formats/deb` | section 67's tests, which now read the code as well: no case added | unchanged, 20 ms and under 20 ms | as section 67 | nothing |
| Web unit, `copy-dialog.spec.ts` | `R-UI-013 a version the remote has not described yet is said plainly, leaves Copy on and offers Copy again, which sends the same copy` | 38 ms alone, 76 ms in the whole run | three answers of the fake API | the job `web`: nothing measurable |
| Web unit, `copy-model.spec.ts` | `R-UI-013 a version a remote has not described yet passes in a moment: said plainly, and never refused all of it` | under 5 ms | none | nothing measurable |
| Render | the screen `copy-npm-not-described` (power user, every width, both schemes, also in German): two states of one dialog, both answers given in the browser | 15.8 s in the English pass, 5.8 s in the German one | no copy runs; the seed's cached npm version | one part of the layout legs: about 16 s |

With 25 formats the cost stays the same: the code is one for every format whose remote describes in the background.

## 70. What the screens and the setup of Hugging Face datasets add (HFDS-6, 2026-12-19)

A dataset's pages, its commands and the client `datasets`, the upload dialog's choice of kind, and the renders' dataset. Measured on the
development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_049_ADatasetsConvertRefNamesItsCommit`, `TestR_HF_050_TheSnippetsOfDatasetsInEveryClass` (four classes and access cases, the guide of each) | under 5 ms each; the package 0.37 s [V] | strings | the job `unit tests`: nothing measurable |
| Unit, `internal/api/v1` | `TestR_HF_050_ADatasetsVersionIsInstalledByItsIDAndItsKind`; `TestR_HF_013_TheSnippetsHFTokenIsTheTokenInTheHubsSpelling` runs its shells for `datasets` too | under 5 ms; the second 1.00 to 1.42 s with three clients, a third of it the new client's [I] | strings | the job `unit tests`: about 0.4 s [I] |
| Web unit | 12 tests in `model-commit.spec.ts`, `commit-name.spec.ts`, `package-detail.spec.ts`, `package-version.spec.ts`, `upstream-docs.spec.ts`, `repository-content.spec.ts`, `huggingface-upload-dialog.spec.ts`, `huggingface-api.spec.ts`, `clients.spec.ts`, `version-command.spec.ts` | 0.25 s together, the dataset's page 91 ms the longest [V, `.out/test-web.xml`] | the fake's dataset `datasets/acme/tickets` of three commits | the job `web`: nothing measurable |
| Renders | `package-huggingface-dataset`, `package-version-huggingface-dataset-card` (with the panel's tab `datasets`), `package-version-huggingface-dataset-convert`, `setup-huggingface-datasets` of each class, the state `dataset` of `repository-huggingface-upload`; the manual's shot `huggingface-dataset` | 6 screens, 12 states, 72 pictures; 22 s of render tests and 2.8 s for the shot [V]; about 27 s in the job `ui-layout` at 0.378 s a picture (section 3.5) [I]; the German pass 5 of the screens | the stub Hub's dataset `acme/support-tickets` (two commits on `main`, the convert ref; files of a few bytes to 32 KiB held, about 73 KiB together, the listed train file of 5.9 MiB not fetched), seeded through the remote | on a change of the format's screens and in the nightly; nothing on a push that leaves them alone |

The seed's dataset was not timed apart from the run [not measured]; it fetches three revisions, their trees and the files it holds over
loopback [I: under a second]. `huggingfacelocal` ran green after the change (26.1 s) [V]. With 25 formats the cost stays the format's own:
no other format's leg or render runs these.

## 71. What a version refused for a moment said as "not yet" adds (COPY-NOTYET, 2026-12-19)

The line of a version refused with `not_described_yet` says **not yet** in the text's colour, not **refused** in red (api-and-ui.md
Q-UI-2415). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit, `copy-model.spec.ts` | `R-UI-013 a refusal that passes in a moment is "not yet", any other refusal "refused", …` and `R-UI-013 what was taken says whether the dry run would or the run did, by copy or move` | under 1 ms each | none | the job `web`: nothing measurable |
| Web unit, `copy-dialog.spec.ts` | section 69's test and the plain refusal's read the line's class and word: no case added | 50 ms and 24 ms, as before | as section 69 | nothing |
| Render | `copy-npm-not-described` (its second state now `not-yet`) and `copy-pypi-page-stale`: no screen added | 5.6 s and 6.4 s in the English pass | as before | nothing |

## 72. What a commands button's name, Python's colours, the panel's height and the dataset case's commands add (HFDS-FOLLOW, 2026-12-19)

A row's and a head's commands button and panel and a commit tag's acts on the tab Upstream named by the version's name (R-UI-283), the
render check reading accessible names,
the code window's tokenizer for `python`, the panel hung below its button as tall as the shown tab (api-and-ui.md Q-UI-2417), and the
e2e dataset case's downloads taken from the setup. Measured on the development machine (`darwin/arm64`, beside other sessions' runs)
[V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface`, `internal/api/v1` | `TestR_HF_050_TheSnippetsOfDatasetsInEveryClass` and `TestR_API_030_TheCommandLinesKeepTheirLanguage` assert `python`: no case added | unchanged | strings | nothing |
| Web unit | `R-UI-121 a Python script colours …` (`code-syntax.spec.ts`), `R-UI-009 keepAll stacks every tab …` (`tabs.spec.ts`), `R-UI-009 a position below the button …` (`client-command-menu.spec.ts`), `R-UI-283 a row's version …` (`commit-name.spec.ts`), `R-UI-283 an image whose tags are hashes …` (`package-detail.spec.ts`), `R-UI-283 a commit tag's acts are named "Commit tag" …` (`remote-upstream.spec.ts`, two renders of the tab); the names asserted in four tests of `package-version.spec.ts`, `package-detail.spec.ts`, `repository-content.spec.ts`, `client-command-menu.spec.ts` | under 10 ms each, the image's page 79 ms [V, `.out/test-web.xml`]; the whole run 143 s | the fakes' model, dataset and image | the job `web`: nothing measurable |
| Layout fixture | `R-UI-283 a name a screen reader speaks is read …` (`layout-checks.spec.ts`) in Chromium, Firefox and WebKit | 33, 29 and 42 ms [V] | one fixture page | the job `ui-layout-fixtures`: about 0.1 s |
| Render check | `hash-primary` reads every `aria-label`, `alt` and visually hidden text once per light picture | the layout checks with it 47.9 ms a picture, 47.6 ms without (means of 21 pictures each of `repositories-long-keys` and `package-huggingface-versions`, medians 52 and 51 ms) [V]: inside the noise; the whole English pass (1,410 screen tests, 1.0 h locally at a load average of 36 to 49) found one screen, `repository-oci-upstream-lookup`, whose commit tag's cache act and switch were named by the hash | none | the layout legs: nothing measurable [I] |
| Renders | no screen added; the manual's shot `huggingface-dataset` retaken (its button's name) | — | — | nothing |
| e2e, set `huggingface` | `TestHuggingFace_R_HF_051_HfReadsADatasetAndUploadsOne` reads the setup twice (`hf.install.dataset` of the remote, `hf.install.dataset.local` of the virtual) instead of writing its two `hf download` lines | the test 10.4 s (setup 2.6 s with the two reads, the steps 0.9 to 1.6 s), the set's go test 31.6 s, `make e2e SET=huggingface` 202 s, at a load average of about 30 [V]; section 68's run: 9.0 s, setup 1.6 s, the set 28.3 s | two answers of the setup API of about a kilobyte | `e2e (huggingface)` and the nightly's `format-huggingface`: up to a second [I: two requests in process; the rest of the difference is the machine's load] |

With 25 formats the cost stays the same: the tokenizer, the tabs and the check are shared code, tested once without a format's client,
and the e2e case's two reads are Hugging Face's own.

## 73. What the copy dialog's names of a commit tag add (COPY-NAME, 2026-12-19)

The copy dialog names the version it copies and the lines of its report as the version's page does, an image's commit tag "Commit tag",
the hash behind the line's checksums button (api-and-ui.md R-UI-013, Q-UI-2395). Measured on the development machine (`darwin/arm64`,
beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit | `R-UI-283 the version copied is named as its page names it, …` (`copy-model.spec.ts`), `R-UI-283 an image's commit tag is named in the title and the dry run's line …` (`copy-dialog.spec.ts`), `R-UI-283 R-STOR-119 Copy to… of a tag that is a hash opens the dialog named as the page is …` (`package-version.spec.ts`) | under 1 ms, 60 ms and 39 ms [V, `.out/test-web.xml`] | one fake image, one answer of the fake copy API | the job `web`: about 0.1 s [I] |
| Render | `copy-oci-commit-tag`: the dialog and the dry run's report of the seed's `signing/cosign` build tagged by its commit alone, into `image-source` | 6 pictures a language (two states, light at 1,440 and 390 px, dark at 1,440 px); 11.3 s in the English pass beside six copy screens, 4.0 s in the German [V]; about 2.3 s a language in the job `ui-layout` at 0.378 s a picture [I] | the seed's image (329 B), no new seed; the dry run changes nothing | on a change of the copy dialog's screens and in the nightly; nothing on a push that leaves them alone |

Before the change the render found the hash in the title and the line at both widths (`hash-primary`, six findings) [V]. With 25 formats
the cost stays the same: the name is the copy dialog's, shared by every format, and only OCI has commit tags.

## 74. What a commit tag's name in every form of a time adds (COMMIT-TAG-WORDS, 2026-12-19)

A commit tag's name reads as a sentence on the reader's today and on another day, in English and German (api-and-ui.md Q-UI-2418).
Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit | `R-UI-283 a commit tag's name reads as a sentence in every form of a time, …` (`commit-tag.spec.ts`): the six forms of a time, today and three days later, English and German; four assertions of `isToday` and `inSentence` added to a case of `time-format.spec.ts` | 1.9 ms and under 1 ms [V, `.out/test-web.xml`] | one time, two clocks; the German units marked by `loadTranslations` | the job `web`: nothing measurable [I] |

No render is added: `package-version-oci-commit-tag` and `copy-oci-commit-tag` show the name already. With 25 formats the cost stays the
same: only OCI has commit tags.

## 75. What today's word in a sentence adds (TODAY-WORDS, 2026-12-19)

A stamp after a sentence's words writes today's word in lower case, after a colon with the capital, in every place that names one
(api-and-ui.md Q-UI-2419, formats/huggingface.md Q-HF-183). Measured on the development machine (`darwin/arm64`, beside other sessions'
runs) [V, `.out/test-web.xml`] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit | `R-UI-250 a stamp after the sentence's words …` (`time-format.spec.ts`): the rule's words, a sentence and its parts | under 1 ms | one time, two clocks | the job `web`: nothing measurable [I] |
| Web unit | `R-UI-283 a commit of the reader's today reads as a sentence …` (`commit-name.spec.ts`), `R-STOR-037 a one-time rule's run and a deletion at a time …` (`cleanup-model.spec.ts`), `R-UI-227 the German Stand: keeps the capital …` (`bastion.spec.ts`), each in English and German | 758 ms, 10 ms and 746 ms; the two slow ones read messages.de.xlf once in their worker (`germanTranslations`) | one time; the build's German file | the job `web`: under a second of a worker's time, less of its wall time [I: the specs run in parallel workers] |
| Web unit | a line each added to `data-table.spec.ts`, `cleanup.spec.ts`, `bastion.spec.ts` and `time-format.spec.ts` (a stamp in lower case still makes a column of stamps) | under 1 ms each | — | nothing measurable [I] |
| Go unit | `TestR_UI_272_TheCrawlerTextsMatchTheApplicationsGermanWords`, `TestR_UI_283_AModelsCommitIsNamedInTheCrawlerText`: the English words changed, no case added | unchanged | — | none |

No render is added: `package-huggingface-local`, `cleanup-tab` and `bastion-start` show the words already. With 25 formats the cost
stays the same: the rule is the shared formatter's, and only Hugging Face names a commit by its date.

## 76. What every format's kit test in `make test-kit-bounds` adds (KIT-BOUNDS, 2026-12-20)

`make test-kit-bounds` selected `-run 'TestR_ARCH_010'` and missed the kit tests of eleven formats; it selects
`-run 'TestR_ARCH_010|_Conformance$'` now (architecture.md [Q-ARCH-1396](../spec/architecture.md#q-arch-1396--every-formats-kit-test-runs-in-make-test-kit-bounds-and-an-architecture-test-holds-the-names-to-its-pattern)).
Measured on the development machine (`darwin/arm64`, 20 CPUs, beside other builders, load 11 to 36) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit (in the job `build-no-node`) | the kit tests of Alpine, Cargo, Composer, Conda, Go, Helm, Maven, Ollama, PyPI, RPM and RubyGems, without the race detector | `make test-kit-bounds` warm, three runs each: 12.4, 12.3, 11.1 s before, 11.9, 12.0, 12.8 s after (one more after-run 20.3 s at load 23); the two patterns alternated, three rounds: 9.6, 9.8, 9.8 s against 9.7, 10.3, 11.0 s; 40 to 44 user CPU s before, 46 to 50 after [V]. The slowest added check: Conda's check 23, 1.3 s [V] | the formats' kit fixtures, nothing new | `build-no-node` about 3 to 6 CPU s, a few seconds of wall time; its step took 87 to 149 s in the last three runs on `main` [V], so the 60 s the package allowed is far off [I] |
| Unit (architecture) | `TestR_ARCH_028_EveryFormatsKitTestRunsInTheKitsTimeBounds`: nine fixture files of a few lines, then the Makefile and every test file of the tree that names `formattest` | 0.3 to 0.9 s, three runs [V] | no data | the unit job: under 1 s [I] |

The wall time hardly moves because the added packages run beside `formattest/testformat` (5 to 6 s), which bounds the run. With 25 formats
the run grows by each new format's kit test, which runs in its own package beside the others.

## 77. What the pub format's writes beside the publish add (PUB-5, 2026-12-20)

The deploy by path, the retraction and the discontinuation through the management API, the delete with the restore and the tombstone,
the copy and the move of a pub package (formats/pub.md R-PUB-009 to R-PUB-013, R-PUB-023). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit | `TestR_PUB_011_ADeployIsTakenAtTheArchivesOwnPathOnly`, `TestR_PUB_012_ADiscontinuationIsThePackagesDeprecation`, `TestR_PUB_012_ADiscontinuationCarriesWhatPubCarries`, `TestR_PUB_013_ADiscontinuationOutlivesTheLastVersionFor90Days` over the in-memory twin | under 5 ms each [V] | `pubtest` archives of about a kilobyte | the job running the unit tests: nothing measurable [I] |
| Kit | `TestR_PUB_001_Conformance`: check 9 with the retraction as the yank and the delete, trash and restore as changes, check 18 with the attested archive, check 31 with the copier | 0.01 s each, the whole kit 0.93 s [V] | the same archives | nothing measurable [I] |
| Integration, area `publocal` | `TestR_PUB_009_To_R_PUB_012_PublishDeployRetractAndDiscontinue`, `TestR_PUB_010_And_R_PUB_013_DeleteRestoreCopyAndMove` | 0.9 to 1.2 s and 2.6 to 5.2 s; the area 6.3 and 9.1 s [V], against the 4.6 and 5.1 s the weights file names from before the package grew [I] | archives of about a kilobyte; the oversized upload declares 103 MiB and is refused before it sends a byte | the shard holding `publocal`: about 2 to 4 s (its weight in `test/integration/weights.txt` 5 → 8) [I] |

No render is added: the copy dialog's two new sentences of a refusal (`pub_name_taken`, `pub_version_exists`) show in the screen
`copy-pypi-page-stale`'s place and were rendered once by hand, not as a new render. With 25 formats the cost stays the same: the cases
are pub's own and run in pub's areas only.

## 78. What the pub remote's preset, connection test, search and mirror add (PUB-7, 2026-12-20)

The preset `pub-dev`, the connection test's stage Format with its hints and facts, the catalogue's search, the shadowing check, the
mirror and the row of an archive Quader does not read (formats/pub.md R-PUB-016, R-PUB-017). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit | `TestR_PUB_017_TheHintNamesAHostedURLAndTheArchiveHost` (15 answers), `TestR_PUB_017_TheStageFormatNamesTheNewestVersionAndTheArchiveHost`, `TestR_PUB_016_AnArchiveQuaderDoesNotReadGetsTheRowOfItsListing` | under 5 ms each [V] | listings of `meta` up to 4 KiB built in the test; an archive of a few hundred bytes | the job running the unit tests: nothing measurable [I] |
| Kit | `TestR_PUB_001_Conformance`: check 22 with the catalogue's two cases, an upstream that searches and one that answers no search | under 5 ms; the whole kit 0.90 s [V] | a search page of three names | nothing measurable [I] |
| Integration, area `pubremote` | the catalogue's cases of `TestR_PUB_014_To_R_PUB_017_ARemoteReadsAPubRepository` ([catalogue_test.go](../../test/integration/pubremote/catalogue_test.go)): the search 0.04 s, the mirror pass 0.28 s, the shadowing check 0.10 s, three connection tests 0.01 s, the archive not read 0.16 s | 0.59 s together; the area 7.4 s [V] | four remotes, a local and a virtual of the stub's registry; archives of about a kilobyte, listings below 2 KB, a search page of two names | the shard holding `pubremote`: about 1 s (its weight in `test/integration/weights.txt` 6 → 7) [I] |
| Web unit | the four hints in `R-UI-214 R-UI-288 every reason of the upstream test …` (`server-texts.spec.ts`), `pub-dev` in `R-UI-272 every repository the product declares …` (`upstream-project.spec.ts`), `pubSearch` in `R-CUR-018 R-CUR-007 the hint under the search field …` (`remote-upstream.spec.ts`) | under 4 ms each [V, `.out/test-web.xml`] | none | the job `web`: nothing measurable [I] |
| Render | `new-pub-remote`: the preset in the field, the passed test and the failed one with the archive's host, in English and German; the one pair of pub's budget (`selection.ts`) | 18 pictures a language (three states, light and dark, at 1440, 1024 and 390 px), no finding [V]; about 7 s a language in the job `ui-layout` at 0.378 s a picture [I] | answers of the route, no upstream | the job `ui-layout` of every push: about 7 s, as pub's budget renders on every push [I] |

The manual's shot `upstream-registries` is retaken for the row of pub.dev; it adds no test. With 25 formats the cost stays the same: the
cases are pub's own and run in pub's area only; the contract's two additions are tested by the hint and kit tests every format already
has.

## 79. What pub's advisories, view data, dependencies and exposure add (PUB-8, 2026-12-20)

The advisories of the ecosystem `Pub` on every class, a version's view data, the dependencies, the cleanup's lines and the endpoint's
exposure of the pub format. Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub` | `TestR_PUB_020_TheAdvisoriesAreRenderedFromQuadersRecords`, `TestR_PUB_020_NoAdvisoriesWithoutTheDataOrForAnInternalName`, `TestR_PUB_021_ARecordsRangeMeetsVersionsInPubsOrder`, `TestR_PUB_021_AFullQuotaIsA403WithItsSentence`, `TestR_PUB_021_AVersionIsDescribedByItsPubspecAndTheTextsOfItsArchive`, `TestR_PUB_021_TheSearchFindsADescriptionAndATopicNotTheReadme` | 10 ms or less each [V] | records built in the test, `pubtest` archives of about a kilobyte | the job `unit tests`: nothing measurable |
| Unit, `pubspec`, `formatdata/pub` | `TestR_PUB_021_TheFactsReadTheFourKindsOfDependency`, `TestR_PUB_021_TheDependenciesAreTheHostedOnesOfTheRepository` | under 5 ms each [V] | one pubspec of a few hundred bytes | nothing measurable |
| Kit, `TestR_PUB_001_Conformance` | checks 11 (view), 15 (wiki), 29 and 35 (exposure) now run for pub; the advisories' cases answer `200` and `404` | the four checks 0.04 s together [V]; the kit 0.91 to 0.93 s, on the base 1.00 to 1.83 s (three runs each; check 6 alone takes 0.7 s of it) [V] | the kit's archives; one record | nothing measurable |
| Integration, `publocal` | `TestR_PUB_020_To_R_PUB_022_AdvisoriesAndAnEndpointOfALocal` ([advisories_test.go](../../test/integration/publocal/advisories_test.go)): two records of the scanning's test source and a claimed name's seeded, two replicas more (one answering from the data with the endpoint `customers`, one with the OSV source off); the listing and the answer, a claimed name, the data off, a version's page, the search and a dependent, the endpoint's range | 3.5 s, its own stack included; the area 5.9 to 6.3 s [V], about 2.4 s without the case [I] | eight archives of about a kilobyte; bodies below 2 KB | the shard of `publocal`: about 3.5 s [I] |
| Integration, `pubremote` | `TestR_PUB_020_ARemotesListingNamesQuadersAdvisoriesTime` ([advisories_test.go](../../test/integration/pubremote/advisories_test.go)): one record seeded, the remote's listing and the answer | 2.2 s, its own stack included; the area 5.0 s [V] | two archives of about a kilobyte in the stub, none fetched | the shard of `pubremote`: about 2 s [I] |
| Integration, `vulnsync` | `TestR_VULN_003_RequestsOnlyTheArchivesOfTheEcosystemsItServes` fetches `Pub/all.zip` and its change file too | the area 120.9 s [V], the two requests more under a second [I] | the stub's two `Pub` records | nothing measurable |

No e2e leg is added (PUB-11 is the format's). With 25 formats the cost stays the format's own: the cases are in the format's areas, and
`vulnsync` asks one archive per ecosystem whatever the format count. Each integration test starts a stack of its own, which is most of its
time; the remote's case could share the area's stack and save about a second and a half [I].

## 80. What the folding of pub's packages adds (PUB-FOLD, 2026-12-20)

A copy's dependencies, a remote's archive Quader does not read described by its listing, a Composer description with a NUL character,
and the renders of a pub repository's cleanup rule editor and a pub remote's tab Upstream (formats/pub.md R-PUB-013, R-PUB-016,
R-PUB-017, R-PUB-021; formats/composer.md R-COMPOSER-025). Measured on the development machine (`darwin/arm64`, beside other sessions'
runs at a load average of 23 to 37) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit | `TestR_PUB_016_AnArchiveQuaderDoesNotReadGetsTheRowOfItsListing` also reads the version's search attributes and its description; `TestR_COMPOSER_025_TheSearchAttributesHoldNoNUL` | under 5 ms each [V] | a listing and an archive of a few hundred bytes; one `composer.json` built in the test | the job running the unit tests: nothing measurable [I] |
| Integration, area `publocal` | the case `a copy is found by its description and depends on what its source depends on` of `TestR_PUB_010_And_R_PUB_013_DeleteRestoreCopyAndMove`: a publish with a dependency, the copy, the search by the description and by `dependsOn` | 0.16 to 0.23 s in three runs; the area 9.4 and 12.2 s [V] | one archive of about a kilobyte; answers below 2 KB | the shard holding `publocal`: about 0.2 s [I] |
| Render | `cleanup-editor-pub` (admin: pub's conditions in the rule editor) and `repository-pub-upstream-guide` (power: the tab Upstream while the search is off, the guide opened, `http` looked up), in English and German | 6 and 18 pictures a language, no finding [V]; about 9 s a language in the job `ui-layout` at 0.378 s a picture [I] | the seed's two repositories without packages; the upstream's answers from the route | a push that changes pub's own code and the nightly: about 9 s; every other push nothing, as pub's budget stays `new-pub-remote` [I] |

The areas `pubremote` (9.4 s), `composerlocal` (7.8 s) and `vulnsync` (158.5 s) ran green without a case added [V]. With 25 formats the
cost stays the same: the cases are pub's and Composer's own and run in their areas only.

## 81. What the class virtual of pub adds (PUB-9, 2026-12-20)

A pub virtual repository's merge, its archives, its publish and its advisories (formats/pub.md R-PUB-018 to R-PUB-020, R-PUB-022). Measured
on the development machine (`darwin/arm64`, beside other sessions' runs at a load average of about 23) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub` | `TestR_PUB_018_EachVersionComesFromTheFirstMemberThatHasIt`, `TestR_PUB_018_TheListingIsServedOnTheVirtualsAddress`, `TestR_PUB_019_APublishWithoutADeployTargetNamesTheRepository`, `TestR_REPO_065_WhatAProbeOfPubIsThroughAVirtualRepository` | under 10 ms each [V] | listings of a few kilobytes, one archive of about a kilobyte | the job `unit tests`: nothing measurable [I] |
| Kit, `TestR_PUB_001_Conformance` | check 5 (merge) now runs for pub, over a local and a remote member and over two remotes; check 35 serves the merged listing, a version's document and the advisories | under 0.02 s together [V] | the kit's listings | nothing measurable [I] |
| Integration, `pubvirtual` | `TestR_PUB_018_R_PUB_019_AVirtualRepositoryMergesItsMembers`, eight subtests over one stack and one replica | the area 5.9 and 6.5 s in two runs, of which the subtests 1.8 s [V] | eight archives of about a kilobyte, two seeded records | the shard of `pubvirtual`: about 6 s [I] |
| Render | `new-pub-virtual` (admin: the form with its members and its deploy target), in English and German, in pub's budget | 24 pictures a language (four states, light and dark, at 1440, 1024 and 390 px), no finding; about 10.5 s a language on the loaded machine [V] | the seed's two pub repositories | the job `ui-layout`: about 9 s a language at 0.378 s a picture [I] |

No e2e leg is added (PUB-11 is the format's). With 25 formats the cost stays the same: the cases are pub's own and run in its area only.

## 82. What the Conan format's write path adds (CONAN-3, 2026-12-20)

The format with the class `local`: the ping, the login, the upload file by file and the completion of a revision (formats/conan.md
R-CONAN-001, R-CONAN-002, R-CONAN-005, R-CONAN-007 to R-CONAN-014, R-CONAN-016). Measured on the development machine (`darwin/arm64`,
beside other sessions' runs at a load average of 40 to 70) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/conan` | `TestR_CONAN_001_Conformance`, the fuzz seed of its routes and eleven tests of the paths, the login, the errors, each refusal, the checks, two uploads at once, a complete revision and a pending file | the kit 0.06 s, the package 0.25 to 0.36 s [V] | recipes and binaries under 1 KB built in the test | the job `unit tests`: nothing measurable [I] |
| Unit, `untrusted` and the kit | `TestR_ARCH_028_APassHoldsTheRatioOfTheWholeStream` (since 2026-12-25 `…_WhatIsStreamedHoldsTheRatioOfTheArchive`); `TestR_BAS_086_KitCheck21AcceptsAFormatWhoseReadsAreNotBuilt` | 0.01 and 0.06 s [V] | tars of zeros built in the test | nothing measurable [I] |
| Integration, area `conanlocal` | `TestR_CONAN_002_To_R_CONAN_016_ARepositoryOfConanRecipes`: one stack, one replica, the requests as `conan` sends them | 7.9 s, of which the cases 3.2 s and the stack the rest; the package 9.3 s at a load of 70 [V]; about 5 s on a free runner [I] | recipes and binaries under 1 KB | the shard holding `conanlocal`: about 5 s [I] |
| Render | `new-conan-local` (the creation form), in English and German; the docs shot `new-conan` is taken locally | 6 pictures a language [I] | none of its own | a push that changes Conan's own code and the nightly: about 2 s a language [I] |

No e2e leg is added (CONAN-11 is the format's). With 25 formats the cost stays the format's own: every case is in the format's package or
area. The check of a large package is a measurement, run once and written down in
[H-4355](../spec/formats/conan.md#h-4355--a-package-past-the-bounds-of-the-archive-check-is-refused), not a test.

## 83. What the reads of a local Conan repository add (CONAN-4, 2026-12-20)

The JSON answers, the recipe search, the downloads and the filter of what a caller may read (formats/conan.md R-CONAN-005, R-CONAN-006,
R-CONAN-013, R-CONAN-014, R-CONAN-024). Measured on the development machine (`darwin/arm64`, beside other sessions' runs at a load average
of about 25) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/conan` | `TestR_CONAN_006_*` (five), `TestR_CONAN_005_AFileOfARevisionIsKept`; the kit's cases now serve every read | `TestR_CONAN_006_TheRecipeSearch` 0.05 s with its 10,001 rows, the others under 0.01 s each, the package 0.55 to 0.59 s [V] | revisions under 1 KB; rows without files | the job `unit tests`: about 0.2 s [I] |
| Unit, `internal/formats/conan/refs` | the range of names in `TestR_CONAN_003_TheSearchPatternIsConans` | under 0.01 s [V] | a table of patterns | nothing measurable [I] |
| Integration, area `conanlocal` | `the reads` of `TestR_CONAN_002_To_R_CONAN_016_ARepositoryOfConanRecipes`: a third repository of the same installation, about 110 requests | 1.0 s; the area's test 6.2 s, its package 7.4 s [V] | seven revisions under 1 KB each | the shard holding `conanlocal`: about 1 s [I] |

No render, no e2e leg and no installation is added; `TestR_BAS_086_KitCheck21AcceptsAFormatWhoseReadsAreNotBuilt` is gone with its exemption.
With 25 formats the cost stays the format's own. The cost of the search's statement is a measurement, run once and written down in
[conan.md](conan.md#the-read-path), not a test.

## 84. What the client setup and the screens of pub add (PUB-10, 2026-12-20)

The snippets and the guide, the texts a lookup reads, **Upload package**, a version's page and its acts (formats/pub.md R-PUB-011, R-PUB-017,
R-PUB-025, R-PUB-026). Measured on the development machine (`darwin/arm64`, beside other sessions' runs at a load average of 20 to 47) [V]
unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub` | `TestR_PUB_025_TheSnippetsOfEveryClassAndAPublicRepository`, `TestR_PUB_025_TheGuideGivesACIJobItsLines`, `TestR_CUR_029_APubLookupReadsACopiedCommandOrPage` | under 10 ms each [V] | strings | the job `unit tests`: nothing measurable [I] |
| Kit, `TestR_PUB_001_Conformance` | check 8 (setup templates and guide) now runs for pub | 0.18 s [V] | strings | nothing measurable [I] |
| Web unit | 16 cases: the archive read and sent (`pub-api.spec.ts`), the upload's dialog, the facts, the version's page, the acts' dialogs, the marks, the repository's toolbar, a name's breaks after its underscores | 0.7 s together [V] | archives of a few hundred bytes built in the test | the job `web`: under a second [I] |
| Render | the repositories, the upload, the setup of the three classes and both clients, the guide, the package and its versions; the form `new-pub-local` in German too | 186 new pictures a language, no finding; pub's screens whole with 96 documentation shots 3.8 minutes a language [V] | six uploads of at most 1.5 KiB in the seed; the upload's walk is answered in the browser | a push that changes pub's own code and the nightly: about 70 s a language; every other push that renders the budget: 90 pictures, about 34 s a language, at 0.378 s a picture [I] |
| Documentation shot | `setup-pub` in place of `new-pub` | 2 s [V] | one picture in two schemes | none: one shot for another |

No integration case and no e2e leg is added (PUB-11 is the format's): the screens' upload is the deploy by path, which `publocal` covers.
With 25 formats the cost stays the same: every case is pub's own and runs with pub's screens only.

## 85. What the pub format's e2e leg adds (PUB-11, 2026-12-20)

The format's leg with one client image (`dart pub` of the official Dart image), the pub test upstream in the cluster, the nightly's
`format-pub`, the walk of a pub remote's tab Upstream and one sentence of that tab (formats/pub.md R-PUB-017, R-PUB-024, R-PUB-027;
Q-UI-2429). Measured on the development machine (the cluster `linux/arm64` in kind, the unit and integration tests `darwin/arm64`, beside
other sessions' runs at a load average of 16 to 27) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/pubstub` | `TestTheE2EStubServesItsPackageOnOneHost`: the listing names the archive on the one host without a port and with its SHA-256, and the archive is served there | the package 0.26 s [V] | one archive below 1 KB | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; push cases (pub's stub, e2e test, client and manifests, its files of the shared packages and its pin start `pub`; a key file `*.pub` of other test data starts npm's leg alone) and one screens case; its job and its minutes in the lanes | the package 22.9 and 39.2 s in two runs [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| Integration, unchanged | the areas `publocal`, `pubremote`, `pubvirtual`, which hold everything the client is not needed for | 12.2, 5.5 and 5.5 s [V] | as sections 79 to 81 | nothing: no case is added |
| e2e, set `pub` | `TestR_PUB_024_PubClients` (the pin's release, the edge), `TestR_PUB_024_PubCases` (publish through the virtual, the `405`, resolve, lock, retraction; a revoked token), `TestR_PUB_024_R_STOR_071_PubChecksALink` (a link, altered bytes) | go test 6.3 s (0.2, 3.9 and 1.6 s); the step 40 s on a running cluster with the client image in it, 95 s the first time, which loads the image [V] | five archives below 1 KB: three packed by `dart pub`, one by the test, the stub's one | no other leg: `e2e (pub)` starts only on a change of the format's own files (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 2 min 45 s on a new cluster [V]; in CI about 9 runner minutes [I: `e2e (cargo)`'s, a client image of about the same size] | the client image of 980 MB unpacked | a push that changes the format: about 9 runner minutes [I] |
| Client image | `quader-e2e-pubclients-dart`: the official image by digest with the forwarder and the entrypoint, nothing installed | built and loaded by `make e2e SET=pub` within its step [V]; in CI only when the key of the set `pub` changes [I] | 979,739,886 bytes on `linux/arm64` [V], of which the base 974,896,649; the base 345,954,416 bytes compressed for amd64 [V-live] | the job `clients images`, row `pub`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-pubstub`: the stub as its own process | 2 to 4 s to build [V], built by `e2e.sh` in the leg | 9.3 MB | `e2e (pub)` only |
| Nightly, `format-pub` | the same leg in lane 3 after `format-composer`: lane 3 ended at 206 minutes, lane 2 at 208, lane 1 at 260 (Q-ARCH-545) | 9 min [I] in `nightlyMinutes` | as above | lane 3: 206 to 215 minutes, still below lane 1's 260 |
| Web unit | `R-CUR-009 a search cut by the window of an upstream that counts no hits says how far it reaches, and a whole one says nothing` | 0.08 s [V] | one hit in memory | the job `web`: nothing measurable [I] |
| Render | `repository-pub-upstream` in place of `repository-pub-upstream-guide`: the search, its hits, a lookup and a name the upstream does not have, as the server answers today | 24 pictures a language, 18 before (four states, light and dark, at 1440, 1024 and 390 px), no finding [V]; about 2 s more a language at 0.378 s a picture [I] | the upstream's answers from the route | a push that changes pub's own code and the nightly; every other push nothing, as it stays out of pub's budget |

With 25 formats the cost stays a constant of the format's own: one leg started by its own files alone, one image that no other leg loads,
and one job in the nightly's lane that ended first. Every case runs in a `HOME` and a `PUB_CACHE` of its own, so no case reads another's
archives. Not measured: the leg on an amd64 runner and its minutes in CI; they come with its first runs.

## 86. What the remote Conan repository adds (CONAN-6, 2026-12-20)

The class `remote`: the upstream's answers, the files held to their revision, the passed-through search, the restore's purger (formats/conan.md
R-CONAN-017 to R-CONAN-020). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/conan` | `TestR_CONAN_017_*` (three), `TestR_CONAN_018_*` (four), `TestR_CONAN_019_TheSearchOfARemote`, `TestR_REPO_065_WhatAProbeOfConanIs`; `TestR_CONAN_001_Conformance` runs with the class remote | the package 0.65 to 0.76 s, before 0.55 to 0.59 s [V] | answers in ConanCenter's shapes of a few hundred bytes; revisions under 1 KB | the job `unit tests`: about 0.2 s [I] |
| Unit, `test/conanstub` | `TestTheStubAnswersAsConanCenter` | 0.3 s [V] | one recipe under 1 KB | nothing measurable [I] |
| Integration, area `conanremote` | `TestR_CONAN_017_To_R_CONAN_020_ARemoteReadsAConanRepository`, seven subtests over one stack, one replica and the counting stub | the test 3.3 s, its package 4.6 s [V] | recipes of one file and one binary, under 1 KB each | the shard holding `conanremote`: about 5 s [I] |
| Render | `new-conan-remote` (power: the form with ConanCenter and its connection test), in English and German, in Conan's budget | 12 pictures a language (two states, light and dark, at 1440, 1024 and 390 px), no finding [V] | the test's answer from the route | a push that changes Conan's own code and the nightly: about 5 s a language at 0.378 s a picture [I] |
| Web unit | a case of `repository-content.spec.ts` (no command button for a format without clients) and one of `upstream-project.spec.ts` (the guide) | under 0.1 s [V] | none | nothing measurable [I] |

No e2e leg is added. With 25 formats the cost stays the format's own: every case is in the format's package, stub, area or screen. The run of the
client against ConanCenter is a measurement, run once and written down in [conan.md](conan.md#the-client-against-conancenter), not a test.

## 87. What the removals, the trash can and the copies of a local Conan repository add (CONAN-5, 2026-12-20)

`conan remove`, the restore, copy and move, and the mark of a signing plugin's file (formats/conan.md R-CONAN-013, R-CONAN-015,
R-CONAN-029). Measured on the development machine (`darwin/arm64`, beside other sessions' runs at a load average of about 28) [V] unless
marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/conan` | `TestR_CONAN_015_*` (nine, one a copy out of a remote), `TestR_CONAN_015_WhatARevisionLacks` of `archive`, `TestR_CONAN_013_AnUploadAfterTheRemoval`, `TestR_CONAN_029_ThePluginsFile`; the kit's cases of signatures and copies now run for Conan | each under 0.01 s, the kit 0.11 s, the package 0.55 s [V] | revisions under 1 KB | the job `unit tests`: nothing measurable [I] |
| Unit, `formathost` and the signature schemes | `TestR_STOR_019_TheClosureKnowsWhatTheCopyNamesAndItsTarget`, `TestR_CONAN_029_AConanPluginsSignatureIsUnsupportedUnderItsName` | under 0.01 s each [V] | JSON under 1 KB | nothing measurable [I] |
| Integration, area `conanlocal` | `removed, restored, copied and moved` of `TestR_CONAN_002_To_R_CONAN_016_ARepositoryOfConanRecipes`: two more repositories of the same installation | 2.7 s, of which 1.4 s wait for the signature check in the background; the area's test 10.2 s, its package 11.4 s [V] | six revisions of a few hundred bytes, about 60 requests | the shard holding `conanlocal`: 1 to 2 s [I] |
| Integration, area `conanremote` | `a copy into a local repository fetches what the remote lacks, and refuses a revision it cannot have whole`: one more local repository of the same installation | 0.5 s; the area's test 3.4 s, its package 4.6 s [V] | two recipes and one binary under 1 KB, about 15 requests | the shard holding `conanremote`: under a second [I] |
| Web unit | four cases of `trash-model.spec.ts`, `package-links.spec.ts` and `repository-files.spec.ts` | milliseconds [V] | strings | nothing measurable [I] |

No render and no e2e leg is added. With 25 formats the cost stays the format's own. The proof with the real client (Conan 2.35.0: `conan
remove` of a package revision, a recipe revision and a version, then `conan list` and `conan install`) was run once and is not a test.

## 88. What the generated pages of the formats and the kit's placeholder duty add (DOCS-GEN, 2026-12-20)

What each format can do as two generated pages, every guide's documentation link, and the sentence of a member that is not in use as a
duty of the kit (architecture.md Q-ARCH-1405, api-and-ui.md Q-UI-2430, repositories-and-proxy.md R-REPO-072). Measured on the development
machine (`darwin/arm64`, beside other sessions' runs and a render pass) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Generator, `go run ./internal/tools/refdocs` | now also links the registered formats and writes `format-capabilities.md` and `reference/formats.md` | 0.65 s warm [V] | the formats' declarations | the job `generate`: the package `formats/all`, which the generators of the Bastion's formats and the settings' texts in the same job compile anyway: under a second [I] |
| Unit, `internal/tools/refdocs` | `TestR_ARCH_008_EveryCapabilityIsShownOrLeftOutByName`, `TestR_UI_050_TheFormatsPages` | 0.13 s and 0.21 s [V] | the registered formats; the manual's sources in memory | the job `unit tests`: nothing measurable [I] |
| Unit, `internal/formats/all` | `TestR_UI_050_EveryFormatsGuideOpensItsPage` | under 10 ms [V] | one source file | nothing measurable [I] |
| Kit, check 7 | the placeholder's 404 of every format with the class virtual (20 formats); the defect `HidesPlaceholder` | one `WriteError` per format, microseconds [I]; the defect's case 0.15 s [V] | one error | nothing measurable [I] |
| Removed | the six formats' own tests of the sentence (npm, NuGet, OCI's engine case, Debian, Ansible Galaxy, generic) | milliseconds each [I] | — | — |
| Web unit | the conda sentence in `grade-words.spec.ts` | one assertion [V] | a string | nothing measurable [I] |

No integration case, no e2e leg and no render screen is added. With 25 formats the cost stays the same: a format is a row of the pages, a
line of `HELP_TOPICS` and one `WriteError` in its own kit test.

### Conan's remote: connection test, catalogue, shadowing check and mirror (package CONAN-7)

The hint of the ping, the search, the lookup's reader, the shadowing check and the mirror (formats/conan.md R-CONAN-020). Measured on the
development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conan` | `TestR_CONAN_020_TheHintNamesAWebPageAndARemoteWithoutRevisions`, `…_TheSearchNamesEachPackageOnceTheExactNameFirst`, `…_AConanLookupReadsACopiedReferenceCommandOrPage`, `…_TheShadowingCheckReadsTheSearchOfTheName` | each under 10 ms; the package 0.9 to 1.2 s on a loaded machine [V] | ConanCenter's ping header, answers of a few hundred bytes | nothing measurable [I] |
| Kit | check 22 with the search of a part of a name, check 28 with the mirror's plan | check 28 0.02 s [V] | three names' references; recipes under 1 KB | nothing measurable [I] |
| Unit, `internal/proxy/upstream` | `TestR_REPO_024_TheFormatReadsTheProbesAnswerForAHint` also asserts the header | unchanged [V] | one header | nothing [I] |
| Integration, area `conanremote` | two subtests of `TestR_CONAN_017_To_R_CONAN_020_ARemoteReadsAConanRepository`: a mirror pass of `tiny`, the shadowing check of a first upload | 0.42 s and 0.14 s; the test 3.8 s, its package 5.1 s [V] | four recipes of one header, under 1 KB each | the shard holding `conanremote`: about 0.6 s [I] |
| Render | `new-conan-remote` gains the failed test (`test-hint`); `repository-conan-upstream` (power: search, lookup of a conan.io page, an unknown name), both in English and German, in Conan's budget | 18 and 24 pictures a language, no finding [V] | the server's answers from the route; one seed repository | a push that changes Conan's own code |
| Web unit | the three hints in `server-texts.spec.ts`, `conanSearch` in `remote-upstream.spec.ts` | under 0.1 s [I] | none | nothing measurable [I] |

No e2e leg is added. The run against ConanCenter (the ping, the search, a lookup, a mirror plan of `zlib`'s newest version: 11 requests,
16 KB) is a measurement written down in formats/conan.md's decisions, not a test.

## 89. What the virtual Conan repository adds (CONAN-8, 2026-12-20)

The class `virtual`: the merged answers, the search over the members, the writes at the deploy target (formats/conan.md R-CONAN-021,
R-CONAN-022, R-CONAN-024). Measured on the development machine (`darwin/arm64`, beside other sessions' runs and a render pass) [V] unless
marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/conan` | `TestR_CONAN_021_TheMergesOfAVirtualRepository`, `TestR_CONAN_021_TheAnswersOfAVirtualRepository`, `TestR_CONAN_022_AWriteWithoutADeployTargetIs405`, `TestR_REPO_065_WhatAProbeOfConanIsThroughAVirtualRepository`; the kit's check 5 (merge) now runs for Conan | each under 0.01 s, the kit 0.28 s, the package 0.63 s [V] | parts and answers below a kilobyte | the job `unit tests`: nothing measurable [I] |
| Unit, `test/conanstub` | its search reads the pattern as the format does, so `q=*` matches every reference | 0.2 s, as before [V] | one recipe under 1 KB | nothing [I] |
| Integration, area `conanvirtual` | `TestR_CONAN_021_To_R_CONAN_024_AVirtualRepositoryServesConan`, seven subtests over one stack, one replica, a local member, a remote member and the counting stub | the test 4.9 s, its package 6.2 s [V] | four recipes and one binary of the stub, three uploaded, each under 1 KB, about 40 requests | the shard holding `conanvirtual`: about 6 s [I] |
| Render | `new-conan-virtual`, `repository-conan-virtual`, `package-version-conan-local`, `package-version-conan-cached`, `setup-conan-virtual`, in English and German, in Conan's budget (`package-version-conan-local` left it when CONAN-9's version screens joined, to keep it at 12 pairs); the seed's four Conan repositories and two recipes (`web/e2e/renders/conan.ts`) | 5 screens, 84 pictures a language (6 to 24 each), no finding [V] | two recipes and two binaries under 1 KB | a push that changes Conan's own code and the nightly: about 32 s a language at 0.378 s a picture [I] |

No e2e leg is added. With 25 formats the cost stays the format's own: every case is in the format's package, area or screen. The run of
Conan 2.35.0 through a virtual repository is a measurement, written down in [conan.md](conan.md#the-client-through-a-virtual-repository),
not a test.

## 90. What large Ollama models, a lookup's facts, the size column and the lookup-only tags page add (OLL-FACTS, 2026-12-20)

A model of a layer per tensor, a tag's size and formats in the lookup, the tab Upstream's size column and download button, and the tags page
read at a person's lookup alone (formats/ollama.md Q-OLL-71 to Q-OLL-76, remote-curation.md Q-CUR-305, Q-CUR-306). Measured on the
development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ollama` | `TestR_OLL_004_AModelOfALayerPerTensorIsTakenWhole` (push, fill, lookup, page and download ahead of a model of 1,531 layers) | 0.05 s [V] | 1,531 layers of about 10 bytes, a manifest of 250 KB, in memory | the job `unit tests`: nothing measurable [I] |
| Unit, `internal/formats/ollama` | `TestR_OLL_016_ATagsPagesRowTellsItsFacts`, `…_ALookupSaysTheSizeAndTheFormatsOfEachTag`, `…_TheFormatOfAModel`, `…_ALookupSaysWhyATagIsNotTaken`, `…_ARunAndAPushSendNoRequestToOllamaCom` | under 0.01 s each [V] | three tags pages cut to 2 to 4 KB, the 6 KB page of llama3.2, models of bytes | nothing measurable [I] |
| Unit, `internal/remotecuration/queue`, `internal/api/v1`, `internal/formats` | a bulk planned without the upstream's list is not called complete; a preview keeps a rounded size apart; a content above the bound is listed one file longer | milliseconds each [V] | fakes | nothing measurable [I] |
| Integration, `ollamaremote` | a held list tells its formats and the size of both (`manifests_test.go`); `ollama_listed_tags` keeps, bounds, replaces and forgets a model's tags (`versions_test.go`) | the area 12.6 to 15.7 s with its stack's start; the second subtest under 1 s [V] | the stub's models; 1,001 rows of one tag, written by one statement | the shard of `ollamaremote`: about 1 s [I] |
| Integration, `npm` | `TestR_CUR_024_AFailedDownloadIsToldForADay` (the list of versions names a failed download and its code) | 9.2 s for the area run alone with its stack's start [V] | one tarball of bytes | under a second in its shard [I] |
| Web unit | five tests of the tab Upstream (rounded size, a refused tag, a model's formats, a failed download, a preview's "about"), one of a sync's note | milliseconds each [V] | the fakes' versions | nothing measurable [I] |
| Render | the tab Upstream's walks (npm, OCI, PyPI, Ollama), and the state `sync` of `repository-ollama-upstream-lookup` | one state more of one screen [V] | the walk's answers | the job `ui-layout`: about 2 s [I] |

No e2e leg is added. With 25 formats the cost stays the same: every case but the size column's is Ollama's own, and the column is tested
once on npm's tab.

## 91. What a Conan version's facts and an endpoint's rules add (CONAN-9, 2026-12-20)

The recipe's facts and dependencies on a version's page, binaries named by their configuration, the version line, a quota's answer, the
mark of an archive stored unchecked, the trash can's time of a revision, and a Conan repository on an endpoint with rules
(formats/conan.md R-CONAN-026 to R-CONAN-028, Q-CONAN-63 to Q-CONAN-66, api-and-ui.md Q-UI-2432). Measured at the landing of chain 59 on
the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/conan` | `TestR_CONAN_027_TheDependenciesOfARecipeAreItsRequirements` | under 0.01 s, the package 0.29 s [V] | recipes of a few lines | the job `unit tests`: nothing measurable [I] |
| Unit and kit, `internal/formats/conan` | `TestR_CONAN_027_AVersionIsDescribedByItsNewestRecipe`, `…_TheNewestRecipeRevisionDescribesItsVersion`, `…_ARemoteKeepsTheFactsOfTheRecipeItFetched`, `…_ABinaryIsNamedByItsConfiguration`; the kit's exposure checks now run for Conan, check 35 over a virtual repository's search | each under 0.01 s, the kit 0.24 s, the package 0.59 s [V] | recipes and binaries below a kilobyte, in the package's twin | nothing measurable [I] |
| Integration, area `conanlocal` | `TestR_CONAN_027_To_R_CONAN_028_TheFactsOfARecipeAndAnEndpoint`, two subtests over one stack; the trash can's time of each revision, three assertions more in the delete test | the test 4.5 s with its stack's start, the subtests 0.20 s and 0.09 s [V] | a few recipes and binaries, each under 1 KB | the shard holding `conanlocal`: under 1 s [I] |
| Web unit | three tests of `The facts of a Conan recipe`, one of the trash model | under a millisecond each [V] | the fakes' versions | nothing measurable [I] |
| Render | `package-version-conan`, `-details`, `-deprecated`, `-unchecked` (plain) and `trash-conan` (power), in English and German, in Conan's budget of 12 pairs; the seed's repository `native-libraries` and its recipes (`web/e2e/renders/conan.ts`) | 5 screens, 48 pictures a language (6 to 18 each), no finding [V] | recipes and binaries under 1 KB | a push that changes Conan's own code and the nightly: about 18 s a language at 0.378 s a picture [I] |

No e2e leg is added. With 25 formats the cost stays the format's own: every case is in the format's package, area or screen.

## 92. What the leaves of R's rules add (CRAN-1, 2026-12-21)

R's DCF and R's names, versions and dependencies, held to R 4.6.2's answers (formats/cran.md R-CRAN-003 to R-CRAN-005). Measured on the
development machine (`darwin/arm64`, at a load average of about 25 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran/dcf` | `TestR_CRAN_004_*` (five), `TestR_CRAN_005_*` (four) | the tests 0.07 s, `TestR_CRAN_004_DCFBounds` the most; the package with race and coverage 1.6 to 3.7 s [V] | 29 case files of a few hundred bytes and their answers (9 KB); the bounds as strings of 1 MiB built in the test | the job `unit tests`: about 1 s [I] |
| Unit, `internal/formats/cran/version` | `TestR_CRAN_003_*` (six) | under 0.01 s each; the package with race and coverage 1.2 s [V] | four tables and their answers, about 3 KB | under a second [I] |

No R runs in a test: `testdata/make.R` wrote each table once in the pinned image. No integration case, no e2e leg and no render. With 25
formats the cost stays CRAN's own.

## 93. What the reader of an R package file adds (CRAN-3, 2026-12-21)

A source, Windows, macOS and R 4.6 package file read in a stream with its sums held (formats/cran.md R-CRAN-004). Measured on the
development machine (`darwin/arm64`, at a load average of about 35 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran/pkgfile` | `TestR_CRAN_004_*` (eight), the seeds of `FuzzR_CRAN_004_ReadTar` and `FuzzR_CRAN_004_ReadZip` | the tests 0.05 s, `TestR_CRAN_004_Refusals` the most (0.03 s); the package with race and coverage 1.8 s [V] | archives under 2 KB each built in the test; the three files R's tools made, 13,375 bytes, and their sources, about 1 KB | the job `unit tests`: about 1 s [I] |

No R runs in a test: `testdata/make.sh` built the files once in the pinned image. No integration case, no e2e leg and no render. With 25
formats the cost stays CRAN's own.

## 94. What the linear readers of a long field add (DEB-QUAD, 2026-12-21)

Three readers appended each line or string to the value and copied it once per line: Debian's control reader, its long description and
the Conan recipe's strings side by side. Each bound case below runs in milliseconds at the linear form and for seconds at the quadratic
one, so it catches the regression without a time assertion. Measured on the development machine (`darwin/arm64`, load average about 20
from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/deb/control` | `TestR_DEB_034_AFieldOfTheMostContinuationLinesIsReadInLinearTime`, `TestR_DEB_034_TheLongDescriptionOfAFieldAtTheBoundIsReadInLinearTime` | 0.06 s and 0.03 s; with race and coverage 1.4 s and 0.2 s [V] (quadratic: 22 s per parse and 30 s, from the benchmark [V]) | a field of 1 MiB in 524,287 lines, built in the test | the job `unit tests`: about 1.6 s [I] |
| Unit, `internal/formats/conan/recipe` | `TestR_CONAN_027_StringsSideBySideAtTheBoundAreJoinedInLinearTime` | 0.01 s; with race and coverage 0.4 s [V] (quadratic: 2.3 s [V]) | a recipe of 0.98 MB, 65,000 strings, built in the test | about 0.4 s [I] |

The benchmarks behind the numbers ran once and are not kept as tests. No integration case, no e2e leg. With 25 formats the cost stays the
same: the cases are in the readers' own packages.

## 95. What the Conan format's e2e leg adds (CONAN-11, 2026-12-21)

The format's leg with one client image (Conan 2.35.0 in the PyPI set's Python image), the Conan test upstream in the cluster and the
nightly's `format-conan` (formats/conan.md R-CONAN-023, R-CONAN-024, R-CONAN-030; Q-CONAN-75). Measured on the development machine (the
cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside other sessions' runs at a load average of 13 to 27) [V] unless marked
[I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/conanstub` | `TestTheE2EStubServesTheRevisionsConanWrites`: the stub's recipe and binary have the revisions and package ID `conan create` gave them, `latest` and the search name them, and the binary's empty `conaninfo.txt` is served | the package 0.21 s [V] | one header of 14 bytes and a recipe of a few hundred | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; push cases (Conan's stub, e2e test, client and manifests, its files of the shared packages start `conan`; a file of `conanplugin` starts npm's leg alone), pin cases (Conan's pin starts `conan`, the Python pin `pypi` and `conan`) and one screens case; its job and its minutes in the lanes | the package 30.2 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| Integration, unchanged | the areas `conanlocal`, `conanremote`, `conanvirtual` | as sections 83, 86, 87 and 89 | as there | nothing: no case is added |
| e2e, set `conan` | `TestR_CONAN_023_ConanClients` (the pin's release, the edge, the `401`), `TestR_CONAN_023_ConanCases` (create, upload through the virtual, lock, install from the lockfile, a second revision with `--update`; a revoked token from `.conan.db` and from the environment) | go test 17.2 s (2.5 and 14.3 s; case 1 8.6 s, case 2 4.5 s); the step 79 s with the client image built from the build cache and loaded, and the stub's image built [V] | two recipes of one header, a few hundred bytes, two revisions of one; the stub's one | no other leg: `e2e (conan)` starts only on a change of the format's own files or of the Python pin (`e2e-legs.sh`) |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 3 min 19 s on a new cluster [V]; in CI about 8 runner minutes [I: `format-composer`'s, a client image of about the same size] | the client image of 204 MB unpacked | a push that changes the format or the Python pin: about 8 runner minutes [I] |
| Client image | `quader-e2e-conanclients-conan`: the PyPI set's Python image, Conan and its 13 dependencies installed with their hashes, the forwarder and the entrypoint | built and loaded by `make e2e SET=conan` within its step [V]; in CI only when the key of the set `conan` changes [I] | 203,577,469 bytes on `linux/arm64` [V]; about 167 MB for `linux/amd64`, built once [V] | the job `clients images`, row `conan`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-conanstub`: the stub as its own process | about 5 s to build [V], built by `e2e.sh` in the leg | 9,516,274 bytes | `e2e (conan)` only |
| Nightly, `format-conan` | the same leg in lane 2 after `format-rubygems`: lane 2 ended at 208 minutes, lane 3 at 215, lane 1 at 260 (Q-ARCH-545) | 8 min [I] in `nightlyMinutes` | as above | lane 2: 208 to 216 minutes, still below lane 1's 260 |

No render and no web unit is added: the screens' format list (`FORMATS` of `web/e2e/renders/selection.ts`) named Conan before. With 25
formats the cost stays a constant of the format's own: one leg started by its own files and its pins alone, one image that no other leg
loads, and one job in the nightly's lane that ended first. Every case runs in a `CONAN_HOME` of its own, so no case reads another's cache.
Not measured: the leg on an amd64 runner and its minutes in CI; they come with its first runs.

## 96. What the leaves of Hex's term formats add (HEX-2, 2026-12-21)

The external term format of the API's bodies and `metadata.config` read as hex_core reads it (formats/hex.md R-HEX-005, R-HEX-008).
Measured on the development machine (`darwin/arm64`, at a load average of about 24 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex/etf` | `TestR_HEX_008_*` (six), the seeds of `FuzzR_HEX_008_Decode` | each under 0.01 s; the package with race and coverage 1.2 s [V] | `term_to_binary/1` of 25 terms written by OTP 29.2, 2.7 KB; the bounds by declared lengths, a 64 KiB body built in the test | the job `unit tests`: about 1 s [I] |
| Unit, `internal/formats/hex/erlterm` | `TestR_HEX_005_*` (five), the seeds of `FuzzR_HEX_005_Parse` | each under 0.01 s; the package with race and coverage 1.3 s [V] | 37 case files under 2 KB each with hex_core 0.22.0's verdicts and terms, 7 KB; a 128 KiB file built in the test | the job `unit tests`: about 1 s [I] |

No Erlang runs in a test: the escripts in each `testdata` wrote the answers once in the pinned image. No integration case, no e2e leg and
no render. With 25 formats the cost stays Hex's own.

## 97. What the client setup of Conan and a version's tab Revisions add (CONAN-10, 2026-12-21)

The snippets of the three classes and a public repository, the guide with its CI lines, the version's recipe revisions with their binaries and
unfinished uploads, and the virtual's refusal of a deployer without manage (formats/conan.md R-CONAN-014, R-CONAN-025, R-CONAN-026,
Q-CONAN-71 to Q-CONAN-73). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/conan` | `TestR_CONAN_025_TheSnippetsOfEveryClassAndAPublicRepository`, `TestR_CONAN_025_TheGuideGivesACIJobItsLines`, `TestR_CONAN_026_AVersionNamesItsUnfinishedUploads`; the kit's check 8 now runs for Conan's setup and guide | each under 0.01 s, the kit 0.33 s, the package 0.68 s [V] | templates and the twin's rows | the job `unit tests`: nothing measurable [I] |
| Integration, area `conanlocal` | the view test uploads an unfinished binary and reads the revisions and the pending upload of the version | the area 9.6 s with its stack's start [V], the added requests under 0.1 s [I] | two files under 1 KB | nothing measurable [I] |
| Integration, area `conanvirtual` | a subtest: a deployer without manage is refused the first upload of a name the remote member serves | the area 6.0 s with its stack's start [V], the subtest under 0.1 s [I] | one recipe file under 1 KB | nothing measurable [I] |
| Web unit | four tests of `The facts of a Conan recipe` (the revisions, a revision's files by name, an unfinished upload's folder); `clients.spec.ts` gains Conan's captions | 5 ms for the file [V] | metadata of a few hundred bytes | nothing measurable [I] |
| Render | Conan's budget of 12 pairs: `setup-conan-local` joins, `package-version-conan-local` is back, `package-version-conan` walks the tab Revisions (a binary's details, the oldest revision); `-deprecated`, `-unchecked` and the new `-channel` render on a change of Conan's code and every night. The seed's acme-net 2.4.1 has three revisions and 15 binaries, 12 of the newest, and an unfinished one; the local member's recipe is now acme-rpc | 15 screens, 240 pictures a language, no finding [V]; the budget's 12 screens about 192 pictures [I] | recipes and binaries under 1 KB | a push that changes Conan's own code: about 73 s a language at 0.378 s a picture [I] |

No e2e leg is added. With 25 formats the cost stays the format's own: every case is in the format's package, area or screen.

## 98. What the uploads of a local CRAN repository add (CRAN-4, 2026-12-21)

The format with the class `local`: every path classified, the upload by `PUT` with its checks, the credentials and the refusals
(formats/cran.md R-CRAN-001, R-CRAN-002, R-CRAN-003, R-CRAN-006, R-CRAN-007, R-CRAN-010 to R-CRAN-012). Measured on the development
machine (`darwin/arm64`, at a load average of about 15 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Kit and unit, `internal/formats/cran` | `TestR_CRAN_001_Conformance`, the fuzz seed of its routes, `TestR_CRAN_002_Paths`, `TestR_CRAN_002_FileNames`, `TestR_CRAN_006_Challenge`, `TestR_CRAN_007_Sentences` | the kit 0.17 s, the others under 0.01 s each; the package 0.5 s, with race and coverage 3.9 s [V] | package files under 1 KB built in the test | the job `unit tests`: about 1 s [I] |
| Integration, area `cranlocal` | `TestR_CRAN_002_R_CRAN_006_To_R_CRAN_012_ALocalRepository`: one stack, two repositories, the requests as curl sends them | the cases 2.5 s, the package 3.7 s, about 20 s with the build [V] | about forty requests, packages under 1 KB | its shard: about 4 s (`weights.txt`) [I] |
| Integration, area `conventions` | the two kept tables `cran_names` and `cran_directories` in the list | unchanged, 1.3 s [V] | none | none |
| Render | `new-cran-local` (the creation form), in English and German; the docs shot `new-cran` is taken locally | 6 pictures a language [I] | none of its own | a push that changes CRAN's own code and the nightly: about 2 s a language [I] |

No e2e leg is added (CRAN-12 is the format's). With 25 formats the cost stays CRAN's own: every case is in the format's package or area.

## 99. What the leaf of Hex's registry adds (HEX-4, 2026-12-21)

The registry's messages, the signature with one RSA key and the verification through root keys (formats/hex.md R-HEX-004, R-HEX-016).
Measured on the development machine (`darwin/arm64`, at a load average of about 30 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex/registry` | `TestR_HEX_004_*` (five), `TestR_HEX_016_*` (four), the seeds of `FuzzR_HEX_004_Decode` | 0.13 s the case that makes two 2,048-bit RSA keys, every other case at most 0.04 s; the package 0.4 s, with race and coverage 2.1 s [V] | hex.pm's `packages/jason` (2,275 bytes), its key lists, freshness header and RSA key, 4.2 KB; hex_core 0.22.0's payloads and signed repository, 6.7 KB; ECDSA keys made in the test; a 1 MiB file of zeros gzipped to about 1 KB for the byte bound | the job `unit tests`: about 2 s [I] |

No Erlang and no network in a test: hex.pm's files were fetched once and hex_core's escript ran once in the pinned image. No integration
case, no e2e leg and no render. With 25 formats the cost stays Hex's own.

## 100. What the reads of a local CRAN repository add (CRAN-5, 2026-12-21)

The three indexes, `Meta/archive.rds` and `Archive/` rendered from the rows for the caller's view (formats/cran.md R-CRAN-005,
R-CRAN-008, R-CRAN-009). Measured on the development machine (`darwin/arm64`, with other sessions' builds beside it) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran` | `TestR_CRAN_005_ThreeForms` (sources, macOS, an empty directory, latin1, the filter), `TestR_CRAN_009_ArchiveFromRows`, the kit's new content cases | under 0.01 s each; the package 0.38 s, with race and coverage 5.0 s [V] | `testdata/`: five packages of 206 to 258 bytes, three `.rds` of 403 to 1,168 bytes | the job `unit tests`: under 1 s [I] |
| Integration, area `cranlocal` | `TestR_CRAN_005_R_CRAN_008_R_CRAN_009_TheLocalsReads`: the forms byte for byte, `304`, a hidden name, an empty Windows directory, three versions and a delete, a second replica | 1.9 s; the package 6.2 s with the uploads' test [V] | four packages under 1 KB, about 40 requests | its shard: about 2 s (`weights.txt` 4 → 6) [I] |

R itself ran once by hand against a UI instance (R 4.6.2 installing two packages and an archived version); it is no test. No e2e leg is
added (CRAN-12 is the format's). With 25 formats the cost stays CRAN's own.

## 101. What the screen's upload, the removal, the copy and the signature of a CRAN repository add (CRAN-6, 2026-12-21)

The screen's upload, delete, trash restore, copy and move of a local CRAN repository and its package signature (formats/cran.md
R-CRAN-013, R-CRAN-014, R-CRAN-027). Measured on the development machine (`darwin/arm64`, with other sessions' builds beside it) [V]
unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran` | `TestR_CRAN_005_NeedsCompilationDerived`; the kit's check 9 with a delete, a trash and a restore, check 18 with a signed package and the gate's classes, check 31 | the kit 0.25 s, the package 0.50 s [V] | packages under 1 KB built in the test | the job `unit tests`: under 1 s [I] |
| Unit, `internal/signatures/scheme/openpgp` | `TestR_CRAN_027_Signature`: four archives signed by a key made in the test, a changed file, no key, no package, the bound | 0.01 s [V] | packages of a few hundred bytes, one key made in the test | the job `unit tests`: under 0.1 s [I] |
| Unit, `web` | `cran-api.spec.ts`, `cran-upload-dialog.spec.ts`, 8 tests | 0.25 s of tests [V] | packages of a few hundred bytes built in the test | the job `web`: under 1 s [I] |
| Integration, area `cranlocal` | `TestR_CRAN_013_R_CRAN_014_TheScreensUploadDeleteRestoreCopyAndMove`: the screen's upload of each kind, a wrong R version, delete and restore, a delete for good, a copy, a refused copy, a move | its subtests 1.0 s, the test 5.7 s as the area's first, which starts the stack; the area 8.5 s, was 6.2 s [V] | eleven packages under 1 KB, about 35 requests | its shard: about 3 s (`weights.txt` 6 → 9) [I] |
| Render, `repository-cran-upload` | the page and the dialog in six states, as the power user | 10.2 s for both schemes and three widths [V] | the seed's two packages of about 400 bytes | no leg of a push but CRAN's own; the nightly's pass [I] |

No e2e leg is added (CRAN-12 is the format's). With 25 formats the cost stays CRAN's own.

## 102. What the rule leaves of VS Code extensions add (VSX-1, 2026-12-21)

The leaves of extension IDs, versions, target platforms and the gallery query (formats/vsx.md R-VSX-003, R-VSX-007, R-VSX-009). Measured
on the development machine (`darwin/arm64`, beside other sessions' runs at a load average of about 30 to 40) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx/{names,version,platform,query}` | ten tests `TestR_VSX_003_*`, `TestR_VSX_007_*`, `TestR_VSX_009_*` | under 5 ms each; each package 0.19 to 0.20 s, most of it the test binary's start [V] | four captured query bodies of 235 bytes; the bound cases build bodies of up to 64 KiB in memory | the job `unit tests`: nothing measurable [I] |

No integration area, render or e2e leg is added. With 25 formats the cost stays the same: the tests are the format's own leaves.

## 103. What the readers of a `.vsix` and its signature add (VSX-2, 2026-12-21)

The two members of a `.vsix` read as written, their disagreements, and Open VSX's `.sigzip` with the streaming Ed25519 check
(formats/vsx.md R-VSX-014, R-VSX-015). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless
marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx/vsix` | `TestR_VSX_014_*` (six), the seeds of `FuzzR_VSX_014_Read` | each under 0.01 s; the package with race and coverage 1.3 s [V] | two `.vsix` files vsce packaged, 3,529 bytes; `.vsix` files under 2 KB built in the test; the bounds by declared sizes, nothing inflated | the job `unit tests`: about 1 s [I] |
| Unit, `internal/formats/vsx/sigzip` | `TestR_VSX_015_*` (six), the seeds of `FuzzR_VSX_015_Read` | each under 0.01 s, the comparison with `crypto/ed25519` 0.01 s; the package with race and coverage 1.4 s [V] | keys generated in the test; open-vsx.org's `.sigzip` and key, 1,089 bytes; messages up to 4 KiB | the job `unit tests`: about 1 s [I] |

No client runs in a test: vsce packaged the fixtures once, and the check of a real open-vsx.org signature ran once (the packages'
`testdata/README.md`). No integration case, no e2e leg and no render. With 25 formats the cost stays the format's own.

## 104. What the class remote of VS Code extensions adds (VSX-3, 2026-12-21)

The format `vsx` with the class remote: every route, a remote's documents and fills with the identity, the `.sha256` and the signature
checked, Bearer and anonymous reads (formats/vsx.md R-VSX-001, R-VSX-002, R-VSX-006, R-VSX-011 to R-VSX-016). Measured on the development
machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/vsx` | `TestR_VSX_001_Conformance` (the kit for the class remote), fourteen other `TestR_VSX_*` and `TestR_REPO_065_WhatAProbeOfVSXIs` against the in-memory twin, the seeds of `FuzzR_ARCH_028_Match` | the kit 0.23 s, each other test under 0.01 s; the package 0.6 s, with race and coverage 6.6 s [V] | `.vsix` files of a few hundred bytes and keys built by `vsxtest`; open-vsx.org's extension document and a page of versions, 7,088 bytes | the job `unit tests`: about 6 s [I] |
| Unit, `test/vsxstub` | `TestTheStubAnswersAsOpenVSX` | under 0.01 s [V] | two versions of the stub | under 1 s [I] |
| Integration, `test/integration/vsxremote` | `TestR_VSX_002_And_R_VSX_011_*`, `TestR_VSX_006_*`, `TestR_VSX_012_To_R_VSX_016_*` (six cases), `TestR_VSX_014_And_R_VSX_015_*` (four cases) | the package 6.7 s and 8.8 s in two runs on the shared stack, of which 2.2 s and 4.3 s start the stack in process [V] | the counting stub: eight extensions, one of two versions and a target platform, one unsigned, four made to fail a check; `.vsix` files of a few hundred bytes; no request to open-vsx.org | the job `integration`: about 9 s [I] |
| Integration, `test/integration/conventions` | the purge's list gains `vsx_extensions` and `vsx_files` | unchanged, 3.6 s [V] | none | 0 |
| Renders | the screen `new-vsx-remote` in the format's budget of [selection.ts](../../web/e2e/renders/selection.ts) | 12 pictures a locale [V]; seconds not measured | the creation form, no data | a render run that selects the format: about 10 s [I] |

No e2e leg and no client image: the editors' gallery is VSX-4's, and the e2e set is VSX-10's. `.github/scripts/e2e-legs.sh` lists `vsx` as
a format without a leg, so a change below `internal/formats/vsx/` starts no format's leg. With 25 formats the cost stays the format's own.

## 105. What the gallery of VS Code extensions adds (VSX-4, 2026-12-21)

The gallery's query, `latest`, `item`, the assets, `unpkg` and the identifiers (formats/vsx.md R-VSX-007 to R-VSX-009). Measured on the
development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | seven `TestR_VSX_007_*`, `TestR_VSX_008_*`, `TestR_VSX_009_*` against the in-memory twin; the kit gains eight content cases and the held-version fixture | each under 0.01 s, the kit 0.23 s to 0.29 s; the package 0.6 s, with race and coverage 8.0 s (6.6 s before) [V] | `.vsix` files of a few hundred bytes from `vsxtest`; JSON pages built in the test | the job `unit tests`: about 1.4 s [I] |
| Integration, `test/integration/vsxremote` | `TestR_VSX_007_And_R_VSX_008_*` (six cases), `TestR_VSX_009_*` | 2.6 s and 0.6 s, the package 10.2 s [V] | the counting stub: four versions of two extensions and one more in its own stack, a README of 8 bytes and an icon of 16; no request to open-vsx.org | the job `integration`: about 3.3 s [I] |

The editor ran once and is no test: code-server 4.151.0 installed, pinned and searched an extension against a stack of its own (the
gallery's section of [vsx.md](vsx.md)). No e2e leg, no client image, no render. With 25 formats the cost stays the format's own.

## 106. What Open VSX's read API of VS Code extensions adds (VSX-5, 2026-12-21)

The extension's documents, the REST queries and search, a version's documents below `file/`, `api/version` and VS Code's form of
`latest` (formats/vsx.md R-VSX-010, R-VSX-008, Q-VSX-55 to Q-VSX-59). Measured on the development machine (`darwin/arm64`, beside other
sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | six `TestR_VSX_010_*` and `TestR_VSX_008_VSCodesFormOfTheLatestPathAnswersAsTheGallerys` against the in-memory twin; the kit gains 15 content cases, three documents and a listing of the delivery fixture, the same three in the held case | each under 0.01 s, the kit 0.47 s (0.23 s to 0.29 s before); the package 0.7 s, with race and coverage 11.9 s (8.0 s in §105, a run beside other sessions) [V] | `.vsix` files of a few hundred bytes from `vsxtest`; the rows of three versions built in the test | the job `unit tests`: about 1 s [I] |
| Integration, `test/integration/vsxremote` | `TestR_VSX_010_TheRESTAPIAnswersAsTheiaAndOvsxAsk` (four cases); `TestR_VSX_002_And_R_VSX_011_*` asks four refusals in place of three `404`s | 2.6 s and 3.5 s in two runs, of which about 1 s starts the stack in process; the package 15.6 s [V] | the counting stub: three versions of one extension, a README of 8 bytes; a remote of a repository of the same stack through an `httptest` forwarder; no request to open-vsx.org | the job `integration`: about 3 s [I] |

ovsx ran once and is no test: ovsx 1.5.0 in the pinned image `E2E_CLIENTS_NODE_IMAGE` fetched the newest version, a pinned one and one
target platform against a stack of its own, each `.vsix` byte-equal to the stub's (the section of [vsx.md](vsx.md) on Open VSX's read API).
No e2e leg, no client image, no render. With 25 formats the cost stays the format's own.

## 107. What the class remote of a CRAN repository adds (CRAN-7, 2026-12-21)

The remote's documents, files, `archive.rds`, catalogue and restore purger (formats/cran.md R-CRAN-015 to R-CRAN-019). Measured on the
development machine (`darwin/arm64`, with other sessions' builds beside it) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran` | `TestR_CRAN_016_ServedIndex`, `TestR_CRAN_019_SearchNamesTheSpelledNameFirst`, `TestR_REPO_065_WhatAProbeOfCRANIs`; the kit's checks 4, 22, 23, 24, 28 and 30 on the remote | the kit 0.50 s, was 0.25 s; the new tests under 0.01 s; the package 0.77 to 0.85 s, was 0.50 s [V] | `testdata/cran-packages-excerpt`, 11,661 bytes; an index and files of a few hundred bytes built in the test | the job `unit tests`: under 1 s [I] |
| Unit, `test/cranstub` | `TestR_CRAN_015_TheCountingStubServesARepository` | 0.01 s [V] | two names, files under 1 KB | the job `unit tests`: under 0.3 s [I] |
| Unit, `internal/proxy` | `TestVerify` gains two MD5 cases | under 0.01 s [V] | a few bytes | none measurable |
| Integration, area `cranremote` (new) | `TestR_CRAN_015_ARemoteServesAnUpstreamRepository`: 13 subtests from the three forms of one fetch to the purge | the test 4.5 s, the area 5.2 to 5.8 s with the stack's start [V] | the counting stub: two names, one archived version, one binary, files under 1 KB | its shard: about 5 s (`weights.txt` `cranremote 5`, from the local run until `weights.sh` reads CI) [I] |
| Render, `new-cran-remote`, `repository-cran-upstream` | the creation form with its presets, Bioconductor pressed and the test in stages; the tab **Upstream** with the search, a lookup of 57 versions and a name not found, answered in the browser | about 20 s for both schemes and three widths [I, from the pass's 3.3 min for 102 renders] | the seed's remote `cran-cloud`, which fetches nothing | no leg of a push but CRAN's own; the nightly's pass [I] |

No e2e leg is added. The proof against CRAN itself (R 4.6.2 in `r-base`, `available.packages()` and `install.packages("here")` through a
remote of `https://cloud.r-project.org/`) was run once and written down in formats/cran.md H-4425 and Q-CRAN-67; it is no test. With 25
formats the cost stays CRAN's own.

## 108. What a CRAN version's facts, dependencies, advisories and exposure add (CRAN-10, 2026-12-21)

The view data, the dependencies, the ranges, the release lines, OSV's `CRAN` and an endpoint's exposure of a CRAN repository
(formats/cran.md R-CRAN-025, R-CRAN-026). Measured on the development machine (`darwin/arm64`, with other sessions' builds beside it)
[V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Kit and unit, `internal/formats/cran` | the kit's ranges, lines and exposure in `TestR_CRAN_001_Conformance`; `TestR_CRAN_025_AVersionsFactsAreItsDescriptionAndItsFiles`; `TestR_CRAN_025_TheAdvisoriesNameThePackageAsWrittenInRsOrder` over the 14 records | the kit 0.25 s as before, the others under 0.01 s; the package 0.50 s [V] | `testdata/osv/all.zip`, 11,944 bytes; packages under 1 KB built in the test | the job `unit tests`: under 0.1 s [I] |
| Unit, `cran/version`, `formatdata/cran`, `vuln/advisory` | `TestR_CRAN_025_Ranges`, `TestR_CRAN_025_Uses`, `TestR_CRAN_025_TheDependenciesAreThePackagesOfTheFiveFields`, the `RSEC-` case of `TestR_VULN_003_SourceOf` | under 0.01 s each [V] | DESCRIPTION fields of a few lines | none measurable |
| Unit, `web` | the R Consortium's source in `grade-details.spec.ts`, `RSEC-` in `security-dashboard.spec.ts` | under 0.1 s [I] | none | none measurable |
| Integration, area `cranlocal` | `TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint`: `RSEC-2023-0` from the test source, the version page, the search, dependents, an endpoint's range on a second replica | 1.6 s; the area 9.6 s, was 8.5 s [V] | four packages under 1 KB, about 25 requests | its shard: about 1 s (`weights.txt` 9 → 10) [I] |
| Integration, area `vulnsync` | `CRAN/all.zip` among the archives the test source serves and imports | unchanged within noise; the area 172 s [V] | one record of about 1 KB | none measurable |

No e2e leg and no screen of the render pass are added (CRAN-12 is the format's leg, CRAN-11 its screens; the version page, the grade's
sources and the cleanup editor were rendered once by hand). With 25 formats the cost stays CRAN's own: one archive of one record in the
shared test source, every other case in the format's package or area.

## 109. What the class virtual of a CRAN repository adds (CRAN-9, 2026-12-21)

The virtual's merge per name, its files and its uploads to the deploy target (formats/cran.md R-CRAN-020, R-CRAN-021). Measured on the
development machine (`darwin/arm64`, with other sessions' builds beside it) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran` | `TestR_CRAN_020_TheMergeTakesEachNameFromOneMember`: four members' parts, a claim, a hidden name, `archive.rds` | under 0.01 s; the kit 0.50 s, as before; the package 0.76 to 0.86 s [V] | entries built in the test, no files | the job `unit tests`: none measurable [I] |
| Integration, area `cranvirtual` (new) | `TestR_CRAN_020_AVirtualRepositoryMergesItsMembers`: 9 subtests from the uploads through the virtual to the virtual without a deploy target | the test 2.5 s, the area 3.6 to 6.0 s with the stack's start [V] | the counting stub: five names, one archived version; three uploads; files under 1 KB | its shard: about 4 s (`weights.txt` `cranvirtual 4`, from the local run until `weights.sh` reads CI) [I] |
| Render, `new-cran-virtual` (new) | the creation form with the members and the deploy target, as the administrator, in English and German | 8.6 s for both schemes and three widths in English, as `new-cran-local` takes (8.4 s) [V]; German in the locale's pass [I] | the seed's `cran-local` and `cran-cloud` | no leg of a push but CRAN's own; the nightly's pass [I] |

No e2e leg is added. The proof with R (R 4.6.2 in `r-base`, `install.packages("acmegreet")` through a virtual over a local that holds it
and a remote of the counting stub that holds the `acmetool` it imports) was run once and is written down in formats/cran.md R-CRAN-020;
it is no test. With 25 formats the cost stays CRAN's own.

## 110. What the connection test, the shadowing check and the mirror of a CRAN remote add (CRAN-8, 2026-12-21)

The format's own stages of the upstream test, the hints, the shadowing check with its job and the mirror (formats/cran.md R-CRAN-019,
architecture.md Q-ARCH-1462). Measured on the development machine (`darwin/arm64`, with other sessions' builds beside it) [V] unless
marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran` | six `TestR_CRAN_019_*` tests: the hints, the stages index and file, the registration, the shadowing check, the mirror's names and plan | 0.04 s together, of which the file bound 0.03 s [V] | indexes of a few entries and files of a few hundred bytes built in the test; 64 MiB of zeros hashed in chunks of 1 MiB, where the bound is what is tested | the job `unit tests`: under 0.1 s [I] |
| Unit, `internal/proxy/upstream` | `TestR_REPO_024_AFormatsOwnStagesFollowTheProbe`: the stages in order, the carry, a fetch through a redirect, the fallback path, a failing stage with its exchange, a body past the bound | 0.04 s [V] | a test format's answers of a few KiB, one of 64 KiB and more | none measurable |
| Unit, `test/cranstub` | the second host name in the existing test | unchanged | — | none |
| Integration, area `cranremote` | four subtests in `TestR_CRAN_015_…`: a mirror pass, the shadowing check with the job's fill, two connection tests, a file a redirect serves from a second host | 0.32 s of subtests; the area 5.0 s with the stack's start [V] | four more roots of the stub, one or two packages under 1 KB each | the leg of `integration (shard …)` that holds `cranremote`: about 0.5 s [I] |
| Render, `new-cran-remote` | two more states: the test failing at the package file, and failing Format with the hint | 10.8 s for both schemes and three widths, was about 7 s [I] | answered in the browser | no leg of a push but CRAN's own; the nightly's pass [I] |

No e2e leg is added. With 25 formats the cost stays CRAN's own: a format's stages run only in its own tests.

## 111. What the curation of VS Code extensions adds (VSX-7, 2026-12-21)

The minimum release age, the control manifest, the packs' decisions and the asset route split in two (formats/vsx.md R-VSX-021 to
R-VSX-023, Q-VSX-60 to Q-VSX-64). Measured on the development machine (`darwin/arm64`, beside other sessions' runs and this package's
renders) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | `TestR_VSX_022_TheReleaseAgeHoldsBackAYoungVersionAtAFixedClock` (nine cases at a fixed clock, seven settings), `TestR_VSX_022_AYoungVersionIsNotListedNotFetchedAndAnswers404` (two hosts), `TestR_VSX_023_TheManifestOfThreeRules`, `TestR_VSX_023_TheControlRouteAnswersTheManifestOfTheRemotesRules`; the kit gains four content cases (the control manifest, a document asset, a web resource, an `unpkg` member) and loses three `NoContent` entries | each under 0.01 s, the kit 0.51 s (0.47 s in §106); the package 0.9 s, with race and coverage 13.3 s (11.9 s in §106) [V] | `.vsix` files of a few hundred bytes from `vsxtest`; rule sets of three to six rules | the job `unit tests`: about 1.5 s [I] |
| Unit, `internal/remotecuration/rules` | `TestR_CUR_001_TheSetListsTheRulesThatBlockANameWhole` | under 0.01 s [V] | seven rules | none measurable |
| Integration, `test/integration/vsxremote` | `TestR_VSX_021_To_R_VSX_023_TheRemotesRulesAndReleaseAgeDecideWhatAnEditorGets` (four cases); the area's stack gains a remote and a user | 1.07 s, of which the four cases 0.49 s, the rest the stack and its replica; 4.8 s to 7.4 s in runs beside this package's renders; the package 16.3 s (15.6 s in §106) [V] | the counting stub: six versions of five extensions, a few hundred bytes each; two rules seeded, one written through the API; no request to open-vsx.org | the job `integration`: about 1 s [I] |

No editor ran: the control manifest's effect in VSCodium and code-server is their documentation's [V-doc], not a run. No e2e leg, no
client image. One render screen, `repository-settings-vsx-remote` (admin, both schemes, three widths, English and German; 15.8 s in the English
pass [V]), and one seeded remote; the 99 docs shots the change reached were compared and none changed [V]. With 25 formats the cost stays the format's own.

## 112. What the signatures and advisories of VS Code extensions add (VSX-6, 2026-12-21)

The store's check of `openvsx-ed25519`, OSV's `VSCode` and the malware gate's answers (formats/vsx.md R-VSX-015, R-VSX-019, R-VSX-020).
Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | two `TestR_VSX_019_*`: four real records of OSV decoded with the adapter, both spellings, the fold, the versions; the adapter's edges | each under 0.01 s; the package 1.4 s (0.7 s in §106, a run beside other sessions) [V] | four records of OSV's `VSCode`, 0.8 to 2.2 KB, in `testdata/osv` | the job `unit tests`: well under 1 s [I] |
| Unit, `internal/signatures/scheme/openvsx` | `TestR_SIG_006_OpenVSXSignatureIsCheckedOverTheWholeVsix`, ten cases through the dispatch | under 0.01 s, the package 0.5 s [V] | `.vsix` files of a few hundred bytes and two keys from `vsxtest` | about 0.5 s [I] |
| Unit, `test/osvstub` | two records more in the default fixture | unchanged, 2.7 s [V] | two records of under 1 KB | none |
| Integration, `test/integration/vsxremote` | `TestR_VSX_019_AMaliciousRecordRefusesAVersionBeforeItIsFetched` (two cases and the asset), `TestR_VSX_020_AVsixWithMalwareInOneMemberIsRefusedOnceScanned` (a web replica, the malware scanner in process with the fake `clamd`, a worker), a case of `TestR_VSX_012_To_R_VSX_016_*` that waits for the signature's verdict | 3.2 s to 5.5 s, 2.0 s to 3.9 s and 0.1 s in several runs, each with its stack's start; the package 16.9 s (15.6 s in §106) before the asset and web-resource requests were added, 37.8 s after, in a run beside other sessions' where the earlier tests took longer too (`TestR_VSX_010_*` 12.2 s) [V] | `test/osvstub`'s names in two rows of each table; one `.vsix` of about 1.3 KB; no request to open-vsx.org or osv.dev | the job `integration`: about 6 s to 9 s [I] |
| Integration, `test/integration/signatures` | a case of `TestR_SIG_006_ARemotesUpstreamKeysCheckOnlyItsOwnPackagesSignatures` | the test 2.9 s with its stack [V] | two `.vsix` of under 1 KB | under 0.5 s [I] |
| Integration, `test/integration/vulnsync` | `TestR_VULN_003_*` asks the stub's `VSCode` archive and reads its two entries | the test 16.7 s, as before within noise [V] | two records of under 1 KB | none measurable |

The fake `clamd` now reads the members of a zip, as ClamAV does: every malware case of every format pays a `zip.NewReader` on a zip it is
handed, microseconds for the tests' archives. The render `files-vsx-signatures` joins the renders: the stored `.vsix`'s section
**Signatures** in three states, 8.7 s as plain in one pass [V] (a stub of a registry in the seed, two `.vsix` of about 1.2 KB). No e2e
leg, no client image. With 25 formats the cost stays the format's own.

## 113. What the client setup and the package pages of CRAN add (CRAN-11, 2026-12-21)

The snippets of R, renv and pak for the three classes and a public repository, the guide with its CI lines, the facts of a version's page
and the marks Current and Archived (formats/cran.md R-CRAN-023, R-CRAN-024, Q-CRAN-90, Q-CRAN-91). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit and kit, `internal/formats/cran` | `TestR_CRAN_023_Snippets`, `TestR_CRAN_023_TheGuideGivesACIJobItsLines`; the kit's check 8 now runs for CRAN's setup and guide | each under 0.01 s, the package 0.93 s [V] | templates only | the job `unit tests`: nothing measurable [I] |
| Web unit | three tests of `The facts of an R package version`; `clients.spec.ts` and `guides.spec.ts` gain CRAN's captions and titles | the file under 0.01 s of tests [V] | one metadata object of a few hundred bytes | nothing measurable [I] |
| Render | CRAN's budget grows from 3 to 10 pairs: `setup-cran-local`, `setup-cran-virtual`, `repository-cran-upload`, `package-cran-versions`, `package-version-cran`, `package-version-cran-details`, `cleanup-editor-cran`; `setup-cran-pak` and `package-version-cran-advisories` render on a change of CRAN's code and every night. The seed adds two repositories, 14 package files under 1.2 KB and OSV's CRAN archive (11,944 bytes), graded in the sync the seed already waits for | the seven added screens 32.6 s a language, the two others 9.7 s [V] | packages under 1.2 KB | a push that changes CRAN's own code: about 33 s a language [I] |
| Docs shot | `setup-cran` for the manual's format page; `advisory-sources` taken again for its row OSV CRAN | 2.8 s [V] | — | the shots a change reaches, as before |

No e2e leg is added. With 25 formats the cost stays CRAN's own: every case is in the format's package, its spec file or its screens.

## 114. What the leaf of Hex's names, versions and requirements adds (HEX-3, 2026-12-21)

hex.pm's name rules, Elixir's `Version` and `Version.Requirement` (formats/hex.md R-HEX-003). Measured on the development machine
(`darwin/arm64`, at a load average of about 20 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex/hexver` | `TestR_HEX_003_*` (six), the seeds of `FuzzR_HEX_003_ParseRequirement` | each under 0.01 s; the package 0.09 s, with race and coverage 1.2 s [V] | 305 cases ported from Elixir 1.20.5's `version_test.exs` and beyond, with Elixir's verdicts, 19 KB | the job `unit tests`: under 1 s [I] |

No Elixir runs in a test: `testdata/elixir.exs` wrote the verdicts once in the pinned image. No integration case, no e2e leg and no
render. With 25 formats the cost stays Hex's own.

## 115. What the leaf of the Hex package tarball adds (HEX-5, 2026-12-21)

The tarball's members, both checksums, the fields of `metadata.config` and the README of `contents.tar.gz` (formats/hex.md R-HEX-005).
Measured on the development machine (`darwin/arm64`, at a load average of about 29 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex/tarball` | `TestR_HEX_005_*` (seven), the seeds of `FuzzR_HEX_005_Read` | each under 0.01 s; the package 0.11 s, with race and coverage 1.4 s [V] | hex.pm's `jason-1.4.4.tar`, 26 KB; the other tarballs built in the test, a few hundred bytes each, the ratio's 1 MiB of zeros packed into about 1 KiB | the job `unit tests`: under 2 s [I] |

The `erlterm` test gained one assertion (`ErrTooDeep`), no case. No integration case, no e2e leg and no render. With 25 formats the
cost stays Hex's own.

## 116. What the signing key of a remote adds (HEX-1, 2026-12-21)

A remote of a format that declares `SigningKeys.Remotes` gets its key (R-REPO-080, formats/hex.md R-HEX-006, Q-HEX-4). Measured on the
development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repokeys` | `TestR_HEX_006_ARemoteOfADeclaringFormatGetsItsKeyAndAnyOtherRemoteNone`, over the fake kind and the in-memory row store | 0.01 s [V] | none | none measurable |
| Unit, `internal/formats` | `TestR_HEX_006_RegisterTakesKeysForRemotesOnlyOfAFormatWithTheClassRemote`, four cases | 0.01 s [V] | none | none measurable |
| Web unit, `repository-detail.spec.ts` | `R-HEX-006 R-UI-290 a remote of a format that declares keys for its remotes …` | 0.43 s [V] | the fakes' Debian descriptor with `remotes` | the job `web`: under 0.5 s [I] |

No integration case and no render is added: no format declares `Remotes` before Hex, and the area `repokeys` holds unchanged that a
Debian remote answers `not_applicable` (18.8 s, as before [V]). No e2e leg. With 25 formats the cost stays constant.

## 117. What an offline CRAN remote beside an upload and the remote's version in the renders add (CRAN-FIX, 2026-12-21)

The shadowing check of an offline remote (`NameQuery.Offline`, architecture.md Q-ARCH-1470; formats/cran.md Q-CRAN-77, H-4591) and a
version the remote of CRAN's cloud mirror holds on the package page (R-CRAN-024). Measured on the development machine (`darwin/arm64`,
beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran` | `TestR_CRAN_019_AnOfflineRemoteServesOnlyWhatItStores`: offline with and without a stored name, online with an upstream that fails | under 0.01 s [V] | an index of one entry | none measurable |
| Unit, `internal/formats/helm`, `internal/formathost` | an offline case in `TestR_HELM_015_TheShadowingCheckReadsTheIndexRows`; `TestR_REPO_048_TheQuestionSaysWhetherTheRemoteIsOffline` | each under 0.01 s [V] | none | none measurable |
| Integration, area `cranremote` | one subtest in `TestR_CRAN_015_…`: a deployer's first upload beside an offline remote that stores no index | 0.08 s; the area 5.5 s with the stack's start [V] | one more root of the stub and one package under 1 KB; no request upstream | under 0.1 s [I] |
| Render | `package-cran-cached` joins CRAN's budget (10 to 11 pairs); the seed fills the remote once through a local of the profile (one package of 594 bytes) and puts `cran-cloud` into the virtual | 2.1 s a language [V] | one package under 1 KB | a push that changes CRAN's own code: about 2 s a language [I] |

No e2e leg is added. With 25 formats the cost stays CRAN's own: the platform's part is one field of the question, tested once.

## 118. What one sentence for a failed download in every place adds (DL-WHY-9, 2026-12-21)

The bound's closed key, the failure the version's row and the panel answer, the bulk's stages, the host the tab **Upstream** withholds,
the preview's declared 504 and the German list's room ([remote-curation.md](../spec/remote-curation.md) Q-CUR-330 to Q-CUR-334,
[api-and-ui.md](../spec/api-and-ui.md) Q-UI-2505, Q-UI-2506). Measured on the development machine (`darwin/arm64`, with other sessions'
builds beside it) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/errs` | `TestR_CUR_034_EveryBoundNamesAKeyOfTheList`: every `WithBound` of the tree names a key of the list, every key is used, its words are set | 0.2 to 0.8 s, by the machine's load [V] | the Go files of the tree, parsed | the job `unit tests`: under 1 s [I] |
| Unit, `internal/remotecuration` | `TestR_CUR_034_QuadersSentenceNamesTheBoundByItsKey` | under 0.01 s [V] | one failure | none measurable |
| Unit, `internal/api/v1` | `TestR_CUR_034_TheBoundKeysOfTheAPIAreTheCodes`, the host of an internal upstream in `TestR_CUR_009_…`, the version's row against the list in `TestR_CUR_036_TheDetailsGoToTheirReaders`, the preview's 504 in `TestR_CUR_036_APreviewThat…`, the panel's failure and waiting line in `TestR_OPS_052_…` | under 0.05 s together; the 504's subtest 1.5 s alone, where it reads the API document first, none in the package's run that has read it [V] | failures and rows built in the test | none measurable |
| Vitest, `web/` | the bound's words per key in English and German, the panel's and the version row's sentence from one failure, the bulk's stages, "the upstream" without a host | milliseconds; `make web-test` 68 s as before [V] | fixtures of one failure each | none measurable |
| Integration, area `mirrorapi` | the existing test with the bound's key | unchanged | — | none |
| Render, `repository-oci-upstream-unknown-host` | new screen: the tab **Upstream** of an internal upstream as an administrator and as a Reader | about 4 s per kind, both schemes and three widths [V] | answered in the browser | the render legs of a change under `web/`: about 8 s [I] |
| Render, `remote-downloads-failed` | the bulk's stages, in the existing states | 26 to 29 s per kind, as before [V] | answered in the browser | none |

No e2e leg is added. With 25 formats nothing grows: the bound's keys are one list, tested once, whatever format names them.

## 119. What a file whose every stored copy is damaged adds (BLOB-WHY, 2026-12-21)

The answer of a file without a readable copy, the remote's fetch again and the count of the read (storage.md Q-STOR-846 to Q-STOR-848,
repositories-and-proxy.md Q-REPO-701). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless
marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/items` | `TestR_STOR_055_AFileWithoutAReadableCopySaysWhy` (both answers, the cause, the request ID) | under 0.01 s [V] | none | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_025_ALostItemsAnswerSaysWhyWhoseAndTheRequestID` (three cases); `lost_test.go` follows the new answers | under 0.01 s [V] | none | none measurable |
| Unit, `internal/formats/oci` | `TestR_STOR_055_ALayerWithoutAReadableCopyIsTheRegistrysError` | under 0.01 s [V] | none | none measurable |
| Unit, `internal/blob` | a case of `TestR_STOR_110_TheStoreCountsWhatItAbsorbed`: two damaged copies, `ErrCorrupt`, both marked, the count | under 0.01 s [V] | two objects of 1 KiB in memory | none measurable |
| Unit, `internal/errs` | a case of the forward's table (`bastion_test.go`) | under 0.01 s [V] | none | none measurable |
| Unit, the format kit's check 17 | the same two lost cases per format, each answer now compared with the format's declared error shape and the sentence; `TestR_STOR_055_KitCheck17SaysWhyAStoredFileCannotBeRead` (the defect `HidesLostReason`) | 0.08 s for the new test [V]; no request more per format | the kit's fixtures | none measurable |
| Integration, `test/integration/npm` | `TestR_STOR_055_ALocalFileWhoseEveryCopyIsDamagedSaysWhyWithTheRequestID` (two cases, two replicas), `TestR_REPO_025_ARemoteFileWhoseEveryCopyIsDamagedIsFetchedAgain` (two cases) | 1.69 s and 1.54 s with their stacks, the cases 0.17 s to 0.28 s; the package 185.5 s in a run of four areas [V] | one tarball of 185 bytes per local case, the stub's package of two versions; one object rewritten per case | the job `integration`: about 3 s [I] |

No e2e leg, no client image, no render: no screen changed. The integration cases run in the npm area alone: what a format does
differently is its error shape, which the kit's check 17 holds for every format in process. With 25 formats the cost stays the same.

## 120. What the check of a small file, the web's sentence and a background refetch's cause add (BLOB-WHY-2, 2026-12-21)

A file no larger than the hold-back checked before its first byte, the answers built in one place, the cause of a background refetch
(storage.md Q-STOR-232 amended, Q-STOR-849; repositories-and-proxy.md Q-REPO-702; api-and-ui.md Q-UI-2510). Measured on the development
machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob` | `TestR_STOR_013_AFileNoLargerThanTheHoldBackIsCheckedBeforeItsFirstByte` (four cases: one copy swapped, both, the memory charged, an encrypted copy); two cases of `connections_test.go` and `download_test.go` follow the new behaviour | 0.02 s [V] | objects of 1 KiB in memory | none measurable |
| Unit, `internal/errs` | `TestR_STOR_055_TheAnswersOfAFileWithoutAReadableCopyAreBuiltOnce` | under 0.01 s [V] | none | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_025_ABackgroundRefetchAndTheBackoffSayWhy` (the cause per damage, the backoff's request ID) | under 0.01 s [V] | none | none measurable |
| Unit, `internal/api/v1` | a case of `TestR_CUR_036_TheDetailsGoToTheirReaders`: the cause kept for a reader without the addresses | under 0.01 s [V] | none | none measurable |
| Unit, web (vitest) | a case of `problem-messages.spec.ts` (`blob_unreadable`), a describe of `timeline.spec.ts` (`reasonWord`) | 7 ms and 171 ms for the two files [V] | none | none measurable |
| Integration, `test/integration/npm` | the local case of `TestR_STOR_055_ALocalFileWhoseEveryCopyIsDamagedSaysWhyWithTheRequestID` now answers on the first read; a case of `TestR_REPO_025_ARemoteFileWhoseEveryCopyIsDamagedIsFetchedAgain` (a copy of its length fetched again in the same request) | the cases 0.15 s and 0.07 s, the tests 4.53 s and 1.38 s with their stacks, the package 7.2 s with `-run` [V] | one tarball of 185 bytes per case | the job `integration`: under 1 s [I] |
| Render | the state `import-unreadable` of the vulnerability settings' walk; the storage walk's rows changed in place | about 2 s per run of `make ui-renders` for the new state [I] | answers in the browser | the `ui-layout` part that holds the screen: about 2 s for the admin's and the auditor's walk each [I] |

No e2e leg, no client image. The new integration case runs in the npm area alone: what every format does with a damaged copy is the
blob store's and the kit's check 17. With 25 formats the cost stays the same.

## 121. What the connection test, the catalogue and the mirror of VS Code extensions add (VSX-8, 2026-12-21)

The connection test's two stages and four hints, the catalogue's search and lookup, the mirror by IDs and patterns, and the re-check
of a signature that read No key once its key is stored (formats/vsx.md R-VSX-015, R-VSX-017, R-VSX-018).
Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | four `TestR_VSX_017_*` (the stages, the hints, the facts), three `TestR_VSX_018_*` (the search's exact ID and sizes, the mirror's names, the plan), `TestR_VSX_015_AKeyTheRemoteStoresRequeuesItsSignatures`; the kit's catalogue check now answers a search | each under 0.01 s; the kit's `Conformance` 0.64 s; the package 1.0 s (1.4 s in §112, a run beside other sessions) [V] | canned JSON documents of under 1 KB; no `.vsix` | the job `unit tests`: well under 1 s [I] |
| Unit, `internal/signatures/store` | `TestR_VSX_015_AKeyStoredLaterWakesTheCheckOfItsSignatures` | under 0.01 s, the package 0.6 s [V] | none | none measurable |
| Integration, `test/integration/vsxremote` | three cases of `TestR_VSX_012_To_R_VSX_016_*` (the connection test, a search with paging and a lookup, a mirror pass of a literal ID and a pattern), a case of `TestR_VSX_014_And_R_VSX_015_*` (a key served later, the signature checked again) | 0.01 s, 0.08 s, 0.59 s and 0.26 s; the test 2.2 s and the package 16.8 s with their stacks (16.9 s in §112) [V] | two stub registries in the seed, five extensions, three `.vsix` of about 1.3 KB stored by the pass; no request to open-vsx.org | the job `integration`: about 1 s [I] |

The mirror pass is the only case that stores files: three, the newest version of each platform of two extensions. The render
`new-vsx-remote` gains two pictures, the test passed and failed at the stage registry, answered by the route: the screen 7.2 s in English
and 7.7 s in German in one pass each [V], its time before not measured. No e2e leg, no client image. With 25 formats the cost stays the
format's own.

## 122. What the CRAN format's e2e leg adds (CRAN-12, 2026-12-21)

The format's leg with one client image (R 4.6.2 of the official `r-base` image with renv 1.3.1, remotes 2.5.0 and pak 0.11.2), the CRAN
test upstream in the cluster and the nightly's `format-cran` (formats/cran.md R-CRAN-022, R-CRAN-028; Q-CRAN-95, Q-CRAN-96). Measured on
the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside other sessions' runs at a load average
of 23 to 25) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/cranstub` | `TestR_CRAN_028_TheE2EStubServesItsPackageOnAnyHost`: the e2e stub's file and index entry under its Service's name | the package 0.24 s [V] | one source package of a few hundred bytes | none measurable |
| Unit, `internal/formats/cran` | `TestR_CRAN_023_Snippets` holds the address without its trailing slash and pak's metadata address with it | unchanged, under 0.01 s [V] | strings only | none |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats` and out of the formats without a leg; push cases (CRAN's stub, e2e test, client and manifests, and its files of the shared packages start `cran`; shared code CRAN's package calls and a word that only holds `cran` start npm's leg alone, no CRAN leg), a pin case (pak's pin starts `cran`) and one screens case; its job and its minutes in the lanes | the package 25.2 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| Integration, unchanged | the areas `cranlocal`, `cranremote`, `cranvirtual` | as sections 98, 100, 101, 107, 109 and 110 | as there | nothing: no case is added |
| e2e, set `cran` | `TestR_CRAN_022_CRANClients` (the pins' releases, the edge with its certificate, the `401`, no host outside), `TestR_CRAN_022_CRANCases` (case 1 R's install and a revoked token, case 2 remotes' archived version and renv's lockfile and restore, case 3 pak's install and `304`) | go test 39.7 s: 6.0 s and 33.1 s (case 1 4.5 s, case 2 11.4 s, case 3 15.3 s, the rest the installation) [V] | two source packages of one R function, a few hundred bytes each, two versions of one; the stub's one | no other leg: `e2e (cran)` starts only on a change of the format's own files or of its pins (`e2e-legs.sh`) |
| e2e, the step | `deploy/dev/e2e.sh cran` on a new cluster: the driver, the stub's image and pod, the client image from the build cache loaded into kind, the go test, the evidence | 114 s [V] | as above | as above |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 178 s on a new cluster, the step 114 s, `make dev-down` 7 s [V]; in CI about 10 runner minutes [I: the three measured, the cache's restore of both images and the artifacts' upload, as `format-conda` with a client image of 669 MB] | the client image of 995 MB unpacked | a push that changes the format or its pins: about 10 runner minutes [I] |
| Client image | `quader-e2e-cranclients-r`: `r-base` by digest, renv and remotes from CRAN's source tarballs, pak's binary from ghcr.io by digest, each checked against its SHA-256, the forwarder and the entrypoint | 42 s from a warm Docker cache [V]; in CI only when the key of the set `cran` changes [I] | 994,642,663 bytes on `linux/arm64`, of which the base 967 MB [V] | the job `clients images`, row `cran`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-cranstub`: the stub as its own process | about 5 s to build [V], built by `e2e.sh` in the leg | 9,843,954 bytes [V] | `e2e (cran)` only |
| Nightly, `format-cran` | the same leg in lane 3 after `format-pub`: lane 3 ended at 215 minutes, lane 2 at 216, lane 1 at 260 (Q-ARCH-545) | 10 min [I] in `nightlyMinutes` | as above | lane 3: 215 to 225 minutes, still below lane 1's 260 |

Measured, not a test: before Q-CRAN-96 the same cases took 71 s (case 2) and 40 s (case 3), of which 60 s were renv's wait for
crandb.r-pkg.org and twice 19 s pak's for github.com, each a connection the pod's policy drops (H-4613, H-4614) [V]. No render and no web
unit is added: the screens' format list named CRAN before, and `e2e-legs.sh` now renders CRAN's screens by its leg's list instead of the
formats without a leg. With 25 formats the cost stays a constant of the format's own: one leg started by its own files and its pins alone,
one image that no other leg loads, and one job in the nightly's lane that ended first. Every case runs in a `HOME` of its own, so no case
reads another's cache. Not measured: the leg on an amd64 runner, the client image for `linux/amd64` and its minutes in CI; they come with
its first runs.

## 123. What the local class of Hex adds (HEX-6, 2026-12-21)

The format `hex` with the class local: the publish, the deploy by path, the registry rendered from rows and signed per caller (formats/hex.md
R-HEX-001 to R-HEX-012, R-HEX-026). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | `TestR_HEX_010_*`, `TestR_HEX_005_*`, `TestR_HEX_012_*`: the publish's answers and refusals, the bound before the spool, the signed registry | 0.01 s together [V]; the package 0.6 s with one RSA key generated [V] | tarballs of one module, about 5 KB, built by `hextest` | the job `unit`: under 1 s [I] |
| Kit | `TestR_HEX_001_Conformance`, `FuzzR_ARCH_028_Match` over the in-memory port | 0.26 s [V] | the same | in the 1 s above |
| Integration `hexlocal` (new area) | `TestR_HEX_006_To_R_HEX_012_ALocalRepository`: about fifty requests on one replica, two repositories with their own 4,096-bit keys | 5.0 s, the package 8.1 s with the stack's start [V] | tarballs of one module, about 5 KB each, built in the test | the shard that draws it: about 8 s (`weights.txt` 6) |
| Unit, cross-cutting | one row each in the format tables of `internal/formats/all`, `internal/api/v1`, `bastion/maintest` and `ciworkflows` | none measurable [V] | none | none |
| Renders | `new-hex-local`, `repository-hex-local`, `repository-hex-empty` in the budget of `hex` | rendered only when Hex's code or a screen named for it changes, and in the nightly | five releases of about 5 KB in the seed | none on another format's push |

No e2e leg: Mix's and rebar3's cases come with HEX-13. With 25 formats the cost stays constant: one integration area of 8 s that runs once.

## 124. What the screens and the setup of VS Code extensions add (VSX-9, 2026-12-21)

The setup per editor, the guide, the extension's page with its platforms, signatures, members and blocks, the readme and the icon read
out of a stored `.vsix` (formats/vsx.md R-VSX-004, R-VSX-005, R-VSX-024, R-VSX-025).
Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | `TestR_VSX_024_EverySnippetWithAPublicAndAPrivateRepository`, `TestR_VSX_024_TheInstallTakesAVersion`, `TestR_VSX_005_TheSetupNamesNoVSCodeConfiguration`; the kit's setup check (8) and view check (11) now run for the format | each under 0.01 s; the kit's `Conformance` 1.2 s (0.64 s in §121; the run stood beside a render pass) [V] | templates rendered in memory; the view's fixture of `vsxtest` | the job `unit tests`: well under 1 s [I] |
| Unit, `internal/formats/vsx/vsix` | `TestR_VSX_025_ReadsTheAssetsTheManifestNames` | under 0.01 s; the package 0.24 s [V] | a zip of four members built in the test, under 1 KB | none measurable |
| Web unit | `vsx-facts.spec.ts` (three cases, one a component), one case of `clients.spec.ts`; the snippet and caption cases of `clients.spec.ts` now cover six more clients | about 0.15 s of the spec's 2.0 s [V] | metadata objects in the test | the job `web`: well under 1 s [I] |
| Renders | `package-vsx`, `package-version-vsx` and its `-details`, `-keyless`, `-unsigned`, `-prerelease`, `-deprecated`, `setup-vsx-remote`, `setup-vsx-private`, `repository-settings-vsx-mirror`, `guides-format-vsx`; eight pairs in the push budget | each screen 1.9 to 11.4 s, together 77 s of render time spread over the pass's workers; the pass `GREP=vsx` 319 s in English and 199 s in German, seed and layout checks included [V] | the seed's stub registry: two extensions, 16 `.vsix` of 1.2 to 2.2 KB, one rule | the job `ui-layout`: the five pairs added to the budget, 34 s of render time spread over its legs [V] |

No integration case and no e2e case: the setup's snippets are text proven by the unit tier, the page's reads are the API's of every
format. With 25 formats the cost stays the format's own.

## 125. What the public root's last confirmation adds (SIG-ROOT-AGE, 2026-12-21)

The gauge `quader_signatures_trust_root_age_seconds` counts from the refresh's last success, a newer root or not
([signatures.md](../spec/signatures.md) Q-SIG-536). Measured on the development machine (`darwin/arm64`, with other sessions' builds
beside it) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/job` | `TestR_SIG_039_ARefreshWithoutANewerRootKeepsTheRootCurrent`, `TestR_SIG_039_TheRootsAgeIsTheTimeSinceItsLastConfirmation` | under 0.01 s together [V] | none | none measurable |
| Integration in process, area `signatures` | `TestR_SIG_039_EveryRefreshThatSucceedsConfirmsTheRoot`: a refresh that is not newer confirms, a failure does not | under 1 s [I] | the settings row | the shard that runs `signatures`: under 1 s [I] |
| Chart, `rules_test.yaml` | `QuaderSignatureTrustRootStale` silent over two days of daily successes, firing after 14 days of failures (replaces the one case) | milliseconds in promtool [I] | two series | none measurable |
| Vitest, `web/` | the fact **Checked** and its title in the existing `R-SIG-017` case | milliseconds [V] | one settings answer | none |

No e2e leg is added. With 25 formats nothing grows: the public root is one per installation.

## 126. What a running download's bar, its column Status and the figures that say what they are add (DL-PROGRESS, 2026-12-21)

The tab **Downloads** shows a running row's progress and one column **Status**, the top bar's panel draws a bar on every running row,
and each figure of a transfer says what it is (api-and-ui.md R-UI-211, R-UI-299, R-UI-300; remote-curation.md R-CUR-012, R-CUR-018;
Q-UI-2521 to Q-UI-2523, Q-CUR-337 to Q-CUR-339). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V]
unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_CUR_012_ARunningRowCarriesItsRunsProgress`: a running row's bytes, total, speed and time from the overview's live row; an unpublished run none; one read per list, none for a list without a running row | under 0.01 s [V] | three queue rows, one live row | the job `unit tests`: none measurable |
| Unit, `internal/formats/ollama`, `internal/formats/oci` | a subtest of `TestR_REPO_065_WhatAProbeOfOllamaIs` and `TestR_REPO_065_TheContentOfAProbedTagNamesItsSizes`: every file of a probed model and tag names its size | under 0.01 s each [V] | the packages' fixture manifests, a few hundred bytes | none measurable |
| Web unit | `download-words.spec.ts` "A row's status" (3 cases), `progress-bar.spec.ts` (3), `drawer.spec.ts` (1), one case more of `remote-downloads.spec.ts`, the running case of `upstream-downloads-panel.spec.ts` extended | the six files 7.8 s together; the new cases 0 to 106 ms each, the panel's extended case 335 ms [V] | fixtures in memory | the job `web`: under a second [I] |
| Integration, unchanged | none added: the answer's new member is read in process by the unit test above; `TestR_OPS_050_*` of `proxy` (the overview's read, now shared), `TestR_CUR_010_*` and `TestR_CUR_011_*` of `npm` and `TestR_ARCH_027_*` of `querybudget` (a list without a running row reads nothing more) pass unchanged | 7.5 s, 27.1 s and 26.3 s for the three packages' cases [V] | as before | nothing |
| Renders | `remote-downloads-running` (admin; queue, a figure's tooltip, the running retry opened) and `upstream-downloads-panel-running` (admin; the panel, the bar's and the bytes' tooltips), each in English and German | 10.9 s and 7.4 s in English, 10.7 s and 7.0 s in German [V] | the walks' answers in the browser, no server data | the renders' legs: about 37 s [I: the four measured], spread over the parts |

Measured, not a test: none. With 25 formats the cost stays the same: the status, the bar and the figures are the same for every format and
are tested once without a format's client; the probes' sizes are each one subtest in their own format's package.

## 127. What the VS Code extension format's e2e leg adds (VSX-10, 2026-12-21)

The format's leg with one client image (code-server 4.151.0 from its release archive on `debian:13-slim`), the Open VSX test upstream in
the cluster and the nightly's `format-vsx` (formats/vsx.md R-VSX-026; Q-VSX-79 to Q-VSX-81). Measured on the development machine (the
cluster `linux/arm64` in kind on a new cluster, the unit tests `darwin/arm64`, beside other sessions' runs at a load average of 13 to 30)
[V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/vsxstub` | `TestR_VSX_026_TheE2EStubServesItsExtensionsOnAnyHost`: the e2e stub's document, page, files and signatures under its Service's name | the package 0.24 s [V] | three `.vsix` of about 1.2 KB | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats`, the formats without a leg down to generic, clamav and hex; push cases (the stub, the e2e test, the client and the manifests, and the format's files of shared packages start `vsx`; the scheme `openvsx`, `untrusted` and a name that only holds `vsx` start npm's leg alone, no vsx leg), a pin case (code-server's pin starts `vsx`) and one screens case; its job and its minutes in the lanes | the package 27.7 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| Integration, unchanged | the area `vsxremote` | as sections 112 and 121 | as there | nothing: no case is added |
| e2e, set `vsx` | `TestR_VSX_026_VSXClients` (the pin's release, the edge with its certificate, the `401`, no host outside), `TestR_VSX_026_VSXCases` (case 1 the newest, a pinned and a blocked install with the setup's token; case 2 the install at `public` without a credential and the refusal at `private`) | go test 16.5 s: 7.2 s (5 s of it a timeout) and 8.3 s (case 1 3.5 s, case 2 3.3 s, the rest the installation) [V] | the stub's three `.vsix` of about 1.2 KB, two versions of one extension | no other leg: `e2e (vsx)` starts only on a change of the format's own files or of its pins (`e2e-legs.sh`) |
| e2e, the step | `deploy/dev/e2e.sh vsx` on a new cluster: the driver, the stub's image and pod, the client image loaded into kind, the go test, the evidence | 87 s [V] | as above | as above |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 197 s, the step 87 s, `make dev-down` 4 s [V]; in CI about 9 runner minutes [I: the three measured, the cache's restore of both images and the artifacts' upload, as `format-cran` with a client image of 995 MB] | the client image of 712 MB unpacked | a push that changes the format or its pins: about 9 runner minutes [I] |
| Client image | `quader-e2e-vsxclients-code-server`: the release archive checked against its SHA-256 on the pinned base, the forwarder and the entrypoint | 78 s without the build cache [V]; in CI only when the key of the set `vsx` changes [I] | 712,451,303 bytes on `linux/arm64` [V], against 1.02 GB of `codercom/code-server` | the job `clients images`, row `vsx`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-vsxstub`: the stub as its own process | 3 s to build [V], built by `e2e.sh` in the leg | 9,319,666 bytes [V] | `e2e (vsx)` only |
| Nightly, `format-vsx` | the same leg in lane 2 after `format-conan`: lane 2 ended at 216 minutes, lane 3 at 225, lane 1 at 260 (Q-ARCH-545) | 6.9 min [V] in the dispatch 51134052561 of 2026-12-22, 7 in `nightlyMinutes` (9 [I] before) | as above | lane 2: 216 to 223 minutes, still below lane 1's 260 |

Measured, not a test: code-server's CLI looked up no host name but the gallery's during an install [V: a hook on Node's `dns.lookup` in
the pod], so the pod needs no `hostAliases`; it reads the control manifest without its `Bearer` (H-4626). The plan's step of about 60 s
was an estimate; the measured 87 s are the driver's, the stub's and the image's start, of which the go test is 16.5 s. No render and no
web unit is added: the screens' format list named vsx before, and `e2e-legs.sh` now renders its screens by its leg's list instead of
the formats without a leg. With 25 formats the cost stays a constant of the format's own: one leg started by its own files and its pins
alone, one image that no other leg loads, and one job in the nightly's lane that ended first. Not measured: the leg on an amd64 runner,
the client image for `linux/amd64` and its minutes in CI; they come with its first runs.

## 128. What the generations of a Debian index's rows add (GAP-48, 2026-12-21)

The parse in batches with its swap, the refusal of a rolled-back `Release` pair during an outage of the object store, the virtual build in
the member's transaction (formats/debian.md Q-DEB-173 to Q-DEB-177). Measured on the development machine (`darwin/arm64`, beside other
sessions' runs at a load average of 16 to 20) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/deb` | `TestR_DEB_023_ANewGenerationIsWrittenInBatchesAndSwappedInOnce`, `TestR_DEB_023_AFailureMidParseLeavesTheEarlierGeneration` (four cases), `TestR_DEB_023_ASecondParseOfAnIndexYieldsWaitsOrStartsOver` (four cases, one wait of 250 ms) | 0.25 s [V] | five paragraphs in memory | the job `unit tests`: 0.25 s |
| Unit, `internal/formats/deb` | `TestR_DEB_019_APairIsServedOnlyWhenItsRecordIsStored` (three cases) | under 0.01 s [V] | one release of a few lines | none measurable |
| Integration, `debremote` | `TestR_DEB_023_AParseWritesItsGenerationInBatchesWhileReadersSeeTheEarlierOne`: a batch per row, a reader and a client between them, a run beside a parse outside the job, the housekeeping of a stopped parse | 2.9 s, of which 2.2 s start the stack [V] | the stub's index of three rows and one package file | the job `integration`: 2.9 s |
| Integration, `debremote` | the outage at the end of `TestR_DEB_019_AnOlderReleaseDoesNotReplaceAVerifiedOneButReplacesAnUnverifiedOne`: one request through a proxy before the object store | under 0.5 s of the test's 4.6 s [I] | one release | the job `integration`: under 0.5 s [I] |
| Integration, `debvirtual` | `TestR_DEB_025_TheVirtualBuildIsQueuedWithTheMembersGeneration`: a transaction rolled back, one committed | 2.4 s, nearly all the stack's start [V] | none | the job `integration`: 2.4 s |
| Integration, `postgres` | two statements more in the subtest of the item lookup | not measurable | one row | none |

No e2e leg, no client image: APT sees the same documents. With 25 formats the cost stays the same; the cases belong to the Debian areas.

Measured once, not a test: the parse of the stub's large index (70,000 paragraphs, 14 batches), three runs at a load average of about 75,
the open transactions of the database sampled every 5 ms [V].

| | Before | With generations |
|---|---|---|
| The whole parse | one transaction of its length | 2.2 to 2.5 s in 14 batches, a swap and the deletion of the earlier rows |
| The longest open transaction | the parse's length, about 2 s [I: the same loop in one transaction] | 141 to 162 ms in two runs, 637 ms in the third |
| Between two committed batches, the reading included | none committed before the end | at most 0.23 s: what a drain loses once a parse is resumed |

## 129. What the resumed index step of a Debian mirror adds (DEB-RESUME, 2026-12-21)

A cut parse continued at its cursor, the index read as a stream, the packages stored while the indexes are read (formats/debian.md Q-DEB-179 to
Q-DEB-182, architecture.md Q-ARCH-1483). Measured on the development machine (`darwin/arm64`, beside other sessions' runs at a load
average of 27 to 35) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/deb` | `TestR_DEB_023_ACutParseIsContinuedAtItsCursor` (three cases), `TestR_DEB_023_WhoContinuesAPendingGeneration` | under 0.01 s [V] | a few paragraphs in memory | none measurable |
| Unit, `internal/mirror` | the four tests of [indexes_test.go](../../internal/mirror/indexes_test.go): early storing, its failure, a stop, the version bound | 0.01 s [V] | two or three scripted indexes | none measurable |
| Unit, `internal/formats/deb` | `TestR_DEB_024_TheListerNamesTheIndexesItReadsBeforeItsNames` | under 0.01 s | none | none measurable |
| Integration, `mirror` | `TestR_DEB_024_APassStoresTheScopeAndTheMirrorServesWithTheStubStopped` runs its pass over a shutdown and a second worker | 7.8 s, 4.8 s before [V] | the stub's two indexes of `stable`, a batch per paragraph | the job `integration`: 3.0 s |
| Render | `repository-settings-deb-mirror-indexes`, the administrator, six pictures | 6.9 s, German 6.8 s [V] | answers in the browser | one leg of the renders: 6.9 s |

No e2e leg and no client image. With 25 formats the cost stays the same: the engine's tests use a scripted lister, the rest is Debian's.

Measured once, not a test: the parse of `main/binary-amd64` of Debian stable as of 2026-12-21, from the object store by its hash, into
PostgreSQL [V]. The file has 9.2 MiB (54 MiB decompressed) and 68,829 paragraphs, in 14 batches.

| | Before | With the cursor and the stream |
|---|---|---|
| The whole parse, three runs | 3.5 to 3.7 s | 3.8 to 4.1 s |
| Live heap at a batch, over the idle process | 19.9 MiB, of which 9.2 MiB are the file | 14.7 MiB, of which 8 MiB are the xz window |
| Highest heap with garbage, over the idle process | 84 to 120 MiB | 74 to 97 MiB |
| Cut after 2.6 s, in batch 11 | nothing kept | 51,676 paragraphs kept, none of those read was lost |
| The parse after the cut | 3.6 s | 2.8 s; 2.0 s of it until the first new batch |

A cut therefore costs the time to decompress and skip what is done, here 1.6 s [I: the time to the first new batch less that of a parse
from the start]. An index at the bound of 256 MiB took 256 MiB of memory before and takes what this one does now [I: from the code, no
index of that size was parsed].

## 130. What continuing a cut staged fill adds (FILL-RESUME, 2026-12-21)

A staged fill that a drain, a killed replica or a pre-emption cuts goes on from its last part (storage.md R-STOR-118, Q-STOR-851 to
Q-STOR-856). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/uploads`, `internal/proxy`, `internal/config`, `internal/fills` | four, three and one new `TestR_STOR_118_*` (the config's extended), `TestR_OPS_049_AContinuedDownloadCountsItsStagedBytesOnce` | milliseconds each [V] | parts of 16 bytes, no store, no database | the job `unit tests`: under a second [I] |
| Integration, `test/integration/proxy` | `TestR_STOR_118_AFillADrainCutIsContinuedByAnotherReplica`, `_APreemptedBackgroundFillIsContinuedByTheClient`, `_AnUpstreamWithoutRangesStartsTheFileAgain` | 0.9 s, 0.7 s, 0.65 s [V] | parts of 5 MiB, S3's smallest: 10 MiB, 5 MiB and twice 5 MiB, 1 KiB more each; a stub in the process | the job `integration`: about 2.5 s [I] |
| Integration, `test/integration/uploads` | `TestR_STOR_118_TheCollectionRunDropsTheStagesPastTheirAge` | 0.29 s [V] | none, rows only | as above |
| Web unit | cases of the panel's, the tab's and the words' specs | milliseconds [V] | fixtures in memory | none measurable |
| Renders | no new screen: a row of `remote-downloads-running` and of `upstream-downloads-panel-running` continues, one starts again | unchanged | the walks' answers | nothing |

Measured, not a test: a file of 640 MiB and 1 KiB in parts of 16 MiB, a stub on loopback, the test stack. A drain in the 31st part (304 ms)
left 31 parts, 520,093,696 of 671,089,664 bytes; the next replica fetched 150,995,968 bytes and stored the file whole, 77.5 % not fetched
again [V]. Recording a part took 2.0 to 7.3 ms, 3.0 ms in the median of 39 [V]; a file of 30 GiB records 1,920 parts, about 6 s in all [I].
No e2e leg and no client image; every format gets the behaviour from the shared engine, so with 25 formats the cost stays the same.

## 131. What the slots of the long queues and the section Workers add (WORKER-SLOTS, 2026-12-21)

An administrator chooses how many jobs of the queues `downloads`, `mirror`, `index` and `contents` a worker runs at once, up to the
chart's `worker.slots`; the workers divide a remote's background share; System status shows each worker's speed and busy slots
(architecture.md R-ARCH-016, repositories-and-proxy.md R-REPO-055, operations-and-observability.md R-OPS-003, api-and-ui.md R-UI-038;
Q-HA-583 to Q-HA-586, Q-ARCH-1485, Q-OPS-503, Q-OPS-504, Q-OPS-507, Q-UI-2527 to Q-UI-2529). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/jobs` | `TestR_ARCH_016_AWorkerFollowsTheChosenSlotsLive`, `TestR_ARCH_016_ALongQueuesMaximumIsWhatTheReplicaClaims`, `TestR_REPO_055_TheWorkersDivideARemotesBackgroundShare` | under 0.01 s each [V] | none | the job `unit tests`: about 0.1 s for all rows of this tier [I] |
| Unit, `internal/proxy` | `TestR_REPO_055_FourWorkerSlotsNeverFetchMoreThanARemotesShare`, `…_AShareDividedAmongWorkersIsReadWhileAFetchWaits`, `…_AClientWaitsNoLongerWithFourBusySlotsThanWithOne` | 0.03 s, 0.02 s, under 0.01 s [V] | none: slots only, no body | as above |
| Unit, `internal/sysstate`, `internal/api/v1`, `internal/fills`, `internal/remotecuration/queue` | a refused choice at its pointer; the load's answer; the replica's speed; the running rows within the share | under 0.01 s each [V] | none | as above |
| Chart | `TestR_ARCH_016_WorkerSlots`, six subtests; the memory check switched off with the notes, and a pool's own switch, are two of them | 1.3 s, the package 22 s [V] | rendered manifests | the chart's job: about 1 s [I] |
| Integration, `test/integration/mirror` | `TestR_ARCH_016_AnAdministratorChoosesTheSlotsOfRunningWorkers`: two downloads at once, a lower number reaching the running worker, the share over two workers | 6.5 s with its installation, the three cases 5.6 s, 2 s of it the hold in which the share's two downloads meet [V] | one stub npm registry, 12 tarballs of some hundred bytes | the area's leg: about 7 s [I] |
| Web unit | `worker-load.spec.ts`, six cases | about 0.4 s [V] | fixtures in memory | the job `web`: under a second [I] |
| Renders | `admin-system-workers` (admin; four states, both schemes, three widths) in English and German; the docs shot `system-workers` | 21.0 s in English, 19.5 s in German, the shot 3.1 s [V] | the walk's answers in the browser | the renders' legs: that, spread over the parts |

Measured once, not a test: the memory one slot holds at its peak, the live heap above the idle process [V]. The chart's rule
([Q-HA-584](../spec/ha-and-helm.md#q-ha-584--the-chart-refuses-more-slots-than-a-workers-memory-holds)) counts with the last column.

| Queue | What was run | Peak | Counted |
|---|---|---|---|
| `index` | RPM: `primary.xml.zst` of Fedora 43 Everything, 16 MB, 77,664 packages | 45.3 MiB | 46 MiB |
| `index` | Debian: `Packages.xz` of trixie main amd64, 9.2 MiB, 68,829 packages; its `Translation-en.xz` | 21.8 MiB; 22.1 MiB | |
| `downloads` | four at once of 48 MiB each: a body goes to the spool | 1 MiB a download | 46 MiB: a run may read a remote's index first |
| `mirror` | a pass of 2,000 npm packages, eight fetches at once | 31 MiB, the engine's caches included | 32 MiB |
| `contents` | a `.deb` of 12,000 files and a 200 MB data archive: `xz -9` (a dictionary of 64 MiB, the most the reader admits); `xz -6` | 69.3 MiB; 21.0 MiB | 70 MiB |

With the defaults 64 + 4 × 46 + 2 × 32 + 2 × 46 + 4 × 70 = 684 MiB of the 870 MiB a worker of 1 GiB may use. With 25 formats the cost stays the
same: the slots, the share and the screen are the same for every format and are tested once, without a format's client.

## 132. What the class local of VS Code extensions adds (VSX-11, 2026-12-21)

A local repository takes `ovsx publish` and answers the gallery, the search and Open VSX's API from its own rows, and a readme asks the
repository's wiki level (formats/vsx.md R-VSX-008, R-VSX-013, R-VSX-027 to R-VSX-030, Q-VSX-85 to Q-VSX-88). Measured on the development
machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | `TestR_VSX_027_AVSIXPastTheBoundIsRefusedBeforeItIsRead`, `TestR_VSX_028_APublishRefusesWhatIsNoExtension`, `TestR_VSX_028_AVersionIsPublishedOncePerPlatform`, `TestR_VSX_028_ARowKeepsWhatTheVSIXSays`, `TestR_VSX_008_TheReadmeIsReadByWhoReadsTheWiki`, `TestR_VSX_030_TheOrderOfASearch` | each at most 0.01 s [V] | `.vsix` files of about 1 KB built in memory; the bound by a declared length, no body | none measurable |
| Kit, `internal/formats/vsx` | `TestR_VSX_001_Conformance` over the classes local and remote: the write checks 9, 18 and 31, the wiki's check 15 and the guide's check 8 now run for the class | 0.7 s (0.6 s before the class) [V] | the kit's samples, under 10 KB | the job `unit tests`: under 1 s [I] |
| Integration in process, new area `vsxlocal` | `TestR_VSX_027_R_VSX_028_ALocalRepositoryTakesOvsxPublish`, `TestR_VSX_029_UnpublishRestoreCopyAndMove`, `TestR_VSX_030_R_AUTHZ_034_WhatALocalRepositoryServes`, one stack each | 8.2 s, the three stacks' start included [V] | about twenty `.vsix` files of about 1 KB; no upstream | the shard that runs `vsxlocal`: about 8 s [I] |
| Integration, `vsxremote` | one subtest: a public remote with a private wiki gives a caller without a credential no readme | 0.3 s of the package's 21.5 s [V] | the stub's version already served | the shard that runs `vsxremote`: 0.3 s |

No e2e case and no client image: a local's gallery has the shape a remote's has, which the set `vsx` shows with code-server (R-VSX-026),
and ovsx's requests are sent as they were logged. With 25 formats the cost stays the format's own.

## 133. What the class virtual of VS Code extensions adds (VSX-12, 2026-12-21)

One gallery over local and remote members, with each member's rules, release age and wiki level, and a publish to the deploy target
(formats/vsx.md R-VSX-031 to R-VSX-033, Q-VSX-93 to Q-VSX-98). Measured on the development machine (`darwin/arm64`, beside other
sessions' runs) [V] unless marked [I]. The cost of `vsxlocal` is section 132's.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | five `TestR_VSX_031_*` and `TestR_VSX_033_*` of `virtual_test.go`, `TestR_VSX_033_TheManifestOfAVirtualNamesWhatItServesNothingOf`, `TestR_VSX_009_AVirtualResolvesAUUIDThroughItsMembers`, `TestR_REPO_065_WhatAProbeOfVSXIsThroughAVirtualRepository` | each at most 0.01 s [V] | rows and upstream answers in memory, no file | none measurable |
| Kit, `internal/formats/vsx` | `TestR_VSX_001_Conformance` over the three classes: check 5 (the merge) runs for the format | 0.02 s of check 5 [V] | the kit's samples, under 10 KB | the job `unit tests`: under 1 s [I] |
| Integration in process, new area `vsxvirtual` | `TestR_VSX_031_AVirtualRepositoryIsOneGalleryOverItsMembers`, `TestR_VSX_032_APublishThroughAVirtualGoesToItsDeployTarget`, `TestR_VSX_033_EachMemberKeepsItsRulesInTheVirtual`, one stack each | 9.0 s, the three stacks' start included; the cases themselves about 3 s [V] | the counting stub: two registries of at most four extensions; `.vsix` files of a few hundred bytes | the shard that runs `vsxvirtual`: about 9 s [I] |
| Render, `new-vsx-virtual` (new) | the creation form with the members and the deploy target, as the administrator, in English and German | 8.7 s for both schemes and three widths in English, 9.5 s in German [V] | the seed's `vsx` repositories | no leg of a push but the format's own screens; the nightly's pass [I] |

No e2e case: a virtual's gallery has the shape a remote's has, and ovsx's requests are sent as they were logged (R-VSX-026). With 25 formats
the cost stays the format's own.

## 134. What documentation, retirement and copies of Hex add (HEX-7, 2026-12-21)

Documentation tarballs, `mix hex.retire`, the revert, the package's information and copies of a local Hex repository
([formats/hex.md](../spec/formats/hex.md) R-HEX-013 to R-HEX-015). Measured on the development machine (`darwin/arm64`, beside other
sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | four cases of [api_test.go](../../internal/formats/hex/api_test.go): the information's terms, a retirement's body at its bounds, the yank's text both ways, a refused documentation; the kit now runs its yank, copy and documentation cases | each at most 0.01 s; the package 0.7 s with the kit | terms of under 200 bytes, one body of 64 KiB, tarballs of about 5 KB | the job `unit tests`: well under 1 s [I] |
| Unit, `internal/formats/hex/tarball`, `internal/formats/untrusted` | `TestR_HEX_013_TheDocumentationsBoundsAreMarked`, `TestR_ARCH_028_AnEmptySourceIsNoArchive` | under 0.01 s each | gzipped tars built in the test, the ratio's zeros packed into about 1 KiB | none measurable |
| Web unit | a case each of `deprecation-mark.spec.ts`, `yank-dialog.spec.ts` and `package-version.spec.ts`: Hex's words | none is slow enough for the reporter to print it (300 ms) [V] | one version in the fake API | the job `web`: well under 1 s [I] |
| Integration, area `hexlocal` | `TestR_HEX_013_ADocumentationIsPublishedServedReplacedAndDeleted` (three subtests), `TestR_HEX_014_R_HEX_015_RetirementRevertInformationAndCopy` (four) | the subtests 0.35 s and 0.87 s together; with their repositories, whose keys of 4,096 bits are generated, 6.0 s and 3.4 s | two releases of one module (about 5 KB each), documentation of two pages under 2 KB | the shard that runs `hexlocal`: about 9 s [I: the two measured] |
| Renders | `package-version-hex-retired`: a retired release, its menu, dialog and files, in English and German | 5.4 s in English [V] | the seed's retirement and one documentation of one page | the renders' legs when Hex's code changed: about 11 s [I: twice the measured] |

No e2e case: the clients' are package HEX-13's. With 25 formats nothing grows: each case is Hex's own; what is the same for every format (a
yank's operation, a copy's transaction) stays in the kit.

## 135. What the remote class of Hex adds (HEX-8, 2026-12-21)

The class remote of the format `hex` with hex.pm as its preset: the upstream's files checked and kept as rows, tarballs held to their release
(formats/hex.md R-HEX-016, R-HEX-017). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked
[I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | `TestR_HEX_016_*` (three), `TestR_HEX_017_ATarballIsHeldToItsRelease`, `TestR_REPO_065_WhatAProbeOfHexIs` | 0.25 s together; the package 1.9 s [V] | hex.pm's `packages/jason`, 2.3 KB; tarballs of one module, about 5 KB | the job `unit tests`: about 1 s [I] |
| Kit | `TestR_HEX_001_Conformance`, now with the class remote over an upstream in memory | 0.73 s, 0.26 s before [V] | the same | in the second above |
| Unit, the leaves and the settings | `TestR_HEX_016_ARemotesOwnRootKeys`, `TestR_HEX_017_APublishedTarballWithOlderMetadataIsRead`, `TestR_HEX_005_TheQuotedTextsBoundIsNeverReached`, `TestR_HEX_016_ARemotesKeysAreRequiredAndRead` | under 0.01 s, 0.01 s, 0.10 s, 0.03 s [V] | keys and tarballs made in the test; 336,000 texts of up to seven characters | in the second above |
| Unit, `internal/formats/hex`, where the remote meets documentation, dependencies and exposure | `TestR_HEX_017_AHeldReleaseHasItsDocumentationAndDependencies`, `TestR_HEX_025_ARemoteServesWhatTheRuleAndThePermissionAdmit` | 0.1 s together [V] | two tarballs of about 5 KB, documentation of one page | in the second above |
| Unit, `test/hexstub` | `TestTheStubAnswersAsHexPm` | the package 0.4 s [V] | two releases of about 5 KB | in the second above |
| Integration `hexremote` (new area) | `TestR_HEX_016_And_R_HEX_017_ARemoteReadsAHexRepository`: ten cases, three remotes with their own 4,096-bit keys; a second replica for the case with the advisories, the dependents, the documentation's version and the refused retirement, 0.9 s | 6.9 to 11.9 s, the package 8.1 to 13.2 s with the stack's start [V] | seven packages of one or two releases of about 5 KB, built by the stub; one advisory row | the shard that draws it: about 9 s (`weights.txt` 9) |
| Unit, cross-cutting | one row each in the tables of `internal/formats/all`, `internal/proxy`, `internal/tfprovider`, `internal/wellknown` and the web's words | none measurable [V] | none | none |
| Renders | `new-hex-remote` in the budget of `hex`, English and German; the shots `new-hex` and `upstream-registries` retaken | 5.8 s in German [V] | the form's answers | none on another format's push |

Measured, not a test: the hard links and devices in 85 tarballs of hex.pm (formats/hex.md H-4601), each fetched once. With 25 formats
nothing grows: the stub and the area are Hex's own.

## 136. What the advisories, dependencies, release lines and exposure of Hex add (HEX-11, 2026-12-21)

OSV's `Hex` in the registry and the report, a release's facts, its dependents, the cleanup's release lines and an endpoint's exposure of a local
Hex repository ([formats/hex.md](../spec/formats/hex.md) R-HEX-024, R-HEX-025). Measured on the development machine (`darwin/arm64`, beside
other sessions' runs, load average 40 to 65) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex`, `internal/formatdata/hex` | five cases `TestR_HEX_024_*`: the adapter over both sources' records, the advisories of a `Package` and of `Versions`, a record without a summary or a score, a release's facts, its dependencies; the kit now runs its ranges, lines and exposure | 0.13 s the slowest, the others under 0.01 s; the kit 0.9 s | the two records of `CVE-2026-8468`, 5.6 and 4.9 KB; tarballs of about 5 KB | the job `unit tests`: under 0.5 s [I] |
| Unit, `internal/vuln/advisory`, `test/osvstub` | an `EEF-` case of `TestR_VULN_003_SourceOf`; two records in the stub's dataset | none measurable | about 2 KB | none measurable |
| Web unit | the sources of a Hex grade in `grade-details.spec.ts`, `EEF-` in `security-dashboard.spec.ts` | none is slow enough for the reporter to print it (300 ms) | none | none measurable |
| Integration, area `hexlocal` | `TestR_HEX_024_R_HEX_025_AdvisoriesFactsDependentsAndAnEndpoint` (three subtests); a pattern on names in the case of a reader of one name | the subtests 0.4 s together; 7.3 s with the repository, its key of 4,096 bits and a second replica; the area 23.1 s | eight tarballs of about 5 KB, two advisory rows, about 30 requests | the shard that runs `hexlocal`: about 7 s [I: the measured] |
| Integration, area `vulnsync` | `Hex/all.zip` among the archives the test source serves and imports | unchanged within noise | two records of about 1 KB | none measurable |

No e2e case and no screen of the render pass: the clients' cases are HEX-13's, the screens HEX-12's; the version page, the grade's sources, the
repository's list and the cleanup editor were rendered once by hand. How Mix resolves a pre-release (Q-HEX-80) was measured once and is
written down there. With 25 formats nothing grows: one archive of two records in the shared test source, every other case Hex's own.

## 137. What the connection test, the search and the mirror of a Hex remote add (HEX-9, 2026-12-21)

The connection test's two stages and two hints, the search over the upstream's signed list, the mirror (formats/hex.md R-HEX-018).
Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | six `TestR_HEX_018_*`: the hints, the stages' passes and failures, the mirror's names and plan, the search, a lookup whose stored copy lost its key | 0.35 s together: 0.00, 0.10, 0.10, 0.02, 0.05 and 0.08 s; the package 1.7 s (1.9 s in §135, a run beside other sessions) [V] | signed lists of three to five names, a key list one byte past its 64 KiB | the job `unit tests`: about 0.4 s [I] |
| Unit, `internal/formats/hex/registry` | `TestR_HEX_018_NamesReadOneByOne` | under 0.01 s [V] | a list of a few names | none measurable |
| Kit | the catalogue's cases of `TestR_HEX_001_Conformance` with and without `names` | in the package's time above | the same | in the first row |
| Integration `hexremote` | `catalogueCases`: the connection test over the stub (a pass, a `404`, a bad signature), a mirror pass with a search and a lookup | 0.03 s and 1.39 s; the test 9.4 s, the package 10.6 s [V] | the stub's packages, tarballs of about 5 KB | the shard that draws it: about 1.5 s [I] |
| Renders | `new-hex-remote` gains the test passed and failed at the package list, answered by the route | the screen 9.1 s in English and 10.3 s in German, 5.8 s before (§135) [V] | the walk's answers | none on another format's push |

Measured once, not a test: a page of 10,000 of hex.pm's 23,955 names, 16 ms and 7.1 MB allocated; a search over them 14 ms; the kept
form 814 KiB (R-HEX-018). No e2e leg, no client image. With 25 formats nothing grows: the stub and the area are Hex's own.

## 138. What the screens and the setup of a local and a virtual VS Code extension repository add (VSX-13, 2026-12-21)

The upload dialog, ovsx's publish in the setup, and the uploader and the member on a version's page (formats/vsx.md R-VSX-029, R-VSX-034,
Q-VSX-101 to Q-VSX-104). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | `TestR_VSX_034_ALocalAndAVirtualArePublishedToWithOvsx` | under 0.01 s [V] | the setup's templates, no file | none measurable |
| Web unit | `vsx-upload-dialog.spec.ts` (2 tests), `vsx-api.spec.ts` (2), three cases more in `client-setup.spec.ts`, one each in `vsx-facts.spec.ts` and `repository-names.spec.ts` | 0.1 s, 0.01 s and about 0.4 s [V] | fakes in memory; a file of a few bytes | the job `web (Angular)`: under 1 s [I] |
| Render, seven screens (new): `new-vsx-local`, `repository-vsx-upload`, `repository-vsx-virtual`, `setup-vsx-local`, `setup-vsx-virtual`, `package-vsx-own`, `package-version-vsx-own` | both schemes, three widths, English and German | 37 s in English, 33 s in German, summed over three workers [V] | two repositories, one stub extension and four `.vsix` files of about 1 KB in the seed | a push that changes the format's screens: about 12 s of its render leg [I]; the nightly's pass |

No integration test: no server path changed. No e2e case: ovsx's publish is `vsxlocal`'s and `vsxvirtual`'s (sections 132 and 133). With 25
formats the cost stays the format's own.

## 139. What the virtual class of Hex adds (HEX-10, 2026-12-21)

The class virtual of the format `hex`: a member chosen for each release, the lists, the tarballs and every write to the deploy target
([formats/hex.md](../spec/formats/hex.md) R-HEX-019, R-HEX-020). Measured on the development machine (`darwin/arm64`, beside other
sessions' runs, load average about 35) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | `TestR_HEX_019_*` (three), `TestR_HEX_020_WithoutADeployTargetEveryWriteNamesTheSetting`, `TestR_REPO_065_WhatAProbeOfHexIsThroughAVirtualRepository`; the kit's case of an endpoint over a virtual | 0.2 s together | a local and two remotes in memory; tarballs of a few hundred bytes | the job `unit tests`: under 0.5 s [I] |
| Integration in process, new area `hexvirtual` | `TestR_HEX_019_And_R_HEX_020_OneRegistryOverALocalAndARemote`: eight subtests over one local, one remote and one virtual repository | the subtests 2.5 s together, 8.6 s with the start and three keys of 4,096 bits; the package 9.9 s | the stub's four releases and five tarballs, each about 5 KB or less | the shard that draws it: about 10 s (`weights.txt` 10) |
| Render, `new-hex-virtual` (new) | the creation form with the members and the deployment target, in English and German | 10.2 s for both schemes and three widths in English, 8.4 s in German [V] | the seed's Hex repositories, now with an empty remote | no leg of a push but the format's own screens; the nightly's pass [I] |

No e2e case: a virtual's `Package` has the shape a local's has, and the clients' case over a virtual is HEX-13's. With 25 formats nothing
grows: the area and the screen are Hex's own.

## 140. What a replaced release and a change of the keys of a Hex remote add (HEX-REPLACE, 2026-12-21)

A remote takes a release its upstream replaced, and a change of its keys drops what the old keys checked
([formats/hex.md](../spec/formats/hex.md) Q-HEX-74, Q-HEX-110; [repositories-and-proxy.md](../spec/repositories-and-proxy.md) Q-REPO-720).
Measured on the development machine (`darwin/arm64`, beside other sessions' runs, load average about 15 to 20) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | `TestR_HEX_017_AReleaseTheUpstreamReplacedGoesWithItsTarball`, `TestR_HEX_016_AChangeOfTheKeysDropsTheKeyLists`, `TestR_HEX_015_AReleaseWithoutAPublicationTimeHasNoDate` | 0.01 s, 0.00 s and 0.04 s [V] | two tarballs of a few hundred bytes | the job `unit tests`: under 0.1 s [I] |
| Unit, `internal/formats/catalog` | `TestR_REPO_011_UpstreamEvidenceNamesTopLevelSettingsOfARemote` | under 0.01 s [V] | the page's test schema | none measurable |
| Integration `hexremote` | two subtests of `TestR_HEX_016_And_R_HEX_017_ARemoteReadsAHexRepository`: a release the stub replaces; a change of the keys of the existing remote, with an outage before and after it | 0.27 to 0.43 s and 0.21 to 0.26 s over four runs; the test 8.9 to 14.5 s, as before within its spread [V] | one release of about 5 KB built twice; no new repository | the shard that draws it: about 0.6 s [I] |

The two subtests reuse the area's remote: a new one costs about 1.3 s for its key of 4,096 bits [V], more than both cases together. No
e2e case and no render: no screen changed. With 25 formats nothing grows: the declaration is a format's own, and a format without it
adds no statement to a fill.

## 141. What signing a Hex registry document once per content adds (HEX-CACHE, 2026-12-21)

`names`, `versions` and `packages/<name>` signed once per input and kept in the replica's rendition cache
([formats/hex.md](../spec/formats/hex.md) R-HEX-012, Q-HEX-117 to Q-HEX-119). Measured on the development machine (`darwin/arm64`, beside
other sessions' runs, load average 50 to 60) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | `TestR_HEX_012_AResourceIsSignedOncePerInput`, `TestR_HEX_012_EachViewIsAnInputOfItsOwn`, `TestR_HEX_012_AKeyPromotedDuringTheReadSignsNothing`, `TestR_HEX_016_ARemotesResourceFollowsItsRows`, `TestR_HEX_019_AVirtualsResourceFollowsItsMembers` | 0.28 s, 0.03 s, under 0.01 s, 0.01 s, 0.06 s [V] | tarballs of a few hundred bytes; the twin's 2,048-bit keys, none made in the test | the job `unit tests`: under 0.5 s [I] |
| Unit, `internal/formathost` | `TestR_ARCH_012_TheBudgetEvictsTheLeastRecentlyUsedRendition` | under 0.01 s [V] | seven documents of 900 bytes | none measurable |
| Integration `hexlocal` | the subtest "a resource is signed once per input" of `TestR_HEX_006_To_R_HEX_012_ALocalRepository`, counted by the rendition cache's misses in `/metrics` | 0.18 s; the test 3.3 s, the package 14.5 s with the stack's start [V] | two tarballs of about 5 KB; no new repository | the shard that draws it: about 0.2 s [I] |

Measured, not a test: a signed read of `packages/acme_tiny` (three releases, a 4,096-bit key, in process over the twin, 200 reads) took
16.2 ms before and 24 µs after; a `304` 15.7 ms before and 35 µs after [V]. Neither number holds the database or the custody's opening of
the key, which the cache spares too. No e2e case and no render: no screen changed. With 25 formats nothing grows: the cases are Hex's own.

## 142. What the shadowing check of an offline Debian or RPM remote adds, and what the held tarballs save (OFFLINE-NAMES, 2026-12-21)

An offline remote settles the check by what it stores (debian.md Q-DEB-300, Q-DEB-301; rpm.md Q-RPM-200 to Q-RPM-202). The mirror's
pre-emption test holds its tarballs until it saw what it waits for, where it held each for 2 s (repositories-and-proxy.md R-REPO-055).
Measured on the development machine (`darwin/arm64`, load average 17 to 58 from other sessions) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm` | `TestR_RPM_018_AnOfflineRemoteServesOnlyWhatItStores`, `TestR_RPM_016_AnOfflineRemotesMissIsNoAnswerOfItsUpstream` | 0.01 s each [V] | the port's twin | the job `unit tests`: none measurable |
| Unit, `internal/errs` | `TestR_RPM_016_AnOfflineMissIsNotTheUpstreamsNotFound` | under 0.01 s [V] | none | as above |
| Integration, `debremote` | the subtest "R-DEB-023 an offline remote answers from what it stores" | 0.8 to 1.2 s [V] | the stub's indexes, one package file | its shard: about 1 s [I] |
| Integration, `rpmremote` | the subtest "R-RPM-018 an offline remote answers the shadowing check from what it stores" | 0.4 to 0.6 s [V] | the stub's `repomd.xml`, `primary` and one package | its shard: about 0.5 s [I] |
| Integration, `rpmvirtual` | the subtest "R-RPM-018 an offline remote member that stores nothing of a root does not hold a first publish" | 0.8 s [V] | one package of a few hundred bytes | its shard: about 0.8 s [I] |
| Integration, `mirror` | `TestR_REPO_055_AClientFetchThatHasToWaitPreemptsThePassOfAnotherProcess`, reworked | 3.9 to 5.7 s in three runs, 6.3 to 9.2 s before in three [V] | 19 packages of the stub, a few hundred bytes each | its shard: about 2.5 s less [I] |

No e2e leg and no client image. The two formats have indexes in place of package documents; another such format adds a unit case of its own.

## 143. What a list of cards that moves nothing and the mark of an R package's current version add (LIST-JUMP, 2026-12-21)

The data table measures itself with its closed details hidden (api-and-ui.md R-UI-174, Q-UI-2545); a version is Current by its copies, a
remote's by the index it stores (formats/cran.md R-CRAN-024, Q-CRAN-120). Measured on the development machine (`darwin/arm64`, beside
other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Browser, `make ui-states` | three tests of `data-table.states.spec.ts`: a list alone, one in a group, a row opened and closed by hand; the time is the 200 ms of motion they wait for | 2.5 s per language | a list of three rows in the test | the job that runs `make ui-states`: 5 s [I] |
| Unit, `internal/formats/cran`, `internal/packages/view` | `TestR_CRAN_024_TheCurrentVersionOfARemoteIsItsStoredIndexs`, `TestR_CRAN_024_AVirtualIsAnsweredByOneMember`, `TestR_CRAN_024_AVersionsStateIsItsCopies` | milliseconds | indexes of one to three entries | none measurable |
| Web unit | one test of the package page's marks, one of the mark's words | under 0.5 s [I] | the fakes' package of three versions | none measurable |
| Integration, `cranremote` | one subtest in the installation of the area's one test: the version list of a remote, a local and the virtual over them | 0.5 s | four packages of 300 bytes | the job `integration`: 0.5 s |

No e2e leg and no client image: R sees the same documents. With 25 formats the cost stays the same: the list is one component, and only a
format with the hook `ViewCurrent` reads an index for a mark.

## 144. What the sentences of the bare numbers add (NUM-WHY, 2026-12-21)

Every number the web app shows says what it is (R-UI-300): `<quader-figure>` and `<quader-count>`, the counts of the shared components, the
bulk table's column Status, the check. Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit | `figure.spec.ts`, three cases: a figure by itself, a count inside a control, a header with two named counts | 0.17 s | none | 0.17 s on the web unit job |
| Web unit | two cases of a bulk's status in `download-words.spec.ts`; changed assertions in `page-header`, `disclosure`, `filter-panel`, `remote-downloads`, `upstream-registries`, `mirror-status`, `search-files` | the file 18 ms with its 22 cases; the others unchanged within noise | none | none measurable |
| Lint rule | `R-UI-300 a pill or a figure …` in `lint-rules.test.mjs`; the rule itself over `src/app` in `npm run lint` | under 2 ms; the rule over 981 files 95 ms [V] | sixteen template lines | none measurable |
| Renders | four screens `number-tip-header`, `-tab`, `-disclosure`, `-figure`, one kind each, 1,440 and 390 px, English and German | 1.4 to 2.7 s a screen, about 8 s a language [V] | the seed's | the render legs, once each |

No e2e case and no new set: a number's sentence is the same for every format. With 25 formats nothing grows.

## 145. What the setup and the screens of Hex add (HEX-12, 2026-12-22)

Mix and rebar3 snippets per class, the guide, the screen's upload, the README as the release's page and the key file in the panel
(formats/hex.md R-HEX-022, R-HEX-023, R-HEX-006). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V]
unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/hex` | `TestR_HEX_022_Snippets` (every snippet of both clients, three classes, four credential modes), `TestR_HEX_022_TheGuideGivesACIJobItsLines`, `TestR_HEX_023_AReleasesPageShowsItsReadme` | 0.00 s each; the package 0.38 s | a PEM of 800 bytes, one README | none measurable |
| Unit, `internal/api/v1`, `internal/repokeys` | `TestR_HEX_022_TheSetupWritesThePrimaryKey`, `TestR_HEX_006_TheFingerprintIsTheOneMixPrints` | 0.00 s each | one key of the test's | none measurable |
| Web unit | `hex-facts.spec.ts` (3), `hex-api.spec.ts` (2), `hex-upload-dialog.spec.ts` (2); one case each in `repository-content`, `repository-signing-keys` | 4 ms, 14 ms, 185 ms; the two cases under 0.1 s [I] | tars of a few hundred bytes | about 0.3 s on the web unit job |
| Renders | eleven screens of Hex's budget in `selection.ts`, of them new: `repository-hex-upload`, `repository-settings-hex`, `package-hex`, `package-version-hex-*`, `setup-hex-*` | 2.7 s to 18.3 s a screen; the new ones about 100 s a language | seven releases of about 5 KB, one upload; the remote `hex-cache` fetches one release | the render leg of a change that reaches Hex's screens |

No e2e case and no new set: Mix's and rebar3's own runs stay in Hex's e2e leg, which this package does not change. With 25 formats nothing
grows: each format's screens are bounded by its budget of twelve, and its setup is tested by its own unit tests.

## 146. What the Hex format's e2e leg adds (HEX-13, 2026-12-22)

The format's leg with one client image (Mix of `elixir:1.20.5-otp-29-slim` with the Hex client 2.8.0 and rebar3 3.28.1), the Hex test
upstream in the cluster and the nightly's `format-hex` (formats/hex.md R-HEX-021, R-HEX-027; Q-HEX-129 to Q-HEX-132). Measured on the
development machine (the cluster `linux/arm64` in kind on a new cluster, the unit tests `darwin/arm64`, beside other sessions' runs at a
load average of 9 to 14) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/hexstub` | `TestR_HEX_027_TheE2EStubServesItsPackageAndItsControl`: the e2e stub's package without a publication time, its control API behind its token | the package 0.76 s [V] | one package of a few hundred bytes in two builds | none measurable |
| Unit, `internal/tools/ciworkflows` | the format in `e2eFormats`, the formats without a leg down to generic and clamav; push cases (the stub, the e2e test, the client and the manifests, and Hex's files of shared packages start `hex`; `untrusted` and names that only hold `hex`, `hexdump` and `tohex`, start npm's leg alone), a pin case (rebar3's pin starts `hex`) and one screens case; its job and its minutes in the lanes | the package 25.4 s [V], the cases under a second of it [I] | none | the job `unit tests`: under a second [I] |
| Integration, unchanged | the areas `hexlocal`, `hexremote`, `hexvirtual` | as the sections of HEX-6 to HEX-CACHE | as there | nothing: no case is added |
| e2e, set `hex` | `TestR_HEX_021_HexClients` (the pins' releases, the edge with its certificate, the `401`, no host outside), `TestR_HEX_021_HexCases` (case 1 Mix: publish, information, lock, installs file, `304`, retirement and audit, a replaced release; case 2 rebar3: fetch and lock) | go test 38.7 s and 37.8 s: 7.9 s (2 s of it a timeout) and 30 s (case 1 23 s, case 2 3.5 s, the rest the installation) [V] | `acme_hello` and the stub's `tiny` in two builds, a few hundred bytes each | no other leg: `e2e (hex)` starts only on a change of Hex's own files or of its pins (`e2e-legs.sh`) |
| e2e, the step | `make e2e SET=hex`: the driver, the stub's image and pod, the client image loaded into kind, the go test, the evidence | 84 s the first time, 68 s the second [V] | as above | as above |
| e2e, the leg as a whole | `make dev-up`, the step, `make dev-down` | `make dev-up` 245 s, the step 84 s, `make dev-down` 3 s [V]; in CI about 9 runner minutes [I: the three measured, the cache's restore of both images and the artifacts' upload, as `format-vsx`] | the client image of 344 MB unpacked | a push that changes the format or its pins: about 9 runner minutes [I] |
| Client image | `quader-e2e-hexclients-mix`: the Hex archive and the rebar3 escript checked against their digests on the pinned image, the forwarder and the entrypoint | 39.6 s the first build on `linux/arm64` [V]; in CI only when the key of the set `hex` changes [I] | 344,166,076 bytes on `linux/arm64`, 328,664,164 on `linux/amd64` [V] | the job `clients images`, row `hex`: a lookup of about a minute on a hit [I], only on a run whose leg runs |
| Test upstream image | `quader-e2e-hexstub`: the stub as its own process | built by `e2e.sh` in the leg, a few seconds [I] | 9,843,954 bytes [V] | `e2e (hex)` only |
| Nightly, `format-hex` | the same leg in lane 2 after `format-vsx`: lanes 2 and 3 ended at 225 minutes, lane 1 at 260 (Q-ARCH-545) | 6.8 min [V] in the dispatch 51134052561 of 2026-12-22, 7 in `nightlyMinutes` (9 [I] before) | as above | lane 2: 223 to 230 minutes, still below lane 1's 260 |

Measured, not a test: Mix 1.20 installs Hex from `installs/hex.csv`, and OTP 29 refuses the modules of `hex-1.x.csv`'s build (Q-HEX-129);
Mix's daily check reads `installs/hex-1.x.csv` of the configured repository; `mix deps.update` does not take a replaced release (H-4687).
The plan's step of about 60 s was an estimate; the measured 68 to 84 s are the driver's, the stub's and the image's start, of which the go
test is 38 s. No render and no web unit is added. With 25 formats the cost stays a constant of the format's own: one leg started by its
own files and its pins alone, one image that no other leg loads, and one job in the nightly's lane that ended first. Not measured: the leg
on an amd64 runner and its minutes in CI; they come with its first runs.

## 147. What a format's signature through its data port adds (SIGN-PORT, 2026-12-21)

A format's code asks its data port for a signature and holds no opened key
([architecture.md](../spec/architecture.md) Q-ARCH-1503, [signatures.md](../spec/signatures.md) Q-SIG-537 to Q-SIG-539). Measured on the
development machine (`darwin/arm64`, beside other sessions' runs, load average 25 to 40) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repokeys` | `TestR_REPO_080_AnOpenedKeyIsHandedOutAsASignerThatIsNoKeyType`, `TestR_REPO_080_OpenRSASignerReadsTheSecretAndClearsIt` | 0.03 to 0.17 s and 0.05 to 0.12 s [V] | one RSA key of 2,048 bits, one ECDSA and one Ed25519 key, made in the test | the job `unit tests`: under 0.3 s [I] |
| Unit, `internal/formatdata/hex` | `TestR_HEX_006_ThePortSignsARegistryResourceAsTheKeyDid`: the port's signed file equals the one the key builds, byte for byte | 0.04 to 0.12 s [V] | the kit's two 2,048-bit keys, a payload of a few bytes | under 0.2 s [I] |
| Unit, `internal/formatdata/apk` | `TestR_APK_012_ThePortsSignersSignTheIndexesAsTheKeysDid`: the v2 and v3 indexes signed by the port's signers equal the ones the keys sign | 0.11 to 0.13 s [V] | the kit's two keys, one package entry | under 0.2 s [I] |
| Unit, `internal/archtest` | `TestR_REPO_080_NoFormatHoldsAPrivateKey`: the fixture and the current tree | 0.25 s and 0.05 s inside the package's run; 5 s alone, which is the typed load the package's other checks share [V] | a fixture module of six small files | under 0.3 s [I] |

No new integration case: the areas `hexlocal`, `hexremote`, `hexvirtual`, `apklocal`, `apkremote`, `apkvirtual`, `deblocal`,
`debvirtual`, `ollamaremote`, `repokeys` and `terraformlocal` run unchanged and show that no client's answer changed (17.8, 12.3, 5.5,
35.7, 5.4, 6.6, 135.1, 147.1, 13.3, 16.2 and 36.3 s for the packages, at load average 35 to 40 [V]; not compared with a run before the change). No e2e case and no render: no screen
changed. With 25 formats nothing grows: the check walks the format tree it already loads, and a format adds no case.

## 148. What ovsx's trusted publishing adds (VSX-TRUST, 2026-12-22)

ovsx trades a CI job's ID token for a token of one extension in one repository through the CI exchange (formats/vsx.md R-VSX-027,
Q-VSX-105 to Q-VSX-108, ci-federation.md Q-CI-149). Measured on the development machine (`darwin/arm64`, beside other sessions' runs)
[V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | five `TestR_VSX_027_The*` of `trusted_publishing_test.go`, `TestR_VSX_034_APipelinePublishesWithoutAToken` | 0.02 s together [V] | JSON bodies of bytes, one of 64 KiB for the bound; a fake exchange | none measurable |
| Unit, `internal/ci`, `internal/authz`, `internal/app`, `internal/httpserver`, `internal/auth` | one `TestR_VSX_027_*` each, `TestR_AUTH_001_TheExchangeOfOvsxBelowARepositoryIsAnAddress` | each under 0.01 s [V] | fixtures in memory | none measurable |
| Web unit | the case of ovsx in `client-setup.spec.ts` checks the two folds | no measurable change [I] | fakes in memory | none measurable |
| Integration in process, `vsxlocal` | `TestR_VSX_027_OvsxPublishesByTrustedPublishing`, one stack of its own with the OIDC stub | 3.7 s, the stack's start included (1.3 s on a quiet machine) [V]; the area 10.4 s (8.2 s before) [V] | three `.vsix` files of about 1 KB, five exchanges | the shard that runs `vsxlocal`: about 2 to 4 s [I] |
| Render, `setup-vsx-local`, `setup-vsx-virtual` | one picture more each: the pipeline's fold opened | about 1 s per picture [I] | the seed's `vsx` repositories | none: renders are not a CI leg's |

No e2e case: ovsx's requests are the ones its source sends (`registry.ts`, `trusted-publishing.ts` of ovsx 1.5.0), and the exchange is the
one npm's e2e case runs. With 25 formats the cost stays the format's own.

## 149. What keeping ovsx's token out of the URL adds (VSX-TOKENURL, 2026-12-22)

`api/version` of a VS Code extension repository is one constant answer, and a token in the query of a request below `/api/vsx/` is refused
(formats/vsx.md Q-VSX-110 to Q-VSX-112). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | `TestR_VSX_027_TheVersionIsOneConstantAnswerThatTakesTheTokenInTheHeader`, in place of the audience's case | 0.01 s [V] | the constant's 18 bytes | none measurable |
| Unit, `internal/auth`, `internal/api/dispatch`, `internal/app` | `TestR_AUTH_001_ACredentialInTheQueryIsRefusedBeforeAnyIsRead`, `TestR_AUTH_001_AQueryCredentialIsNamedBelowThePrefixOfTheFormatThatDeclaresIt`, `TestR_ARCH_008_RegisterRefusesAQueryCredentialOutsideTheFormatsPrefix`, `TestR_VSX_027_TheStageRefusesOvsxsQueryTokenExceptOnABastionsForward` | under 0.01 s each [V] | requests in memory | none measurable |
| Integration in process, `vsxlocal` | one subtest more of `TestR_VSX_027_R_VSX_028_ALocalRepositoryTakesOvsxPublish` (six reads of `api/version`); the query's refusal with and without the header; the audience's subtest of `trusted_test.go` replaced | 0.01 s the new subtest, 0.02 s the refusals' subtest [V] | the constant; one `.vsix` of under 2 KB, refused before its body is read | none measurable: the stack is the area's own |
| Integration in process, `vsxvirtual` | the assertion of `api/version` changed to the constant | unchanged [V] | none | none |

No e2e case: ovsx is not in the client image, and the constant and the refusal are the same for every client. Nothing grows with the
number of formats: a format that declares a query credential adds one unit case.

The connection test of a VS Code extension remote probes the registry's search with the remote's credential, so the stage Credential
judges it (formats/vsx.md Q-VSX-109, package VSX-CRED):

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` | `TestR_VSX_017_TheHintsNameAMistypedAddress` (eleven answers of the search), `TestR_VSX_017_TheRegistryStageReadsTheSearchAndAsksTheVersion` (eight cases) | under 0.01 s each [V] | answers of a few hundred bytes | none measurable |
| Unit, `internal/proxy/upstream` | `TestR_VSX_017_TheStageCredentialJudgesAVSXRemotesCredential`: five whole tests against one fake, a wrong token, none, the right one, a missing repository, open-vsx.org | 0.04 s [V] | answers of a few hundred bytes | none measurable |
| Integration in process, `vsxremote` | one subtest of `TestR_VSX_010_…`: seven unsaved connection tests against repositories of the installation; the stub's test names the extensions listed | 0.10 s the subtest [V]; the area 18 s | none more: the repositories and the stub's registry are the area's | about 0.1 s on the `vsxremote` leg |

## 150. What the cut of a streamed fill a check refuses adds (FILL-TRUTH, 2026-12-22)

What a remote's first client receives before the checks end (R-REPO-041), and the gate of a streamed body's digest before its tail
(R-MAL-013, Q-REPO-726). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_MAL_013_AStreamedFillPassesTheGateOfItsDigestBeforeItsTail`, two cases on the engine of the large-file tests | 0.01 s | bodies of 80 KiB | none measurable |
| Integration, `vsxremote` | `TestR_REPO_041_AStreamedFillACheckRefusesReachesItsClientCut`, two subtests in a stack of its own with the malware gate on | 0.4 s each; the test 4 s to 9 s with its stack's start | two `.vsix` of 97 KiB of incompressible bytes, the least that streams past the 64 KiB tail; one verdict row written | the shard that runs `vsxremote`: about 5 s [I] |

No e2e case and no client image: the cut is the engine's, shown once with one format's client of the stack. With 25 formats nothing grows.

## 151. What the mirror engine's one answer of a pre-release adds (MIRROR-PRE, 2026-12-22)

The engine marks a plan's pre-releases, and a plan that leaves versions out reads the bounds' answer (architecture.md Q-ARCH-1509,
repositories-and-proxy.md Q-REPO-729, Q-REPO-730). Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/mirror`, `internal/mirror/discover` | `TestR_REPO_051_TheEngineMarksThePreReleasesOfAPlanByTheFormatsDeclaration`, `TestR_REPO_051_APassLeavesOutThePreReleasesTheEngineMarks` (two cases), `TestR_REPO_051_TheBoundsLeaveOutAPreReleaseByTheirAnswer` | under 10 ms together | plans of three and four items | none measurable |
| Unit, `internal/formats/vsx` | one more version in `TestR_VSX_018_ThePlanIsTheNewestDeliveredVersionOfEveryPlatform`: a pre-release by its number alone, left out | under 1 ms more | one `.vsix` of about 1 KiB | none measurable |
| Kit, `testformat` | one subtest of `TestR_CUR_011_KitCheck28`: the mirroring test format passes, two defects fail check 28 alone | 0.13 s | the shared fixture | 0.13 s on the unit job |
| Kit, every format's conformance | check 28 plans the fixture's package once more under bounds without pre-releases | 0.08 s over the 18 formats that mirror, about 4 ms each | each Delivery fixture's | 0.08 s on the unit job |

No integration case and no e2e leg: the kit shows both rules for every format. A new format adds one plan of its fixture, a few ms.

## 152. What one rule of a pre-release for both engines adds (CAT-PRE, 2026-12-22)

The catalogue's engine, a download's planner, the mirror engine and a pass's bounds ask one `discover.PrereleaseRule`
(architecture.md Q-ARCH-1508, repositories-and-proxy.md Q-REPO-728). Measured on the development machine (`darwin/arm64`, beside other
sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/remotecuration/catalogue` | `TestR_CUR_007_TheEngineFlagsAPreReleaseByTheFormatsRule`: two more versions, and the rule with and without the declaration | under 5 ms | a fake catalogue of five version strings | none measurable |
| Unit, `internal/app` | `TestR_CUR_007_APreReleaseIsFlaggedByTheFormatsOwnRule`: npm and Open VSX besides, each version also asked flagged | 10 ms | version strings | none measurable |
| Unit, `internal/mirror/discover` | two more cases of `TestR_REPO_051_TheBoundsLeaveOutAPreReleaseByTheirAnswer` | under 1 ms | version strings | none measurable |

No new test elsewhere: the mirror engine's two tests take the rule as they took its parts, and kit check 22 already failed a catalogue that
flags without the declaration (`testformat.CatalogueFlagsPrereleases`). No integration case and no e2e leg; nothing grows with formats.

## 153. What six small test and documentation fixes add (TIDY-1, 2026-12-22)

A requirement ID under one heading (architecture.md Q-ARCH-1496), a preset's keys changed by a release (formats/hex.md Q-HEX-110), the
slots' test held by the event, a task's data ports kept from the process's hooks (Q-ARCH-1497), the screen's upload set held to
`formats.ScreenPublisher`, and Hex's bound of the entry names reached.
Measured on the development machine (`darwin/arm64`, beside other sessions' runs), one run each [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/coverage` | two subtests of `TestRuleViolations` over the fixture `req-two-headings`; the rule in every `-check` | milliseconds; `-check` on the real docs 0.54 to 0.78 s, as before (0.53 to 0.76 s) | four pages of a few lines | none measurable |
| Unit, `internal/tools/refdocs` | `TestR_ANS_061_TheScreensUploadIsOfferedForEveryFormatThatPublishesByTheScreen` | under 0.01 s | the UI's source file | none measurable |
| Unit, `internal/formats/hex/tarball` | the case "contents.tar.gz past 16 MiB of entry names" of `TestR_HEX_005_BoundsAreMarked` | 0.14 s; 1.8 s under `-race` | 4,097 empty files of 4,096-byte names, 23 MB of tar in 0.14 MB of gzip | about 1.8 s on the race unit job [I] |
| Unit, `internal/app` | `TestR_REPO_067_PortsComposedForATaskTakeOverNoHookOfTheProcess` (Q-ARCH-1497) | under 0.01 s | none | none measurable |
| Integration, `upstream` | the subtest "R-HEX-016 a release that changes the preset's keys …" of `TestR_REPO_067_Reconcile`, which also creates a second Hex preset after the drop | 0.22 to 0.66 s (two runs of the reconcile) | two key list rows of a byte | its shard: under 1 s [I] |
| Integration, `mirror` | `TestR_ARCH_016_AnAdministratorChoosesTheSlotsOfRunningWorkers`, its two holds of 600 ms and 2 s replaced by the stub's gate | 5.8 s, 8.8 s before | as before | its shard: about 3 s less [I] |

No e2e leg and no client image; none of these grows with the number of formats.

## 154. What curl in the Hex client image and the signed link's case add (HEX-14, 2026-12-22)

The set `hex` runs Mix's `curl` line of the setup, and a third case shows Mix and rebar3 fetching a tarball through a signed link of the
object store and refusing altered bytes, on which `hex.tarball.get` declares a client digest (formats/hex.md Q-HEX-57, R-HEX-027;
storage.md R-STOR-071). Measured on the development machine (the cluster `linux/arm64` in kind, the unit tests `darwin/arm64`, beside other
sessions' runs at a load average of 8 to 18) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/all` | `hex.tarball.get` in the row of `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck` | the package 0.6 s, as before [V] | none | none measurable |
| Kit, `internal/formats/hex` | check 20 now judges `hex.tarball.get`'s answers against the stored blob, in `TestR_HEX_001_Conformance` | within the package's run [V], milliseconds [I] | the kit's fixture | none measurable |
| e2e, set `hex`, case 3 | `TestR_HEX_021_R_STOR_071_MixAndRebar3CheckALink`: a local, a publish, the switch on, two fetches and two refusals | 11.2 s and 12.2 s [V] (18.1 s and 15.6 s in two earlier runs at a higher load) | one tarball of 5,120 bytes; the `307`'s `Location` 620 bytes | `e2e (hex)` only |
| e2e, set `hex`, `curl` | the pin's check and one `curl` of `public_key` per Mix setup | within the cases' seconds [V]; under a second together [I] | one PEM key of about 800 bytes per setup | `e2e (hex)` only |
| e2e, the step | `make e2e SET=hex` | 119 s and 82 s [V] (HEX-13: 84 s and 68 s) | as above | `e2e (hex)`: about 12 s more [I] |
| Client image | Debian's `curl` added | the image's build a few seconds more [I] | 357,273,348 bytes on `linux/arm64`, 13 MB more [V] | the job `clients images`, row `hex`, only when its key changes |

Not a test: both clients' behaviour at a redirect to another origin, logged once with a loopback probe in a container of the client image
(each sends the repository key to the first server and nothing to the second); Renovate's rule for OTP 29, checked with
`renovate-config-validator --strict` and a lookup run (Renovate 44). A change of `test/e2e/cmd/driver/links.go` or
`test/e2e/links_env_test.go` is shared code of the links' cases; this change makes it once. With 25 formats a format that declares adds one
such case of about 12 s to its own leg and nothing to another. The nightly's `format-hex` ran green for the first time in the
dispatch 51134052561 of 2026-12-22, in 6.8 minutes [V].

## 155. What three test and tooling fixes add (TIDY-2, 2026-12-22)

A catalogue ID under one heading (architecture.md Q-ARCH-1510), the restore's item store kept from the process's hooks (Q-ARCH-1511), and
two tests held by their event instead of a time. Measured on the development machine (`darwin/arm64`, at a load of 20 to 43 beside other
sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/coverage` | three subtests of `TestRuleViolations` over the fixture `catalog-two-headings`; the rule in every `-check` | milliseconds; `-check` on the real docs 0.52 to 0.76 s, as before (0.52 to 0.76 s) | five pages of a few lines | none measurable |
| Unit, `internal/app` | `TestR_HA_054_ARestoreOrAReplayTakesOverNoHookOfTheProcess` (Q-ARCH-1511) | 0.01 s | none | none measurable |
| Unit, `internal/app` | the subtest "a rotation that does not load" of `TestListenerTLSWiring`, which waits for the refused pair's count | 1.37 to 1.40 s over ten runs at a load of 41; 1.84 to 1.95 s before | as before | about 0.5 s less [I] |
| Unit, `internal/tfprovider` | the subtest "the wait ends first" of `TestR_TFP_007_ADestroyWaitsForItsJob`, whose wait is never spent | the test 0.00 to 0.01 s over ten runs; 0.05 to 0.06 s before | as before | none measurable |

No integration case and no e2e leg; none of these grows with the number of formats.

## 156. What the replay's own queue adds (RESTORE-KEYS, 2026-12-22)

The restore commands' replay queues declared jobs (architecture.md Q-ARCH-1512). Measured on the development machine (`darwin/arm64`,
integration instance 4, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/jobs` | `TestR_ARCH_016_ADeclaredQueueEnqueuesOnlyADeclaredKind` | milliseconds | none | none measurable |
| Unit, `internal/app` | `TestR_HA_054_TheReplaysQueueTakesTheIndexBuildOfEveryFormatWithKeys` | under 0.01 s | none | none measurable |
| Integration, `deblocal` | `TestR_DEB_032_APostRestoreReplaysAKeyPromotionWithTheCommand`: one installation, `quader admin post-restore` as a process, a second replica | 6.7 s with the binary up to date (20.3 s when it relinked) | one package of a few hundred bytes | its shard: about 7 s [I] |
| Integration, `rpmlocal` | the subtest "the replay of the delete trashes the restored file again and queues the build" of `TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore` | 0.50 s | the test's packages | its shard: under 1 s [I] |

No e2e leg and no client image; one Debian case stands for the composition every format shares, so none of these grows with the number
of formats.

## 157. What declaring every kind a format enqueues adds (REPLAY-KINDS, 2026-12-22)

Every job kind a format's code enqueues is declared, and the replay of a restored Terraform provider version queues its reindex
(architecture.md Q-ARCH-1513, ha-and-helm.md Q-HA-587). Measured on the development machine (`darwin/arm64`, integration instance 4,
at a load of 29 to 32 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/archtest` | `TestR_HA_054_AFormatEnqueuesOnlyDeclaredKinds`: the fixture and the current tree | 0.06 s and 6.2 s alone, of which the typed load the package's other checks share is about 5 s [V]; the check's own share inside the package's run not measured | a fixture module of seven small files | about 1 s [I] |
| Unit, `internal/formats/terraform` | the subtest "a backup's replay" of `TestR_TF_021_ARestoredVersionIsSignedWithTheKeysThatSignNow`, now with the reindex | 0.01 s [V] | as before | none measurable |
| Integration, `terraformlocal` | `TestR_TF_021_APostRestoreQueuesTheReindexThatSignsWithTheNewKey`: one installation, a key rotation, `quader admin post-restore` as a process, a second replica that runs the reindex | 6.25 s in the area's run with the binary up to date (27.8 s when it relinked) [V] | one provider archive under 1 KB | its shard: about 6 s [I] |

`TestR_TF_011_ABackupsReplayBringsARestoredProviderVersionBack` now also counts the queued reindex (1.4 s, as before). No e2e leg and no
client image. With 25 formats nothing grows: the check walks the format tree it already loads, and only Terraform's replay changed.

## 158. What the replay of an Ansible clearing adds (ANSIBLE-TOMB, 2026-12-22)

The replay of `ansible.tombstone.cleared` lifts what the clearing lifted, and a restore from the trash queues the reindex also after an
administrator's clearing (formats/ansible.md Q-ANS-170, Q-ANS-171, architecture.md Q-ARCH-1515). Measured on the development machine
(`darwin/arm64`, integration instance 4, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/ansible` | `TestR_ANS_029_TheReplayOfAClearingLiftsWhatTheClearingLifted` | 0.00 s | none | none measurable |
| Unit, `internal/formats/ansible` | the restore after a clearing in `TestR_ANS_012_TheRestoreOfATrashedArchiveDropsItsTombstoneAndQueuesTheReindex` | 0.00 s | the twin | none measurable |
| Integration, `ansiblelocal` | `TestR_ANS_029_TheReplayOfARestoresClearingListsTheVersionAgain`: the handlers in process, the replica's worker runs the reindex | 3.3 to 4.3 s over five runs | one archive of about a kilobyte | its shard: about 3.5 s [I] |
| Integration, `ansiblelocal` | the second half of `TestR_ANS_029_AReplayWithholdsADeletedVersionAgain` (kept, cleared by the administrator, then freed) | the test 1.75 s over two runs, 1.3 s before | as before | under 0.5 s [I] |
| Integration, `ansiblelocal` | the restore after a clearing in `TestR_ANS_012_TheRestoreOfATrashedArchiveBringsItsVersionBack` | the test 1.6 to 1.8 s over three runs, 1.3 to 2.4 s before | one archive more of the test's | under 0.5 s [I] |

The client view through `quader admin post-restore` was measured once and not kept as a test: the in-process case shows the same
listing, document, download and copy, and the command adds only the composition Q-ARCH-1512's Debian case already holds. No e2e leg and
no client image; only Ansible's handler changed, so nothing grows with the number of formats.

## 159. What the replay that shows what the source showed adds (ANSIBLE-JOURNAL, 2026-12-22)

Ansible's archives follow the platform's journal, each stored one too (formats/ansible.md Q-ANS-172, architecture.md Q-ARCH-1522,
Q-ARCH-1523). Measured on the development machine (`darwin/arm64`, beside other sessions' runs at a load of about 45) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/items` | `TestR_HA_054_AStoredFileIsJournaledForAFormatThatAsksForIt`, `TestR_HA_054_AnEntryBringsBackWhatItsDeletionHolds` | 0.00 s each | none | none measurable |
| Unit, `internal/formatdata/ansible` | `TestR_ANS_029_TheReplayOfAClearingFreesTheNumberTheSourceFreed`, in place of the clearing's table of ANSIBLE-TOMB | 0.00 s | none | none measurable |
| Unit, `internal/formats` | `TestR_ARCH_008_ValidateRefusesAStoredJournalBesideAnOwnJournal` (gone since Q-ARCH-1546); kit check 9 replays Ansible's removals too | 0.00 s | none | none measurable |
| Integration, `ansiblelocal` | `TestR_ANS_029_APostRestoreShowsEveryVersionAsTheSourceDid`: nine versions in one run of `quader admin post-restore` on a copy of the database (`Stack.RestorePoint`), in place of the two in-process replay tests of 1.8 and 3.3 to 4.3 s | 11.7 s | ten archives of about a kilobyte | its shard: about 6 s [I] |

The 53 sequences of the measurement (127.9 s before the change, 201 s after it with five more) are no test. No e2e leg and no client image.
With 25 formats nothing grows: a format that sets `StoredJournal` adds no test of its own.

## 159. What the checks header-word and press-moved add (RENDER-CHECKS, 2026-12-22)

Two checks of the renders ([web-ui.md](web-ui.md#renders-of-every-screen), api-and-ui.md Q-UI-2583, Q-UI-2584). Measured on the
development machine (`darwin/arm64`, beside other sessions' runs), over one pass of every screen in English and one in German, the German
one in two parts, with a measurement in the checks that is not kept [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Fixtures (`make ui-layout-test`) | five cases of `header-word` in `layout-checks.spec.ts`, three of `press-moved` in `presses.spec.ts`, each in three engines | 0.07 to 0.4 s a case of `header-word`, 0.1 to 1.4 s a case of `press-moved`; 8.6 s for the 24 runs together | pages of a few elements | the job `ui-layout-fixtures`: about 4 s, on its two workers [I] |
| Renders, `press-moved` | a listener on every press of every walk; at a screen's end the checks of the presses whose animations still ran | 0.13 to 0.15 ms a press, at most 0.8: 1.2 s over 9,051 presses in English, 1.0 s over 6,595 in German; the screens' ends 4.2 s and 4.5 s in all, at most 0.3 s each | none | about 1 s a leg of `ui-layout` (six legs, English) [I] |
| Renders, `header-word` | each light picture's first window height in German: the lists that stand as cards, measured as tables, each header word's best mark tried | at most 49 s over the 8,370 light pictures of the German pass (5.9 ms each, at most 113), measured with every list judged; the lists that stand as cards alone cost less | none | nothing measurable: the legs render English, where the check answers at once [I]; the German pass of a landing, at most 6 ms a light picture |
| Walks | `settleAct` before an act that follows a fold, in the walks of 35 screens | the 83 screens and kinds whose walks were named or share one: 589 s before and 629 s after, one run each at another load; the median screen 0.2 s more | none | about 2 to 3 s a leg: 40 s over six legs of three workers [I] |

What a format adds: nothing of its own; a format's screens are pictures of the pass, at the costs above.

## 160. What the replay that shows every npm version as before adds (JOURNAL-NPM, 2026-12-22)

npm's files follow the platform's journal (formats/npm.md Q-NPM-134, Q-NPM-135, architecture.md Q-ARCH-1524). Measured on the development
machine (`darwin/arm64`, beside other sessions' runs at a load of about 40) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/npm`, `internal/formats/npm` | `TestR_NPM_047_TheReplayTakesAndFreesANumberByWhatIsStored`, `TestR_NPM_047_AReplayedRestoreGivesThePackageItsLatestTag`; kit check 9 replays npm's removals too | 0.00 s each | the twin | none measurable |
| Integration, `npm` | `TestR_NPM_047_APostRestoreShowsEveryVersionAsTheSourceDid`: seven packages in one run of `quader admin post-restore` on a copy of the database, in place of the in-process replay test | 9.7 s; the replaced test 1.4 s | 14 tarballs of a few hundred bytes | its shard: about 8 s [I] |
| Integration, `backup` | two npm replay tests in place of six; the reinstate's go with the command | 2.9 and 2.0 s; the six 20.5 s, of which 9.6 s with a build of the binary | six tarballs of a few hundred bytes | its shard: about 10 s less [I] |
| Integration, `files` | the replay of a move the database holds, with the source stored again, in `TestR_STOR_019_CopyAndMove` | under 0.1 s of the test's 3.2 s | two files of two bytes | none measurable |
| Integration, `terraformlocal` | `TestR_TF_021_APostRestoreQueuesTheReindexThatSignsWithTheNewKey` runs on a copy of the database taken at the restore point, where it ran on the source's own | 14.4 s with a relink of the binary, 27.8 s with one before | as before | none measurable [I] |
| e2e, `backup` | the restore from the trash can through the API in place of the command in a pod | not run | as before | none [I] |

The 61 sequences of the measurement (78.6 s before the change, 110 s after it) and the 800 publishes of the journal object's cost (62 s) are
no tests. No e2e leg and no client image. With 25 formats nothing grows: npm sets no `StoredJournal`, and a format that moves onto the
platform's journal brings one case of its own.

## 161. What the replay that shows every Debian package file as before adds (JOURNAL-DEB, 2026-12-22)

Debian's files follow the platform's journal (formats/debian.md Q-DEB-302, Q-DEB-303, architecture.md Q-ARCH-1526). Measured on the
development machine (`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/deb`, `internal/formats/deb` | `TestR_DEB_032_OnlyTheCoordinatesOfAFileAreReplayed`, `TestR_DEB_032_AReplayedChangeKeepsTheBoundsOfARepository`, `TestR_DEB_032_AnIndexTheReplayLeftBehindIsNotServed`; kit check 9 replays Debian's removals too | 0.00 s each | the twin | none measurable |
| Integration, `deblocal` | `TestR_DEB_032_APostRestoreListsEveryPackageFileAsTheSourceDid`: ten packages in one run of `quader admin post-restore` on a copy of the database, in place of three replay tests in process | 14.7 s; the three replaced were not measured | 13 packages of a few hundred bytes | its shard: about 12 s [I] |
| Integration, `postgres` | the serve-facts kind `deb_suite` in place of `deb_local`, in `TestDebMigrations` | as before | rows only | none measurable |

The 82 sequences of the measurement (129.5 s before the change, 164.9 s after it) are no test. No e2e leg and no client image. With 25
formats nothing grows: the case is Debian's own, and another format whose index a job builds adds one check to its own case.

## 162. What an index withheld after a restore adds (INDEX-WAIT, 2026-12-22)

RPM and Alpine refuse an index that names a file a restore's replay took out, on Debian's mechanism (architecture.md Q-ARCH-1534). Measured
on the development machine (`darwin/arm64`, beside other sessions' runs at a load of about 40) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/indexhold`, `rpm`, `apk` | `TestR_REPO_081_AWithheldIndexAnswers503AndSaysWhy`, `TestR_RPM_012_AWithheldRootServesNoMetadata`, `TestR_RPM_012_TheMetadataOfARootAreItsUnit`, `TestR_APK_009_AWithheldDirectoryServesNoIndex`, `TestR_APK_009_TheIndexesOfALocalDirectoryAreItsUnit` | 0.00 s each | none | none measurable |
| Unit, `internal/archtest` | `TestR_REPO_081_AFormatThatBuildsAnIndexWithholdsIt`, on the tests' one typed load of the tree | 0.1 s | a fixture of three small packages | none measurable |
| Integration, `rpmvirtual` | `TestR_RPM_012_AfterARestoreNoIndexNamesAFileThatIsNotServed`: one run of `quader admin post-restore` on a copy of the database, both repositories read before and after the builds | 20.2 s, of which the command 7.4 s; 40.6 s with a build of the binary | seven packages of a few hundred bytes | its shard: about 18 s [I] |
| Integration, `apkvirtual` | `TestR_APK_009_AfterARestoreNoIndexNamesAFileThatIsNotServed`: the same, and the repository without a signing key | 19.2 s | seven packages of about 600 bytes, four keys of 2,048 bits | its shard: about 17 s [I] |
| Integration, `postgres`, `querybudget` | the serve-facts kind `index_unit` in place of `deb_suite` | as before | rows only | none measurable |

What the clients do on the 503 (Q-RPM-203, Q-APK-79) was run once by hand and is no test. No e2e leg and no client image. With 25 formats
nothing grows by itself: the check is tested once, and a new format that builds its index in a job adds a restore to a case of its own.

**INDEX-WAIT-2** (2026-12-22) adds no restore: the three restores of the areas also hold a package deleted just before the restore point
(architecture.md Q-ARCH-1535). Two or three runs each, beside a render pass and other sessions' runs [V]:

| Tier | What it adds | Run time of the whole test | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `rpmvirtual` | two roots, one with only the virtual repository's build outstanding | 29.9, 24.7 and 20.8 s, before 20.2 s | four packages of a few hundred bytes | its shard: about 3 s [I] |
| Integration, `apkvirtual` | one directory | 13.5 and 13.9 s, before 19.2 s under a higher load | two packages of about 600 bytes | its shard: under 1 s [I] |
| Integration, `deblocal` | two suites, one as RPM's | 13.5 and 11.3 s, before 14.7 s | four packages of a few hundred bytes | its shard: about 1 s [I] |
| Integration, `backup` | `TestR_BAK_022_ARestoreBuildsEveryIndexInFullWhateverBuildWaited`: the restore's fix-ups on rows, no restore; since RESTORE-FULL (Q-ARCH-1543) `quader admin post-restore` on the same rows too | 1.8 s, of which the second command 0.1 to 0.2 s | 21 repository and 15 job rows, the job rows twice | its shard: about 2 s [I], RESTORE-FULL under 0.5 s of it [I] |
| Unit, `rpm`, `archtest`, web | a case each in tests that stand | under 0.1 s | none | none measurable |
| Render, `repository-settings-deb-virtual` | the state `index`, six pictures, in English and in German | about 2 s [I] | none | its part of `ui-layout`: about 4 s [I] |

## 159. What a key per set of client images adds (CLIENT-KEYS, 2026-12-22)

A set's key takes the set's own rows, and a leg builds a set the cache has lost (architecture.md Q-ARCH-1528, Q-ARCH-1529). Measured on
the development machine (`darwin/arm64`, load 60 to 90 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | `TestClientImagesASetsKeyHoldsNothingOfAnotherSet`: 30 runs of the script with stubs over six sets, a fixed number | 5.2 s of wall, 5.0 s of CPU | none | the unit job: under 3 s [I] |
| Unit, `internal/tools/ciworkflows` | `TestClientImagesALegBuildsWhatTheCacheHasLost`: two runs with stubs | 0.3 s | none | the unit job: under 0.5 s [I] |
| Unit, `internal/tools/ciworkflows` | `TestTheRowsOfAClientImageSetNameWhatItsBuildReads`, `TestTheClientImagesActionSavesOnlyInTheBuilder` and the leg's step | 0.03 s | none | none measurable |

What it takes from the pipeline: 21 of the 31 commits that changed an input of a client image between 2026-11-29 and 2026-12-22 rebuilt
every set; one would have [V, replayed over `main`]. No e2e leg gains time on a hit; a loss costs the leg that set's build, 26 to 231 s
with its save in two runs of 2026-12-22 [V]. With 25 formats the key test costs the same.

## 163. What the replay that serves every image as before adds (JOURNAL-OCI, 2026-12-22)

OCI's files follow the platform's journal (formats/oci.md Q-OCI-358, Q-OCI-359, architecture.md Q-ARCH-1532, Q-ARCH-1533). Measured on the
development machine (`darwin/arm64`, load about 40 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/oci`, `internal/formats`, `internal/items` | `TestR_OCI_033_ATagNamesEveryFileOfItsImage`, `TestR_OCI_033_AReplayedRemovalTakesWhatNamesTheFileAndTheLayersItLeavesUnnamed`, `TestR_OCI_033_AReplayedTagGetsItsVersionAndPublishesNothing`, `TestR_ARCH_008_ValidateRefusesAnItemLinkerWithoutAStoredJournal`, a case of the journal's entries; kit check 9 replays OCI's removals too | 0.00 s each | the twin | none measurable |
| Integration, `ocilocal` | `TestR_OCI_033_APostRestoreServesEveryImageAsTheSourceDid`: 13 image names in one run of `quader admin post-restore` on a copy of the database, in place of the replay tests in process here and in `oci` | 15.7 s; the replaced were not measured | files of a few hundred bytes | its shard: under 15 s [I] |

The 87 sequences of the measurement (four runs of 5 to 7 min after the change, as many before it) are no test. No e2e leg and no client image. With
25 formats nothing grows: the case is OCI's own, and Ollama's would replace the one it has.

## 164. What the replay that serves every model as before adds (JOURNAL-OLLAMA, 2026-12-22)

Ollama's files follow the platform's journal as OCI's do (formats/ollama.md Q-OLL-77 to Q-OLL-79, architecture.md Q-ARCH-1539), and the catalog
leaves out what lies in the trash can (formats/oci.md Q-OCI-360). Measured on the development machine (`darwin/arm64`, load 12 to 35 beside
other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ollama` | `TestR_OLL_020_ATagNamesEveryFileOfItsModel`, `TestR_OLL_020_AReplayedRemovalTakesWhatNamesTheFileAndTheLayersItLeavesUnnamed`, `TestR_OLL_020_AReplayedTagGetsItsVersionAndPublishesNothing`, `TestR_OLL_020_ARestoredModelNeedsEveryFileItNames`, `TestR_OLL_005_RemovingANameTakesAListWithItsChildren`; two older ones of the mark rewritten; kit check 9 replays Ollama's removals too | under 0.01 s each | the twin, files of bytes | none measurable |
| Integration, `ollamalocal` | `TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid`: 13 model names in one run of `quader admin post-restore` on a copy of the database, in place of the two tests of the mark (0.5 s and about 2 s without the installation's start) | 11.5 s, 29.4 s with a build of the binary; the area 19.2 s, 9.8 s before | files of a few hundred bytes | its shard: about 10 s [I] |
| Integration, `oci` | an image in the trash can in `TestTheCatalogPageOfARepositoryListsTheNamesWithAManifest` | two statements | rows only | none measurable |

The 88 sequences of the measurement (two runs of about 2 to 3 min before the change, as many after it) are no test. No e2e leg and no client
image. With 25 formats nothing grows: the case is Ollama's own.

## 165. What the replay that shows every NuGet version as before adds (JOURNAL-NUGET, 2026-12-22)

NuGet's files follow the platform's journal, and its own entries decide only a number the restored database does not hold
(formats/nuget.md Q-NUGET-259, architecture.md Q-ARCH-1542). Measured on the development machine (`darwin/arm64`, load about 30 beside
other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/nuget`, `internal/formats/nuget` | `TestR_NUGET_033_TheEndStateOfANumberDoesNotDependOnTheOrderOfItsEntries` on the new rule, `TestR_NUGET_033_NoEntryAboutANumberChangesOneWhoseVersionTheDatabaseHolds`; kit check 9 replays NuGet's removals too | 0.00 s each | the twin | none measurable |
| Integration, `nuget` | `TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid`: 16 package names, seven of them with a forged entry, in one run of `quader admin post-restore` on a copy of the database | 22.9 s | 25 files of a few hundred bytes | its shard: about 20 s [I] |
| Integration, `backup` | the five replay tests of NuGet in process are gone | 7.9 s less | | its shard: about 7 s less [I] |

The 111 sequences of the measurement are no test. No e2e leg and no client image. With 25 formats nothing grows: the case is NuGet's own.

## 166. What the sweep of layers no model names adds (SHARED-LAYER, 2026-12-22)

`ollama-sweep` on the frame it shares with `oci-sweep` (formats/ollama.md Q-OLL-80, Q-OLL-81, architecture.md Q-ARCH-1545). Measured on the
development machine (`darwin/arm64`, load 25 to 40 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ollama` and `/oci` | `TestR_OLL_005_APurgeLeavesTheRowsAnotherFileNeeds`, `TestR_OLL_005_ALayerATrashedModelNamesIsDeletedIntoTheTrashAlone`, `TestR_OLL_005_APermanentRemovalLeavesWhatADeletionInTheTrashNeeds`, `TestR_OCI_007_AManifestKeepsItsRowWhileAnotherDeletionHoldsIt` | under 0.01 s each | the twins, files of bytes | none measurable |
| Integration, `ollamalocal` | `TestR_OLL_020_ALayerOnlyDeletedModelsSharedLeavesWithTheSweep`: eight subtests on the area's shared installation | 4.4 s | models of four files of a few hundred bytes | its shard: about 4 s [I] |
| Integration, `ollamalocal` | three model names more in `TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid`, each with a run of the task | 2.2 s | the same | its shard: about 2 s [I] |
| Integration, `ocilocal`, `mavenlocal` | a layer a trashed image names, and a run while deletions are paused, in `TestR_OCI_018_WhatTheTrashHoldsIsReachable`; the pause in the snapshot sweep's subtest | one or two runs of a sweep each | bytes | none measurable |
| Unit, `internal/formats/ollama` and `/oci` | a push writes the row a stored manifest lost: `TestR_OLL_005_APushWritesTheRowAStoredModelLost` (nine cases), `TestR_OCI_007_APushWritesTheRowAStoredManifestLost` (three) | under 0.01 s each | the twins, files of bytes | none measurable |
| Integration, `ollamalocal` | the guard of a manifest without its row: a ninth subtest on the shared installation, three such names and a neighbour | 2.2 s | seven pushes of files of a few hundred bytes | its shard: about 2 s [I] |
| Integration, `ocilocal` | two subtests in the installation of `TestR_OCI_019_TheSweepRemovesOnlyUnreferencedBlobsAfterTheGrace`: the guard, and an image deleted twice whose one deletion was purged | 1.3 s and 0.6 s | files of a few hundred bytes | its shard: about 2 s [I] |

A measurement, run once and not kept: the guard's query over 860,000 items, 100,000 of them in the trash can (seeded by SQL in 26 s), whose
numbers stand in formats/oci.md Q-OCI-71.

No e2e leg and no client image. With 25 formats nothing grows: a format that shares files gives the frame three statements and tests those.

## 167. What a symbol package's own rows and the check of stored builds add (SYMBOL-PUSH, 2026-12-22)

A symbol package's rows belong to its file (formats/nuget.md Q-NUGET-262), the own deletion journal of a format is gone (architecture.md
Q-ARCH-1546), and a stored build is checked again after a point-in-time restore (backup-and-restore.md R-BAK-022). Measured on the
development machine (`darwin/arm64`, load 28 to 45 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/nuget`; web unit | `TestR_NUGET_020_ASymbolPackageInTheTrashCanLeavesItsPlaceFree`; the refusal's sentence, a row of the table in `trash-model.spec.ts` | under 0.01 s each | the twin | none measurable |
| Unit, `internal/formats` | gone: the rule and the kit's comparison of an own journal, with their tests | | | none measurable |
| Integration, `nuget` | `TestR_NUGET_020_ASymbolPackageInTheTrashCanDoesNotBlockTheNextPush`: two repositories, one replica | 2.8 s | symbol packages of 8 KB | its shard: about 3 s [I] |
| Integration, `nuget` | `TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid`: four package names with symbols, the PDB asked for beside them, the restored replica indexing | 30.4 s, 22.9 s before | symbol packages of 8 KB | its shard: about 7 s [I] |
| Integration, `backup` | `TestR_BAK_022_AStoredBuildIsCheckedAgainAfterARestore`: one installation, two starts of its replica, one run of `quader admin post-restore` | 7.3 s; a format's case about 0.1 s of it after the restore | one package under a kilobyte per format | its shard: about 7 s [I] |

No e2e leg and no client image. With 25 formats only one whose requests ask for a stored build adds a case to the last test: two repositories,
one package and about 0.1 s, in the one installation.

## 168. What holding every format to a file deleted twice adds (TRASH-TWICE, 2026-12-22)

Kit check 36 and one case per repaired format on PostgreSQL (storage.md Q-STOR-857, Q-STOR-858, architecture.md Q-ARCH-1548). Measured on
the development machine (`darwin/arm64`, load about 26 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Kit, every format's `TestR_ARCH_010_Conformance` | check 36: five histories, two cases for a format that takes the coordinates again; a format's own two files deleted apart | 0.00 to 1.15 s a format, 6.7 s over all 24 | what the fixtures store already, files of bytes | the unit job: about 7 s of processor time, spread over its packages [I] |
| Unit, `formattest/testformat` | `TestR_STOR_022_KitCheck36`: passes, a refusing publish, a checksum over the publish times (0.01 s), the defect `purge-by-coordinates`, the missing fixture | below 1 s | files of 200 bytes | none measurable |
| Integration, `pypilocal`, `mavenlocal`, `vsxlocal`, `huggingfacelocal` | a case each inside the area's existing test: no installation of its own | 0.1 to 0.5 s each | files of bytes | its shard: below 1 s [I] |

No e2e leg and no client image. A new format adds its own run of the check, on average 0.3 s, and nothing to another format's.

## 169. What entries that fail alone and a manifest that finds its row again add (TRASH-REST, 2026-12-22)

The purge and its sibling jobs pass an entry that fails (storage.md Q-STOR-859), the sweeps write a lost manifest row again (formats/oci.md
Q-OCI-362), and a bundle without its tarball brings back no npm version (formats/npm.md Q-NPM-136). Measured on the development machine
(`darwin/arm64`, load 20 to 45 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `items`, `jobs`, `blob`, `formatdata/layersweep`, `formats/npm`, `formats/oci` | the pause and the stored reason; `Failures`; the count of a run; a name that fails and a manifest read again; the bundle; the row from stored bytes | milliseconds each | none, or fixtures of bytes | none measurable |
| Integration, `files` | `TestR_STOR_022_ADeletionThatCannotBePurgedStopsNoOther` and `TestR_STOR_023_AFileThatCannotComeBackStaysAlone`, over the store and the test's hook | 3 to 4 s each | files of one byte | its shard: about 7 s [I] |
| Integration, `cleanup` | `TestR_STOR_045_AFileThatCannotBeRemovedKeepsNoOtherInTheCache`; the dispatch's existing case with a rule that cannot be read | 1.4 s idle, 6.8 s loaded | five rows, files of one byte | its shard: about 2 s [I] |
| Integration, `ocilocal`, `mavenlocal`, `ollamalocal`, `npm` | a name that fails, a version that fails; the lost row healed by the sweep in place of the second push; one publish more | 1.4 to 3 s for `ocilocal`, below 1 s for the others | files of bytes | its shard: about 3 s in all [I] |
| Web unit, `trash.spec.ts` | the notice, the row, the emptied trash can that is not empty | 0.05 s | fakes | none measurable |
| Render, `trash-admin` | the state `purge-failed`: two widths, two schemes, answered in the browser | a few seconds [I] | none | the part that holds the screen: a few seconds [I] |

No e2e leg and no client image. A new format adds nothing: the walks are shared, and the case per sweep belongs to the sweep.

## 170. What the order of the users, the sorts' comparison and the press check's calls add (POLISH-9, 2026-12-22)

The users are listed by the name shown (api-and-ui.md Q-UI-2610), a list's sorts are compared with the API description (architecture.md
Q-ARCH-1549), and a press can be judged by the answers of open calls (Q-UI-2612). Measured on the development machine (`darwin/arm64`,
load 20 to 75 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_API_011_EveryListsSortsAreTheDescriptions`, `TestR_LIM_034_TheUsageListsNameEveryKindOfCaller` | 3.5 s and 0.00 s | the package's source | about 3 s [I] |
| Web unit, lint rules | one case of `data-table.spec.ts`, one of `user-list-table.spec.ts`, one of `lint-rules.test.mjs` | under 0.1 s each | a few lines | none measurable |
| Fixtures (`make ui-layout-test`) | three cases of `presses.spec.ts`, each in three engines | 0.2 to 0.4 s each | a page of a few elements | the job `ui-layout-fixtures`: about 1 s [I] |
| Integration, `identity` | `TestR_UI_024_UsersAreInTheOrderOfTheNamesTheyShow`: pages of one, both directions, names changed between pages | 4.6 s | seven users | its shard: about 4 s [I] |
| Walks | `settleAct` before each section of a repository's settings, before the connection test of eleven forms and before five other acts | of the first 19 screens named, 29 renders: 516 s before and 496 s after, one run each, the second at a lower load | none | not measurable |

The calls' half of the press check runs only when asked for. With 25 formats nothing grows: a format's lists are read by the one unit test.

## 171. What signing the revocation journal adds (JOURNAL-SIGN, 2026-12-23)

Every entry of the revocation journal is signed and a restore replays signed ones alone (ha-and-helm.md Q-HA-588 to Q-HA-591). Measured on the
development machine (`darwin/arm64`, load 15 to 40 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/journal`, `/replay`, `/ship`, `internal/backup/restore`, `internal/secrets`, `cmd/quader` | the signature and each reason for a refusal, a key the ring lacks, a forged version over a signed one, the time a key signed until, the flag, the status column | under 0.01 s each | entries of bytes | none measurable |
| Web unit; chart | one row of the card "Stored-secret keys"; the key ring's mount and `postRestore.extraArgs` in the case of the post-restore Job | under 0.1 s each | | none measurable |
| Integration, `backup` | `TestR_HA_054_AForgedEntryIsNotAppliedAndTheEntryItReplacedIs`: shipper and replayer in process, an overwritten, a planted and a deleted object in a versioned bucket | 4.0 to 6.3 s, 0.1 s of it the three replays | four objects of about 300 bytes | its shard: about 5 s [I] |
| Integration, every area that plants or replays entries | the existing tests sign what they plant | none measurable | the same | none measurable |

A measurement, run once and not kept: signing takes 7.4 µs per entry of 300 bytes (4.8 KB in 26 allocations). No e2e leg and no client image.
With 25 formats nothing grows: a signature does not know the format.

## 172. What the names of the download queue add (SRF-QUEUE-1, 2026-12-23)

The queue and the upstream catalogue tell a caller only names the caller may read (remote-curation.md Q-CUR-343). Measured on the
development machine (`darwin/arm64`) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | the queue, the syncs, the `409`s, the index, the unlisted remote, the catalogue and what a start may name | about 0.05 s together | a handful of rows in memory; 100,001 short names for the bound | none measurable |
| Integration, `repository` | `TestR_CUR_005_APartialReadersQueueHoldsItsNamesAlone`: the statements narrowed to names | 3.6 s, nearly all of it the stack and the replica | thirteen seeded rows | its shard: about 4 s [I] |

With 25 formats nothing grows: the decision is the listing's, and no case names a format's client.

## 173. What one spelling of a `.vsix`'s members adds (SRF-VSX-1, 2026-12-23)

A `.vsix` unpacks to the `package.json` Quader checked (formats/vsx.md Q-VSX-118, Q-VSX-119; architecture.md Q-ARCH-1586, Q-ARCH-1587).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_AReservedNameHasOneSpelling`, `TestR_ARCH_028_AUnicodePathOfEitherHeaderIsAName`, `TestR_ARCH_028_JSONObject` | under 0.01 s each | archives of a few hundred bytes, one of 9 KB | none measurable |
| Unit, `internal/formats/vsx/vsix` | `TestR_VSX_014_AMemberHasOneSpellingInTheArchive`, `TestR_VSX_014_TheIdentityIsReadAsTheEditorReadsIt` | under 0.01 s each | `.vsix` files of about 1 KB | none measurable |
| Unit, `internal/formats/vsx` | `TestR_VSX_010_ASearchPastItsHitsIsAnEmptyPage`, rows more in three `TestR_VSX_010_*` | under 0.01 s | three rows | none measurable |

The installs with code-server and the read of 30 extensions of open-vsx.org were measurements, run once; nothing of them is kept. With 25
formats a format adds one row to its own refusal table: the guard is tested once.

## 174. What the pictures of projects and repositories add (ICON-1, 2026-12-23)

Users, projects and repositories share one mechanism for their picture and its cut (api-and-ui.md R-API-055, Q-API-616 to Q-API-626). Measured
on the development machine (`darwin/arm64`, go1.27.5, load 28 to 40 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/avatar` | the cases of the cut, a second frame header, the turned picture, the estimate against what a decode allocates, the bounds at 1,048,576 pixels | the package 14.3 s, most of it the tests that were there | pictures of 64 to 200 pixels made in the test, headers alone for the estimates | below 1 s [I] |
| Unit, `internal/api/v1` | who sets a picture, a hidden owner against a missing one, the tag of a changed cut, the rate class, a repository's tag | below 0.1 s each | fakes | none measurable |
| Integration, `api` | `TestR_API_055_ThePicturesOfAProjectAndARepository`: set, two changes with one tag, anonymous reads, `upstream`, a move, a delete that queues both images | 2.7 s | three PNGs of a few hundred bytes | its shard: about 3 s [I] |
| Integration, `upstream`, `conventions` | two rows more in the guards of `upstream`, a table more in the list | none measurable | one blob row | none measurable |
| Nightly, `make test-performance` | the slowest accepted pictures, now 16 inputs | 24 s in all, 9 s of it building the inputs | made in memory | the nightly alone |

No e2e leg and no client image. With 25 formats nothing grows: a picture does not know the format.

**The slowest accepted pictures.** The least CPU time of seven runs of the whole of `Process`, both PNGs included, at 1,024 x 1,024 pixels
(the last row 968 x 968). The budget is 1 s, the margin of the slowest 4.2.

| Input (bytes) | CPU |
|---|---|
| PNG, 8-bit RGBA, Adam7, Paeth (1,047,140) | 236 ms |
| PNG, 16-bit RGBA, Adam7, Paeth (1,040,630) | 230 ms |
| PNG, 16-bit RGBA, Paeth (1,038,872) | 143 ms |
| PNG, noise of 16 colours, zoom 4 (921,807) | 128 ms |
| JPEG baseline, noise (1,018,187) | 125 ms |
| JPEG progressive, 3 components, 46 scans, dense (992,878) | 107 ms |
| JPEG progressive, gray, 48 scans, at the visit limit (1,044,844) | 96 ms |
| JPEG progressive, 3 components, 10 scans (1,042,793) | 95 ms |
| WebP lossless, one bit a pixel (131,106) | 90 ms |
| JPEG progressive, gray, 10 scans (1,032,653) | 85 ms |
| PNG, noise of 2 colours, zoom 4 (337,147) | 71 ms |
| JPEG progressive, 3 components, AC refinement, at the limit (6,594) | 68 ms |
| JPEG progressive, gray, AC refinement, at the limit (2,501) | 59 ms |
| JPEG progressive, 4 components, DC scans, at the limit (95,550) | 58 ms |
| JPEG progressive, 3 components, DC scans, at the limit (98,678) | 56 ms |
| JPEG progressive, gray, DC scans, at the limit (98,928) | 46 ms |

**The level of the encoder**, a measurement not kept as a test: an icon of 256 x 256 pixels of noise costs at `png.BestCompression` 0.12 s for
two colours, 0.60 s for eight, 2.15 s for twelve and 0.73 s for sixteen, and 5 to 12 ms at the default level. The icons of real photos and
drawings are 2 to 6 % larger at the default level, one flat banner 22 % (3,244 to 3,955 bytes).

## 175. What the crop dialog adds (ICON-2, 2026-12-23)

One card and one dialog for every kind of picture (api-and-ui.md R-UI-051, R-UI-301). Measured on the development machine (`darwin/arm64`,
load 50 to 120 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit, `shared/picture/` | the browser's formula against the server's `cut-cases.json`; what a chosen file is refused for and reduced to; the card and the dialog on the profile: 54 tests | under 0.1 s each | files of bytes, a decoder of the test | below 1 s [I]; the 128 lines of the old card's tests are gone |
| States in Chromium, `picture-dialog.states.spec.ts` | the looks in both schemes and widths; a real pointer, wheel and two fingers; 390 by 700 px; a photo with EXIF orientation 6: 8 tests | 8.7 s, once per language | pictures of at most 640 x 480 pixels drawn in the test | `ui-states`: about 17 s |
| Renders | the screen `profile-avatar` with two states; the documentation's shot `avatar-crop` | 13 s; 4 s | one drawn picture | the renders: about 17 s |
| e2e, `15-avatar` | the journey goes through the dialog and changes the cut; no journey more | not measured since the change | one small PNG | `access-long`: a few seconds [I] |

With 25 formats nothing grows: the dialog does not know the format.

## 176. What the source's gates of a copy add (SRF-COPY-1, 2026-12-23)

A copy or move takes only what the caller could download from the source (storage.md Q-STOR-865, Q-STOR-866). Measured on the
development machine (`darwin/arm64`, load 25 to 32 beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/files`, `internal/items`, `internal/api/v1` | every gate of a download for a copy and a move, the writer's pass, what the source keeps, a replaced file, the names of a message, the upload limit, a hidden target and trash repository, the codes of the API | under 0.01 s each, the codes 0.25 s (they type-check the packages, as before) | rows in memory | none measurable |
| Web unit and states | the sentences of the new codes, the count, one state of the dialog | under 0.1 s; the state's pictures about 1 s [I] | | none measurable |
| Integration, `files` | three cases of `TestR_STOR_019_CopyAndMove`: a file with malware, a file replaced after the plan, a path that holds nothing | 0.06 s, 0.05 s and under 0.01 s | three files of bytes | none measurable |
| Integration, `npm` | one more copy at the end of `TestR_NPM_050_…`: the described version, blocked by a rule | about 0.3 s [I] | the 1 KB tarball the test has | none measurable |

A measurement, run once and not kept: a dry run of 2001 files in one request took 16 to 18 s, with the malware protection on as well as
off, and 25 to 36 s in a busier minute; the same dry run before the change took 19 to 39 s. The gates are 2.1 to 3.0 ms of each file with
the malware protection on, about a sixth of the copy; the rest is the savepoint and the statements of each unit, as before. No e2e leg and
no client image. With 25 formats nothing grows: the gates are the platform's, and one format's test shows a delivery rule.

## 177. What one reading of a conda record adds (SRF-CONDA-1, 2026-12-23)

A record of a conda channel is one document to every client (formats/conda.md Q-CONDA-76, Q-CONDA-77; architecture.md Q-ARCH-1593).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_CompactJSON` | under 0.01 s | documents of a few bytes | none measurable |
| Unit, `internal/formats/conda/condapkg` | `TestR_CONDA_005_WhatTwoReadersReadDifferentlyIsRefused`, `TestR_CONDA_005_WhatARecordKeepsAndLeavesOut` | under 0.01 s each | `index.json` files of about 100 bytes, one `.conda` of 1 KB | none measurable |
| Unit, `internal/formats/conda/repodata` | `TestR_CONDA_018_ARecordIsHeldToItsFileName` | under 0.01 s | 15 indexes of about 100 bytes | none measurable |

The runs with conda, mamba and pixi and the read of twelve public indexes were measurements, run once; nothing of them is kept. With 25
formats nothing grows: `CompactJSON` is tested once, and a format that uses it adds a row to its own refusal table.

## 178. What the check of a conda index for addresses adds (SRF-CONDA-2, 2026-12-24)

A conda remote stores no index and no shard that sends a client past Quader for a file (formats/conda.md Q-CONDA-79, Q-CONDA-80). Measured
on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | `TestR_CONDA_013_AClassicIndexNamesNoPlaceOfItsOwn`, `TestR_CONDA_014_AShardNamesNoPlaceOfItsOwn` | under 0.01 s each | 20 indexes and 8 shards of about 200 bytes | none measurable |
| Unit, `internal/formats/conda/repodata` | three rows of `TestR_CONDA_018_ARecordIsHeldToItsFileName`; the two seeds of `FuzzR_CONDA_013_NoAddressPasses` | under 0.01 s | documents of about 100 bytes | none measurable |

The runs with conda, two mambas and pixi and the pass over 36 public indexes were measurements, run once; nothing of them is kept. With 25
formats nothing grows.

## 179. What one spelling of a package's metadata file adds (SRF-ARCHIVE-1, 2026-12-24)

Eight formats reserve the name of the member they read (architecture.md Q-ARCH-1586), and Ansible's documents are read by exact names
(formats/ansible.md R-ANS-010). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_AReservedNameHasOneSpellingInATar` | under 0.01 s | ten tars of a few hundred bytes | none measurable |
| Unit, the readers of PyPI, Cargo, pub, CRAN, Composer, Helm and Conda | one to five rows more in the refusal test each has | under 0.01 s each | archives under 1 KB | none measurable |
| Unit, `internal/formats/ansible/collection` | `TestR_ANS_010_TheDocumentsAreReadByExactNames`, twelve rows in `TestR_ANS_031_CraftedArchivesAreRefusedEachForItsReason` | under 0.01 s | archives under 1 KB | none measurable |

The read of real packages of the public registries was a measurement, run once; nothing of it is kept. With 25 formats a format adds a
row to its own refusal table: the guard is tested once.

## 180. What the bounds of an Ansible archive add (SRF-ANSBOUNDS-1, 2026-12-24)

The compression ratio is the archive's, a large `meta/runtime.yml` refuses nothing, and a bound a fill crosses is Quader's
(formats/ansible.md Q-ANS-176 to Q-ANS-178). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ansible/collection` | `TestR_ANS_010_ARuntimeFileNeverRefusesAnArchiveForItsSize` (five rows), two rows in `TestR_ANS_031_BoundsAreRefusedAsBounds` | 0.05 s, under 0.01 s | archives up to 800 KB: one holds a file above its 1 MiB bound | none measurable |
| Unit, `internal/formats/ansible` | `TestR_ANS_031_ABoundAnUpstreamsArchiveCrossesIsQuaders` (six rows) | 0.01 s | archives up to 70 KB | none measurable |
| Unit, `internal/signatures/scheme/openpgp` | one row in `TestR_SIG_031_AnAnsibleCollectionIsCheckedToEveryFile` | under 0.01 s | an archive of about 70 KB | none measurable |

The pass over 214 real collections and the installs with `ansible-galaxy` were measurements, run once; nothing of them is kept. With 25
formats nothing grows.

## 181. What the rule for an archive's links adds (SRF-TARLINK-1, 2026-12-24)

The shared tar reader refuses an entry a client would write through one of the archive's links (architecture.md Q-ARCH-1597), and a pub
remote does not store such an archive (formats/pub.md Q-PUB-59, Q-PUB-62). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_NoEntryIsWrittenThroughALink`, `TestR_ARCH_028_TheNamesOfLinksCountAgainstTheBoundOfTheNames` | under 0.01 s each | 23 tars of a few hundred bytes and two more | none measurable |
| Unit, `internal/formats/pub`, `internal/proxy` | a case, today a row of `TestR_PUB_016_AnArchiveIsStoredOnlyWhenItWasReadToItsEnd`; one subtest of `TestR_CUR_034_AFailureSaysWhoseItIs` | under 0.01 s each | one archive under 1 KB; an answer of 10 bytes | none measurable |
| Unit, `internal/formats/pub/archive`, `internal/formats/conan/archive` | one row more in the refusal test each has | under 0.01 s each | archives under 1 KB | none measurable |

Measurements, run once and not kept: the read of 3,057 real packages, and the worst case, 4,000 names of 4 KB, 2,040 folders deep, which is
all the 16 MiB of the names allow. The best of three runs:

| Archive | Time | Held |
|---|---|---|
| Without a link | 0.17 s | 19 MiB |
| One link at the end of the folders | 0.61 s | 19 MiB |
| The same, the names in capital letters | 0.75 s | 19 MiB |
| The same, names of letters that are not ASCII (0.14 s without a link) | 1.29 s | 19 MiB |
| 9,900 links in one folder | 0.03 s | 2 MiB |

With 25 formats nothing grows: the rule comes with the option that admits links and is tested once.

## 182. What an index without channel relations adds (SRF-CONDARELATIONS-1, 2026-12-24)

No index Quader serves names another channel (formats/conda.md Q-CONDA-83, Q-CONDA-84). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda/repodata` | `TestR_CONDA_013_AClassicIndexNamesNoOtherChannel`, the seeds of `FuzzR_CONDA_013_NoRelationPasses`, five cases in `TestR_CONDA_012_TheUpstreamBasesAreRewritten` | under 0.01 s each | 17 indexes of about 300 bytes | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_013_ADocumentIsReadForRelationsOnce`, cases in `TestR_CONDA_012_AServedShardIndexNamesNoBase` | under 0.01 s | indexes of about 100 bytes | none measurable |
| Integration, `condaremote` | one subtest and one remote of a channel with one package | 0.1 s | under 2 KiB | 0.1 s in the job `integration` |

The runs with conda, mamba and pixi, the read through a Bastion and the copy of two public indexes were measurements, run once; nothing of
them is kept. With 25 formats nothing grows.

## 183. What an archive's version by pub's equality adds (SRF-PUBVERSION-1, 2026-12-24)

A pub remote takes an archive whose pubspec writes its listing's version with a leading zero (formats/pub.md Q-PUB-60). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub` | `TestR_PUB_016_AnArchiveIsItsPathsVersionByPubsEquality` (15 rows), `TestR_PUB_016_AVersionIsRecordedAsItsListingSpellsIt` | 0.01 s each | 16 archives of a few hundred bytes | none measurable |

The read of nine such archives of pub.dev was a measurement, run once; nothing of it is kept. With 25 formats nothing grows.

## 184. What the rule for a PAX global header adds (SRF-TARGLOBAL-1, 2026-12-24)

The shared tar reader passes over a PAX global header only as `git archive` writes it (architecture.md Q-ARCH-1599), and a role archive may
start with it (formats/ansible.md Q-ANS-179). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_OnlyTheGlobalHeaderOfGitArchiveIsPassedOver` (16 archives) | under 0.01 s | archives below 4 KiB | none measurable |
| Unit, `internal/formats/ansible` | `TestR_ANS_020_ARoleArchiveStartsWithTheGlobalHeaderOfGitArchive` | under 0.01 s | two archives below 1 KiB | none measurable |
| Unit, `internal/formats/pypi/dist`, `internal/formats/terraform` | two rows in the tests of what is read and refused; one archive in the test of a forge's archive | under 0.01 s each | archives below 1 KiB | none measurable |
| Integration `ansibleremote`, e2e `ansible` | no new case: the test upstream's role archives have the header | none | 1 KiB more in each before compression | none measurable |

The reads of real archives were measurements, run once; nothing of them is kept. With 25 formats nothing grows; a format that takes the option
adds a row to its own refusal table.

## 185. What the guard over a tar's extension headers adds (SRF-TARLOCAL-1, 2026-12-24)

The shared tar reader, and the readers of npm, of a Debian control archive and of an Alpine member, refuse an entry whose extension headers
two unpackers read differently (architecture.md Q-ARCH-1600). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_AnEntryHasOneExtensionHeaderOfAKind` (40 archives), `TestR_ARCH_028_TheExtensionHeadersOfRealWritersAreRead` | 0.02 s | archives below 8 KiB, built in the test; four fixtures of 200 to 330 bytes | none measurable |
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_TheGuardKeepsStepWithTheReader` (300 archives) | 0.2 s | archives of a few KiB | none measurable |
| Unit, `internal/formats/rubygems/gemfile` | two rows | under 0.01 s each | archives below 2 KiB | none measurable |
| Unit, `internal/formats/npm/tarball`, `internal/formats/deb/debfile`, `internal/formats/apk/apkfile` | three rows; `TestR_DEB_007_TheControlArchiveIsReadBehindTheGuard` (4 archives); `TestR_APK_003_AMemberIsReadBehindTheGuard` (6 files) | under 0.01 s each | archives below 4 KiB | none measurable |

Measurements, run once and not kept: the read of 7,101 real packages, whose counts are in Q-ARCH-1600, and the cost of the guard, the best of
nine walks over an uncompressed archive:

| Archive | `archive/tar` alone | With the guard | `TarReader`, gzip included |
|---|---|---|---|
| 10,000 entries of 10 bytes | 18 ms | 18 ms | 32 ms |
| The same, a PAX header before each | 39 ms | 40 ms | 61 ms |
| One entry of 512 MiB | 16 ms | 16 ms | not measured |

With 25 formats nothing grows: the rule is tested once, and a format that reads through `TarReader` adds nothing. A format with a tar reader of
its own adds one table of rows.

## 186. What the icons of projects and repositories add (ICON-3, 2026-12-23)

The marks, the two cards and the seed's two icons (api-and-ui.md R-UI-051, R-UI-020, R-UI-102). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V] unless marked [I].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit, `own-picture.spec.ts`, `pictures-api.spec.ts` | the marks with, without and with a broken picture; the addresses of the calls: 4 tests | 0.2 s | addresses, no picture | below 0.1 s [I] |
| Web unit, `icon-cards.spec.ts` | the card in both settings pages: who sees it, what follows a save and a removal, none on `upstream`: 4 tests, each a whole page with its accessibility check | 4.9 s with the first load of the pages | a file of 8 bytes | below 2 s [I] |
| Web unit, two cases in `repository-list.spec.ts` and `search-field.spec.ts` | the badge in a list; the mark of a suggestion | 0.3 s each | none | below 0.1 s [I] |
| Render seed | two icons of 128 x 128 pixels, drawn in [icons.ts](../../web/e2e/renders/icons.ts) | below 1 s | two PNGs of a few kilobytes | each leg of `ui-layout`: below 1 s [I] |

No render, integration or e2e test more: the screens that show the icons existed. With 25 formats nothing grows: the badge is one component
whatever the icon.

## 187. What the kept reading of a conda remote's classic index adds (SRL-CONDACACHE-1, 2026-12-24)

A replica reads a stored classic index once per change, whatever files are asked for (formats/conda.md Q-CONDA-85). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | `TestR_CONDA_014_AClassicIndexIsReadOnceForAllItsFiles`, `TestR_CONDA_014_AReplicaKeepsABoundedNumberOfClassicFiles`, `TestR_CONDA_014_TheBoundsHoldAnacondaMain` (no data), `TestR_CONDA_014_TheReadOfAClassicIndexIsCharged`, `TestR_CONDA_014_AClassicIndexAnswersAsAScanOfIt`, `TestR_CONDA_014_RequestsAtOnceReadAClassicIndexOnce` | under 0.01 s each | indexes of at most five records, under 1 KB | none measurable |

The reads of five of Anaconda's indexes and one of conda-forge's were measurements, run once; nothing of them is kept. With 25 formats nothing grows.

## 188. What the bounds of a conda package's `info/` add (SRF-CONDAINFO-1, 2026-12-24)

The walk of `info/` is held to 2 GiB, 30 s and 50,000 entries in both forms of a package (formats/conda.md Q-CONDA-86). Measured on the
development machine (`darwin/arm64`, busy) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda/condapkg` | `TestR_CONDA_004_ALargeInfoIsRead` | 0.06 s and 0.16 s; 2.6 s with the race detector and coverage of every package | two files of about 8 and 30 kB: 65 MiB of zeros, written in chunks and never held, and 10,001 empty entries | the unit job: about 2 s |
| Unit, `internal/formats/conda/condapkg` | `TestR_CONDA_004_TheWalkOfInfoIsBounded`, in place of a case that wrote 64 MiB | 0.02 s | files of at most 2 kB, 1 MiB of zeros | none measurable |

The size and the count are what is tested. The read of 99 real packages, the installs with conda and the reads at the bounds were
measurements, run once; nothing of them is kept. With 25 formats nothing grows.

## 189. What the pin of a conda channel's detectors adds (SRF-CONDADETECT-1, 2026-12-24)

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda/repodata` | one row each in `TestR_CONDA_013_AClassicIndexNamesNoOtherChannel` and `TestR_CONDA_012_TheUpstreamBasesAreRewritten` (formats/conda.md Q-CONDA-87) | under 0.01 s [V] | two documents of about 300 bytes | none measurable |

The install through a remote of prefix.dev was a measurement, run once. With 25 formats nothing grows.

## 190. What the memory of a refused file adds (SRF-REFETCH-1, 2026-12-24)

A replica does not fetch a file it has just refused at every request (repositories-and-proxy.md Q-REPO-744), and a client's refused fetch
is a failed download (Q-REPO-745). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_REPO_040_AFileQuaderRefusedIsNotFetchedAtEveryRequest` (18 kinds of refusal, 7 requests each) | 0.16 s | bodies of 80 KiB from a loopback stub | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_040_WhatEndsARememberedRefusal`, `TestR_REPO_041_ARefusalThatMayPassIsAskedAgainOnce`, `TestR_REPO_040_TheRememberedAnswerSaysWhatItIs`, `TestR_REPO_025_ARememberedRefusalAndTheStoredCopy` | 0.12 s in all | the same | none measurable |
| Integration `proxy` | two requests more in the first case of `TestFillHook` | milliseconds | none new: 400 KB more once | none measurable |

The runs with the pub client were a measurement, run once. With 25 formats nothing grows: the engine remembers for every format and is
tested once.

## 191. What the npm tarballs with one reading add (SRF-NPMDOT-1, 2026-12-24)

npm's reader takes a `./` inside a name, an equal copy of a file and the header of `git archive` (formats/npm.md Q-NPM-141). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/npm/tarball` | `TestR_NPM_007_AnArchiveOfOneReadingIsRead` (14 archives), `TestR_NPM_007_AnArchiveOfTwoReadingsIsRefused` (22), `TestR_NPM_007_ATwinCountsAgainstEveryBound` (8 reads of 3 archives) | 0.02 s together | archives below 4 KiB before compression, built in the test | none measurable |
| Unit, `internal/formats/npm/tarball` | `TestR_NPM_007_TheTarballsOfRealPackersAreRead`; 13 rows of `TestSplitName`; three seeds of `FuzzTarball` | under 0.01 s | two fixtures below 400 bytes | none measurable |

The read of 1,403 real tarballs, the runs with npm and pnpm, and the cost of the hash (Q-NPM-141) were measurements, run once; nothing of them
is kept. No integration case and no e2e leg. With 25 formats nothing grows: the rule is npm's own reader's.

## 192. What the padding of real packages and a chart's file packed twice add (SRF-REALPKG-1, 2026-12-24)

The shared tar reader and npm's own take zeros after the gzip stream as padding (architecture.md Q-ARCH-1601), and the reader of chart
archives takes an equal copy of a file (formats/helm.md Q-HELM-46). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_OnlyZerosMayFollowTheGzipStream` (12 archives), `TestR_ARCH_028_ThePaddingAfterTheGzipStreamEndsWithItsSource` (2 reads) | 0.01 s together | archives of about 100 bytes, at most 100 KiB of zeros after one, 1 MiB made as it is read | none measurable |
| Unit, `internal/formats/npm/tarball`, `internal/formats/pub/archive` | one case each | under 0.01 s each | archives below 1 KiB and 40 KiB of zeros | none measurable |
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_AnEqualCopyOfAFileCountsOnce` (17 archives), `TestR_ARCH_028_AFilePassedOverIsHashedWithinTheInflatedCapAlone` (3 reads) | 0.02 s together | archives of about 200 bytes, and one of 2 MiB of zeros in 2 KiB | none measurable |
| Unit, `internal/formats/chartarchive`, `internal/formats/helm` | `TestR_HELM_005_AFilePackedTwiceIsReadOnceWhenTheCopiesAreEqual` (4 reads), two rows of `TestR_HELM_009_TheRefusalsOfAnUpload` | under 0.01 s each | archives below 1 KiB | none measurable |

The read of 674 real archives and the runs with the clients were measurements, run once; nothing of them is kept. No integration case and no
e2e leg. With 25 formats nothing grows: both rules are the shared reader's, and a format sets the second only if its own client reads
such an archive.

## 193. What the pin of an npm remote's fill adds (SRF-NPMREMOTELINK-1, 2026-12-24)

An npm remote reads no tarball before it stores it (formats/npm.md Q-NPM-142). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/npm` | `TestR_NPM_025_ARemoteStoresATarballWithoutReadingIt` | under 0.01 s | none | none measurable |

The read of 26,197 real tarballs and the installs with npm were measurements, run once; nothing of them is kept. No integration case and no
e2e leg. With 25 formats nothing grows: the choice is npm's.

## 194. What the recorded form of a local's version adds (SRF-PUBLOCALVERSION-1, 2026-12-24)

A pub local records a version in its canonical form (formats/pub.md Q-PUB-61). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub` | `TestR_PUB_009_AVersionIsRecordedInItsCanonicalForm`, `TestR_PUB_010_AnArchiveOverACopysSpelling`, `TestR_PUB_020_TheAnswerNamesTheCanonicalVersion`, cases in `TestR_PUB_011_ADeployIsTakenAtTheArchivesOwnPathOnly` and `TestR_PUB_021_ARecordsRangeMeetsVersionsInPubsOrder` | under 0.02 s each | about 15 archives of 400 bytes | none measurable |
| Unit, `internal/formats/pub/pubver` | rows in the tables of `TestR_PUB_003_*` | under 0.01 s | strings | none measurable |

The run with `dart pub` was a measurement, run once; nothing of it is kept. With 25 formats nothing grows.

## 195. What one checksum for both forms of an RPM list adds (SRF-RPMZCKSAME-1, 2026-12-24)

An RPM remote holds `primary` and `primary_zck` of a root to one text (formats/rpm.md Q-RPM-216). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm/repodata` | `TestR_RPM_016_BothFormsOfPrimaryAreHeldToOneChecksum`, `TestR_RPM_016_AListIsHeldToTheTextItsRepoMDNames` | under 0.01 s, 0.03 s | ten documents of a few hundred bytes; the committed fixtures of 1 to 4 KB | none measurable |
| Unit, `internal/formats/rpm` | `TestR_RPM_016_TheTwoFormsOfPrimaryAreOneText` | 0.03 s | the same fixtures | none measurable |

The runs with dnf 4, dnf5 and zypper and the pass over Fedora's roots were measurements, run once; nothing of them is kept. With 25 formats
nothing grows.

## 196. What the repository filter of four lists adds (SRL-REPOFILTER-1, 2026-12-24)

A filter by a repository no one has answers as one by a repository the caller does not read (api-and-ui.md Q-API-630). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_AUTHZ_016_TheRepositoryIDFilterOfAList`, `TestR_AUTHZ_016_AListsRepositoryFilterTellsNoHiddenRepository` | under 0.01 s and 2 s, of which the suite's shared API document takes 1.8 | none | none measurable |
| Integration, `malware` | one subtest and one empty repository | 0.2 s | one file of 8 bytes | 0.2 s in the job `integration` |
| Integration, `signatures` | one subtest over the three lists and one empty repository | 0.2 s | none | 0.2 s in the job `integration` |

With 25 formats nothing grows: the lists hold every format's content.

## 197. What the audience of a reservation's owners adds (SRL-CLAIMOWNERS-1, 2026-12-24)

The claims of a repository name a reservation's owners only to who manages it or reads its configuration (repositories-and-proxy.md
Q-API-629). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_REPO_023_AReservationWithoutItsOwnersSaysNothingOfThem`, `TestR_REPO_023_WhoReadsTheOwnersOfAReservation` (13 callers) | under 0.01 s each | none | none measurable |
| Unit, `web` | two cases of `repository-names.spec.ts` | under 0.01 s, 0.05 s | none | none measurable |
| Integration, `repository` | one case of `TestClaimsAPI` | 0.1 s | one claim | 0.1 s in the job `integration` |

With 25 formats nothing grows: a claim is the same for every format and is tested without one's client.

## 198. What a repository's links as copies add (SRF-TFSYMLINK-1, 2026-12-24)

The links of the archives a Terraform remote writes and stores (formats/terraform.md Q-TF-121, Q-TF-122). Measured on the development machine
(`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/terraform` | `TestR_TF_017_ALinkOfARepositoryIsStoredAsWhatItNames` (one table through GitHub's rewrite and a Git commit), `TestR_TF_017_AnArchivesLinksAreHeldToTheSharedReadersRules`, `TestR_ARCH_028_TheCopiesOfLinksAreBounded`, `TestR_TF_022_ALinkedFileIsDocumentedAsItsTarget`; rows in the tests of the remote's archives and of the upload | 0.12 s together | archives below 2 KiB, packs below 4 KiB, built in the test | none measurable |
| Unit, `internal/formats/terraform/moduledoc` | `TestR_TF_022_AnArchiveStoredAsServedIsReadAgain` | under 0.01 s | one archive below 1 KiB | none measurable |
| Integration `terraformremote`, e2e `terraform` | no new case: a link in the monorepo module and in the Git module of the test upstream | none | one or two entries more in each of two archives | none measurable |

The run over the 600 most downloaded modules of the public registry and the installs of five of them were measurements, run once; their counts
are in Q-TF-121 and nothing of them is kept. With 25 formats nothing grows: the rule is Terraform's own.

## 199. What a database beside an RPM list adds (SRF-RPMPRIMARYDB-1, 2026-12-24)

An RPM remote passes the SQLite form of the package lists on as named, unread (formats/rpm.md Q-RPM-217). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm` | `TestR_RPM_016_TheSQLiteFormOfAListIsPassedOnAsNamed` | 0.04 s; 0.5 s as `make test` builds it (race detector, coverage) | one fixture of 2.4 KB, 104 KB decompressed | the unit leg about 0.5 s |

The runs with dnf 4, dnf5 and zypper through a remote were measurements, run once; nothing of them is kept. With 25 formats nothing grows.

## 200. What the budgets of a read with a body add (SRL-BASTIONBODY-1, 2026-12-24)

A read route that takes a body is charged and its credential read like a `GET` (bastion.md Q-BAS-598). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | `TestR_BAS_096_AReadWithABodyIsChargedToItsSubjectLikeAGet` (4 cases), `TestR_BAS_096_ATokenLearnedFromAReadWithABodyIsChargedByItsKey` (2 routes), `TestR_BAS_036_ACredentialAReadWithABodyShowsInvalidIsAFailedAuthentication` (3 routes, 4 answers) | 0.02 s, below 0.01 s, 0.03 s | bodies of 20 to 100 bytes | none measurable |

With 25 formats nothing grows: the rule is the engine's and is tested with one format's route and the token service's.

## 201. What the bound on a path glob's wildcards adds (SRL-GLOB-1, 2026-12-24)

A path glob of the file search holds at most 32 star wildcards (api-and-ui.md Q-API-631). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | nine globs more in `TestR_API_028_AGlobCompiles`: at and above the bound for each star wildcard, `?` not counted, the group of `**/` | below 0.01 s | globs below 200 bytes | none measurable |

The cost of the dearest globs in PostgreSQL was measured once and is no test; its numbers stand in
[search.md](../security/search.md#h-5027--a-long-path-glob-still-costs-up-to-ninety-times-a-usual-one). With 25 formats nothing
grows: the file search is one for every format.

## 202. What a recipe's empty continuation line and a long set of a Conan search add (SRL-CONANPARSE-1, 2026-12-24)

A line of a recipe without a token is no line, and a set of the search's pattern is a table (formats/conan.md Q-CONAN-82, Q-CONAN-83).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conan/recipe` | `TestR_CONAN_027_AnEmptyContinuationLineIsABlankLine` (9 recipes), the 11 seeds of `FuzzR_CONAN_027_Read` | under 0.01 s each | recipes below 100 bytes, the two fixtures | none measurable |
| Unit, `internal/formats/conan/refs` | `TestR_CONAN_003_ASetMatchesTheCharactersItIsWrittenWith` (25 sets), `TestR_CONAN_003_ALongSetIsTheSetOfItsDistinctCharacters` (6 patterns), one row | under 0.01 s each | sets below 20 bytes; 50 KB a long set, whose length is what is tested | none measurable |

Measurements, run once and not kept: 90 seconds of the fuzz target (5.9 million inputs, no failure), the facts of the 4,139 recipes of
conan-center-index, 217,793 random sets against Python's `fnmatch`. With 25 formats nothing grows.

## 203. What the check of an analysis while it arrives adds (SRL-ANALYSIS-1, 2026-12-24)

The worker's bounds on a scanner's answer (vulnerability-scanning.md R-VULN-043, Q-VULN-403, Q-VULN-404). Measured on the development
machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/vuln/imagescan` | `TestR_VULN_043_AnAnswerIsCheckedWhileItArrivesAndItsGzipIsKeptByteForByte` (16 answers under lowered bounds) | 0.02 s | documents below 200 KiB, made in the test | none measurable |
| Unit, `internal/vuln/imagescan` | one row in `TestR_VULN_041_EveryAnswerOfTheScannerMapsToItsCodeAttemptAndWait`, two checks in `TestR_VULN_043_TheAnalysisIsCheckedUnderLimitsAndItsPackagesCounted` | 0.01 s | bytes | none measurable |

The heap of an oversized answer and the sizes of two real images' analyses were measured once and stand in the two decisions. With 25
formats nothing grows: the image scanning has one worker's check.

## 204. What the suggestions' check of examinations adds (SRL-SUGGEST-1, 2026-12-24)

The search field's suggestions leave out what a request's examination withholds (api-and-ui.md Q-API-632). Measured on the development
machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration `search` | one subtest of `TestR_API_061_ASuggestionNamesOnlyWhatTheCallerMayRead` (five requests), a remote and a user more in the fixture | 0.12 s | two packages, three versions, two requests: rows, no artifact | about 0.1 s in the shard of `search` |
| Unit, `internal/packages/view` | `TestR_API_061_ASuggestionStoredDuringTheReadIsWithheld` | under 0.01 s | two names in memory | none measurable |
| Unit, `internal/remotecuration` | the ids in `TestR_CUR_015_WhatARequestsExaminationWithholds` | under 0.01 s | five ids | none measurable |

With 25 formats nothing grows: the check is the same for every format.

## 205. What the hash of a refused badge address adds (SRL-STATUSBADGE-1, 2026-12-24)

A replica keeps a refused badge address by its hash (api-and-ui.md Q-API-633). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_API_087_ARefusalKeepsNoneOfItsAddress`, `TestR_API_087_AKeptPictureHoldsItsOwnAddressAlone` | 0.05 s, under 0.01 s | two versions of 60 KiB, a query of 4 KiB | none measurable |

The memory of a full cache (16,384 refusals, 3.3 MB) was a measurement, run once; nothing of it is kept. With 25 formats nothing grows.

## 206. What the finds without an examination's files add (SRL-FINDS-1, 2026-12-24)

The malware finds and the signatures' lists leave out what an open request's examination stored (malware-scanning.md Q-MAL-178). Measured
on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_CUR_015_TheFindsWithholdWhatAnExaminationStored`, `TestR_CUR_015_TheGateWithholdsWhatAnExaminationStored` | 1.6 s, of which the suite's shared API document takes 1.5, and under 0.01 s | fakes, no bytes | none measurable |
| Unit, `internal/signatures/gate` | one case of `TestR_SIG_072_ThePreviewJudgesTheStoredItemsInBatches` | under 0.01 s | fakes | none measurable |
| Integration, `signatures` | `TestR_SIG_034_AnAttachmentWithoutAFileSaysWhichPackageItIsOf` | 0.4 s | one signature of about 120 bytes | 0.4 s in the job `integration` |

With 25 formats nothing grows: the scope asks a format only for a path's package and version.

## 207. What the last part of a gem's file name adds (SRF-GEMPLATFORM-1, 2026-12-24)

A RubyGems remote serves files named by their content address or in the gem's own spelling of their platform (formats/rubygems.md
Q-GEMS-63, Q-GEMS-64). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rubygems/names`, `…/index` | `TestR_GEMS_003_TheLastPartOfAFileName`, five readings and seeds more in the table and the fuzz target of a full name, lines with `platform:` in `TestR_GEMS_005_InfoLinesAreReadAndWrittenAsRubyGemsOrgWritesThem` | under 0.01 s each | names and lines of a few hundred bytes | none measurable |
| Unit, `internal/formats/rubygems` | the six tests of `last_part_test.go`, `TestR_GEMS_018_AVersionsFilesAreNamedByPlatformAndPlannedByName` | 0.05 s together | 20 gems of 4 KB built in the test | none measurable |
| Unit, `internal/packages/view`, the web | one entry more in `TestR_GEMS_024_PlatformsComeFromTheFormatsMetadata` and in `rubygems-facts.spec.ts` | under 0.01 s each | maps | none measurable |
| Unit, the labels of files at content addresses (Q-UI-2625): `internal/formats/rubygems`, `internal/api/v1` | `TestR_GEMS_024_AFileAtAContentAddressIsNamedByWhatItIsBuiltFor`, `TestR_UI_283_AFolderNamesAFileAtAContentAddress` | under 0.01 s each | rows of an in-memory store | none measurable |
| Unit, the web | cases of the labels in `blob-name.spec.ts`, `package-version.spec.ts`, `files-views.spec.ts`, `search-files.spec.ts`, `copy-dialog.spec.ts` and `trash-model.spec.ts` | 0.4 s together | answers of a few hundred bytes | none measurable |
| Layout check on a fixture page | one fixture of `hash-primary` with five rows, in three browsers | 0.1 s | a page of 1 KB | 0.1 s in the job `ui-layout-fixtures` |
| Integration, `rubygemsremote`, `rubygemsvirtual` | one subtest of seven requests, two of them for the labels; one file more at the stub and two more requests in a subtest | 0.3 s, under 0.1 s | four gems of 4 KB | 0.4 s in the job `integration` |

Measurements, run once and not kept: the reader over the 1,893,353 file names of rubygems.org's `versions`; the installs with `gem` and
Bundler 4.1.4 through a remote and a virtual of rubygems.org. With 25 formats nothing grows.

## 208. What the forms of real gems add (SRF-GEMREFUSED-1, 2026-12-24)

The reader of a `.gem` takes `!binary` keys, a nil among the e-mail addresses, an empty platform and one CR LF at the end
(formats/rubygems.md Q-GEMS-65 to Q-GEMS-67). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rubygems/gemfile` | the four tests of `real_forms_test.go` (33 gems), one gem more in `TestR_GEMS_004_TheGemsOfTestdataRead` | 0.02 s together | gems below 4 KB built in the test, one fixture of 4 KB | none measurable |
| Unit, `internal/formats/rubygems`, `…/marshal` | the two tests of `real_forms_test.go`, one gem more in `TestR_GEMS_006_TheRZOfAVersionIsRubys` | under 0.01 s each | three gems of 4 KB, a `.rz` of 263 bytes | none measurable |
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_OneLineBreakMayEndAPlainTarThatAdmitsIt` (9 archives) | under 0.01 s | 2 KiB, once 34 KiB | none measurable |
| Unit, `internal/signatures/scheme/gemx509` | one row in `TestR_GEMS_027_SignedGemsAreValid` | under 0.01 s | a gem of 8 KB | none measurable |

The read of 877 gems of rubygems.org and the installs and pushes with `gem` were measurements, run once; nothing of them is kept. No
integration case and no e2e leg. With 25 formats nothing grows: every other format reads without the option.

## 209. What the refusal of a rejected token on the registry's core routes adds (SRF-BASTIONCORE-1, 2026-12-24)

A Bastion refuses a credential it knows as rejected on `/v2/`, `/v2/_token` and `/v2/_catalog` too (bastion.md Q-BAS-599). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | `TestR_BAS_036_ARejectedCredentialIsRefusedOnTheRegistrysCoreRoutes` (5 cases), `TestR_BAS_051_AUsableCredentialIsForwardedOnTheRegistrysCoreRoutes` (3 routes, 4 answers), `TestR_BAS_036_TheTwoFormsOfASignInAreOneFailedAuthentication`, `TestR_BAS_036_OneStaleTokenDoesNotPutItsAddressIntoTheTimeout` (3 routes, 26 requests), two rows more in the table of section 200 | 0.05 s together | bodies below 100 bytes | none measurable |
| Unit, `internal/api/bastionmark`, `internal/api/registry` | `TestR_BAS_013_TheAuthenticationStagesRefusalStatesInvalidAndTheStatusSaysWhy`, `TestR_BAS_013_TheTokenServiceStatesInvalidOnItsVerdictOnly` (3 answers each) | under 0.01 s each | no body | none measurable |

The sign-ins with Docker, Podman and Helm were a measurement, run once; nothing of them is kept. With 25 formats nothing grows.

## 210. What the decision of a symbol request adds (SRL-NUGETSYM-1, 2026-12-24)

A remote's symbol file is decided before it is asked for, and the first pushed file of a key answers (formats/nuget.md Q-NUGET-266,
Q-NUGET-267). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost`, `internal/files` | `TestR_REPO_023_ARemoteRefusesAFileOfNoPackageByItsRoutingName`, `TestR_REPO_023_AFileOfNoPackageIsKeptByItsRoutingName`, one assertion of `TestR_EP_014_FilesSeamClassifiesForTheGenericLayer` | under 0.01 s each | rows in memory | none measurable |
| Unit, `internal/formats/nuget` | `TestR_NUGET_022_ARemotesSymbolFileIsDecidedBeforeItIsAskedFor`, one case of `TestR_NUGET_021_ABrokenPdbIsUnparseable` | under 0.01 s each | bytes | none measurable |
| Integration, `nuget` | `TestR_NUGET_021_ALaterSymbolPackageNeitherReplacesNorHidesAFile` | 3.7 s, most of it two pushes and their indexing jobs | two packages of a few KB, 101 rows by SQL | 3.7 s in the job `integration` |
| Integration, `nuget` | one claim and one request in `TestR_NUGET_022_ARemoteAsksItsSymbolServerAndAVirtualRepositoryItsMembers` | under 0.1 s | none | 0.1 s in the job `integration` |

The two measurements over public packages and archives (Q-NUGET-266, Q-NUGET-267) were run once; nothing of them is kept. With 25 formats
nothing grows: the refusal by a routing name is tested without a format's client.

## 211. What one answer for every repository name adds (SRL-ROUTES-1, 2026-12-24)

Terraform's discovery by path and Cargo's `me` answer a caller without a credential alike for every name (architecture.md Q-ARCH-1602).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/dispatch` | `TestR_ARCH_008_AnAnonymousAnswerIsGivenOnABoundHostOnly`, `TestR_ARCH_008_AConstantPageIsTheSameForEveryRepositoryName`, one case of `TestR_TF_002_…`, five of `TestR_ARCH_008_RegisterRefuses…` | under 0.01 s each | none | none measurable |
| Unit, `internal/archtest` | one line of the fixture `constanswer` | none measurable | none | none measurable |
| Integration, `cargolocal`, `terraformlocal` | two requests more in a case each has; the default endpoint of `terraformlocal` binds a second host | under 0.01 s each | none | none measurable |

With 25 formats nothing grows: the rule is the dispatcher's and is tested with the format of its tests.

## 212. What the key of a queued file operation and the hidden trash add (SRL-FILEJOBS-1, 2026-12-24)

A queued copy, move, restore or delete is one job per request and caller, and an entry of a hidden repository is an unknown one (storage.md
Q-STOR-867, Q-STOR-868). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/jobs`, `internal/items` | `TestR_ARCH_016_ARequestKeyIsTheWholeRequest`, `TestR_STOR_018_AQueuedDeleteIsOneJobPerRequestAndCaller` | under 0.01 s each | one path of 4 KiB | none measurable |
| Unit, `internal/files` | the four tests of `queued_test.go` | under 0.01 s each | 52 rows in memory | none measurable |
| Integration, `files` | one subtest of `TestR_STOR_023_RestoreAndPermanentRemoval` | 0.1 s | one empty repository, two files of one byte | 0.1 s in the job `integration` |

With 25 formats nothing grows: the operations are the same for every format and are tested without one's client.

## 213. What the values of a client setup add (SRL-SNIPPET-1, 2026-12-24)

A package, a version, a scope and an image reach a setup snippet as harmless values (api-and-ui.md Q-API-634 to Q-API-639). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_API_030_AHostileValueIsOneArgumentOfEveryInstallCommand`: 70 shell templates of 21 formats, one `sh` each | 1.6 s, 3.4 s in the whole package on a busy host | under 300 bytes a template | the same seconds in the unit job |
| Unit, `internal/api/v1` | the other five `TestR_API_030_*` of [setup_values_test.go](../../internal/api/v1/setup_values_test.go), `TestR_SIG_055_TheImageOfTheVerifySnippetIsOneShellWord` | 0.03 s together | strings | none measurable |
| Unit, `internal/formats/formattest` | one subtest of the kit's own test, check 8 | under 0.01 s | strings | none measurable |

A format adds one `sh`, about 25 ms, per shell install template; the 25 formats of today are in the figure.

## 214. What the badge of a file with a long path adds (SRF-BADGEPATH-1, 2026-12-24)

A kept badge's row is keyed by the hash of its subject (api-and-ui.md Q-API-650, Q-API-651). Measured on the development machine
(`darwin/arm64`) at a load of 80 [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `querybudget` | in `TestR_API_087_AKeptBadgeCostsNoStatementAndAfterAChangeOneRow`: an upload and two badge requests, one row after the job, two rows of the longest subject through the store | 0.8 s, one request, 0.1 s | one file of five bytes, two subjects of 2,049 bytes | 0.9 s in the shard of `querybudget` |

With 25 formats nothing grows: a row's key is the same for every format.

## 215. What the count of a rejected credential adds (SRF-BASTIONCOUNT-1, 2026-12-24)

One rejected credential is one failed authentication per answer period at a Bastion, however many requests carry it at once (bastion.md
Q-BAS-600), and a password has a key of its own (Q-BAS-601). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | the seven tests of `rejected_test.go`: 25 requests at once, held at the double until all have arrived, over the routes that read a credential, 1 to 3 replicas and two engines on one store | 0.45 s together | bodies below 100 bytes | none measurable |
| Unit, `internal/bastion/engine` | the three tests of `password_test.go`: a double that refuses passwords, one that takes them, a table of keys | 0.02 s together | bodies below 100 bytes | none measurable |
| Unit, `internal/bastion/shared`, `internal/cluster/kv` | `TestR_BAS_034_ASwapReturnsTheRecordItReplaced`, `TestR_BAS_034_ASwappedRecordThatFailsItsSignatureIsNone`, `TestR_BAS_034_ASwapOfAnAnswerReturnsTheRecordItReplaced` | 0.1 s together | records below 200 bytes | none measurable |
| Integration, `bastionshared` | one step in `TestR_BAS_034_AnAnswerStoredByReplicaAIsFoundByReplicaB`: two swaps by two replicas | under 0.01 s | two records below 200 bytes | none measurable |

The runs with real clients were a measurement, run once; nothing of them is kept. With 25 formats nothing grows.

## 216. What a long path in a Bastion's catalogue adds (SRF-LONGPATH-2, 2026-12-24)

A row of the public catalogue is keyed by the hash of its path (bastion.md Q-BAS-602). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastionmain/catalogue` | `TestR_BAS_103_ADocumentWithoutAPathLeavesTheRestOfItsRepository` | 0.01 s | two files in memory, one path of 4 KiB | none measurable |
| Integration, `bastion` | one step of `TestR_BAS_101_TheBatchReadCutsInTheDatabase` | 0.02 s | one row with a path of 4 KiB | none measurable |

The migration over 200,000 rows, the plans before and after and the walk from an upload to a Bastion's page were run once; nothing of them
is kept. With 25 formats nothing grows: a path is the same for every format.

## 217. What the claim of a long name adds (SRF-CLAIMLEN-1, 2026-12-24)

Every name a local repository takes is claimed, up to 1,024 bytes (repositories-and-proxy.md Q-REPO-746, formats/maven.md Q-MVN-64).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_REPO_023_AClaimMatchesAsThePatternItIs` (some 87,000 pairs), `TestR_REPO_023_ANameNoClaimHoldsIsRefusedWithItsReason` | under 0.01 s each | strings | none measurable |
| Unit, `internal/formats/all` | `TestR_REPO_023_NoFormatsNameIsLongerThanAClaim`: the name rule of every format | 0.01 s | names of 40 to 4,000 bytes | none measurable |
| Unit, `maven2/layout`, `maven` | `TestR_MVN_003_APackageNameHasAtMost1024Bytes`, `TestR_MVN_003_ANameOver1024BytesIsRefusedWithTheReasonFirst` | under 0.01 s each | strings | none measurable |
| Integration, `mavenlocal`, `golocal`, `repository` | one case each in an existing test | 0.34 s, 0.10 s, 0.02 s | about fifteen requests, files of under 2 KiB | 0.5 s in the job `integration` |
| Integration, `mavenvirtual`, `postgres`, `backup` | one name more in an existing case | under 0.1 s each | names of 257 to 1,026 bytes | none measurable |

With 25 formats only the table over the name rules grows, by some microseconds a format.

## 218. What the rules for a refused credential add (SRF-BASTIONREPEAT-1, 2026-12-24)

When a refused credential is a failed authentication at a Bastion, and what the Bastion keeps of it (bastion.md Q-BAS-603 to Q-BAS-605). Measured on
the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | the three tests of `malformed_test.go`: 18 kinds of credential 25 times each with the double and with the real guard, 25 different ones, 20 guesses with and without them | 0.16 s together | bodies below 100 bytes | none measurable |
| Unit, `internal/bastion/engine` | `TestR_BAS_020_AHandlers401ToAnAcceptedTokenKeepsTheTokenUsable` (4 cases) | 0.02 s | bodies below 100 bytes | none measurable |
| Unit, `internal/api/bastionmark` | `TestR_BAS_013_AHandlers401LeavesAnAcceptedTokenStanding` (24 requests), `TestR_BAS_013_ALoginRoutesRefusalIsNoStatementAboutTheToken` (7 requests through Conan's real route) | 0.04 s together | no body | none measurable |
| Unit, `internal/bastion/answers`, `internal/bastion/engine` | `TestR_BAS_020_ARejectionIsUsableFromTheStartOfTheFeedHistory`, `TestR_BAS_020_ARejectionIsKeptAtOnceAfterAFeedReset`, `TestR_BAS_034_ARejectionAnotherReplicaKeptIsJudgedByTheOwnHistory`: the harness's clock, a burst of 200 requests, two engines on one store | 0.03 s together | bodies below 100 bytes | none measurable |

The runs with real clients were a measurement, run once; nothing of them is kept. With 25 formats nothing grows.

## 219. What reading an upstream's pub archive to its end adds (SRF-PUBWALK-1, 2026-12-24)

A pub remote stores an archive only when Quader read it to its end (formats/pub.md Q-PUB-62, Q-PUB-63). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub` | `TestR_PUB_016_AnArchiveIsStoredOnlyWhenItWasReadToItsEnd` (17 archives; it replaces the test of the one refusal Q-PUB-59 had) | 0.1 s | archives of at most 12 KB, two unpack to 2 MB | none measurable |
| Unit, `internal/formats/pub/archive` | `TestR_PUB_004_OnlyThePubspecIsRefusedByItsCause` | 0.1 s | archives of at most 12 KB | none measurable |
| Unit, `internal/proxy` | two rows in `TestR_CUR_034_AFailureSaysWhoseItIs` | under 0.01 s | none | none measurable |
| Integration, `pubremote` | no new case; the fixture `acme_odd` is another archive | 0 s | the same | 0 s |

The read of 370 real archives (1.0 GB) and the installs with `dart pub` were measurements, run once; nothing of them is kept. With 25
formats nothing grows.

## 220. What the ratio of a whole pub archive adds (SRF-PUBRATIO-1, 2026-12-24)

The compression ratio of a pub archive is the archive's, not a file's (formats/pub.md Q-PUB-64). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub/archive` | `TestR_PUB_004_TheRatioIsTheArchives` (three archives) | 0.04 s | archives of at most 48 KB, which unpack to 5 MB at most | none measurable |

The read of 1,397 real archives and the installs with `dart pub` were measurements, run once; nothing of them is kept. With 25 formats
nothing grows.

## 221. What the bounds of the assistant's two outside parties add (SRL-AGENT-1, 2026-12-24)

What the model endpoint and the docs search send is bounded, and a slow body holds no slot of the docs search (agent.md Q-AGENT-73,
Q-AGENT-74). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/agent` | `TestR_AGENT_003_AnEndpointThatSendsTooMuchEndsTheTurn` (4 cases), `TestR_AGENT_003_AMessageRunsAtMost32ToolCalls`, `TestR_AGENT_020_AnOversizedDocsAnswerIsAToolErrorWithoutItsText` (4 cases), one case of `TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages` | 0.04 s, 0.02 s, 0.03 s, 0.02 s | up to 10 KB an answer, the bounds lowered to 4 KiB | none measurable |
| Unit, `internal/docssearch` | `TestR_AGENT_022_ASlowBodyHoldsNoSlot` | under 0.01 s | 16 KiB | none measurable |

With 25 formats nothing grows: the assistant knows no format.

## 222. What the bounds of one event of the assistant's model endpoint add (SRF-AGENTEVENT-1, 2026-12-24)

One event, what a turn keeps, an error's body and the models list of the endpoint test are bounded (agent.md Q-AGENT-75 to Q-AGENT-77).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/agent` | `TestR_AGENT_003_AnEventIsReadUpToItsBounds` (17 cases, reads of 1 byte and of 4 KiB), `TestR_AGENT_003_OnlyWhatQuaderReadsOfAChunkIsKept` | under 0.01 s each | up to 14 KB a case, the bounds lowered to 1 KiB and 40 values | none measurable |
| Unit, `internal/agent` | `TestR_AGENT_003_ATurnNamesTheBoundItsEndpointCrossed` (7 cases) | 0.03 s | up to 4 KB a turn; one event of 100 KB | none measurable |
| Unit, `internal/agent` | `TestR_AGENT_003_AnErrorAnswerNamesItsStatus` (4 cases), `TestR_AGENT_007_AStreamedErrorShowsItsTypeAndCodeOnly` (6 cases) | 0.01 s, 0.02 s | up to 2 KB; one body of 64 KiB | none measurable |
| Unit, `internal/agent` | `TestR_AGENT_001_TheEndpointTestReadsAModelsListOfAnyLength` (8 lists, with a key and without), `TestR_AGENT_001_TheModelsListGetsTheKeyOnTheEndpointsOriginOnly`, two cases of `TestR_AGENT_001_R_UI_288_TheEndpointTestShowsItsStages` | 0.03 s, under 0.01 s, 0.01 s | a list of 120 KB | none measurable |

The memory a turn takes was a measurement, run once; no test asserts it. With 25 formats nothing grows: the assistant knows no format.

## 223. What the turns of the projects in the cleanup add (SRL-CLEANQUEUE-1, 2026-12-24)

One project's cleanup runs keep no other project's from starting (storage.md Q-STOR-869). The order lives in the statements, so no cheaper
tier shows it. Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `cleanup` | eight cases of `TestR_STOR_040_DeleteRulesTimesAndTheGate`, on its replica: the waiting places, the slot of a run that ends (completed, stopped, failed, lost worker, three slots, no other project), a dispatch of two rules and of two rules with due marks | 1.0 s together, at most 0.3 s each | four empty repositories, two files of a byte | 1 s in the job `integration` |

With 25 formats nothing grows: a run's turn does not depend on its format.

## 224. What a gem's signature over SHA-1 adds (SRF-GEMSHA1-1, 2026-12-24)

A gem signed over SHA-1 reads a weak algorithm, and the screens and the gate's sentence say so (formats/rubygems.md Q-GEMS-68,
signatures.md Q-SIG-542). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/scheme/gemx509` | `TestR_GEMS_027_SignatureOverSHA1IsWeak` (8 forms, each with RSA 3072 and P-384), `TestR_GEMS_027_GemSignedOverSHA1IsWeak` | 0.1 s, under 0.01 s | gems of 4 KB built in the test, one fixture of 8.5 KB | none measurable |
| Unit, `internal/signatures/gate` | `TestR_SIG_068_ANotCheckedRefusalNamesTheAlgorithmAsACause` | under 0.01 s | one sentence | none measurable |
| Unit, the web | eight cases in `signatures.spec.ts`, `repository-signatures.spec.ts`, `gate-words.spec.ts` and `repository-signature-gate.spec.ts` | 0.5 s together | answers of a few hundred bytes | none measurable |
| Renders | `package-version-rubygems-weak` in English and German, four states | 13 s | one row of the seed | none in a push that leaves RubyGems' code alone |

The check of 16 gems of rubygems.org and the pushes and downloads with `gem` 4.0.16 were measurements, run once; nothing of them is kept.
With 25 formats nothing grows: the words and the gate's sentence are the same for every format.

## 225. What the bounds of the search texts add (SRL-LISTTEXT-1, 2026-12-24)

A list's search text holds at most 256 characters, and a filter is UTF-8 without a NUL (api-and-ui.md Q-API-640). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/edge`, `internal/textfold`, `internal/scim` | `TestR_API_011_AListHoldsItsFiltersToTheirBounds`, `TestR_HA_013_ATextPastTheBoundMatchesNothing`, `TestR_AUTH_039_APagePastEveryResource` | under 0.01 s each | texts up to 1 KB | none measurable |
| Unit, `internal/api/v1`, `internal/formats/vsx` | `TestR_API_011_TheUsageListsBoundTheirSearch`, a few requests more in the tests of the audit log, the suggestions, the principals' lookup and the Open VSX search | under 0.01 s each | texts below 1 KB | none measurable |
| Integration, `search`, `identity` | one subtest of three statements in `TestR_HA_013_NoIndexOrStoredColumnFoldsCase`, one request more in `TestR_AUTH_039_SCIMProvisioning` | 0.02 s, under 0.01 s | texts of 1 KB | none measurable |
| Web unit, `search-text.spec.ts` (Q-UI-2626) | five cases of the shared field | 0.7 s together | texts below 2 KB | under 1 s of one worker |
| Web unit, `search-field`, `search-results`, `search-files`, `audit-log`, `principal-field` | one case each | 0.9 s together | texts below 1 KB | 1 s of one worker |
| States, `search-text.states.spec.ts` | the hint in a list's head, at 390 and 1440 px, light and dark, in English and German | 0.8 s in each language | one component | 1.6 s, `ui-layout-fixtures` |
| Unit, `internal/api/v1` | `TestR_DEB_039_TheFilterIsBoundedInCharacters` | under 0.01 s | 0.5 KB | none measurable |

The requests with a text of 50,000 characters, before and after, were a measurement, run once. With 25 formats nothing grows: the rule holds
by the filter's name, whatever format the repository has.

## 226. What the rule for the upstream's address adds (SRL-UPSTREAMADDR-1, 2026-12-24)

The address a file was fetched from is told to some readers only (remote-curation.md Q-CUR-344). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_STOR_016_TheUpstreamsAddressFollowsTheConfigurationsView`: six callers, four repositories, the description and the signatures' origin | under 0.01 s | five items in memory | none measurable |
| Unit, `internal/api/edge`, `internal/signing/attest` | one subtest of the item description, three cases more of `TestR_SIG_051_AnUploadNamesItsPrincipalAndAFillItsUpstream` | under 0.01 s | none | none measurable |
| Integration, `signing` | two remotes with a file each in `TestR_SIG_053_AFilesAttestationWaitsForItsVerdictAndFollowsTheMalwareState` | within the test's 11 s, not measurable apart | two files of bytes | none measurable |

With 25 formats nothing grows: the rule asks a format only for its presets and is tested without one's client.

## 227. What the silent question for the upstream's address adds (SRF-ADDRAUDIT-1, 2026-12-24)

Whether a reader is told a file's upstream address is asked without a refusal in the audit log (authorization.md R-AUTHZ-029). Measured on
the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_AUTHZ_029_WithholdingTheUpstreamsAddressRefusesNothing`: three callers, three answers, the real decision point | under 0.01 s | one item and three repositories in memory | none measurable |

With 25 formats nothing grows: the question is the same for every format.

## 228. What a file's details keep to themselves adds (SRL-FILEDETAIL-1, 2026-12-24)

Property keys without look-alikes, a repository's property sets without their other repositories, the last downloader for who manages the
file (storage.md Q-STOR-872 to Q-STOR-874). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/properties` | rows more in `TestR_STOR_020_KeysAndValues` and `TestR_STOR_020_ReservedNamespacesComeFromTheFormats` | under 0.01 s | strings | none measurable |
| Unit, `internal/api/v1` | `TestR_STOR_015_TheLastDownloaderIsToldToWhoManagesTheFile`: seven callers | under 0.01 s | one item in memory | none measurable |
| Web unit, `features/properties`, `features/repositories/content` | rows of the key rules, a stored key in the editor, the rows of a file's Details | about 0.3 s together | fixtures | none measurable |
| Integration, `files` | in `TestR_STOR_020_ItemProperties`: a set assigned to a second repository, two answers read | within its subtest's 0.07 s | none | none measurable |
| Integration, `transfer` | the existing read of the statistics, as a reader and as an administrator | within its subtest's 0.43 s | none | none measurable |

With 25 formats nothing grows: the namespaces come from the catalogue, and no format's client takes part.

## 229. What the names on a release and on a signing key add (SRL-ACTORNAMES-1, 2026-12-24)

Who rotated a signing key, who released a file and why are told to an internal caller only (api-and-ui.md Q-API-652, malware-scanning.md
Q-MAL-179). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_API_089_AKeyNamesWhoRotatedItToInternalCallersOnly`, `TestR_MAL_021_R_SIG_070_AReleaseNamesWhoAndWhyToInternalCallersOnly` | under 0.01 s each | one key, one release | none measurable |
| Unit, `internal/api/edge` | `TestR_MAL_022_WhoReleasedAFileIsNamedWhereTheContextSaysSo` | under 0.01 s | one verdict | none measurable |
| Web unit | one case each of `malware-finds`, `signature-gate`, `repository-signature-gate`, `signature-settings` | 0.2 s together | one release each | 0.2 s in the job `web` |

With 25 formats nothing grows: a release and a key have one representation for every format.

## 230. What the bounds of the claims add (SRL-AUTOCLAIM-1, 2026-12-24)

Manual and automatic claims are counted apart (repositories-and-proxy.md Q-REPO-747). Measured on the development machine
(`darwin/arm64`) [V]; no case is per format.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_REPO_023_AFirstPublishDecidesOnTheManualClaimsItsExactClaimAndACount`, `TestR_REPO_023_AutomaticClaimsTakeNoPlaceOfAManualOne`, `TestR_REPO_023_OverlappingClaimsAreThoseThatShareAName`, `TestR_REPO_061_AReplayNotesEachKindOfClaimAboveItsOwnLimit` | under 0.01 s each | names in memory | none measurable |
| Integration, `repository` | two new cases (1,000 manual claims beside a new name; the read's count, its two forms and their tags), the three cases at the limit now with 10,000 rows of `generate_series` | 0.05 s and 0.03 s; 0.14 to 0.17 s each | rows of under 50 bytes, no payload | about 0.5 s in the job `integration` |
| Web unit, `repository-names.spec.ts`, `repository-names.states.spec.ts` | the warning at the limit and none below; one state | 0.25 s | a fake answer | about 0.3 s in the jobs of the web |

## 231. What the inputs of sign-in and token settings add (SRI-AUTH-1 and SRI-AUTH-2, 2026-12-24)

What a claim set, a return address, a signed token request, a number of seconds and a `User-Agent` may be (identity-and-authentication.md
Q-AUTH-810 to Q-AUTH-813, architecture.md Q-ARCH-1710, ci-federation.md Q-CI-260). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth/oidc` | `TestR_AUTH_006_AClaimSetNamesEachMemberOnce` (5 documents), ten rows of `TestR_AUTH_005_SafeReturnTo` | under 0.01 s together | strings below 100 bytes | none measurable |
| Unit, `internal/auth`, `internal/app` | one case of `TestR_AUTH_050_TheTokenServiceAuthenticatesOllamasSignedRequest`, `TestR_AUTH_050_ASignedRequestIsVerifiedOverAConfiguredOrigin` | under 0.01 s each | three requests in memory | none measurable |
| Unit, `internal/api/v1`, `internal/auth/token` | `TestR_AUTH_040_ALifetimeOfAnyNumberOfSecondsStaysOutsideItsBounds`, two rows of `TestR_AUTH_040_ALifetimeOutsideItsBoundsNamesTheBoundsAtItsMember` | under 0.01 s each | numbers | none measurable |
| Unit, `internal/ci` | one row of `TestR_CI_001_RefusalsOfTheSettings` | under 0.01 s | a number | none measurable |
| Integration, `login`, `ci` | one step each in `TestR_AUTH_042_LoginJourneyOverTheAPI` (two sign-ins), `TestR_AUTH_034_NpmWebLoginOnTwoReplicas` and `TestR_CI_007_AnExchangeIssuesACIToken`: the refusal is the database's, so no cheaper tier shows it | 0.03 s, 0.01 s, 0.01 s | headers of up to 514 bytes | 0.05 s in the job `integration` |

With 25 formats nothing grows.

## 232. What the fixes to keys, signatures, pins, release jobs and logins add (BUNDLE-CRYPTO-1, 2026-12-24)

debian.md Q-DEB-380, signatures.md Q-SIG-620, architecture.md Q-ARCH-1680 to Q-ARCH-1683, authorization.md Q-AUTHZ-550. Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/openpgp` | the three tests of `strength_test.go` | under 0.01 s each | two DSA keys and two signatures of GnuPG, 2.8 KB | none measurable |
| Unit, `internal/signatures/scheme/sigstore` | `TestR_SIG_008_TheTrustRootSaysWhatABundleMustProve` (4 cases) | 0.01 s | bundles made in the test, a few KB | none measurable |
| Unit, `internal/tools/ciworkflows` | `TestR_HA_033_EveryImageOfTheContainerfileIsPinnedByDigest`, `TestTheComposeSetupsQuaderReleaseMovesWithItsDigest`, `TestAJobThatPublishesRestoresNoSharedCache`, `TestAJobWithTheAppsTokenRunsNoInstallScripts` | 0.03 s or less each | files of the repository | none measurable |
| Unit, `internal/tools/ciworkflows` | `TestPublishCoverageRecordFollowsNoLinkOfAnArtifact` | 1.7 s, beside the package's other tests | a git repository of five commits, two zips below 1 KB | none measurable |
| Chart | a stricter expression in `compose_test.go`, a refused render in `tls_test.go` | none measurable | none | none measurable |
| Integration, `identity` | `TestR_AUTHZ_011_AnotherLoginOnAnAccountInUseNeedsRolesWrite` | 0.9 s | eleven users, eleven requests | 0.9 s in the job `integration` |

The release job of the Terraform provider downloads its modules itself: 950 files in 30 s, once a release. The image build, the start of
the Docker Compose setup and the release tooling without install scripts were run once; nothing of them is kept. With 25 formats nothing
grows.

## 233. What seven small rules of backup, import, log and CI add (BUNDLE-BACKUP-1, 2026-12-24)

What a restore reads of a table file (Q-BAK-190, Q-BAK-191), post-quantum recipients (Q-BAK-192), the identity of an imported archive
(Q-IMP-50), the streams no log level silences and the scrubber on stored records (Q-OPS-550, Q-OPS-551), the anchor of a template and the
quotes of a snippet (Q-CI-200, Q-CI-201). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/backup` | `TestR_BAK_003_ATableFileIsReadUpToTheManifestsSizes` (takes the cases of a removed test over), `TestR_BAK_031_AnInflatedStorageKeysFileIsNotRead` | 0.02 s together | one file that would decompress to 1 MiB, the others bytes | none measurable |
| Unit, `internal/backup/create` | `TestR_BAK_006_CheckExistingCopiesOverAnObjectOfAnotherChecksum` | 0.01 s | bytes | none measurable |
| Unit, `internal/backup/format`, `create`, `restore`, `verify` | the existing tests of `R-BAK-027` with hybrid keys, two refused key kinds more | under 0.02 s each | keys of 2 KB | none measurable |
| Unit, `internal/importer` | `TestR_IMP_004_AnArchiveOfAnotherIdentityIsNotSent` (12 cases) | 0.02 s | archives of under 1 KiB | none measurable |
| Unit, `internal/observability` | `TestR_OPS_010_TheRequestLogAndTheAuditCopyFollowNoLevel` (3 cases), five cases more in `TestR_OPS_013_ScrubJSONScrubsEveryStringValue` | under 0.01 s | bytes | none measurable |
| Unit, `internal/ci`, `internal/ci/claims` | `TestR_CI_027_AStoredValueIsOneQuotedScalarOfTheSnippet` (nine values in three files), five rows more in `TestR_CI_014_TheAnchorOfARepositoriesTemplate` | 0.01 s | texts of 4 KB | none measurable |

No integration or end-to-end test was added. With 25 formats nothing grows but the importer's table, by one or two rows for a format whose
target takes the identity from the archive.

## 234. What the early refusals and the bounded reads of ten formats add (BUNDLE-FORMATS-1, 2026-12-24)

What a format cleans, refuses or charges before it keeps it: texts (ansible, apk, rpm), a publish decided before its body (terraform, pypi,
helm, rubygems, pub), a version that is none (npm), a registry file's memory (hex). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `ansible`, `apk`, `rpm` | six tests `TestR_ARCH_028_*`: a text the database refuses is stored without what it refuses | 0.02 s together | documents of under 2 KB | none measurable |
| Unit, `terraform`, `pypi`, `helm`, `rubygems`, `pub` | eight tests: a refused publish keeps nothing, an allowed one is decided once, a form without an end stops | 0.05 s together | archives of 0.3 to 5 KB | none measurable |
| Unit, `npm/remote` | `TestR_NPM_024_AKeyThatIsNoCanonicalVersionIsNoVersion`, one case of an existing test | 0.02 s | a document of a few KB | none measurable |
| Unit, `hex`, `hex/registry` | `TestR_HEX_016_AReadChargesWhatItHolds`, `TestR_HEX_016_AReadIsChargedBeforeItIsHeld` | 0.09 s together | a file of 2 KB that unpacks to 1 MiB, a package of 45 KB | none measurable |
| Integration, `ansiblelocal`, `apklocal` | `TestR_ARCH_028_ACollectionWhoseTextHoldsWhatTheDatabaseRefusesIsPublished`, one case in an existing test | 1.27 s, 0.09 s | two archives of under 2 KB | 1.4 s in the job `integration` |

The memory of a decoded Hex package against its charge was measured once (formats/hex.md Q-HEX-170). A new format that takes deploys through
`/files/` adds one unit case of milliseconds.

## 235. What the bounds of BUNDLE-INFO-2 add (2026-12-24)

Seven small packages of the security review. Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `ci` (Q-CI-250) | one row more in `TestR_CI_030_TheReplayCleanupDeletesWhatHasPassedInBatches` | not measurable apart | one row | none measurable |
| Unit, `internal/vuln/osv` (Q-VULN-500) | `TestR_VULN_009_AVersionIsBelowAnyLimitOfARange`, six records | under 0.01 s | 1 KB | none measurable |
| Unit, `internal/agent/tools` | `TestR_AGENT_005_TheViewStateLosesASecretWhereverTheSchemaPlacesIt` | under 0.01 s | 0.2 KB | none measurable |
| Unit, `internal/config` (Q-OPS-600) | `TestR_OPS_005_AnOriginsHostIsADNSNameOrAnAddress`: seven places of an origin, eight hosts each | 0.2 s | none | none measurable |
| Web unit, `repository-model.spec.ts` (Q-UI-2720) | two cases of `curlOf` | 0.01 s | 0.3 KB | none measurable |
| Unit, `internal/auth/principal` (Q-AUTH-900) | three rows of `TestR_AUTH_007_APendingLinkAtAPublicIssuerNeedsAVerifiedEqualAddress` | under 0.01 s | none | none measurable |
| Unit, `internal/formats/generic`, `internal/formats/maven` (Q-CUR-440) | `TestR_GENERIC_025_NoDigestOfAFileTheRulesRefuse`, `TestR_GENERIC_030_AMemberWhoseRulesRefuseTheFileIsPassedOver`, `TestR_MVN_012_NoDigestOfAFileTheRulesRefuse`, `TestR_MVN_016_AMemberWhoseRulesRefuseTheFileIsPassedOver` | under 0.01 s each | files of a dozen bytes | none measurable |
| Unit, `internal/auth/clilogin` | `TestR_AUTH_036_ADevicesToolNameIsText`, six names | under 0.01 s | none | none measurable |

With 25 formats nothing grows: what these packages change is shared, or belongs to one format whose own test shows it.

## 236. What a source distribution's file packed twice adds (SRF-PYSDISTDUP-1, 2026-12-24)

PyPI's reader takes an equal second copy of a file in a `.tar.gz` source distribution (formats/pypi.md R-PYPI-005). Measured on the development
machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pypi/dist` | `TestR_PYPI_005_AnEqualSecondCopyOfAnSdistsFileCountsOnce` (11 archives) | under 0.01 s | archives below 1 KiB, built in the test | none measurable |

The read of three real source distributions and a wheel from pypi.org was a measurement, run once; nothing of it is kept.

| File | SHA-256 | Entries | Before | After |
|---|---|---|---|---|
| `pyarrow-27.0.0.tar.gz`, 1.3 MB | `5566bb16fb1806a440641c263b24cbd1c64fcda29f5f0d4ee625aee3201c27e1` | 392, two names twice | refused | read in 27 ms |
| `pyarrow-27.0.0-cp313-cp313-win_amd64.whl`, 30 MB | `552752ccf60f7c7612862bb8c275d8b5b46a609a350180ba85882052159da2e4` | 816 | read | read |
| `scipy-1.18.1.tar.gz`, 31 MB | `52c4b7422442aba924d03ad4019852b08a92e64ea187b933135687bfe2747307` | 5,076 | read in 474 ms | read in 552 ms: the hash of 114 MB |
| `django-6.1.4.tar.gz`, 11 MB | `15426d60693e8d1cdeb73cbbb776a2222a6953cf9e16de32e303bd9581e3cbef` | 10,315 | refused: more than 10,000 entries | the same |

No integration case and no e2e leg. With 25 formats nothing grows.

## 237. What a Python distribution of many files adds (SRF-PYENTRIES-1, 2026-12-25)

PyPI's reader takes up to 150,000 entries (formats/pypi.md R-PYPI-005, Q-PYPI-380). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pypi/dist` | `TestR_PYPI_005_ADistributionOfManyFilesIsRead` | 0.05 s; 1.0 s with the race detector and coverage | a tar.gz of 10,002 empty files, 60 KB; three archives below 1 KB; the 98 bytes that end a zip of 150,001 entries | 1 s in the job `unit` |
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_TheExtraFieldsAndCommentsOfAZipAreBounded` | under 0.01 s | a zip of two entries, below 400 bytes | none measurable |

The read of 59 real files from pypi.org and the memory of a read were measurements, run once (Q-PYPI-380); nothing of them is kept. No
integration case and no e2e leg. With 25 formats nothing grows.

## 238. What the closed defaults of permissions, secrets and publish forms add (SRL-PATTERNFOLD-1, SRL-VISDEFAULT-1, SRL-ANSSIG-1, SRL-SECRETREF-1, SRL-FORMS-1 and SRI-AUTHZ-1, 2026-12-24)

A name pattern's spelling, the level of a create while `public` is off, who signs a collection version, how a mounted secret travels, how
long a publish form is and two states nothing produces (Q-ANS-250, Q-ANS-251, Q-AUTHZ-540, Q-AUTHZ-541, Q-HELM-110, Q-REPO-810, Q-REPO-811,
Q-SIG-610). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, format kit | the pattern's spelling in check 10, for every format | not measurable | names in memory | none measurable |
| Unit, `internal/visibility`, `internal/project`, `internal/repository`, `internal/authz`, `internal/proxy/upstream` | `TestR_AUTHZ_033_TheDefaultThatApplies`, `TestR_AUTHZ_033_TheLevelAProjectIsCreatedWith`, `TestR_AUTHZ_033_NoLevelOfACreateIsPublicWhilePublicIsUnavailable`, `TestR_AUTHZ_015_AnUnreadableRepositoryDocumentIsDisabledAndHidden`, `TestR_REPO_033_AMountedSecretTravelsOnlyOverHTTPS`, one case each of `TestRemoteSecrets` and `TestR_ARCH_008_AnUnfoldableNameFailsClosedInRouting`, one row of `TestR_AUTHZ_030_WhoReadsByEachLevel` | under 0.01 s each | values in memory | none measurable |
| Unit, `internal/formats/helm`, `internal/formats/ansible` | `TestR_HELM_009_AFormIsReadNoFurtherThanAnUploadMayBeLong`, `TestR_ANS_008_AFormIsReadNoFurtherThanItsArchiveAllows` | 0.01 s, 0.06 s | a form of 60 KB; about 1 MiB generated while it is read | none measurable |
| Integration, `ansiblelocal`, `ansiblevirtual` | one case of `TestR_SIG_031_ASignaturePostedForALocalVersionIsServed`, one request in the test of the virtual repository: the ownership is asked in the transaction of the change | 0.5 s, 0.01 s | an archive and a signature of bytes | about 0.5 s in the job `integration` |

With 25 formats nothing grows but the kit's one comparison per format.

## 239. What six small checks of inputs and records add (bundle INFO-4, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastionmain`, `internal/bastion/iface`, `internal/bastion/guard`, `internal/bastion/engine` | `TestR_BAS_015_ACursorTheFeedCannotHaveWrittenIsRefused`, `TestR_BAS_016_ABlocksReasonIsOneOfTheClosedList`, `TestR_BAS_016_AStatusTakesEveryReasonOfABlock`, `TestR_HF_034_AXorbsNumberIsDigitsAlone` (bastion.md Q-BAS-850, Q-BAS-851) | under 0.01 s each | strings, one of 10 KiB | none measurable |
| Unit, `internal/api/v1`, `internal/bastion/engine` | `TestR_API_003_NoStringOfABodyHoldsANUL` (ten bodies refused, one accepted), `TestR_BAS_016_ADownloadEventHoldsTextTheMainInstallationTakes` in place of the test of `clipText` (api-and-ui.md Q-API-640) | under 0.01 s each | bodies below 100 bytes, two texts of 4 to 25 KiB | none measurable |
| Unit, `internal/formats/pub` | `TestR_PUB_014_AListedVersionsPubspecStatesThatVersion`, 14 pubspecs (formats/pub.md Q-PUB-310) | under 0.01 s | documents of about 100 bytes | none measurable |
| Unit, `internal/repository`, `internal/remotecuration/queue`, `internal/api/v1` | `TestR_CUR_003_ADeciderAnswersThatItCannotReadTheRules`, `TestR_CUR_027_AStepOfASyncWaitsForRulesItCannotRead`, `TestR_CUR_005_ADownloadIsNotStartedOnRulesNobodyRead`, `TestR_CUR_009_ALookupWithoutTheRulesAnswers503` (remote-curation.md Q-CUR-110) | under 0.01 s each | two versions at most, no payload | none measurable |
| Unit, `internal/items`, `internal/formats/formattest` | `TestR_ARCH_005_TheStoreWritesNoPathARequestCouldNotName` (ten paths, six ways to write), `TestR_ARCH_005_TheHostStoresNoPathARequestCouldNotName` (architecture.md Q-ARCH-1960) | under 0.01 s each | paths of up to 2 KiB, bodies of one byte | none measurable |
| Integration, `bastioniface` | two cursors more in `TestR_BAS_015_TheFeedNamesIDsOnlyAndAMalformedCursorIsRefused` | two requests, under 0.01 s | none | none measurable |

With 25 formats nothing grows.

## 240. What a Go module of many files adds (SRF-ENTRIES-2, 2026-12-25)

Go's reader takes up to 200,000 entries (formats/go.md R-GO-005, Q-GO-350). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go/modzip` | `TestR_GO_005_AModuleOfManyFilesIsRead`, `TestR_GO_005_NamesCollideAsTheGoCommandSaysTheyDo`, `TestR_GO_005_TheCheckOfTheNamesKeepsNothingPerFolder` | 0.13 s; 2.2 s with the race detector and coverage | a zip of 10,002 empty files, 1.4 MB; 20,000 trees of two to four names; 64 names of 1,000 folders | 2.2 s in the job `unit` |
| Unit, `internal/formats/go` | `TestR_GO_006_AZipOfManyFilesAtAnotherPathIsNamedItsOwn`, `TestR_GO_006_AZipAtAnotherPathIsNamedItsOwn` | 0.02 s; 0.2 s with both | a zip of 10,001 empty files, 1.4 MB; three below 300 bytes | 0.2 s in the job `unit` |
| Integration, `goremote` | one step: a remote fetches and stores a zip of 10,001 files | 0.12 s | 1.5 MB, built by the stub | 0.1 s in the job `integration` |

The read of 31 real modules and of 62 archives of five other formats, and the memory of a read, were measurements, run once (Q-GO-350);
nothing of them is kept. No e2e leg. With 25 formats nothing grows: the case is Go's alone.

## 241. What the bounds of a project's Owner and of a repository's cleanup list add (BUNDLE-LIMITS-1, 2026-12-25)

What an Owner may name in a download limit rule and read of the usage, and what a repository's manager reads of an instance-wide cleanup
rule: two integration tests grow by cases on the stack they start, one is new. Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `api/v1` | seven tests `TestR_LIM_011_A*`, `TestR_LIM_031_*`, `TestR_LIM_033_*`, `TestR_LIM_034_A*`, `TestR_LIM_035_*`, and `TestR_STOR_037_*`, `TestR_STOR_042_ACellOfTheReportIsNoFormula` | under 0.01 s each beside the shared parse of the API's document | none; fakes and a usage store without rows | none measurable |
| Integration, `limits` | `TestR_LIM_032_AnOwnersRuleNamesOnlyCallersItsProjectKnows` | 2.6 s | a dozen inserted rows, no download | 2.6 s in the job `integration` |
| Integration, `limits` | three cases in `TestR_LIM_035_AnOwnersExplanationTellsNoRoleOfAnotherUser`, one in `TestR_LIM_029_R_LIM_014_WhoSeesWhichUsageAndTheSumOfASubject` | 0.29 s, 0.03 s | seven inserted rows, no further download | 0.3 s in the job `integration` |
| Integration, `cleanup` | the instance-wide case of `TestR_STOR_040_DeleteRulesTimesAndTheGate` runs the rule in two repositories | 0.87 s, the case whole | two npm versions of a few hundred bytes, a file of one byte | under 0.9 s in the job `integration` |
| Component, `web` | one assertion in an existing test of the tab **Cleanup** | none measurable | none | none measurable |

A new format adds nothing here: none of these goes through a format's client.

## 242. What the reads of three large packages add (SRF-ENTRIES-3, 2026-12-25)

A Go remote checks a zip as the go command does, and a module's names may take 32 MiB (formats/go.md Q-GO-780, Q-GO-781); the metadata of
a Hex package may take 1 MiB (formats/hex.md Q-HEX-600). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go/modzip` | `TestR_GO_010_AServedZipIsReadAsTheGoCommandChecksIt`, `TestR_GO_010_AServedZipIsRefusedWhereAPublishLeavesOut`, `TestR_GO_005_NothingDeflatePacksIsPastTheRatio` | 0.08 s; 0.9 s with the race detector and coverage | twelve zips of a few hundred bytes; 20 MiB of zeros in a zip of 21 KiB | 0.9 s in the job `unit` |
| Unit, `internal/formats/go/modzip`, `internal/formats/untrusted` | `TestR_GO_005_TheNamesOfAModuleHaveABoundOfTheirOwn`, and three cases of `TestR_ARCH_028_ZipDeclaredLimits` | under 0.01 s | a zip of twelve entries, 1.5 KB | none measurable |
| Integration, `goremote` | one step for another: a zip with a vendored package is served, stored and verified | 0.06 s | a zip below 600 bytes | none |
| Unit, `internal/formats/hex/tarball` | `TestR_HEX_005_ALongListOfFilesIsRead` | 0.02 s; 0.15 s with the race detector | five tarballs, their `metadata.config` 414 KB, 128 KB twice, 1.1 MB | 0.2 s in the job `unit` |
| Unit, `web` | one line of the existing case of `hex-api.spec.ts` | 0.02 s for the file | a text of 400 KB | none measurable |

The read of a module cache of 3,896 zips, the memory of a read the go command's own fetch of a toolchain and the read of 66 Hex packages were measurements, run once; nothing of them is
kept. No e2e leg. With 25 formats nothing grows.

## 243. What the sign-in of a closed installation adds (SRF-SIGNINOPEN-1, 2026-12-25)

`endpoints.default.auth.anonymous: false` keeps the sign-in open and nothing else (R-AUTH-037, Q-AUTH-1290). Measured on the development
machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth`, `internal/app` | `TestR_AUTH_037_AClosedEndpointWithTheWebInterfaceOpensTheSignInOnly`, `TestR_AUTH_037_TheSignInScreensReadsAreOpenForReadingOnly`, `TestR_EP_010_TheSignInFollowsTheConfiguredSurface` | under 0.01 s each | requests in memory | none measurable |
| In process, `internal/app` | eight requests more on the replica of `TestEndpointRefusesAnonymousByDefault` | under 0.01 s | none | none measurable |
| Unit, web | one case of `interceptors.spec.ts` | under 0.01 s | one answer | none measurable |
| Integration, `endpoints` | `TestR_AUTH_037_AClosedInstallationLetsItsPeopleSignIn`: a database, one replica, eleven requests | 2.4 s | one file of 5 bytes | about 2.4 s in the job `integration` |

No end-to-end case and no client. With 25 formats nothing grows.

## 244. What five bounds and checks of registry requests add (bundle BUNDLE-REGISTRY-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_034_AReconstructionNamesABoundedNumberOfXorbs`, `TestR_HF_025_TheFoldersACommitDeletesWalkABoundedNumberOfFiles`, `TestR_HF_010_AMessageCutsTheNameItRepeats`, `TestR_HF_025_ACommitIsDecidedOnEveryFileItChanges` (formats/huggingface.md Q-HF-730 to Q-HF-732) | 0.01 s each at most | rows alone, files of a few bytes, two lines of 100 KB | none measurable |
| Unit, `internal/api/registry`, `internal/formats/ollama` | a second route in the two mount tests, `TestR_OLL_008_TheSourceOfAMountIsANameOfTheRepository` (formats/oci.md Q-OCI-920) | 0.02 s each at most | strings | none measurable |
| Unit, `internal/formats/oci` | `TestR_CUR_009_AQuayCursorQuaderDidNotWriteStartsAtTheFirstPage` (formats/oci.md Q-OCI-921) | under 0.01 s | a canned answer of three rows | none measurable |
| Unit, `internal/uploads` | `TestR_STOR_011_TheSessionsOfAPrincipalAreBoundedAcrossRepositories` (storage.md Q-STOR-1420) | 0.01 s | four bytes | none measurable |
| Integration, `ollamalocal` | one step of `TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost`: a mount with and without `pull` on its source | 0.18 s | one blob below 1 KiB | 0.2 s in the job `integration` |
| Integration, `uploads` | `TestR_STOR_011_TheSessionsOfAPrincipalAreCountedAcrossRepositories` | 0.4 s | four sessions of 5 to 8 bytes | 0.4 s in the job `integration` |

The time of a session's insert at 4,000 and 16,384 live sessions (Q-STOR-1420) and a push of a derived model by Ollama v0.40.22
(Q-OCI-920) were measurements, run once; nothing of them is kept. With 25 formats nothing grows.

## 245. What six small checks of signatures, keys, spool files, SQL and answers add (bundle INFO-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go` | `TestR_GO_012_ALookupNeedsTheSignatureOfEveryKeyOfAKnownName` (formats/go.md Q-GO-860) | 0.01 s | one record, keys made in the test | none measurable |
| Unit, `internal/auth/jws` | three keys more in `TestTheKeyRulesOfAJWKSet` (ci-federation.md Q-CI-770) | under 0.01 s | keys of about 1 KB, none generated at that size | none measurable |
| Unit, `internal/blob` | one case of `TestTransfer`, two of `TestR_STOR_080_WritingToAnEncryptedConnection`: a spool file changed after the upload (storage.md Q-STOR-1380) | 0.02 s | 2 KiB to 130 KiB in memory | none measurable |
| Unit, `internal/archtest`, `internal/packages` | one case of `TestSQLSourceRules`, `TestR_API_029_APackageNameHoldsNoControlCharacter` (ha-and-helm.md Q-HA-1100, Q-HA-1101) | under 0.01 s each | two sources of a few lines, eight names | none measurable |
| Unit, `internal/httpserver`, `internal/api/v1` | five cases of `TestR_API_017_AnAnswerThatCarriesASecretIsNeverCompressed`, one of `TestR_API_017_TheAnswerStageReadsTheMarks` (api-and-ui.md Q-API-1160) | under 0.01 s each | 1 to 2 KiB each | none measurable |
| Integration, `limits`, `postgres` | the suggestions of a project (two requests, two rows); two values with one MD5 and the definitions of two keys (storage.md Q-STOR-1381) | 0.01 s, 0.02 s | 144 bytes of values | none measurable |

What the compare of the spool costs an upload and what a call of the audit key costs were measurements, run once; nothing of them is kept.
With 25 formats nothing grows.

## 246. What the store, RPM file, SCIM connector and Terraform key fixes add (SRL-STORE-1, SRL-RPMFILES-1, SRL-SCIM-1 and SRL-TFKEY-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/downloadlinks` | rows in `TestR_STOR_072_TheLinksHost` and `TestR_STOR_074_TheConnectionOfALink` | under 0.01 s | strings | nothing |
| Unit, `internal/config` | `TestR_STOR_031_TheSTSAddressFollowsTheEndpointsRule` | 0.33 s | strings | 0.3 s in the job `unit` |
| Unit, `internal/blob`, `internal/limits/usage` | `TestR_STOR_026_TheSweepLeavesUploadsOutsideTheFamilies`, `TestR_LIM_028_TheBoundHoldsAcrossFailedFlushes` | under 0.01 s each | records in memory | nothing |
| Unit, `internal/formats/rpm` | `TestR_RPM_015_ARemoteServesOfOtherFilesOnlyKeysAndTheTwoTextFiles`, `TestR_RPM_015_TheTypeOfATreesFileIsQuaders` | 0.01 s | bytes, and one body of 256 KiB | nothing |
| Integration, `rpmremote`, `rpmvirtual` | three assertions in cases that exist: a boot image is a 404 | milliseconds | a file of a few bytes in the stub | nothing |
| Unit, `internal/auth/token` | `TestR_AUTH_039_TheConnectorsScopeAdmitsNothing` | under 0.01 s | none | nothing |
| Integration, `identity` | one step of `TestR_AUTH_039_SCIMProvisioning`: what the connector's token reads and what is refused to it; two cases of the marking | 0.3 s | a few requests, no payload | 0.3 s in the job `integration` |
| Unit, `internal/openpgp`, `internal/formatdata/terraform` | `TestR_TF_008_AGeneratedKeyIsAVersion4ECDSASigningKeyWithoutExpiry` in place of the RSA one, `TestR_TF_021_AnImportTakesTheKindsItsClientsRead`, `TestR_TF_008_AGeneratedKeyIsECDSAOnP256`, `TestR_TF_021_AnImportTakesWhatEveryClientReads` | 0.1 to 0.7 s together, most of it opening a key with a passphrase | keys below 3 KB | nothing: the second an RSA key took is gone |
| Integration, `terraformlocal`, `terraformvirtual` | the cases that exist, on the new key | less than before: no RSA key is generated | as before | nothing |
| Web unit | one case of the signing-key panel | 0.05 s | none | nothing |

The proof that Terraform 1.5's library reads ECDSA keys, the keys GnuPG makes for an import, and the 28 published RPM keys read for Q-RPM-680
were measurements, run once; nothing of them is kept. No e2e leg. With 25 formats nothing grows: every case is one format's or the core's.

## 247. What six small checks at the edges add (BUNDLE-EDGE-1, 2026-12-25)

A failed connection test, the probe of a remote for a new package's name, a Bastion's registration, SSH module sources, the external
status of a role holder, and three rules of reading a signature. Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/outbound` | `TestR_OPS_013_AFailedStageShowsNoValueOfAHandedAddress` | 0.03 s | four answers of a server in process | none measurable |
| Unit, `internal/outbound` | `TestR_TF_017_NoSHA1SignatureOverSSH` | 0.08 to 0.12 s | one RSA key of 2048 bits, an SSH server in process | 0.1 s in the job `unit` |
| Unit, `internal/repository`, `internal/proxy` | two rows of a sign-in key's check, a location's key of 1024 bits, one row of the errors of a fetch | about 0.2 s | two RSA keys | 0.2 s in the job `unit` |
| Unit, `internal/formathost` | `TestR_CUR_002_TheShadowingProbeAsksNoUpstreamForANameTheRulesBlock` | under 0.01 s | none; ten cases in memory | none measurable |
| Unit, `internal/api/v1`, `internal/bastionmain` | lines of the configuration's permission test, `TestR_BAS_093_EveryMemberOfAPatchIsKnownToThePermission` | under 0.01 s | none | none measurable |
| Unit, `internal/openpgp`, `internal/signatures/scheme` | `TestR_DEB_020_ACriticalNotationIsNotRead`, `TestR_SIG_006_TheDeclaredContentTypeIsTheSignedOne`, a case each of `TestR_SIG_013_AWeakHashAndAHostileObjectAreRefused` and `TestR_OCI_060_AChartsProvenanceIsHeldToItsChartLayer` | 0.01 s | signatures of a few hundred bytes, packages of a few KB | none measurable |
| Integration, `identity` | one case of `TestR_AUTHZ_011_IdentitiesWriteDoesNotReachTheRoles`: 14 groups, 14 requests | 0.3 to 0.8 s | three principals | under 1 s in the job `integration` |

No end-to-end case and no client. With 25 formats nothing grows.

## 248. What five checks of names, addresses, keys and pins add (BUNDLE-OWNER-1, 2026-12-25)

What an Owner may learn of accounts, certificates and proxies elsewhere, where a stored credential goes, what a repeated `Idempotency-Key`
stands for, and that a CI pin is compared exactly. Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1`, `internal/authz` | `TestR_AUTHZ_026_WhoWritesAProjectsPolicyDecidesWhatTheAnswerTells`, `TestR_AUTHZ_019_WhoAddedAnOwnerIsNamedToInternalCallers`, `TestR_API_014_ARepeatedRequestHasTheSameQueryPreconditionAndBody`, one case beside | under 0.01 s each | requests in memory | none measurable |
| Unit, `internal/hostpattern`, `internal/repository`, `internal/outboundproxies`, `internal/agent` | `TestR_REPO_024_ACredentialsPatternStaysBelowOneDomain`, four cases beside, `TestR_AGENT_001_TheKeyIsSealedAndKeptOnlyForItsAddress` in place of the one for the host | under 0.01 s each | sixteen host patterns | none measurable |
| Unit, `internal/ci/claims`, `internal/ci/profile` | five rows in four existing tables | under 0.01 s each | conditions of about 100 bytes | none measurable |
| Unit, web | one case of `ci-model.spec.ts`, two of the settings, one assertion of the mapping editor | under 0.02 s each | none | none measurable |
| Integration, `authz` | four cases on the stack of three existing tests | 0.05 to 0.48 s, 0.76 s together | three inserted accounts, 25 requests | 0.8 s in the job `integration` |
| Integration, `projects`, `repository` | one case each on the stack of an existing test | 0.13 s, 0.07 s | a client certificate, a proxy and an account as rows; 15 requests | 0.2 s in the job `integration` |
| Integration, `agent`, `api` | a second stub on another port in one existing case, one expectation changed in another | 0.04 s; none | requests of a few hundred bytes | none measurable |

No end-to-end case and no client. With 25 formats nothing grows.

## 249. What five bounds on foreign text and on a project's rows add (SRL-NUGETDEPS-1, SRL-POLICYCOUNT-1, SRL-VSXPAGE-1, SRL-JSONMEMBERS-1 and SRI-ACCOUNTS-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/nuget` | four rows in `TestR_NUGET_005_PackagesThatBreakTheRulesAre400`, `TestR_NUGET_005_TheFrameworksToolsWriteAreAccepted`, `TestR_NUGET_005_ACopyOfARemotesVersionIsHeldToTheFrameworkRuleOfAPush` | under 0.01 s | packages of bytes | nothing |
| Integration, `nuget` | a step of `TestR_STOR_019_ANuGetVersionIsCopiedAndMovedAsAPushDecides`: a push, a refused copy | milliseconds | a package of a few hundred bytes | nothing |
| Integration, `authz` | `TestR_AUTHZ_021_AProjectHoldsABoundedNumberOfPoliciesAndPatterns` | 0.4 s | 499 policies and 4,998 patterns of a few bytes, written by two statements: the count is the point | 0.4 s in the job `integration` |
| Unit, `internal/formats/vsx` | `TestR_VSX_012_APageHoldsAtMostTheEntriesItWasAskedFor`, `TestR_VSX_012_APageIsReadByItsMembersNames`, `TestR_VSX_012_APageOfCountlessEntriesIsRefusedBeforeItIsBuilt` | 0.01 s | a page of about 60 KB, documents of bytes and one page of 1 MB: its count is what is refused | nothing |
| Unit, `internal/formats/cargo` | two rows in `TestR_CARGO_016_AnUnreadableLineCostsOnlyItsVersion` | under 0.01 s | lines of a few hundred bytes | nothing |
| Unit, `internal/formats/npm` | seven rows in `TestR_NPM_024_CheckRefusesWhatThePageListsAsInvalid`, `TestR_NPM_024_OtherSpellingsOfAMemberAreUnknownMembers`, `TestR_NPM_024_TheListsBesideTheVersionsAreCounted` with a lowered bound | under 0.01 s | documents of a few hundred bytes | nothing |
| Integration, `identity` | a subtest of `TestR_AUTH_046_RepositoryAccountsAndTheirTokens` | 0.2 s | 998 accounts of a few bytes, written by two statements: the count is the point | 0.2 s in the job `integration` |

No e2e leg. With 25 formats nothing grows: every case is one format's or the core's.

## 250. What the README, page policy and command line fixes add (SRL-READMEBIDI-1, SRL-CSP-1 and SRL-TERMINAL-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/packages/readme` | `TestR_UI_008_CodeReadsInTheOrderItIsCopied`, `TestR_UI_008_SanitizedHTMLStaysWithinTheLimit` | 0.01 s, 0.06 s (0.8 s under the race detector) | bytes; 216 KB, because the size is what is tested | 0.8 s in the job `unit` |
| Unit, `internal/webui`, `internal/docserver`, `internal/docsite`, `internal/bastion/gui` | `TestR_UI_001_AFileOpenedByItselfRunsNothing`, three cases of `TestNewRejects`, assertions in the policy cases that exist | under 0.01 s each | bytes | none measurable |
| Unit, `cmd/quader`, `internal/termtext`, `internal/backup/format` | five cases of the writer and the streams, `TestR_BAK_019_AForeignNameForgesNoLineOfTheOutput`, `TestR_IMP_006_TheReportShowsAForeignVersionOnItsOwnLine`, `TestR_BAK_003_AManifestNamesOnlyTheFilesABackupWrites` | 0.01 s together | bytes | none measurable |

No integration and no end-to-end case. The walk of the pages in three browsers for Q-UI-3432 was a measurement, run once; every journey of `web/e2e`
asserts that no page breaks its policy. With 25 formats nothing grows.

## 251. What the questions for a recent sign-in add (BUNDLE-RECENT-1, 2026-12-25)

Seventeen operations and the repository writes that widen ask for a recent sign-in (R-API-007, R-AUTHZ-033), and their forms keep what was
typed. Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | the marks' table and the classification, two requests in process per widening operation | 0.2 s for the four tests, most of it before this change | none | none measurable |
| Unit, `internal/repository` | `TestR_AUTHZ_033_AnUpdateThatWidensIsToldFromOneThatDoesNot`, seventeen cases | under 0.01 s | none | none measurable |
| Unit, `web` | sixteen cases: the specs of the forms, the unsaved-changes guard, what a draft leaves out | 0.01 to 0.3 s each, about 1.2 s together | form values | about 1 s of test time over the workers of the job `web` |
| Integration, `repository` | `TestR_AUTHZ_033_AWriteThatWidensAsksForARecentSignInBeforeItStores` | 2.2 s | repository documents, no artifact | 2.2 s in the job `integration` |
| Integration, `identity` | `TestR_AUTH_044_DeletingAMarkedGroupSaysSo` | 0.4 s | one user, two groups | 0.4 s in the job `integration` |

No end-to-end case and no client. With 25 formats nothing grows.

## 252. What a copy that asks for an upload's checks adds (bundle BUNDLE-COPY-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/maven` | `TestR_MVN_005_ACopyAsksTheTargetsVersionPolicy`, `TestR_MVN_014_APOMADeployWouldRefuseIsMarked` (formats/maven.md Q-MVN-850, storage.md Q-STOR-2210) | under 0.01 s each | rows in memory, POMs of a few hundred bytes | none measurable |
| Unit, `internal/formathost`, `internal/formats/pypi`, `internal/formatdata/npm` | `TestR_STOR_019_AFileItsRemoteCouldNotReadIsNotCopied`, `TestR_PYPI_013_AFileAnUploadWouldRefuseIsMarked`, `TestR_NPM_050_ATarballAPublishWouldRefuseIsMarked` (storage.md Q-STOR-2210) | under 0.01 s each | archives below 1 KiB | none measurable |
| Unit, `internal/formats/deb` | cases of `TestR_DEB_036_AStoredPackageFileHasTheVersionItsOwnControlDataDeclares` (formats/debian.md Q-DEB-1170) | under 0.01 s | packages below 1 KiB | none measurable |
| Unit, `internal/formats/helm` | `TestR_HELM_023_ACopiedProvenanceFileSignsTheArchiveBesideIt`, `TestR_HELM_012_ACopyOutOfARemoteStatesWhatTheArchiveSays`, `TestR_HELM_012_AnArchiveAnUploadWouldRefuseStaysInTheRemote`, `TestR_HELM_021_ARemotesArchiveIsReadByItsFill` in place of the job's two (formats/helm.md Q-HELM-900, Q-HELM-901) | under 0.01 s each | archives of a few hundred bytes | none measurable |
| Unit, web | one case of `copy-model.spec.ts` extended | under 0.01 s | two refusals | none measurable |
| Integration, `npm` | `TestR_STOR_019_ATarballTheRemoteCouldNotReadIsNotCopied` | about 5 s, its installation included | one tarball below 1 KiB | about 5 s in the job `integration` |
| Integration, `helmremote`, `helmlocal` | the cases that exist, without the job `helm-describe` they waited for | less than before | as before | nothing |

No end-to-end case and no client. With 25 formats nothing grows: the platform's refusal of a marked file is tested once for every format.

## 253. What the outbound proxy's certificate, a remote's rules in the explanation and the accepted trust anchors add (SRI-OUTBOUND-1, SRI-RESOLUTION-1 and SRI-SIGVIEW-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/outbound` | `TestR_REPO_034_AnHTTPSProxyReceivesNoClientCertificate`, `TestR_REPO_037_TheRouteTellsTheProxyFromATarget`, `TestR_REPO_037_OnlyTheProxysOwnDialIsExemptFromThePrivateRefusal`, `TestR_REPO_037_AnHTTPSProxyThatNeverEndsItsHandshakeFailsInTime` (of it 0.1 s its lowered timeout), three cases in existing tables | 0.2 s in all | a proxy and an upstream in process, answers of bytes | 0.2 s in the job `unit` |
| Unit, `internal/virtual`, `internal/formathost`, `internal/files` | `TestR_REPO_019_TheMembersRulesAnswerBeforeItsCacheIsRead`, `TestR_CUR_004_ARefusedFileAnswersTheSameStoredOrNot`, two subtests | 0.02 s | none | none measurable |
| Unit, `internal/api/v1` | `TestR_SIG_037_AProjectsListKeepsTheInstallationsCountsToItself`, `TestR_SIG_073_TheAcceptedAnchorsFollowTheConfigurationsView` | under 0.01 s | none | none measurable |
| Unit, web | one row of `virtual-members.spec.ts`, one case each of `signature-gate.spec.ts` and `signature-settings.spec.ts` | under 0.1 s each | none | none measurable |
| Integration, `signatures` | one request and one assertion more in `TestR_SIG_070_ReleasesPreviewImpactAndTheAPI` | milliseconds | none | none measurable |

No end-to-end case and no client. With 25 formats nothing grows.

## 254. What the seal of the list cursors adds (BUNDLE-CURSOR-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/edge` | `TestR_API_010_ACursorIsSealed`, `TestR_API_010_AListWithoutCursorKeysIsNotServed` | under 0.01 s | cursors of about 200 bytes | nothing |

The walks of the lists run through the seal unchanged, in the unit and the integration tier. With 25 formats nothing grows.

## 255. What the search guard of every client query adds (SRL-SEARCHGUARD-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost`, `internal/formats/searchguard` | `TestR_CUR_002_AQueryNamesNoPackageTheRemoteKeepsFromItsUpstream` (eleven cases), `TestR_CUR_002_ASearchTextIsReadWordByWord` | under 0.01 s | names of a few bytes | nothing |
| Unit, `internal/formats/{conan,cargo,vsx,ansible,go}` | `TestR_CONAN_019_APatternOfAProtectedNameStaysHere`, `TestR_CARGO_014_ASearchForAProtectedCrateStaysHere`, `TestR_VSX_012_ASearchForAProtectedExtensionStaysHere`, `TestR_ANS_056_ASearchForAProtectedNameStaysHere`, `TestR_GO_014_AModuleTheRulesRefuseIsNoQuery` | under 0.01 s each | searches in memory | nothing |
| Kit, check 23 of the seven formats that name `Queries` | three requests for each query of the fixture | milliseconds | the fixture's | nothing |
| Unit, `internal/formats/formattest` | `TestR_CUR_003_AnAdapterThatBuildsQueriesNamesThem` | 0.1 s | the test format's fixture | nothing |

No integration case and no client. A new format whose adapter builds queries names one or two requests in its fixture.

## 256. What an upload's streamed metadata and a restore's plain output add (bundle BUNDLE-LAST-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm/repodata` | `TestR_RPM_005_AnEntryIsNeverHeldUncompressed` (formats/rpm.md Q-RPM-1750) | 0.1 s, 5 s with the race detector and coverage | a header in memory, 160 paths that share 64 KiB, 100,000 dependencies of one letter | 5 s in the job that runs `make test` |
| Unit, `internal/backup/create` | `TestR_BAK_002_AMarkerIsReadUpToItsBound` | 0.01 s | 1 MiB of spaces in memory, 64 KiB of it read | none measurable |
| Unit, `internal/backup/restore` | `TestR_BAK_035_AnUnauthenticatedRestoreNamesTheStoresItReadsTheJournalFrom` (backup-and-restore.md Q-BAK-1971) | 0.01 s | a backup in memory | none measurable |
| Integration, `backup` | the restore in `TestR_BAK_020_CommandExitCodes` runs with `--json` (Q-BAK-1970) | as before | as before | nothing |

No new integration case and no end-to-end case. With 25 formats nothing grows.

## 257. What the bounds of an RPM package's metadata entry add (SRF-RPMSELFREAD-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm/repodata` | `TestR_RPM_005_WhatRenderWritesEveryReaderReads`, `TestR_RPM_005_AnEntryLeavesRoomForItsLocation` (formats/rpm.md Q-RPM-2900) | 0.01 s each, 0.2 s with the race detector and coverage | headers in memory, entries of at most 10 KiB under lowered bounds | 0.4 s in the job that runs `make test` |
| Unit, `internal/formats/rpm/repodata` | `TestR_RPM_005_AnEntryIsNeverHeldUncompressed` also moves the entry (section 256 has its cost) | as stated there | as stated there | as stated there |
| Unit, `internal/formats/rpm/build` | `TestR_RPM_029_AMembersLargestElementIsStillCut` | under 0.01 s | one element of 4 KiB | none measurable |
| Unit, `internal/formats/rpm` | a case of `TestR_RPM_009_WhatAnUploadRefuses` with the real bound | under 0.01 s | one package of 54 KB | none measurable |
| Integration, `rpmlocal` | the subtest of a stopped build waits for the retry, up to a minute | as before | as before | nothing |

No new integration case and no end-to-end case. With 25 formats nothing grows: the rule is RPM's own.

## 258. What the root's rollback check, the identity's key types and the weak key's reason add (SRL-TUF-1, SRL-SIGNKEY-1 and SRF-WEAKKEYTEXT-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/shipped`, `internal/signatures/job` | the versions a refresh is held to and what a refused one leaves, against an update repository in memory | under 0.1 s | metadata of a few KB, keys made by the test | none measurable |
| Integration, `signatures` | `TestR_SIG_017_ARefreshWithOlderMetadataChangesNothing` | 0.17 s | six rows of a few KB | 0.2 s in the job `integration` |
| Unit, `internal/signing` with `key`, `bundle` and `job` | the refusal of RSA keys in place of the cases that took them; a leaf under a CA with RSA keys | 0.02 s each at most | 2.9 KiB of keys, 0.9 KiB less than before | nothing |
| Chart, `TestR_HA_071` | one render and two refusals in place of three | 0.3 s | none | nothing |
| Integration, `signing` | `TestR_SIG_046`: the pair without npm is P-384, the refused one RSA 3072 | as before, the area 32.6 s | certificates of 1 KB | nothing |
| Unit, web | the key type's two choices in cases that exist | nothing more | none | nothing |
| Unit, `internal/openpgp`, `internal/repository`, `internal/signatures/anchors`, `internal/formats/deb` | a weak key's reason and name: assertions in four existing tests | under 0.01 s | a key of 1 KB that exists | nothing |

No end-to-end case and no client. With 25 formats nothing grows.

## 259. What naming the uploader to internal callers alone adds (SRL-ORIGIN-1 and SRL-ORIGIN-2, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/edge`, `internal/api/v1` | the audience test over four callers; a file's description, an upload's origin and an import task, each for an outside and an internal caller | under 0.01 s each | none | none measurable |
| Unit, `internal/packages/view`, `internal/formats/maven`, `internal/formats/oci` | the member without the name and who gets it: two tests, one assertion | under 0.01 s | none | none measurable |
| Unit, `internal/signing/statement`, `internal/signing/attest`, `internal/bastionmain/catalogue` | one golden file more, a table of recorded kinds in place of one case, adapted assertions | under 0.01 s | a statement of 1 KB | none measurable |
| Unit, web | two cases of `maven-builds.spec.ts`, the words of a kind without a name | 0.15 s | none | none measurable |
| Integration, `transfer`, `signing`, `mavenlocal` | assertions in three existing cases, one request more | milliseconds | none | nothing |
| Unit, `internal/formats/npm`, `internal/api/dispatch` | an npm publisher in the documents, a merged document, the search, the lookup and the metadata: five tests; what the dispatcher tells a format: one | 0.03 s for the documents, under 0.01 s for the others | one tarball of bytes | none measurable |
| Integration, `npm` | a step of `TestR_NPM_039_TheLookupAnswersTheChecksumsOfAVersion`: 21 reads as two users | 0.16 s | one package of a few hundred bytes that the test published | 0.2 s in the job `integration` |
| Integration, `bastion` | two existing tests compare an npm document without who published it | none | none | nothing |

No end-to-end case and no client. With 25 formats nothing grows.

## 260. What three corrections of the search guard add (SRF-ANSROLELOOKUP-1, SRF-CONANVIRTSTEM-1 and SRF-CARGOTOTAL-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ansible` | `TestR_ANS_020_ALookupOfAProtectedNameStaysHere` (fifteen cases), `TestR_ANS_022_AMemberARolesNameIsKeptFromIsNotAskedForIt` | 0.01 s | lookups in memory | nothing |
| Unit, `internal/formathost`, `internal/remotecuration/rules` | `TestR_CUR_002_ThePlanOfARemoteIsItselfUnlessAGlobalClaimCoversTheName`, `TestR_CUR_002_WhetherARuleCanAllowBelowAFolder` | under 0.01 s | names of a few bytes | nothing |
| Unit, `internal/formats/conan` | six more patterns in `TestR_CONAN_019_APatternOfAProtectedNameStaysHere`, `TestR_CONAN_021_AHitIsJudgedByItsExactName` | under 0.01 s each | three references | nothing |
| Unit, `internal/formats/{cargo,vsx}` | `TestR_CARGO_014_TheTotalCountsWhatTheSearchCouldList` (six cases), two more windows in `TestR_VSX_031_ASearchIsOneWindowOverTheMembers` | under 0.01 s, 0.01 s | five rows; the seven extensions it had | nothing |
| Kit, check 23 of Ansible | one more request of `Queries` | milliseconds | the fixture's | nothing |

Two assertions of the area `cargovirtual` and one of `vsxvirtual` read the new count. No integration case and no client is added.

## 261. What the verdict kept through a concurrent sweep adds (SRF-STREAMCUT-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`, beside other sessions' runs) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `malware` | one subtest of `TestR_MAL_001_WhatACommitStoresIsScannedOnce`: a commit held open across a run of the sweep | 0.2 s to 1.6 s under load | the area's file of 68 bytes | the same on the shard that runs `malware` |

`TestR_REPO_041_AStreamedFillACheckRefusesReachesItsClientCut` (`vsxremote`) runs on a replica without jobs and costs what it did. With 25
formats nothing grows.

## 262. What the malware job's version of a call and a panic beside a failed call add (SRF-MALJOBDB-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/job` | `TestR_MAL_010_ARefusalNamesTheVersionOfItsCall`, one row more in `TestR_MAL_047_APanicOfTheModelCheckEndsItsRowOnly` | under 0.01 s | rows in memory | nothing |

No integration case and no client. With 25 formats nothing grows.

## 263. What the versions in the image references and the check for newer versions add (FEAT-VERSION-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Chart, `test/chart` | `TestR_HA_047_EveryImageNamesItsVersion`, `TestR_HA_047_TheChartsNameTheReleasesImagesByTagAndDigest`, `TestR_HA_047_TheIndexKeepsTheTimeOfEachRelease` | 6.8 s for all of `TestR_HA_047`, 0.5 s of it for the index | four charts rendered, one packaged twice | under 7 s in the job that runs `make chart-test` |
| Unit, `internal/tools/ciworkflows` | `TestR_HA_047_AReleasesTagResolvesToTheDigestBesideIt` with a stub in place of `docker buildx imagetools` | 0.2 s | answers of bytes | none measurable |
| Unit, `internal/releasecheck`, `internal/sysstate`, `internal/config`, `internal/api/v1` | ten tests `TestR_OPS_1080_…` | 0.2 s together | indexes of a few hundred bytes, one of 3 MiB built in memory: its count of nodes is what is refused | none measurable |
| Unit, web | four cases of the card, two of the general settings | under 0.1 s each | none | none measurable |
| Browser, `make ui-states` | the card's states at two widths | 0.6 to 0.8 s a language | none | under 2 s in the job that runs `make ui-states` |
| Integration, `api` | `TestR_OPS_1080_TheReleaseCheckAcrossReplicas`: a stub for the index, a web and a worker replica | a few seconds; 15 s with the start of the stack, which the package has anyway | an index of a few hundred bytes | a few seconds in the job `integration` |

No end-to-end case and no client. No test asks the public chart repository: the test stack and the local profiles point the check at a
closed loopback port or turn it off. With 25 formats nothing grows.

## 264. What judging an exact name for itself adds (SRF-STEMNAMES-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/searchguard`, `internal/repository` | `TestR_CUR_002_AnExactNameIsKeptOnlyWhereItIsProtectedItself`, `TestR_CUR_002_AMergeKeepsAnExactNameOnlyWhereItIsProtectedItself` | under 0.01 s each | names of a few bytes | nothing |
| Unit, `internal/formats/{npm,nuget,cargo,vsx,go,pypi,helm}` | one case each and two of NuGet, both directions: `TestR_…BesideAProtectedPrefix…` | 0.05 s (npm), at most 0.01 s each (the others) | two to five rows or an upstream answer of a few hundred bytes | nothing |
| Unit, `internal/formats/{hex,apk,conda,cran}` | one case each, the same | 0.29 s, 0.27 s, 0.03 s, 0.02 s, with the package's shared test key where the format signs | two packages of at most a few hundred bytes | nothing |
| Integration, `condavirtual`, `rubygemsvirtual` | one more claimed prefix beside a name the areas already ask for | none measurable | one row | nothing |

A format that judges names adds one such case. With 25 formats that is under 5 s over the whole unit tier; no end-to-end leg changes.

## 265. What the size of an RPM folder adds (SRF-RPMROOTSUM-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm/repodata` | `TestR_RPM_009_TheBoundsOfARootAreTheReaders`, `TestR_RPM_009_TwoFullRootsMerge` (formats/rpm.md Q-RPM-4250) | 0.03 s, 0.8 to 2.2 s with the race detector and coverage | at most 60 packages, 130 KB, under lowered bounds | 2 s in the job that runs `make test` |
| Unit, `internal/formats/rpm`, `internal/formatdata/rpm` | `TestR_RPM_009_AFullFolderTakesNoPackage`, `TestR_RPM_009_AFullFolderSaysWhatHelps`, `TestR_RPM_021_AListTooLargeToMergeFailsUnderAName` | under 0.01 s each | packages and lists of a few hundred bytes | none measurable |
| Unit, `internal/formatdata/rpm` | `TestR_RPM_002_ADepthChangeHoldsOneBatchOfFrames` | 0.01 s, 0.8 s with the race detector and coverage | 501 rows that share one frame of a few hundred bytes | 1 s in the job that runs `make test` |
| Integration, `rpmlocal` | `TestR_RPM_009_AFullFolderRefuses` | 3.3 s | five packages of a few hundred bytes; a row's recorded size fills the folder | 3.3 s in the area's shard |
| Integration, `postgres` | `TestR_RPM_012_TheSumsOfARoot` | 0.3 s | a dozen rows of a few bytes, on a clone | 0.3 s in the area's shard |
| Integration, `backup` | a subtest of `TestR_BAK_021_RestoreEndToEnd` | under 0.01 s | one row more in the backup | nothing |

No end-to-end case. With 25 formats nothing grows: the rule is RPM's own. No list of real size is built: the boundary is the same at some
kilobytes.

## 266. What the checks of an RPM remote's keys on save and the weak key's reason for every key add (SRF-RPMKEYSAVE-1 and SRF-WEAKKEYKINDS-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_RPM_017_ARemotesUpstreamKeysAreCheckedOnSave`: one text per reason and four that are taken | 0.01 s | 35 keys of 1 KB made by the test, two public ones that exist | nothing |
| Unit, `internal/formats/apk/adb`, `internal/repository`, `internal/signatures/anchors` | the reason of a weak RSA key: assertions in four existing tests, one row more | under 0.01 s | one RSA key of 1024 bits made by the test | nothing |
| Unit, `internal/openpgp` | the key file of an upstream as published: `TestR_DEB_020_AnUpstreamsKeyFileIsTakenAsItIsPublished`, `TestR_DEB_020_AKeyFileOfAnUpstreamIsRefusedForWhatItLacks` | 0.05 s | about ten keys of 1 KB made by the test | nothing |
| Unit, `internal/repository` | `TestR_RPM_017_R_DEB_020_ARemotesUpstreamKeysAreTakenAsPublished`, both formats | 0.01 s | three keys of 1 KB made by the test | nothing |
| Unit, `internal/formats/rpm`, `internal/formats/deb` | a published key file through a remote (SRF-RPMKEYFILE-1): `TestR_RPM_015_APublishedKeyFileReachesTheClientWithoutTheTextAroundIt`, `TestR_DEB_021_AKeyFileBesideAFlatArchiveIsServedAsItCame`, four rows more in an existing test | under 0.01 s | bytes to a kilobyte | nothing |
| Unit, `internal/openpgp` | an expired or revoked signing subkey (SRF-EXPSUBKEY-1): `TestR_DEB_020_AKeyWhoseSigningSubkeyHasEndedCountsAsExpired` | 0.03 s | seven keys of 1 KB made by the test | nothing |
| Unit, `internal/formats/rpm`, `internal/formats/deb`, `internal/proxy/upstream`, web | a connection test with an expired key (SRF-TESTEXPIRED-1): `TestR_RPM_018_TheConnectionTestNamesAnExpiredKey`, `TestR_DEB_020_R_UI_288_TheConnectionTestsStageSignature`, `TestR_UI_288_AFormatsSignatureStageWithNothingToCheckIsSkipped`; two cases in `connection-test.spec.ts`, one in `repository-create.spec.ts` | 0.05 s, web 0.2 s | five keys of 1 KB made by the tests, one answer of 128 KiB | nothing |
| Integration, `rpmremote`, `debremote` | one and three connection tests more in two existing tests | milliseconds | requests of bytes to 3 KB on the loopback | nothing measurable |
| Unit and integration, existing tests | text around the block and an expired key in the readers of the stored keys (Debian, RPM, signatures); one key more in `debremote`; three sentences of the web | under 0.01 s | one key made by the test | nothing |

No end-to-end case and no client. With 25 formats nothing grows.

## 267. What five tests that failed on a loaded host add (BUNDLE-FLAKES-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`, 20 cores) at a load of 80 to 130 [V]; the integration rows are medians of 20 to 40
runs of the one test before and after.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_REPO_026_AWaitThatEndsAsTheHolderStoresFetchesNothing` (three cases) | 0.03 s | bodies of 1 KiB | nothing measurable |
| Unit, `internal/formats/composer` | `TestR_STOR_022_VersionsOfOneMomentCarryOneTimeInTheDocument` | under 0.01 s | rows in memory | nothing |
| Integration, `proxy` | the first subtest of `TestCollapse` waits for states instead of a sampled second | 7.8 s before, 7.5 s after | the tarball it had | nothing |
| Integration, `proxy` | `TestR_REPO_078_ARangeOfAFileAWorkerDownloadsWaitsForTheDownload` | 2.9 s before, 3.5 s after | the 96 KiB it had | nothing measurable |
| Integration, `ociremote` | `TestR_LIM_037_TheUpstreamBudgetOfTheProbesCallerDecides` without its sleeps of 4 s | 14.1 s before, 10.1 s after | the images it had | 4 s less on the shard that runs `ociremote` |

`TestR_RPM_012_BuildsUnderLoadAndAStoppedBuild` (`rpmlocal`) only waits longer where it failed before. No end-to-end case and no client.
With 25 formats nothing grows.

## 268. What four small corrections of the web interface add (BUNDLE-UISMALL-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit (Vitest) | the load of a newly chosen client's CI snippet (`ci-editor-screens.spec.ts`), a refused host and header said once (`upstream-settings.spec.ts`), the help of the anchors' column **Signatures** (`signature-settings.spec.ts`); steps added to a case of `format-settings.spec.ts` and one of `signature-settings.spec.ts` | 0.05 s, 0.02 s and 0.07 s; the longer cases 0.10 s and 0.02 s in all | the fakes' answers of bytes | under 0.3 s in the job that runs `make web-test` |

No render screen, no integration case and no client. With 25 formats nothing grows.

## 269. What the bounds of a Debian index add (SRF-DEBROOTSUM-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/deb/debfile` | `TestR_DEB_007_WhatIsStoredTheIndexCanList` | under 0.01 s | two packages of some kilobytes | none measurable |
| Unit, `internal/formatdata/deb` | the five `TestR_DEB_009_…` of `bounds_test.go`, a case of the replay's test | under 0.01 s | paragraphs of a hundred bytes, under lowered bounds | none measurable |
| Integration, `deblocal` | `TestR_DEB_009_ASuitesArchitecturesAreBounded` | 6.0 s | three packages of a few hundred bytes | 6 s in the area's shard |
| Integration, `deblocal` | `TestR_DEB_009_AFullIndexRefuses` | 3.5 s | five package files of a few hundred bytes; the index's row of the sums says it is full | 3.5 s in the area's shard |
| Integration, `deblocal` | the recount of the sums in `TestR_DEB_032_APostRestoreListsEveryPackageFileAsTheSourceDid` | under 0.01 s | two reads | nothing |
| Integration, `postgres` | `TestR_DEB_009_TheSumsOfAnIndex` | 0.4 s | a handful of rows of some hundred bytes, on a clone | 0.4 s in the area's shard |

No end-to-end case. With 25 formats nothing grows: the rule is Debian's own. No index of real size is built: the comparison is the same at a
few paragraphs.

## 270. What the size of an apk directory adds (SRF-APKROOTSUM-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) under load [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk/{apkindex,adb,dirindex}` | `TestR_APK_009_AnEntrysSizeIsWhatIsWrittenAndRead`, `TestR_APK_009_AnEntrysSizeHoldsWhereverItStands`, `TestR_APK_009_ADirectoryWithinItsBoundsIsRead`, `TestR_APK_013_AnEntryAboveTheBoundIsRefused` (formats/alpine.md Q-APK-1590) | 0.13 s together, two keys of 2,048 bits | at most 30 packages of about 200 bytes and one value of 64 KB, under lowered bounds | none measurable |
| Unit, `internal/formats/apk` | `TestR_APK_015_R_APK_018_AnIndexIsReadByItsSizesWhoeverWroteIt`, `TestR_APK_013_APackageNoIndexCanListIsRefused` | 0.1 s | 4,000 small entries; 1 MB in memory | none measurable |
| Integration, `apklocal` | `TestR_APK_009_AFullDirectoryRefuses` | 4.3 to 6.5 s, most of it the stack's start | five packages of about 575 bytes; a row's recorded size fills the directory | about 5 s in the area's shard |
| Integration, `postgres` | `TestR_APK_009_TheStepThatAddsADirectorysSums` | 0.5 s | five rows of a few bytes, on a clone | 0.5 s in the area's shard |
| Integration, `backup` | a subtest of `TestR_BAK_021_RestoreEndToEnd` | under 0.01 s | one row more in the backup | nothing |

No end-to-end case. With 25 formats nothing grows: the rule is apk's own. No index of real size is built: the boundary is the same at some
kilobytes. The margin of real directories was counted once and stands in the decision.

## 271. What the ratio of an archive, a provider's licences and a large extension manifest add (BUNDLE-RATIO-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `untrusted` | `TestR_ARCH_028_WhatIsStreamedHoldsTheRatioOfTheArchive` (four rows for gzip and Zstandard), in place of a test of the option | 0.01 s | tars of at most 70 KiB | nothing |
| Unit, `terraform`, `clamav/cvd` | `TestR_ARCH_028_AModulesRatioIsTheArchives`; one more case in `TestR_MAL_033_AContainerPastTheBoundsIsReadWithoutMembers` | 0.04 s, 0.01 s | archives under 70 KiB | nothing |
| Unit, `npm/tarball` | `TestResourceLimits`: 80 and 48 MiB of zeros in place of 64, 16 and 4, packed at gzip's fastest level, which packs zeros as small | 4.3 s under the race detector, 7.6 s before; the memory test beside it 1.6 s, 4.5 s before | tarballs of 50 to 80 KiB | 6 s less in the job that runs `make test` |
| Unit, `terraform` | `TestR_TF_006_AProviderShipsTheLicencesOfItsModules`; two more cases of `TestR_TF_006_ACraftedProviderZipIsRefused`, one fewer | under 0.01 s | a zip of 30 KiB | nothing |
| Unit, `vsx/vsix` | `TestR_VSX_014_AnExtensionWithManyCommandsIsRead`; one more case each in `TestR_VSX_014_BoundsOfTheUntrustedReader` and `TestR_VSX_014_AMemberAboveItsBoundCarriesTheBound` | 0.01 s | a `package.json` of 1 MiB, since its size is what is tested, packed to 100 KB | nothing |

No integration case and no client. With 25 formats nothing grows.

## 272. What the bounds of a local Conda index add (SRF-CONDARENDER-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) under load from other work [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | `TestR_CONDA_010_AClassicIndexPastTheHeldBound`, `TestR_CONDA_010_TheRenditionOfALargeIndex`, `TestR_CONDA_010_WhatARequestHoldsIsCharged` (formats/conda.md Q-CONDA-1590), `TestR_CONDA_008_R_CONDA_011_AFullName` (Q-CONDA-1591) | 0.2 s together | at most five packages below 1 KB, under lowered bounds | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_010_WhatARenderHoldsDoesNotGrow` | 0.3 s, 2.8 s with the race detector and coverage | 4,000 records made as they are read, 980 KB of index that nobody keeps | 3 s in the job that runs `make test` |
| Unit, `internal/formats/conda/repodata`, `internal/formats/untrusted` | `TestR_CONDA_018_AMembersOwnRecords`, `TestR_CONDA_008_AShardIsWrittenOnlyAsFarAsItIsRead`, a case of `TestR_ARCH_028_MsgpackReader` | 0.04 s together | a few records in memory, the 4 KB shard that was there | none measurable |
| Integration, `condalocal` | `TestR_CONDA_007_R_CONDA_010_AnIndexPastWhatARequestHolds`, `TestR_CONDA_008_R_CONDA_011_AFullName` | 1.5 to 7 s each, almost all of it the installation | an installation each, four and two packages below 1 KB | 3 to 14 s in the area's shard |
| Integration, `condavirtual` | a comparison in the build's test | as before | as before | nothing |

No end-to-end case. With 25 formats nothing grows: the indexes are Conda's own. No index and no shard of real size is built.

## 273. What a path of 2,048 bytes in every key adds (BUNDLE-LONGPATH-1, 2026-12-25)

Every path within the bound is storable (generic.md Q-GENERIC-53, storage.md Q-STOR-870). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository`, `internal/api/v1` | the bound's cases of the path tests, `TestR_API_004_AnOverlongItemPathNamesTheBoundAndItsLength` | under 0.01 s | strings | none measurable |
| Unit, `internal/items` | `TestR_STOR_019_ACopyWhoseTargetIsTooLongIsRefusedWhole` | under 0.01 s | paths of 2 KiB in memory | none measurable |
| Unit, `internal/items`, `internal/formatdata/deb` | the journal's entry at the bound and one byte over it | under 0.01 s | strings | none measurable |
| Integration, `files` | three steps of `TestR_STOR_017_AListingOfAMostlyHiddenFolder`: the longest path through every operation, a level in pages, a cursor of another folder | 0.25 s, 0.27 s, 0.04 s | a few dozen requests, files of a few bytes | 0.6 s in the shard of `files` |
| Integration, `conventions` | `TestR_STOR_003_EveryKeyHoldsAPathOfTheBound`: one insert per index that holds a path, about 28 today | 0.4 s | one path of 2 KiB each | 0.4 s in the shard of `conventions` |
| Unit, `internal/formats/npm` | `TestR_NPM_007_ANameAndAVersionTooLongTogetherAreSaidToBe` (Q-ARCH-1960) | 0.01 s | three tarballs of a few hundred bytes | none measurable |

The kit's check 2 sends the same two inputs, half as long, and the badge's test one upload and two requests fewer. The plans, the migration
over long rows, a registry client's tag pages and a Bastion's pages of long paths were run once; nothing of them is kept. With 25 formats
nothing grows: a format that adds a table with a path adds one insert.

## 274. What the repairs of the nightly's red legs add (SRF-NIGHTRECOUNT-1 to SRF-NIGHTTOKEN-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V], derived from the nightly's own times [A],
not run before the nightly [N].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `backup` | `TestR_STOR_047_AReplayedUnpublishLeavesTheUsageExact` | 3.2 s and 7.5 s in two runs, the start of its replica included [V] | two tarballs of 181 bytes | the same on the shard that runs `backup` |
| Unit, `test/e2e/journeylog` | `TestR_HA_020_OnlyAChangedNetworkIsNoFailureOfTheUpgrade` | under 0.01 s [V] | lines of text | nothing |
| End to end, E1.8 | requests that wait until the edge reaches each replica; the burst once more only after a replica left the edge | a few seconds [N] | answers of `whoami` | the same on the leg that runs E1.8 |
| Performance run, nightly | a warm-up round of 300 publishes (V-4), two more rounds of 2,000 downloads per replica (V-5a) | about 14 s and 40 s [A] | tarballs of the run's own size | under a minute on the nightly's job, nothing on a push |

The upgrade's journey and the loads' token file add no run time. With 25 formats nothing grows.

## 275. What the tests of the release workflow add (SRF-CHARTJOBPOST-1 and SRF-SCOUTRETRY-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | `TestNoCheckoutReplacesTheActionsAJobStillNeeds` reads the parsed workflows | 0.02 s | none | none measurable |
| Chart, `test/chart` | `TestR_HA_047_TheChartRepositoryIsPublishedFromItsOwnFolder`, `TestR_HA_047_TheScanReportHoldsNothingBack`, `TestR_HA_047_TheScanReportPullsWithTheAccount` (2026-12-26) read `build.yml` | 0.01 s each | none | none measurable |

With 25 formats nothing grows.

## 276. What letting a kept version of the public root go adds (SRF-ROOTTUF-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/shipped` | `TestR_SIG_017_AKeptVersionIsAFloorWhileItsDocumentVerifies`, `TestR_SIG_017_WhichDocumentsAReleaseReplaces`, `TestR_SIG_017_AKeptDocumentThatDoesNotReadKeepsItsVersion` | 0.1 s, 0.02 s and under 0.01 s | seven update repositories in memory, documents of a few hundred bytes | none measurable |
| Unit, `internal/signatures/store` | `TestR_SIG_017_WhichRefreshBringsNewTargets` | under 0.01 s | numbers only | nothing |
| Integration, `signatures` | `TestR_SIG_017_AKeptVersionHoldsWhileItsDocumentVerifies` | 0.3 s | one update repository in memory, six rows of a few KB | under a second in the job `integration` |

No end-to-end case and no client. With 25 formats nothing grows.

## 277. What four corrections of repositories, limits, the chart and properties add (BUNDLE-REPO-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `virtual` | `TestR_REPO_013_AVirtualRepositoryThatAnotherListsIsDetachedOrRefused` (three cases) | 0.5 s | seven repositories and one name with one version as rows, no payload | 0.5 s in the shard that runs `virtual` |
| Unit, `internal/api/v1` | `TestR_LIM_011_ATechnicalTokensIDIsTheOneItsCallerIsCountedUnder` | under 0.01 s | strings | nothing |
| Unit, `internal/config` | `TestR_EP_010_TheChartNamesEveryTokenTypeAnEndpointAccepts` | under 0.01 s | reads the chart's schema | nothing |
| Unit, `internal/properties` | `TestR_STOR_020_ARemovalTakesAStoredKeyAsItStands` | under 0.01 s | strings | nothing |

No end-to-end case and no client. With 25 formats nothing grows: none of the four belongs to a format.

## 278. What the bounds that real upstreams pass add (GAP-49, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/helm/index` | `TestR_HELM_013_ALargeIndexIsReadChartByChart`, the seeds of `FuzzR_HELM_013_PiecesReadAsTheWhole` | under 0.01 s each, 0.03 s with the race detector and coverage | texts of at most 20 KB under lowered bounds, 13 seeds of at most 1 KB; no buffer of 32 MiB any more | nothing |
| Unit, `internal/formats/huggingface` | `TestR_HF_047_ADatasetOfManyConfigurationsShowsItsFacts` | 0.01 s | a card of 90 KB | nothing |
| Unit, `internal/formats/nuget` | `TestR_NUGET_045_ALargeV2SearchAnswerIsRead` (the size is what is tested) | 0.1 s, 1.9 s with the race detector | 9 MB made in memory | 2 s in the job that runs `make test` |
| Unit, `internal/formats/nuget/remote` | `TestR_NUGET_045_TheAnswersOfASearchAreReadWithinOneBudget` | under 0.01 s | two entries of bytes | nothing |
| Integration, `proxy` | a path named twice in the document of `TestURLMapFollowsTheStoredDocument` | nothing | one line | nothing |

An index of 98 MiB through a replica and the database, and the indexes of 27 to 121 MiB of formats/helm.md Q-HELM-3810, were measured once
and are no tests. No end-to-end case and no client. With 25 formats nothing grows.

## 279. What the fixes of the model check, the scanner's lost call, an image's kind and the worker's memory check add (BUNDLE-MODEL-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/modelcheck` | `TestR_MAL_044_ManyStringsLeaveRoomForTheImports` | 0.05 s | a pickle of 70,000 strings of 5 bytes, 560 KB, made in the test (the number is the point); fixtures it had | under 1 s in the race run |
| Unit, `internal/malware/modelcheck` | `TestR_MAL_044_AFailedReadOfTheStoreIsNoVerdict` | under 0.01 s | fixtures it had, 1.2 KB made in the test | nothing |
| Unit, `internal/vuln/imagescan` | a call and a detection whose connection breaks in the middle of the answer: a case each of `TestR_VULN_041_EveryAnswerOfTheScannerMapsToItsCodeAttemptAndWait` and `TestR_VULN_048_EveryAnswerOfADetectionMapsToItsCodeAttemptAndWait` | 0.01 s each | answers of 50 to 300 bytes | nothing |
| Unit, `internal/formats/oci` | eight manifests of image, chart, SBOM and unknown types in `TestR_OCI_041_KindOfArtifact`; one foreign type more in `TestR_OCI_056_AManifestWithAForeignLayerIsRefused` | under 0.01 s | a few hundred bytes each | nothing |
| Chart | one subtest of `TestR_ARCH_016_WorkerSlots`: seven renders of the chart | 0.5 s | rendered manifests | the chart's job: under 1 s |

Measured once, not a test [V]: the live heap of one model check at its peak, by streams that fill one kind of value each. Without a place among
the heavy checks (Q-MAL-168) it holds at most 19.1 MiB (4,096 imports, then short texts); 17.9 MiB of short texts alone, 15.1 MiB of plain
values, 12.2 MiB of tuples. The chart counts 20 MiB
([Q-HA-3800](../spec/ha-and-helm.md#q-ha-3800--the-memory-check-of-a-worker-counts-the-model-checks-by-the-malware-scanners-fleet)). With 25
formats all of it stays the same: none of these tests knows a format's client.

## 280. What the second failed readiness probe adds (SRF-READYTHRESHOLD-1, 2026-12-25)

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Chart, `test/chart` | the readiness numbers in `TestChart` (R-HA-034) and one assertion more in `TestR_BAS_043_PodDisruptionBudgetAndSpreading` | nothing measurable: both read a render that was made already | none | nothing |

No test waits for a kubelet. With 25 formats nothing grows.

## 281. What the web stage of the image and the report of a crashed build add (SRF-NGBUILDSEGV-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`, 20 cores) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | `TestR_ARCH_003_TheImagesWebStageBuildsAsTheGatingJob` | under 0.01 s | three files of the repository | nothing |
| Script (`npm run test:lint`) | `build-crash.test.mjs`, five cases | 0.1 s | the readers' answers of bytes | nothing measurable |

The stage `web` built in 124 s, as before (128 s); its base is Debian's slim variant, which is larger than Alpine's and which the npm clients'
image pulls already. No end-to-end case. With 25 formats nothing grows.

## 282. What the record of a large change of claims adds (SRF-CLAIMAUDIT-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_REPO_023_AChangeIsCutBetweenItsClaims`, `TestR_REPO_023_TheLargestClaimFitsAnEvent`, `TestR_REPO_023_TheListsOfAWriteAreCountedBeforeTheyAreParsed` (repositories-and-proxy.md Q-REPO-5220) | under 0.01 s each, at most 0.04 s with the race detector and coverage | ten claims of a few bytes under lowered bounds; one claim with 200 owners, 0.8 MB in memory | nothing measurable |
| Unit, `internal/repository` | `TestR_REPO_023_AChangeOfEveryClaimIsRecordedWithinTheBoundsOfAnEvent` | 0.04 s, 0.7 s with the race detector and coverage | 12,000 patterns in memory, 2 MB: the size is what is tested | 0.7 s in the job that runs `make test` |
| Integration, `repository` | one case of `TestClaimsAPI`: the full list of the longest patterns in one `PUT` | 0.9 s | a body of 1.06 MiB, 1,000 rows | 0.9 s in the area's shard |

`TestClaimsAPI` now also writes its events with the product's audit writer, which costs nothing measurable. No end-to-end case and no
client. With 25 formats nothing grows: a claim is the same for every format.

## 283. What holding a Cargo publish to its `Cargo.toml` adds (GAP-23, 2026-12-25)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cargo` | `TestR_CARGO_010_APublishOfCargoIsTaken`, `…_APublishThroughAnAddressOfItsOwnIsTaken`, `…_ThePublishNamesTheManifestsDependencies` (15 cases), `…_WhatTheManifestAloneShowsIsRefused` | 0.05 s in all | one publish Cargo 1.100.1 wrote: 5.0 KB of JSON and a `Cargo.toml` of 2.5 KB | nothing measurable |
| Unit, `internal/formats/cargo/crate` | the dependency tables, the grammar of a target and a feature | under 0.01 s | documents of a few hundred bytes | nothing |
| Unit, `internal/formathost`, `internal/httpserver`, `internal/app` | `TestR_EP_003_*`: the repository a registry's address names, the origins of an endpoint and of all endpoints | under 0.01 s each | a few URLs | nothing |
| Integration, `cargolocal` | one dependency more in a publish that was there, naming the repository on the endpoint `customers` | none measurable; the area takes 6.3 s | 100 bytes | nothing |

No request, no render screen, no client and no end-to-end case more. With 25 formats nothing grows: the rule is Cargo's own.

## 284. What a conda package's window, its place in an index and its sizes add (BUNDLE-CONDAWIN-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda/condapkg` | A case of `TestR_CONDA_004_ALargeInfoIsRead`: a file held again 65 MiB later | 0.05 s, 0.6 s with the race detector | 13 kB; the zeros are written in chunks | none measurable |
| Unit, the same package | Two cases of `TestR_CONDA_005_WhatARecordKeepsAndLeavesOut`, `TestR_CONDA_005_RunExportsNameNoAddress` | under 0.01 s | strings, a file under 1 KB | none measurable |
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_AZipMemberHasOneSize` | under 0.01 s | eleven archives of about 200 bytes | none measurable |

With 25 formats nothing grows: the rule on sizes is tested once, in the reader the formats share.

## 285. What the bounds and readers of Alpine's files add (BUNDLE-APK-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk/apkindex` | `TestR_APK_007_NoLineIsLongerThanApkReads` (Q-APK-4660) | 0.01 s | entries of up to 130 KB in memory, since their size is what is tested | none measurable |
| Unit, `internal/formats/apk` | `TestR_APK_018_AMergedV2IndexHoldsNoLineLongerThanApkReads`; one case more in `TestR_APK_013_APackageNoIndexCanListIsRefused` | 0.01 s | a description of 130 KB in memory | none measurable |
| Unit, `internal/formats/apk` | `TestR_APK_018_AMergedPackagesAdbPastItsFormatIsRefusedAlone`, `TestR_APK_018_ATooLargeMergedPackagesAdbIsRefusedByName` (Q-APK-4661); the bound is lowered for them | 0.04 s | two entries | none measurable |
| Unit, `internal/formats/apk/apkindex` | `TestR_APK_007_EveryMemberIsHeldToTheTarRules` (Q-APK-4662) | 0.01 s | archives of a few KB | none measurable |
| Unit, `internal/formats/apk/apkfile` | `TestR_APK_003_NoFactComesFromTheDataMember` (Q-APK-4663) | 0.01 s | one package of under 1 KB | none measurable |

No integration case and no client. With 25 formats nothing grows: the files are apk's own.

## 286. What four corrections around Hugging Face add (BUNDLE-HF-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `TestR_HF_007_AFillWhoseListingLeftTheCacheIsStillVerified` | under 0.01 s | two stored pages of one entry | nothing |
| Unit, `internal/formats/huggingface` | two cases more in `TestR_ARCH_005_WhatIsReadOfAnUpstreamsDocumentIsCharged`; `TestR_REPO_079_ARefsCommitIsListedOnce` | under 0.01 s | a listing of 300 entries, four refs | nothing |
| Vitest | one case of `model-files.spec.ts` (R-HF-014) | under 0.01 s | fourteen names | nothing |
| Vitest | one case of `trash-model.spec.ts` (R-HF-036) | under 0.01 s | three codes | nothing |
| Integration, `huggingfaceremote` | `TestR_HF_007_ADownloadOutlivesTheReplicasCaches` | 3.5 s | two files of a few hundred bytes, their upstream answers delayed by 0.3 s | 3.5 s in the area's shard |

Measured once, no test: the commits of 10,000 refs are listed in 1.7 ms, 167 ms before.

No end-to-end case and no client. With 25 formats nothing grows.

## 287. What the refusal of a published Go toolchain adds (SRF-TOOLCHAINLOCAL-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go` | `TestR_GO_006_AToolchainIsNotPublished`, `TestR_GO_009_AToolchainIsCopiedOnlyWithItsVerifiedRecord` | under 0.01 s each | zips below a kilobyte built in the test, none of a real toolchain | nothing |

No integration case, no end-to-end case and no client. With 25 formats nothing grows.

## 288. What the copy of a fetched version that claims no name adds (SRF-COPYCLAIM-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_REPO_023_ACopyOfAFetchedVersionAsksForNoClaimOfItsName` | under 0.01 s | none | nothing |
| Integration, `repository` | a subtest each of `TestAutoClaim` and `TestR_REPO_048_FirstPublishMeetsAMembershipChange` | 0.03 s and 0.08 s | rows | 0.1 s on the shard of the area |
| Integration, `govirtual` | a subtest of the area's one test: two copies at the default, the other version and both lookups through the virtual | 0.5 s | zips of about 200 bytes | 0.5 s on the shard of the area |
| Integration, `npm` | a subtest of `TestR_STOR_119_ANpmVersionIsCopiedDecidedAsAPublish`, with a worker that reads the fetched tarball | 2.5 s | two tarballs below a kilobyte | 2.5 s on the shard of the area |
| Integration, `vulnfindings` | `TestR_VULN_010_ACopyOfAFetchedVersionKeepsItsPublicFindings` | 1.0 s | one tarball below a kilobyte, one advisory | 1 s on the shard of the area |

No end-to-end case and no client. The rule is the host's, so no format adds a test: with 25 formats nothing grows.

## 289. What the first own version of a copied name adds (SRF-COPYFIRSTPUBLISH-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats`, `internal/formathost`, `internal/virtual`, `internal/items`, `internal/files` | `TestR_REPO_023_OnlyVersionsThatAreNoUpstreamsCountAsOwn`, `TestR_REPO_023_TheHostClaimsTheNameAnOwnCopyMakesTheTargets`, a subtest of `TestR_REPO_048_Outcomes`, rows of the cases that stood | under 0.01 s each | none | nothing |
| Unit, the contract's kit | check 27 runs each publish case once more over a name held as a copy; two cases of its own test | 0.02 s and 0.01 s | the fixtures the formats had | nothing measurable |
| Unit, `conan`, `nuget`, `oci`, `ollama` | one small test each of what only that format's push does beside a copied version | under 0.01 s each | packages, manifests and layers of bytes | nothing |
| Integration, `packages` | `TestR_REPO_048_TheMarkOfAnUpstreamsVersion`: who sets the mark, who ends it, what keeps it | 1.7 s, nearly all of it the area's stack | rows | 2 s on the shard of the area |
| Integration, `npm` | `TestR_REPO_048_TheFirstOwnVersionOfACopiedNameIsAFirstPublish`: a publish, a copy, a publish without automatic claims, a restore | 16.2 s with its stack and worker, 9.3 s the four cases | tarballs below a kilobyte | 16 s on the shard of the area |
| Integration, `pypivirtual` | `TestR_REPO_048_AFileUploadedIntoACopiedReleaseMakesItTheRepositorysOwn` | 3.1 s | two files below a kilobyte | 3 s on the shard of the area |
| Integration, eleven `…remote` areas | one call of `testenv.CopiedOut` on a version the area had fetched: the copy, its mark, no claim | about 0.1 s each | the file the area had | 1 s over all shards |
| Render, the states of the Ansible upload | the refusal of a name a remote serves | 1.6 s a language, both schemes and two widths | the fakes' answers of bytes | 3 s in the job that renders |

No end-to-end case and no client. A new format with a copier adds one line in its `…remote` area and the kit's repeated cases: with 25
formats about 2.5 s over all shards.

## 290. What the exemption by a config's bytes adds (SRF-EXEMPTCONFIG-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/oci/manifest` | `TestR_OCI_053_ACacheConfigIsKnownByItsBytes`, `TestR_OCI_053_ACacheConfigAboveTheBoundIsNotOpened` | under 0.01 s | documents of at most 1.2 KB; fixtures of 3 KB, one cache recorded from Buildx | nothing |
| Unit, `internal/formats/oci` | `TestR_VULN_059_AConfigLeavesAManifestOutByItsBytes`, cases in two tests it had | under 0.01 s | a few hundred bytes each | nothing |
| Integration, `oci` | three pushes more in `TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage` | about 0.2 s [I] | about 2 KB | nothing measurable |
| Integration, `vulnimage` | `TestR_OCI_053_ACacheOfARemoteIsHeldUntilItsConfigIsRead` | 4.5 s | three manifests, configs and layers of at most 1.2 KB | 4.5 s in the area's shard |
| Integration, `files` | one row and one assertion more in `TestR_OCI_059_ASignedIndexIsPromotedWithItsSignatures` | nothing | none | nothing |

Measured once, no test [V]: the cache config of a build of 100 steps has 37,367 bytes; reading a config of 4 MiB allocates 21 MiB in BuildKit's
shape and 64 MiB at worst, which the memory guard is charged for. No end-to-end case. With 25 formats nothing grows: the rule is OCI's.

## 291. What a journal entry stored as written adds (SRF-JOURNALSCRUBNAME-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/audit` | `TestR_HA_054_AJournalEntryIsStoredAsItsProducerWroteIt` | under 0.01 s, 0.01 s with the race detector and coverage | thirteen documents of about 150 bytes, one of 1 MiB for the bound | nothing measurable |
| Unit, `internal/journal/replay` | `TestR_OPS_013_WhatAReplayReportsIsScrubbed` | under 0.01 s | four objects of bytes in memory | nothing measurable |
| Integration, `audit` | one more member in the entry of a case of `TestR_OPS_015_TransactionalEvents` | nothing | bytes | nothing |
| Integration, `backup` | `TestR_HA_054_AReplayBringsAPatternBackAsItWasWritten` | 0.5 s | two entries of a few hundred bytes | 0.5 s in the area's shard |

No end-to-end case and no client. With 25 formats nothing grows: the writer and the replay are the same for every format.

## 292. What the count of the largest model checks adds (SRF-MODELHEAVYCOUNT-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/modelcheck` | `TestR_MAL_047_NoDictionaryIsOpenedWithoutAPlace` | 0.05 s | four files under 1 KB made in the test | nothing |
| Unit, `internal/malware/modelcheck` | `TestR_MAL_044_AContainerIsToldByItsFirstBytes` | 0.03 s | streams of 16 KB made in the test | nothing |
| Unit, `internal/formats/untrusted` | `TestR_MAL_047_TheXZHeadReaderReadsTheFirstBytesInTheSmallestDictionary` | 0.02 s | ten streams of at most 10 KB | nothing |
| Unit, `internal/malware/modelcheck` | `TestR_MAL_047_TheChartCountsTheHeavyChecks` | under 0.01 s | the chart's template | nothing |
| Unit, `internal/malware/modelcheck` | one case more in `TestR_MAL_047_ChecksThatHoldMuchTakeTurns` | 0.2 s | a pickle of 0.7 MB made in the test: the number of its values is the point | under 2 s in the race run |
| Unit, `internal/malware/modelcheck` | `TestR_MAL_044_LZ4FramesAreReadToTheEnd` | 0.01 s | five files under 1 KB | nothing |
| Chart | three renders more in `TestR_ARCH_016_WorkerSlots`; one assertion more in `TestR_HA_050_SizingProfiles` | 0.2 s | rendered manifests | the chart's job: under 1 s |

Measured once on 2026-12-25, not a test [V]: the live heap of one model check at its peak, sampled between two reads of its stream. The chart's
figures are these, rounded up ([Q-HA-8270](../spec/ha-and-helm.md#q-ha-8270--the-two-largest-model-checks-count-in-a-workers-memory)).

| Model check | Peak |
|---|---|
| with a place: a walk at its bounds in an xz or lzma file whose dictionary is at its bound | 157.3 MiB |
| with a place: the same walk alone; a safetensors header of 16 MiB | 93.2 MiB; 48 MiB |
| without a place: a pickle alone, or in zlib, gzip or a ZF file | 19.2 to 20.2 MiB |
| without a place: a pickle in bzip2 | 23.2 MiB |
| without a place: a pickle in LZ4 with blocks of 4 MiB, alone and as a tar's entry | 28.2 MiB, 28.7 MiB |

With 25 formats all of it stays the same: none of these tests knows a format's client.

## 293. What the pace of a remote's upstream requests adds (SRF-UPSTREAMPACE-1, 2026-12-25)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/cluster/kv` | the four `TestR_REPO_3270_…` of the turns, on a clock of the test | 0.06 s, 0.7 s with the race detector | numbers | nothing |
| Unit, `internal/proxy` | the six `TestR_REPO_3270_…`, on a clock a wait moves, and two rows of the failure table | 0.03 s at most each, 0.3 s in sum with the race detector | answers of bytes from a stub in the process | nothing measurable |
| Unit, `internal/repository`, `internal/wellknown`, `internal/formats/catalog`, `internal/outbound`, `internal/formathost` | the field's range, omitted against `null` in a document and in a merge patch, the preset's pace, the reconcile's step, the log field, the mirror's wait | under 0.01 s each | documents of bytes | nothing |
| Unit, `internal/formats/nuget`, `internal/api/v1` | Chocolatey's 15 in the two existing `TestR_NUGET_046_…` | nothing measurable | none | nothing |
| Web unit | the field in a remote's details and on a registry's page, Chocolatey's 15 in both, its words | 0.5 s | fakes | nothing measurable |
| Integration, `proxy` | `TestR_REPO_3270_ThePacedRemotesOfAHostShareItsTurns` | 5.8 s with its database and two replicas | packages of bytes | 6 s in the area's shard |
| Integration, `upstream` | a case of the reconcile and one of the address | 0.4 s | none | 0.4 s |
| Integration, `valkey` | `TestR_REPO_3270_TwoReplicasTakeTheTurnsOfOneHost` | 0.5 s | one key | 0.5 s |

No end-to-end case and no client. With 25 formats nothing grows: a pace knows no format.

## 294. What the download of a refused image adds (SRF-MISSINGDATAPROBE-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/vuln/enforce`, `internal/vuln/imagescan`, `internal/limits`, `internal/formathost`, `internal/formats/oci` | the mark over six causes; the look for late layers in the task's run alone; the counted start; the decision with the switch off and without the right to fill; what is handed over by tag and by digest | under 0.05 s together | fakes, a few hundred bytes | nothing |
| Integration, `vulnimage` | `TestR_VULN_015_ARefusedReadOfARemotesImageBringsTheImageAndALaterTryPasses`, six reads over one stack | 5.3 s | the stub registry's images, kilobytes | 5.3 s in the area's shard |
| Integration, `vulnimage` | `TestR_VULN_034_AnImageWhoseLayersCameAfterItsLastAttemptIsDueAgain` | 0.4 s | two rows, four blobs of one byte | 0.4 s in the area's shard |

Measured once, no test [V]: the statement that looks for late layers, over 10,000 failed rows of ten layers
([Q-VULN-3850](../spec/vulnerability-scanning.md#q-vuln-3850--a-scan-that-ended-for-missing-layers-is-due-again-once-the-layers-are-stored)). No
end-to-end case. With 25 formats nothing grows: only OCI has an image scan.

## 295. What the limits of a token request and of a push add (GAP-50, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/registry` | `TestR_EP_015_ATokenRequestIsChargedToTheCallerItAuthenticated`: five cases through the endpoint's class, stage 7 and the token service | 0.01 s | counters in memory | none measurable |
| Unit, `internal/limits` | `TestR_LIM_003_ATokenRequestIsDecidedForTheSubjectItsHandlerAuthenticated` | under 0.01 s | counters in memory | none measurable |
| Unit, `internal/api/v1` | `TestR_LIM_005_TheClassOfWritesCountsPublishes` over the route tables of the two registry formats; `TestR_EP_015_TheDefaultClassIsTheRequestFiguresOfStandard` | under 0.01 s | none | none measurable |
| Integration, `limits` | `TestR_LIM_005_APushSpendsAUnitPerManifestAndATokenRequestMeetsItsCallersFigure`, a replica of its own | 3.4 s | five blobs and four manifests, a few hundred bytes | 3.4 s in the area's shard |

The integration area `endpoints` and the dev profile set the class `external` to 50 requests a second and a burst of 200, so the cases of
the class's mechanism send as many requests as before. No end-to-end case and no client. With 25 formats nothing grows: the rule is
about the routes of a registry, and a format on that protocol adds its route table to the one unit test.

Measured once, no test: a push and a pull of 1,531 tiny layers through a further endpoint, 25 s and 14 s.

## 296. What the names and revocation lists of client certificates add (GAP-39, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tlsfiles` | `TestR_ARCH_035_WhatAFileOfRevocationListsMayHold`, `…ALoadedRevocationListStaysInUse`, `…WhichCertificatesAListIsAskedAbout` | 0.02 s | certificates and lists of a few hundred bytes made by the test; one file of 4 MiB, since its size is what is tested | none measurable |
| Unit, `internal/httpserver` | `TestR_ARCH_035_AListenerAdmitsTheNamesItLists`, `…AListenerRefusesARevokedCertificate`, `…EveryRefusedClientCertificateIsCounted`, `…OnlyARefusedClientCertificateIsCounted`: real handshakes over the loopback | 0.09 s | the same | none measurable |
| Unit, `internal/config`, `internal/hostpattern`, `internal/bastion/server` | `TestR_ARCH_035_WhatNarrowsAClientCA`, `TestR_ARCH_035_APatternMatchesANameOfACertificate`, `TestR_BAS_042_ARefusedClientCertificateIsCountedAndItsLineKeepsItsForm` | 0.03 s | strings, one certificate | none measurable |
| Unit, `internal/app` | `TestR_EP_004_AnEndpointNarrowsItsClientCertificates`, in process | 0.45 s | one endpoint, three certificates | 0.5 s in `unit` |
| Chart, `test/chart` | four renders more in `TestTLS` and `TestEndpoints`, one promtool case of `QuaderTLSRevocationListStale` | about 0.1 s a render, beside the others | none | under 1 s in the chart job |

No integration case, no end-to-end case and no client. With 25 formats nothing grows: a listener is the same for every format.

## 297. What reading hard links in Conan and conda packages adds (GAP-22a, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_AHardLinkIsASecondNameOfAnEarlierFile`, `TestR_ARCH_028_AFileThatIsOneWithAReservedMemberHasOneSpelling` | under 0.01 s each | archives of a few hundred bytes | none measurable |
| Unit, `internal/formats/conda/condapkg` | `TestR_CONDA_004_AnInfoFileThatIsAHardLinkReadsAsItsTarget`; two fixtures now read instead of refused | 0.03 s | files under 2 KB, one new fixture of 332 bytes | none measurable |
| Unit, `internal/formats/conan/archive` | two cases of `TestR_CONAN_012_ARevisionIsHeldToItsManifest` | under 0.01 s | archives under 1 KiB | none measurable |
| Integration, `conanlocal` | one case turned from a refusal into an upload and a download | none measurable | an archive of a few hundred bytes | nothing |

No client and no end-to-end case. With 25 formats nothing grows: the rule is tested once, in the reader the formats share.

## 298. What an unreadable entry of an apk index adds (GAP-51a, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk/apkindex` | `TestR_APK_007_AnUnreadableEntryCostsOnlyItself`, nine kinds of entry; three cases of `TestR_APK_007_RefusedIndexes` went | under 0.01 s | indexes of under 3 KB | none measurable |
| Unit, `internal/formats/apk/adb` | `TestR_APK_008_AnUnreadableEntryCostsOnlyItself`, six kinds of entry and two bounds | under 0.01 s | indexes of under 10 KB | none measurable |
| Unit, `internal/formats/apk` | `TestR_APK_015_R_APK_018_AnUnreadableEntryCostsOnlyItself` | 0.13 s, most of it two RSA keys made once | three packages of about 600 bytes | none measurable |

No integration case and no client. With 25 formats nothing grows: the files are apk's own.

## 299. What `require` over a Go remote's stored versions adds (GAP-18b, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go` | six cases of `TestR_GO_012_TheChecksumDatabasesPolicies`, `TestR_GO_012_RequireSaysWhyAStoredVersionIsNotServed` with three | under 0.01 s | strings | nothing |
| Unit, `internal/virtual` | one case of `TestR_REPO_019_NotFoundAndFailure` | under 0.01 s | strings | nothing |
| Integration, `goremote` | requests more in the step that sets the database later, over two virtual repositories more | the step 1.0 s, most of it the wait for an audit event that was there before | the modules of one file it had | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the check is Go's own, the walk's rule is tested once.

## 300. What reading every file an RPM remote serves adds (SRF-RPMREPODATA-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm` | `TestR_RPM_016_OfRepodataARemoteAsksOnlyForWhatRepoMDNames`, `TestR_RPM_015_AnAttachedDocumentOfAnUpstreamIsHeldToItsKind`; eight cases more in `TestR_RPM_015_ARemoteServesOfOtherFilesOnlyKeysAndTheTwoTextFiles`, five in `TestR_RPM_015_TheTypeOfATreesFileIsQuaders` | under 0.01 s each | documents of a few hundred bytes, one of 256 KiB in memory, four key files the repository holds | nothing measurable |
| Unit, `internal/formats/rpm/repodata` | eight cases more in `TestR_RPM_011_CheckAttached` | under 0.01 s | a few dozen bytes | nothing |
| Integration, `rpmremote` | two reads more in the first case | none measurable; the area takes 11 s | a key of under 1 KB, a refusal | nothing measurable |

No end-to-end case and no client. With 25 formats nothing grows: the files are RPM's own.

## 301. What the version of a gem a remote does not read adds (SRF-GEMUNREAD-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rubygems` | `unread_test.go`: five tests of a remote's `.gem` that is not read (R-GEMS-013, R-GEMS-016, R-GEMS-017, R-GEMS-024) | 0.03 s | files of 9 bytes, three gems of 4 KB | none measurable |
| Integration, `rubygemsremote` | five subtests in the installation of `TestR_GEMS_015_ARemoteOfRubygemsOrg` (R-VULN-015, Q-GEMS-2010) | 1.0 s | files of 17 bytes, two gems of 4 KB, about 25 requests | 1.0 s in the area's shard |

No end-to-end case and no client. With 25 formats nothing grows: the statements are RubyGems' own.

## 302. What comparing a listed version in the format's order adds (SRF-MATCHCANON-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/vuln/match` (Q-VULN-2530) | `TestR_VULN_009_AListedVersionIsTheSameTextOrEqualInTheFormatsOrder`, `TestR_VULN_009_EntriesPreparedTogetherAnswerEachByItsOwnList` | under 0.01 s | strings | none measurable |
| Unit, `internal/vuln/match` | `TestR_VULN_009_APreparedListIsSearchedNotWalked`, asked by four goroutines | 0.03 s with the race detector | 1,000 version strings | none measurable |
| Unit, `internal/vuln/evaluate` | `TestR_VULN_011_AnEntryIsPreparedOncePerName` | under 0.01 s | one entry | none measurable |
| Unit, the formats CRAN, Composer, Maven, RubyGems and Debian | one list more in a test each has | under 0.01 s | strings | none measurable |

The cost of the search itself was measured once and is no test ([vulnerabilities.md](vulnerabilities.md#the-cost-of-a-name)). With 25
formats a format whose order holds two texts equal adds one line to its own test.

## 303. What an unreadable entry of an RPM list adds (GAP-51c, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm/repodata` | [unread_test.go](../../internal/formats/rpm/repodata/unread_test.go), five tests; two cases of `TestR_RPM_016_ReadPrimaryBounds` went | 0.06 s the longest, under 0.01 s each other | documents of up to 7 KB, createrepo_c's `primary` of 4 KB | none measurable |
| Unit, `internal/formatdata/rpm` | `TestR_RPM_019_APackageOfARemoteMemberThatDoesNotReadCostsOnlyItself`, twelve roots | 0.05 s | two members of up to three packages, under 3 KB each | none measurable |
| Integration, `rpmremote` | the subtest `R-RPM-016 a package that does not read costs only itself` | 0.17 s of 9 | the stub's `primary` of three packages | 0.2 s in `integration` alone |

No end-to-end case and no client. With 25 formats nothing grows: the files are RPM's own.

## 304. What pub's version canon adds (SRF-PUBCANON-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub` | `TestR_CUR_006_PubsCanonIsItsCanonicalForm`, `TestR_CUR_006_ARuleOfPubMeetsTheVersionInEverySpelling` | under 0.01 s each | strings of bytes, one rule | nothing measurable |
| Unit, `internal/formats/pub` | `TestR_PUB_017_TheCatalogueNamesAVersionInItsCanonicalForm`, `TestR_PUB_017_AVersionsPlanReachesTheListedText` | under 0.01 s each | listings of two to five versions, at most 3 KB | nothing measurable |
| Unit, `internal/formats/pub` | one version more in `TestR_PUB_015_AListingsVersionIsFoundByItsName` | nothing | none | nothing |

No integration and no end-to-end case. With 25 formats nothing grows: the canon is pub's.

## 305. What the pubspec's reader after the SDK's adds (SRF-PUBYAML-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/pub/pubspec` | 69 documents more in `TestR_PUB_004_ThePubspecAsDartReadsIt` | under 0.01 s | 4 KB of documents of bytes | nothing |
| Unit, the same | `TestR_PUB_004_ALineSeparatorIsACharacter`, and a key at the depth's bound in `TestR_PUB_004_TheDepthIsBounded` | under 0.01 s | two documents of 19 KB built in the test | nothing |

The comparison with the reader of the Dart SDK is a measurement ([pub.md](pub.md#the-pubspecs-reader)), run when its pin moves. With 25
formats nothing grows: the reader is pub's own.

## 306. What a browser login on an endpoint without anonymous access adds (SRF-TFLOGINCLOSED-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth`, `internal/httpserver`, `internal/app`, `internal/api/v1`, `internal/formathost` | which endpoint offers a login, which routes the stage opens, what a login not offered answers, the refusal of the anonymous subject (R-AUTH-034, R-AUTH-036, R-AUTH-037, R-EP-005) | under 0.01 s each | strings | none measurable |
| Integration, `endpoints` | `TestR_AUTH_037_TerraformLoginOnAClosedInstallation`: the whole login with a standard OAuth client | 2.2 s, most of it its own stack and replica | one empty repository, 9 requests | 2.2 s in the area's shard |
| Integration, `npm` | two endpoints and four requests more in `TestR_NPM_048_DocumentsOnAnEndpointWithRules` | under 0.02 s | requests without content | none measurable |

No end-to-end case and no client. With 25 formats nothing grows: the rule is the endpoint's, not a format's.

## 307. What Conan's login with every accepted token adds (SRF-CONANLOGIN-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conan` | `TestR_CONAN_008_Login`, rewritten: three kinds of token, five refusals | under 0.01 s | strings | nothing |
| Unit, `internal/api/bastionmark` | `TestR_BAS_013_ALoginRoutesRefusalIsNoStatementAboutTheToken`: 7 requests as before, without the login service | 0.02 s | no body | nothing |
| Integration, `conanlocal` | a CI identity's token in the case of the login: an issuer double, one exchange, two requests | 0.25 s | no file | 0.25 s in the area's shard |

No end-to-end case and no client. With 25 formats nothing grows: the route is Conan's own.

## 308. What asking the advisory data for an apk package's release adds (GAP-21a, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk/advisorykey` (Q-APK-11840) | `TestR_APK_023_AVersionIsReleasedInABranchTheDataCovers` | under 0.01 s | strings | none measurable |
| Unit, `internal/vuln/report` | `TestR_VULN_039_AnApkVersionWaitsForDataThatIsNotComplete`; two rows more in `TestR_VULN_021_ARepositoryNoneOfWhoseVersionsIsMatchedIsNotCovered` | under 0.01 s | structs | none measurable |
| Integration, `apklocal` | one upload and five reads more in `TestR_APK_023_APackageIsMatchedByItsOriginInTheBranchOfItsPath` | 0.25 s | one package of about 575 bytes | 0.25 s in the area's shard |

No client and no end-to-end case. The statement's cost was measured once and is no test ([Q-APK-11840](../spec/formats/alpine.md#q-apk-11840--a-directory-names-a-release-only-where-alpines-data-has-an-entry-of-its-branch)).
With 25 formats nothing grows: only formats whose advisories name a release ask.

## 309. What judging a first download as its fill adds (GAP-21c, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/vuln/evaluate` | `TestR_VULN_015_AnRPMMissIsMatchedAsItsFillStoresIt`, `TestR_VULN_015_AnApkMissWithoutAnOriginIsProvisional` | under 0.01 s | structs | none measurable |
| Unit, `internal/vuln/enforce` | a case more in a test it has | under 0.01 s | structs | none measurable |
| Unit, `internal/formats/rpm` | `TestR_RPM_016_ACachedPackageIsTheVersionItsRowNames` | under 0.01 s | one row in memory | none measurable |
| Unit, `internal/proxy` | `TestR_VULN_015_AProvisionalMissIsAnsweredFromTheStoredItem`, three cases | 0.06 s with the race detector | bodies of 80 KiB in memory | none measurable |
| Integration, `vulnfindings` | `TestR_VULN_015_AnApkPackageWithoutAnOriginInItsIndexIsJudgedBeforeItsFirstByte` | 1.3 s | four packages of 100 KiB: a body must be longer than the 64 KiB the engine withholds | 1.3 s in the area's shard |
| Integration, `vulnfindings` | four statements more in the RPM test it has | none measurable; the test takes 1.0 s | rows | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the hold is the engine's, and the two readings are RPM's and apk's own.

## 310. What the bound on the files of an archive adds (TORCH-FILES, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | `TestR_MAL_007_ManyMembersAreReadFromOneRange` | 0.01 s, 0.08 s with the race detector and coverage | three zips of about 0.4 MB made in memory: the number of their members is the point | nothing measurable |
| Unit, `internal/malware/job` | `TestR_MAL_008_TheFingerprintHoldsTheLimitsValues` | under 0.01 s | none | nothing |
| Unit, `internal/malware`, `internal/config` | the new key in the fingerprint's test, in the defaults and in the refused values | under 0.01 s | none | nothing |
| Chart | the line `MaxFiles` in the `clamd.conf` case of `TestR_HA_068_TheMalwareScannerAndClamd`, no render more | nothing | rendered YAML | nothing |
| Web unit | one sentence more in the case of R-MAL-008 | under 0.05 s | fakes | nothing |
| Unit, `internal/malware/clamd` | `TestR_MAL_005_AClamdThatEndsWithTheContentIsLost`, `TestR_MAL_007_ShutdownWaitsUntilClamdTookIt` | under 0.1 s together | bytes, the fake `clamd` | nothing measurable |
| Unit, `internal/malware/scanner` | one subtest more in `TestR_MAL_005_EveryAnswerMapsToItsRow` | 0.2 s, most of it a call that runs past its time | bytes | nothing measurable |
| Unit, `internal/malware/job` | `TestR_MAL_005_ContentThatEndsClamdIsFailedAfterItsAttempts` and one row in the table of the codes | under 0.01 s | none | nothing |
| Chart | the start command of `clamd` in the existing case, no render more | nothing | rendered YAML | nothing |

The measurement of `clamd` is no test ([malware.md](malware.md#an-archive-of-many-files-m)). No integration case, no end-to-end case and no
client. With 25 formats nothing grows: the bound knows no format.

## 311. What the reading of every member of a zip adds (SRF-SCANZIPUNREAD-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | the two `TestR_MAL_007_…` and the `TestR_MAL_008_…` of [zip_entries_test.go](../../internal/malware/unpack/zip_entries_test.go) | 0.05 s together, 0.3 s with the race detector | zips of under 1 KB, a tar of 10 KB and one zip of 0.2 MB whose number of members is the point | nothing measurable |
| Unit, `internal/malware/scanner` | the three tests of [zip_test.go](../../internal/malware/scanner/zip_test.go) | 0.5 s, of which 0.3 s a call that runs past its time | zips of at most 10 KB, the fake `clamd` | nothing measurable |
| Unit, `internal/app` | `TestR_MAL_005_ACallAndItsTokenOutlastTheScannersWork` | under 0.01 s | none | nothing |
| End to end, `e2e (vuln)` | one upload more in `TestVuln_R_MAL_030_TheRealClamdFindsTheTestsMarker` | not run: 2 s at most, a verdict its case waits for beside others | 220 bytes | 2 s at most in that leg |
| Chart | the line `ReadTimeout` in the `clamd.conf` case of `TestR_HA_068_TheMalwareScannerAndClamd`, no render more | nothing | rendered YAML | nothing |

No integration case, no leg and no client. With 25 formats nothing grows: a zip is read the same whatever format stored it.

## 312. What following a stored file of a generic remote and fetching its signatures under a gate add (GAP-14, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/generic` | `revisit_test.go`: what decides a replacement, the files stated about a path, when a path is due, the bound of the memory, the switch (R-GENERIC-021) | under 0.01 s each | strings; 4,097 keys once | none measurable |
| Unit, `internal/formathost`, `internal/audit` | the event of a replaced file, and both shapes of its schema (R-REPO-041) | under 0.01 s | strings | none measurable |
| Integration, `genericremote` | `TestR_GENERIC_021_AStoredFileTheUpstreamReplacedIsTakenAfterThePeriod`, six subtests in one installation | 2.4 s | files of 64 bytes, about 60 requests | 2.4 s in the area's shard |
| Integration, `genericvirtual` | one subtest in the installation of `TestR_GENERIC_010_AGenericVirtualRepositoryOverMembersOfEveryFormat` | 0.7 s | files of 64 bytes, three requests | 0.7 s in the area's shard |
| Unit, `internal/signatures/gate` | `TestR_SIG_067_TheGateAsksForTheFetchItLacks`, 15 cases | under 0.01 s | rows built by the test | none measurable |
| Unit, `internal/formats/generic` | the target of a file's fetch, and which answers end a run (R-GENERIC-023) | under 0.01 s | strings | none measurable |
| Integration, `genericremote` | `TestR_GENERIC_023_AGatedFileIsJudgedWithTheSignatureFilesItsUpstreamHasBesideIt`, four subtests in one installation | 3 s | files of 64 bytes, three OpenPGP signatures of a key made in the test | 3 s in the area's shard |

No end-to-end case and no client. With 25 formats nothing grows: the rules are the generic format's own, and the gate's is tested once.

## 313. What a build per Ruby in a local RubyGems repository adds (SRF-GEMLOCAL-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it, the unit tests with the race detector [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rubygems` (Q-GEMS-5800) | `TestR_GEMS_003_APushedFilesName` | under 0.01 s | strings | none measurable |
| Unit, `internal/formats/rubygems` | `TestR_GEMS_010_AVersionHoldsABuildPerRuby`, `TestR_GEMS_010_ABuildOnce`, `TestR_GEMS_011_ADeployNamesTheFileAsAPushDoes` | 0.08 s together | gems of 4 KB built in the test, four at most | none measurable |
| Integration, `rubygemslocal` | one subtest in the installation of `TestR_GEMS_010_R_GEMS_013_DeleteRestoreCopyAndMove` | 0.3 s | five gems of 4 KB, about ten requests | `integration` 0.3 s |
| Web unit, `rubygems-api.spec.ts` | two uploads more in the test of the upload | under 0.01 s | strings | none measurable |

No area, no end-to-end case and nothing in another format's leg. With 25 formats the cost stays the same: no other format names a file so.

## 314. What the one script that installs the web packages adds (SRF-RENDERSNPMCI-1, 2026-12-26)

Measured in the pinned Linux image and on the development machine (`darwin/arm64`, load 34) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | `webpackages_test.go`: a link is refused, a worktree clones, an install where no clone fits, one script installs, and `npx` installs nothing; the first three in a git repository of their own with stubs of `npm`, `npx` and `curl` | on Linux 0.2 to 0.3 s each, side by side 0.3 s; on the loaded machine 0.9 to 2.6 s each, 2.9 s together | files of a few bytes | 0.3 s in the unit tier, no other leg |

Nothing is installed or fetched. With 25 formats nothing grows: no format is named.

## 315. What the lifetime, the member and the bounds of Ansible's documentation add (GAP-13, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ansible` | `TestR_ANS_043_ARemovedArchiveTakesTheRowsOfItsVersionThatNoStoredDocumentStandsFor`, `TestR_ANS_041_TheDocumentationComesFromTheMemberTheVersionComesFrom` (9 cases), `TestR_ANS_033_ARefusedCallerIsNoFailureOfTheUpstream`, `TestR_ANS_035_AReplicaBuildsAtMostItsSlotsOfDocumentationAtATime`, `TestR_ANS_035_ADocumentationAnswerIsChargedAndHoldsNoSlotWhileItIsWritten` | 0.01 s together | documents of about 100 bytes in memory | none measurable |
| Unit, `internal/api/v1` | `TestR_ANS_036_TheDocumentationOfANamedRepositoryIsItsFirstHoldersAlone` | under 0.01 s | structs | none measurable |
| Integration, `ansibleremote` | `TestR_ANS_043_ARemovedArchiveTakesTheDocumentationOnlyOnceTheDocumentIsGone` | 1.5 s | one archive of about 1.5 KB in two repositories | 1.5 s in the area's shard |
| Integration, `ansiblelocal` | one read more, the task of Galaxy's `PATCH`, in a test it has | under 0.01 s | no body | none measurable |

No client and no end-to-end case; the client images of the set `ansible` install the same packages, now by hash. With 25 formats nothing
grows: the documentation is Ansible's own. The memory of a build was measured once and is no test
([Q-ANS-5392](../spec/formats/ansible.md#q-ans-5392--a-replica-builds-four-docs-blob-answers-at-a-time-and-charges-them-to-the-memory-guard)).

## 316. What the former names of a Hugging Face remote add (GAP-18a, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/huggingface` | `moved_test.go`: which redirect moves a name (15 chains), the name document, the redirect of the 28 examples of the read routes, a name learned and asked again, through a virtual repository, in the lookup | under 0.1 s | names of a few bytes, the fixture's documents | none measurable |
| Unit, `internal/upstreamurl`, `internal/proxy`, `internal/formathost` | `TestR_REPO_039_TheChainWithinTheOrigin`, `TestR_REPO_029_AMovedDocumentIsNotAnsweredStale`, `TestR_REPO_041_AMovedNameIsPermanentForThePassAndTheQueue` | under 0.05 s | two answers of 80 KiB at a loopback upstream | none measurable |
| Unit, `test/hfstub` | `TestR_HF_002_TheStubsFormerNamesRedirect` | under 0.05 s | answers of a few hundred bytes | none measurable |
| Integration, `huggingfaceremote` | `TestR_HF_002_AFormerNameIsAnsweredWithTheCurrentOne`, three subtests | 1.4 s with its installation | documents of a few hundred bytes, one file of 777 bytes | 1.4 s in the area's shard |
| Integration, `huggingfacevirtual` | one subtest in the installation of the area's one test | 0.1 to 0.3 s | model infos of a few hundred bytes | under 0.5 s in the area's shard |
| End to end, set `huggingface` | one `hf download` of one file more in an existing case | not run here; about 3 s by the case's other downloads | one file of under 1 KB | 3 s in the set's leg, no other leg |

With 25 formats nothing grows: the names are the Hub's own, and what the engine does with a moved document is tested once.

## 317. What checking an openSUSE remote adds (GAP-21b, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm` and its `advisorykey` | `TestR_RPM_027_AnOpenSUSEAdvisoryNamesTheBinariesOfItsUpdate`, `TestR_RPM_027_AnOpenSUSEPackageStandsInTheReleaseItsPathNames` | under 0.01 s | two real records, 4.4 KB together | none measurable |
| Unit, `internal/vuln/osv` | `TestR_VULN_009_TheBinariesAnEntryListsAreItsEntries` | 0.05 s | one record of 20,001 binaries, built in memory for the bound | none measurable |
| Unit, `internal/vuln/evaluate`, `internal/vuln/report` | four rows more in `TestR_VULN_015_AnRPMMissIsMatchedAsItsFillStoresIt`, seven in `TestR_VULN_021_ARepositoryNoneOfWhoseVersionsIsMatchedIsNotCovered`; `TestR_VULN_039_AnRPMVersionWaitsForDataThatIsNotComplete` | under 0.01 s | structs | none measurable |
| Integration, `vulnfindings` | `TestR_VULN_009_AnRPMRemoteOfOpenSUSEIsMatchedInTheReleaseOfItsPaths` | 2.9 s (three runs: 2.7 to 3.0 s) | seven packages as rows, no bytes | 2.9 s in the area's shard |
| Integration, `vulnsync` | one archive more in `TestR_VULN_003_RequestsOnlyTheArchivesOfTheEcosystemsItServes` | none measurable | one record | none measurable |
| Renders | one screen more, `package-version-rpm-scan-states`: two states | 11 s in one language | answers in the browser | 11 s in one leg |

No client and no end-to-end case. With 25 formats nothing grows: the records and the release of a path are RPM's own.

## 318. What the maintainer scripts of a Debian package add (GAP-98, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/deb/debfile` | `TestR_DEB_3980_…`: three tests over the fixtures of `dpkg-deb` and archives made in the test | 0.02 s | three package files of under 4 KB, the others a few hundred bytes | none measurable |
| Unit, `internal/formats/deb`, `internal/formatdata/deb` | the names over a version's files; the metadata member | under 0.01 s each | strings | none measurable |
| Web unit | `deb-scripts.spec.ts` (five cases), one case more in `version-metadata.spec.ts` and `package-version.spec.ts` | 0.3 s the five, 0.2 s the others | strings, one of 5 KB | none measurable |
| Integration, `deblocal` and `debremote` | assertions more in the existing case of each | nothing measurable beside the area's own 184 s and 98 s | scripts of under 100 bytes, no package more | none measurable |

No end-to-end case and no client. One render key more, `package-version-deb-scripts` (one kind of user, 12 pictures, 11 s in each
language), outside the budget of a push; three existing keys open the scripts. The stub's scripts are opt-in, so no other test's
package has one. With 25 formats nothing grows.

## 319. What the order of an image's page adds (SRF-COMMITTAGORDER-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `package-versions-model.spec.ts` | the images a name names apart from those only commit tags name | under 0.01 s | rows in memory | none measurable |
| Unit, `package-detail.spec.ts` | three cases: the order and the section, an image of commit tags alone and the filter, the count past a page | 0.5 s | fakes of 2 to 52 tags | 0.5 s in `web` |
| Renders | the state `opened` of `package-oci-commit-tags` and `package-oci-branch-commit-tags`, the screen `package-oci-commit-tags-only`, both languages | about 7 s a language | images the seed has | about 7 s a pass, spread over the parts of `ui-layout` |

No integration case, no client: the server's list is unchanged. With 25 formats nothing grows: only an image has commit tags.

## 320. What reading a repeated folder and a plain tar adds (SRF-NPMOLD-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/npm/tarball` | `TestR_NPM_007_APlainTarIsReadAsItsGzipIs` | under 0.01 s | archives of 5 KiB built in the test | nothing |
| Unit, the same | eight cases more in `TestR_NPM_007_AnArchiveOfOneReadingIsRead` and `TestR_NPM_007_AnArchiveOfTwoReadingsIsRefused`, two in `TestR_NPM_007_ATwinCountsAgainstEveryBound`; three gone from the tables that refused the two shapes | under 0.01 s | archives below 1 KiB | nothing |

The publish and the copy with npm were run once and are no test
([Q-NPM-7690](../spec/formats/npm.md#q-npm-7690--a-folder-entry-that-comes-again-and-a-plain-tar-have-one-reading-and-are-read)). With 25
formats nothing grows: the reader is npm's own.

## 321. What removing the upstream log's switch adds (SRF-LOGUPSTREAM-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/config` | a case more in `TestStrictValidation` | under 0.01 s | two lines of configuration | nothing |
| Unit, `internal/outbound` | `TestR_OPS_011_TheLevelOfTheComponentGovernsTheUpstreamLog` | under 0.01 s | two requests without content on the loopback address | nothing |

With 25 formats nothing grows: the log is the outbound client's.

## 322. What holding pins that belong together adds (SRF-RENOVATEPAIRS-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | `TestPinsThatBelongTogetherMoveTogether`: every set of `make versions-check` against the rules of `renovate.json` | 0.01 s | four files of the repository | none measurable |

With 25 formats nothing grows: a format's client pins belong to no such set.

## 323. What a login that reads its own credential alone adds (SRF-LOGINNAMES-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth`, `internal/auth/clilogin` | the routes of npm's login beside a stale, a valid and an unreadable header on four endpoints; the logout's budget (R-AUTH-035) | under 0.01 s each | strings | none measurable |
| Integration, `login` | five requests more in `TestR_AUTH_035_NpmLegacyLoginAndLogout` | under 0.1 s | bodies of bytes | none measurable |
| Unit, `internal/api/dispatch` | an identity route for three callers and four names (Q-ARCH-14990) | under 0.01 s | in-memory requests | none measurable |
| Unit, `internal/auth`, `internal/auth/clilogin`, `internal/api/v1` | the legacy login's password on three endpoints; an address without a registry in the record and at the approval (Q-AUTH-8180) | under 0.01 s each | strings | none measurable |
| Kit, `TestR_ARCH_010_Conformance` of npm and Conan | check 37; the other formats skip it | under 0.01 s a format | bytes | none measurable |
| Web, `cli-login.spec.ts` | the page at an address without a registry | 0.03 s | one record | none measurable |
| Render walk `cli-login` | the state `no-registry` | about 2 s a pass | none | about 2 s in one shard of `ui-layout`, once per language |
| Integration, `login`, `npm`, `conanlocal`, `endpoints` | one case each: a hidden and a missing name are alike, and the approval is refused | 0.16, 0.03, 0.01 and 0.06 s | bodies of bytes | 0.3 s over the shards |
| E2e, npm's own set | none more: the login the matrix has runs beside a token line that no longer authenticates | 0 s | a line | none |

With 25 formats only one whose client logs in through its registry adds anything: the milliseconds of check 37.

## 324. What the commit tags of the form `sha-<hex>` add (SRF-SHATAGS-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/oci` and `commit-tag.spec.ts` | the table of tags of the test each has, now one file with 28 tags | under 0.01 s | strings, 3 KB | none measurable |
| Unit, `cleanup.spec.ts` | a scheduled and a kept commit tag of an image, named without its hash | 0.1 s | fakes of three rows | 0.1 s in `web` |
| Unit, `package-detail.spec.ts` and `layout-rules.spec.ts` | a leading tag longer than 24 characters may break, a shorter one not, and the rule that does it | under 0.1 s | fakes of four images | none measurable |
| Integration, `postgres` | the same table asked of `OCINamedLatest` and `PackageViewList` in `TestR_OCI_031_ACommitTagIsTheLatestOnlyOfAnImageThatHasNothingElse` | 0.4 s | 29 images of rows, no blob | 0.4 s in the area's shard |
| Layout check on a fixture page | four rows more in three cases of `hash-primary` | none measurable | a page of 1 KB | none measurable |

No screen, no client: the renders of the commit tags show the form on tags the seed has. With 25 formats nothing grows: only an image has
commit tags.

## 325. What the reading of every member of every zip adds (SRF-SCANZIPLOCAL-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | `TestR_MAL_007_EveryMemberOfAZipIsAPart` with more forms, `TestR_MAL_007_TheMembersArePartsBehindABound`; the tests of section 435 that said when a zip is not read again now say that it is | 0.05 s together, the package 0.6 s, 2.4 s with the race detector | zips of under 1 KB, a tar of 10 KB, one zip of 0.4 MB whose number of members is the point | nothing measurable |
| Unit, `internal/malware/scanner` | `TestR_MAL_007_TheScannerReadsEveryMemberOfAZip`, `TestR_MAL_046_TheZipASplitTarEndsWithIsReadToo` | 0.05 s together | zips and tars of at most 10 KB, the fake `clamd` | nothing measurable |
| Unit, `internal/malware/unpack`, `modelcheck`, `job` and `scanner` | the file that is the model check's alone (Q-MAL-16780) and the end record: `TestR_MAL_007_TheEndRecordIsLookedForInTheLastBytesFirst`, `TestR_MAL_046_OnlyAZipOfExactlyTheBytesIsLeft`, `TestR_MAL_046_AWholeArchiveIsToldByItsDirectory`, `TestR_MAL_046_TheCallNamesTheFileThatIsTheModelChecksAlone`, `TestR_MAL_044_BothTakeTheSameLimitsAsBoundsOfSize`, `TestR_MAL_046_TheModelChecksFileIsNotReadMemberByMember`, more refused calls in `TestR_MAL_005_TheScannerRefusesMalformedCallsAndCountsItsSlots` | 0.1 s together | a few KB built in the test, the bound set to 1 KiB, the fixtures of `testdata` | nothing measurable |
| Unit, `internal/api/scanlisten` | a range of the whole blob in the existing `TestR_MAL_046_TheBlobRouteServesOneRangeOfTheBlob` | nothing measurable | 39 bytes | nothing |

No integration case, no end-to-end case and no client. With 25 formats nothing grows: a zip is read the same whatever format stored it.
The times of real archives before and after are a measurement, in
[R-MAL-007](../spec/malware-scanning.md#r-mal-007--the-malware-scanner-what-it-unpacks-and-what-it-hands-to-clamd).

## 326. What asking a route as two signed-in callers adds (SRF-WHOAMISHARED-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Kit, each format's conformance test | check 38: conan, hex, huggingface, npm and terraform are judged, the others skip it after asking their `Volatile` routes; check 12 with grants of the caller | 0.04 s for huggingface, at most 0.01 s for each other format | bytes | none measurable |
| Unit, `testformat` | `TestR_BAS_013_KitCheck38`; one defect more in the table of check 12 | 0.09 s; the defect one run of the kit | bytes | none measurable |
| Integration, `bastion` | `TestR_BAS_013_AnAnswerThatDependsOnTheCallerIsEachCallersOwn`: two callers, one Bastion, two rounds | 9.9 s, of which 6 s are the main installation and the Bastion starting | documents of a few hundred bytes | about 10 s in the area's shard |

No client and no end-to-end case. With 25 formats a format adds the milliseconds of check 38; the integration test shows the Bastion's side
once and gains no case per format.

## 327. What the slow-Valkey test adds by leaving a stalled runner out (SRF-VALKEYBOUND-2, 2026-12-26)

Measured on the development machine (`darwin/arm64`, load 10 to 113) and in a Linux container on it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `test/integration/testenv` | `TestR_ARCH_027_AStallIsNoTimeOfACall`: seven calls with and without a stall | under 0.01 s | none | none measurable |
| Integration, `valkey` | `TestR_HA_057_SlowValkeyBoundsEachRequest` runs one goroutine more that sleeps 1 ms at a time | 7.3 s, as before | none | 0 s |

With 25 formats nothing grows. The runs that split a late command into its parts were made once and are no test
([Q-HA-12860](../spec/ha-and-helm.md#q-ha-12860--a-call-under-a-slow-valkey-is-held-to-command_timeout-by-the-time-the-process-ran)).

## 328. What the fragments of other Ansible collections add (GAP-99, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ansible/docgen` | `foreign_test.go` (`TestR_ANS_063_…`, five tests), `TestR_ANS_051_APrivateFragmentIsMergedAndListedNowhere`, one text more in `TestR_ARCH_028_WhatAGeneratedDocumentationSaysIsStorable` | about 0.02 s together | sources of about 1 KiB; one bound with 1.4 MiB in memory | none measurable |
| Unit, `internal/formats/ansible` | `TestR_ANS_063_DocsBlobTakesFragmentsOfWhatTheSameAddressServes` (10 cases); the fragments in the test of a copy | under 0.01 s | documents of about 200 bytes | none measurable |
| Unit, `internal/api/v1` | `TestR_ANS_063_TheNearestRepositoriesAreLookedInFirst`; the Bastion's case in an existing test | under 0.01 s | structs | none measurable |
| Unit, `web` | one case of `ansible-doc-entry.spec.ts` | 0.13 s | one entry | none measurable |
| Integration, `ansiblelocal` | `TestR_ANS_063_AModuleTakesTheOptionsOfAFragmentOfAnotherCollectionOver` | 3.0 s, starting the instance included | five archives of about 1 KiB | the same in the area's shard |
| Integration, `ansiblelocal`, `ansibleremote` | the fragments beside the changelog in two tests they have | under 0.05 s | one file of 100 bytes in the stub's archive | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the documentation is Ansible's own. The render `ansible-doc-module` shows the
page; no render key was added. The comparison with the 13 collections of the public Galaxy was run once and is no test
([R-ANS-063](../spec/formats/ansible.md#r-ans-063--an-entry-takes-over-the-fragments-of-other-collections)).

## 329. What the reading of every zip inside a blob adds (SRF-SCANZIPNESTED-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | the nine tests of [zip_inside_test.go](../../internal/malware/unpack/zip_inside_test.go): the kept end is lowered, so that no zip has to be large | 0.05 s together, the package 0.7 s, 2.7 s with the race detector | zips of under 5 KB, two files of 64 KB of line ends | nothing measurable |
| Unit, `internal/malware/scanner` | the three of [nested_zip_test.go](../../internal/malware/scanner/nested_zip_test.go), against the fake `clamd` | 0.4 s together, of which 0.35 s wait for the lowered `scan_timeout` | zips just above 256 KB, since the scanner's kept end is what is tested, a tar of 0.4 MB | 0.4 s in the unit job |

No integration case, no end-to-end case and no client. With 25 formats nothing grows: a zip is read the same whatever holds it and whatever
format stored it. The times of real archives before and after, and the comparison with Python's `zipfile`, are measurements, in
[R-MAL-007](../spec/malware-scanning.md#r-mal-007--the-malware-scanner-what-it-unpacks-and-what-it-hands-to-clamd) and
[Q-MAL-21410](../spec/malware-scanning.md#q-mal-21410--a-zip-inside-the-blob-is-read-member-by-member-as-the-blob-is).

## 330. What the hashes of a Sigstore signature and the names of an unread key add (SRF-SIGSTOREP384-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/scheme/sigstore` | `TestR_SIG_006_ASigstoreSignatureVerifiesWithTheHashItsSignerUsed` (39 signatures, each by certificate and by key), `TestR_SIG_006_ASubjectNamedBySHA384IsHashedWithinItsBound`, `TestR_SIG_006_AKeyTheSigstoreFamilyDoesNotReadIsUnsupportedAndNamed`, `TestR_SIG_007_ALogEntryOfALargeCurvesSignatureProvesItsTime` | 0.6 s together, most of it two RSA keys | documents of about a kilobyte | under 1 s in the unit tier |
| Unit, `internal/signatures/scheme/rawkey/pki` | `TestR_SIG_006_AKeyIsWeakOnlyWhenItIsAndElseNamed`, 11 keys | 0.01 s | keys made in the test, no RSA key generated | none measurable |
| Unit, `internal/signatures/trust` | `TestR_SIG_012_AnEnvelopeOfALargeCurveBecomesValidWithItsKey` | 0.01 s | an envelope of 200 bytes | none measurable |

No integration case, no client and no end-to-end case. With 25 formats nothing grows: the schemes are the same for every format.

## 331. What an index without a ratio and a marked package of an apk remote add (SRF-APKREMOTERATIO-1, SRF-APKFILLINFO-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk/apkindex`, `internal/formats/apk/adb` | `TestR_APK_015_AnIndexIsHeldToItsSizesAlone` in each | 0.09 s and 0.01 s | an index of at most 900 KB, built in memory | 0.1 s in the unit tier, no other leg |
| Unit, `internal/formats/apk` | `TestR_APK_015_APackageAnUploadWouldRefuseForItsEntryIsMarked`, four packages | 0.08 s | packages of at most 1 MB, built in memory, as the size is what is tested | 0.1 s in the unit tier, no other leg |
| Integration, `apkremote` | no new case; the stub's index is one the former rule refused | none measurable | an index of under 1 MB, a few KB sent | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: both rules are apk's own.

## 332. What a remote that accepts the expired keys of an archive adds (SRF-EXPIREDARCHIVE-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/openpgp` | `TestR_DEB_020_R_RPM_017_ARemoteThatAcceptsExpiredKeysRelaxesTheExpiryNowAlone` | 0.04 s | keys the test makes, documents of a few bytes | none measurable |
| Unit, `internal/repository`, `internal/formats/{deb,rpm}`, `internal/formatdata/deb` | `TestR_RPM_017_R_DEB_020_ARemoteIsToldToAcceptExpiredKeys`, `TestR_DEB_020_AnExpiredKeyVerifiesTheReleaseOfAnArchive`, `TestR_DEB_020_TheConnectionTestTakesAnExpiredKeyAsTheFetchDoes`, `TestR_RPM_017_AnExpiredKeyVerifiesTheMetadataOfAnArchive`, `TestR_RPM_018_TheConnectionTestTakesAnExpiredKeyAsTheFetchDoes` | under 0.05 s together | keys of 1 KB, a release and a `repomd.xml` of a few hundred bytes | none measurable |
| Integration, `debremote` | `TestR_DEB_020_ARemoteToldToAcceptExpiredKeysServesAnArchiveThatNoLongerChanges`, a virtual repository over the remote included | 3.0 s with its installation | the stub's release of 6.5 KB and one index | 3 s in the area's shard |
| Integration, `rpmremote` | one subtest in the installation of the area's one test | 0.2 s | one pair of about 3 KB | 0.2 s in the area's shard |
| Web, `repository-detail.spec.ts` | one case of the checkbox, the notice and the removal of the keys | 0.07 s | fakes | none measurable |
| Renders, `new-rpm-remote-test`, `repository-settings-rpm-remote` | three states more: keys expired, accepted, the settings page with the notice | about 5 s | fakes | 5 s in the renders' leg of a change under `web/` |

No client and no end-to-end case: a client sees a repository that answers or does not. With 25 formats nothing grows: only Debian and RPM have
the setting.

## 333. What reading a remote's file while it arrives adds (SRF-RANGEWAIT-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob` | `arrival_test.go`: a body read while it arrives, from memory and from the file, its failure, the budget after the last reader | 0.1 s with the race detector | bodies of 200 KiB | none measurable |
| Unit, `internal/api/edge` | `arriving_test.go`: which requests an arriving file answers, and with what | under 0.01 s | bodies of a few bytes | none measurable |
| Unit, `internal/proxy` | `arriving_test.go` (nine tests), one test in `takeover_held_test.go` | 0.5 s with the race detector | one body of 256 KiB each, from a loopback upstream | under 1 s in the unit leg |
| Integration, `proxy` | `TestR_REPO_026_AFileIsReadThroughTheHostWhileItArrives` | 0.3 to 0.7 s | one body of 300 KiB | under 1 s in the area's shard |

No sleep: the upstream holds the second half back until the readers have the first. No client and no end-to-end case. With 25 formats
nothing grows: the engine and the host read for every format, and none is named.

## 334. What the signing key of every Bastion and its metrics token add (GAP-4a, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/config` | `TestR_BAS_032_NoBastionServesWithoutASigningKey` (4 cases), `TestR_BAS_040_MetricsAuthIsNoneByDefaultAndStaticNeedsItsToken` | under 0.01 s | configurations of a few hundred bytes | none measurable |
| Unit, `internal/bastion/cache` | `TestR_BAS_032_TheCacheIsNotOpenedWithoutASigner`, `TestR_BAS_032_AnUnsignedRecordIsNeverUsed` | under 0.01 s | records of a few hundred bytes on a temporary volume | none measurable |
| Unit, `internal/bastion/server` | `TestR_BAS_040_StaticAuthenticationProtectsTheMetricsAndLeavesTheProbesOpen` | 0.03 s | three requests without a body | none measurable |
| Chart render, `test/chart` | [bastion_signingkey_test.go](../../test/chart/bastion_signingkey_test.go), four tests; one of them reads the templates of both charts without Helm | under 0.5 s together | the chart | under 0.5 s in the job that runs the chart's tests |
| End to end, set `oci` | the script waits for one Secret more of the secrets operator | not run here; about 1 s by the set `bastion`'s same wait | 32 bytes | 1 s in the set's leg, no other leg |

With 25 formats nothing grows: the key and the token are the Bastion's, not a format's.

## 335. What the archetype catalogue of a Maven repository adds (GAP-73a, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/maven/archetypes`, `internal/formats/maven/jar` | the reader, the writer and its golden file, the bounds at lowered values, the three descriptor names | under 0.05 s | catalogues of three entries, JARs of about 150 bytes | none measurable |
| Unit, `internal/formats/maven` | `TestR_MVN_4900_*`: each class's list, its filter, its failures; the kit's cases of the path | under 0.05 s each, `TestR_MVN_4900_ALargeCatalogueIsSentAsItIsRendered` 0.10 s | catalogues of three entries, one of 3,000 rows made in memory | 0.2 s in the unit tier |
| Integration, `mavenlocal`, `mavenremote`, `mavenvirtual` | one subtest each in the area's installation | 0.3 to 0.5 s, 0.1 s, 0.1 s | JARs of about 150 bytes, a catalogue of four entries at the stub | 0.7 s over the areas' shards |
| Integration, `postgres` | `TestR_MVN_4900_TheCataloguesPageReadsItsIndex` | 0.3 s | rows alone | 0.3 s in the area's shard |

No client and no end-to-end case: `mvn archetype:generate` was run once by hand. With 25 formats nothing grows: the catalogue is Maven's own.

## 336. What an Ansible remote's removed archives add (SRF-ANSIBLELEFTOVER-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ansible` | `TestR_ANS_018_WhatARemoteShowsOfARemovedArchiveGoesWithIt` (7 cases), `TestR_ANS_018_ACachedArchivesDocumentationIsFetchedAgain` | 0.01 s together | none | none measurable |
| Integration, `ansibleremote` | `TestR_ANS_018_WhatARemoteKeepsOfAVersionGoesWithWhatItWasReadFrom` (3 cases) | 10.3 s, of which 7.6 s are the two instances starting | two archives and five documents of about 1 KiB | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the rows are Ansible's own.

## 337. What the small bounds of an import, an upload session and a picture add (GAP-37, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/importer` | `TestR_IMP_008_ASourcesDocumentIsDecodedWithADepthAndAMemberBound`, the bound set to 200 values | 0.01 s | nine documents of at most 13 KB | none measurable |
| Unit, `internal/formats/untrusted` | one case more in the test of the JSON bounds | under 0.01 s | under 1 KB | none measurable |
| Unit, `internal/formats/pub` | `TestR_PUB_015_AListingOfManyValuesIsNotNestedTooDeeply` | 0.06 s | 4 MB made in the test: the general bound of a document's values is fixed | none measurable |
| Unit, `internal/uploads`, `internal/formathost` | the sessions of anonymous callers by address: four tests | 0.01 s together | 8 bytes of uploads, in-memory rows | none measurable |
| Unit, `internal/avatar`, `internal/api/v1` | the deadline's answer in two existing tests; `TestR_API_055_AnUploadABusyServerCouldNotDecodeInTimeIsToldToTryAgain` | 0.15 s together | a request of 4 bytes | none measurable |
| Integration, `uploads` | one start more in `TestR_STOR_011_AStartAboveTheCapIsRefusedByTheDatabase` | a few ms | one row | none measurable |

No client and no screen. With 25 formats nothing grows: only a format the importer reads adds a line to the table of its documents.

## 338. What the second read of an unread file adds (SRF-REREAD-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, the kits of `apk`, `deb`, `maven`, `pub`, `pypi`, `rubygems` | check 39 of the format contract over one fixture each | under 0.01 s each, `apk` 0.02 s | two files of at most a few KB each, built in memory, `apk` one with a line of 127 KiB that compresses to a few hundred bytes | none measurable |
| Unit, `internal/formats/formattest/testformat` | `TestR_STOR_019_KitCheck39`, the check against a format with each defect | 0.07 s | bytes | none measurable |
| Unit, `internal/packages/reread`, `internal/formathost`, `internal/formats` | when a file is due; what the job does on each outcome; the ranged reads; the declaration without a reader | under 0.01 s together | bytes, one object of under 1 MB in memory | none measurable |
| Integration, `postgres` | `TestR_STOR_019_TheMarkedFilesThatAreDue` | 0.75 s | a few rows | 0.8 s in the area's shard |
| Integration, `npm` | `TestR_STOR_019_ATarballTheRemoteCouldNotReadIsNotCopied` starts a second worker of another release | 7.7 and 11.9 s, before 6.1 s | the tarballs it had | 2 to 6 s in the area's shard |
| Integration, `rubygemsremote` | one case more in the remote's test: the task `describe` over the stored files | 0.5 to 0.9 s | the gems it had | 0.9 s in the area's shard |

No client and no end-to-end case. A format that marks files adds one fixture to its own kit, under 0.02 s; one that marks none adds
nothing. With 25 formats that is under a second in the unit tier and nothing in another format's leg.

## 339. What the trust in a Bastion's token, marking and clock adds (GAP-7, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | `TestR_BAS_020_AnAnswerForAnotherCallerIsNotKept` (3 cases) | 0.01 s | documents of a few bytes | none measurable |
| Unit, `internal/bastion/link` | `TestR_BAS_026_AnEmptyReadTakesTheMainInstallationsTime` (2 cases) | 0.03 s | one feed entry | none measurable |
| Unit, `web` | four expectations more in the test of the card's replicas | under 0.01 s | none | none measurable |
| Integration, `postgres` | the count of deployments with networks listed | 0.02 s | five rows | none measurable |
| Integration, `bastioniface` | `TestR_BAS_015_AnEmptyReadFromATimeAnswersTheDatabasesTime` | 0.3 s | none | the same in the area's shard |
| Integration, `bastionreg` | `TestR_BAS_004_ADeletedRegistrationsTokenIsStillLoggedWhenUsed`; a deleted registration's value declared again, twice | 0.6 s and 0.4 s | rows alone | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: all of it is the Bastion's, not a format's.

## 340. What a grant bound to its token's hash and the NAT64 prefix lengths add (GAP-10, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth/downloadgrant`, `internal/auth`, `internal/app` | `TestR_EP_021_TheKeyRingAloneMintsNoGrantOfAToken`; one case more among the refusals; the hash at the seam | under 0.01 s each | bytes | none measurable |
| Unit, `internal/outbound`, `internal/config` | the six lengths of RFC 6052; which lengths the configuration takes | under 0.1 s together | bytes | none measurable |
| Integration, `identity` | one request more in `TestR_EP_021_AGrantIsCheckedAgainstTheTokenTable` | none measurable | one token | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: both rules are the same for every format.

## 341. What a CRAN signature's uncovered files and a reader without fill add (GAP-36, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `signatures/scheme/openpgp` | `TestR_CRAN_027_Signature`: a package with one hidden file, with four, with a changed file, with another signature | under 0.01 s | five packages of a few hundred bytes | none measurable |
| Unit, `web` | two rows and one sentence more in `signatures.spec.ts` | none measurable | the fakes' answers | none measurable |
| Integration, `cranremote` | one subtest in the area's one installation: a reader who may not fill the remote | 0.3 s | five files of a few hundred bytes | 0.3 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: both rules are CRAN's own.

## 342. What a pool file's name read whatever its case adds (GAP-41, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `formats/deb` | `TestR_DEB_036_ASpellingThatDiffersByCaseAloneIsHeldToTheSameRules`, one row more in `TestClassify` | 0.01 s | bytes | none measurable |

No client, no integration and no end-to-end case. With 25 formats nothing grows: the rule is Debian's own.

## 343. What the trust of a VS Code extension remote adds (GAP-35, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/vsx` with `openvsxkeys` | `TestR_VSX_015_OnlyAnUpstreamKeySignsAVsix`, `TestR_VSX_017_TheSigningKeyStageHoldsTheRegistrysKeyToTheUpstreamKeys`, `TestR_VSX_016_OpenVSXsKeyIsPinned`, one case more in `TestR_VSX_022_AYoungVersionIsNotListedNotFetchedAndAnswers404` | 0.09 s, 0.02 s, under 0.01 s, under 0.03 s | `.vsix` files of under 2 KB, keys of 113 bytes | 0.1 s in the unit leg |
| Unit, `internal/proxy/upstream` | `TestR_VSX_012_ARedirectLeadsOnlyToTheUpstreamAndItsExtraHosts` | 0.12 s | answers of a few bytes from loopback servers | 0.1 s in the unit leg |
| Unit, `internal/repository` | `TestR_VSX_022_ARemotesUpstreamKeysAreReadWhenTheyAreSaved` | under 0.01 s | none | none measurable |
| Integration, `vsxremote` | one subtest with a second key of the stub, and one remote more in the area's installation | 1.5 s | `.vsix` files of under 2 KB | 1.5 s in the area's shard |
| Renders, `new-vsx-remote` | one state more: the registry signs with another key | about 2 s [I] | fakes | 2 s in the renders' leg of a change under `web/` |

No client and no end-to-end case: an editor sees a version that is offered or not. With 25 formats nothing grows: the settings are the
format's own.

## 344. What the `dep11` and `cnf` files of a Debian mirror add (GAP-74, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/deb` | `TestR_DEB_024_AMirrorKeepsTheFilesOfDesktopsAndCommandNotFound` | under 0.01 s | none | none measurable |
| Unit, `test/debstub` | a few lines more in the test of the stub's suites | none measurable | five files of under 100 bytes | none measurable |
| Integration, `mirror` | one subtest in the installation of `TestR_DEB_024_TheVersionBoundKeepsTheNewestVersionOfEachNameAcrossTheSuites` | 0.10 s of the test's 9.9 s | the stub's files for `amd64` and the icons, each under 100 bytes and read by two hashes | 0.1 s in the area's shard, and the few requests of the pass |

No client and no end-to-end case. With 25 formats nothing grows: the files are Debian's own.

## 345. What the links after a restore that misses an object add (GAP-12, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/backup/postrestore` | `TestR_HA_026_LinksGoOffUnlessEveryCopyWasFound` (7 cases) | under 0.01 s | none | none measurable |
| Integration, `blob` | one subtest in the installation of `TestR_STOR_014_TheSwitchReachesEveryReplica`: `quader admin post-restore` as a process on a copy of the database, a third replica | 3.3 s with the binary up to date, 18.4 s when it relinked | one blob of 40 bytes | about 3 s in the area's shard [I] |

No client and no end-to-end case. With 25 formats nothing grows: the case is the installation's, whatever the format.

## 346. What the similar names of every search add (GAP-67a, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/textfold` | `TestR_API_062_ANameLikeAText`, `TestR_ANS_058_TheQueryOfAnyOfSeveralWords` | under 0.01 s | about twenty names | none measurable |
| Unit, `web/` | one case each in `principal-field.spec.ts` and `audit-log.spec.ts` | 0.3 s each at most | one person | under 1 s in the job `web` |
| Integration, `search` | `TestR_API_062_AMisspelledNameIsFoundInEveryKind` (5 subtests) | 0.9 s | the area's fixture, one repository more | the same in the area's shard |
| Integration, `ansiblelocal` | cases in the test of R-ANS-058 there was | a few requests, not measured apart | two modules more in its collection | none measurable |
| Integration, `querybudget` | the misspelled text in the test of R-ANS-058 there was | about 0.2 s of its 1.6 s | the 10,000 rows it had | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: a format adds nothing to a search.

## 347. What the package of a Debian file of any name adds (SRF-DEBNAMEFORM-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `formats/deb`, `formats/deb/rows` | `TestR_DEB_036_AFileOfAnotherNameIsDecidedByThePackageItsIndexLists`; seven rows more in the tables of a file's indexes | 0.01 s | bytes | none measurable |
| Unit, `formats/deb` | `TestR_DEB_022_APackageFileBelowDistsIsDelivered`; rows more in the tables of paths, routes and indexes | 0.01 s | the eight rows of a recorded index | none measurable |
| Unit, `formats/deb` | `TestR_DEB_037_AVersionLeavesTheListWithItsCachedFileWhateverTheFileIsCalled`, four names | 0.01 s | four files of a kilobyte | none measurable |
| Integration, `debremote` | two subtests in an installation the area starts anyway: three remotes of built archives; the first also removes its two cached files | 1.1 s and 0.4 s | nine files of a kilobyte | 1.5 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the rule is Debian's own.

## 348. What the screens and lists that hide a claimed or examined file add (bundle SIGHT, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Row | Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|---|
| SRF-CLAIMVIEW-1 | Unit, `internal/repository` | `TestR_REPO_023_TheRefusedNamesAreWhatTheRemoteRefuses` (5 cases) | 0.01 s | none | none measurable |
| SRF-CLAIMVIEW-1 | Integration, `search` | `TestR_REPO_023_ThePackageScreensLeaveOutAClaimedNameOfARemote` (4 callers) | 3.8 s, most of it the start of its stack | three package rows, no file | the same in the area's shard |
| SRF-FINDCLAIM-1 | Unit, `internal/api/v1` | `TestR_REPO_023_TheFindsLeaveOutAClaimedNameOfARemote` (2 callers), `TestR_REPO_023_TheGateLeavesOutAClaimedNameOfARemote` (5 cases) | 0.05 s beside the package's shared environment | none | none measurable |
| SRF-FINDPLACE-1 | Integration, `malware` | a subtest of `TestR_MAL_022_TheOperationsAnswerByRole` (7 filters) | 0.2 s | four files of 8 bytes, 250 rows that name one of them | the same in the area's shard |
| SRF-FINDPLACE-1 | Unit, `internal/api/v1` | `TestR_SIG_038_ARepositoryFilterIsMetByAFileTheCallerSees` | 0.01 s | none | none measurable |
| SRF-MALWAREVIEWS-1 | Unit, `internal/api/v1` | `TestR_MAL_041_TheControllersFilesAreThoseTheCallerSees` (2 callers) | 0.02 s | none | none measurable |
| SRF-SYMBOLVIRT-1 | Unit, `internal/files` | `TestR_REPO_023_AVirtualRepositoryRoutesAFileOfNoPackageByItsRoutingName` | under 0.01 s | none | none measurable |
| SRF-TRASHDEPLOY-1 | Integration, `files` | a subtest of `TestR_STOR_023_RestoreAndPermanentRemoval` (5 lists, 2 restores) | 0.06 s | one file of one byte | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the rules are the same for every format.

## 349. What holding every route of a Go remote to `require` adds (SRF-GOFILESGATE-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go` | `TestR_GO_012_ALookupVerifiesTheVersionAsAWhole` (5 cases), `TestR_GO_012_RequireServesNoStoredFileWithoutAVerifiedRecord` (16 cases), three rows more of `TestR_GO_012_TheChecksumDatabasesPolicies` | under 0.01 s together | none | none measurable |
| Integration, `goremote` | the step that sets a database and `require` later, extended by `/files/`, a copy and the version's other file | 0.9 s, the whole step | the step's modules of a few hundred bytes | under 1 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the check is Go's own.

## 350. What the check past a broken file inside an artifact adds (SRF-SCANBROKENINNER-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | [broken_test.go](../../internal/malware/unpack/broken_test.go), six tests; one of them asks eleven kinds in four containers | 0.1 s together, 0.5 to 2.2 s with the race detector | blobs of under 8 KiB made in memory | 1 to 2 s in the unit tier |
| Unit, `internal/malware/scanner` | `TestR_MAL_007_AFileWhoseContentBreaksDoesNotEndTheCheck` (11 cases, the fake `clamd`) | 0.1 s, 0.2 s with the race detector | blobs of under 2 KiB, two of 258 KiB that are nearly all zeros | none measurable |
| Unit, `internal/formats/untrusted` | one condition more in an existing case | none | none | none |
| End to end, set `vuln` | two files more in the case of the pinned image (R-MAL-030) | not run here; the pinned `clamd` answers each in under 0.1 s | 0.8 KiB each | under 2 s in the set's leg, no other leg |

With 25 formats nothing grows: no format is named.

## 351. What the version of an RPM package fetched before its metadata were read adds (SRF-RPMEPOCHCACHED-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm` | `TestR_RPM_016_ACachedPackageIsNamedByItsRowElseItsHeaderElseItsFileName` (9 cases), `TestR_RPM_016_AHeaderAndARowSpellOneVersion`, check 39 of the format contract | under 0.01 s each | packages of a few hundred bytes | none measurable |
| Unit, `internal/vuln/evaluate`, `internal/vuln/enforce` | `TestR_VULN_015_AnAssumedVersionReadsTheBlockedFindingsOfItsEpochs`, `TestR_VULN_015_ABlockOnAnAssumedVersionWaitsForTheStoredFile` | under 0.01 s each | structs | none measurable |
| Unit, `internal/proxy` | `TestR_VULN_015_ABlockOnTheFileNamesVersionWaitsForTheStoredFile` (3 cases), `TestR_RPM_016_AHookOfUnlistedArtifactsRunsForNoOther` | 0.01 s | two bodies of 80 KiB in memory | none measurable |
| Integration, `rpmremote` | one step in the area's one installation: a package before the parse, its second architecture after it, both removed | 0.5 s | three packages of a few hundred bytes | the same in the area's shard |
| Integration, `vulnfindings` | `TestR_VULN_015_AnRPMPackageNoRowNamesIsJudgedByItsHeadersVersionBeforeItsFirstByte` | 1.4 s | two packages of 100 KiB | 1.4 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the rule is RPM's own, and the engine's part is tested once without a
format.

## 352. What one answer per key for a Sigstore signature adds (SRF-RSASIZES-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `signatures/scheme/sigstore` | RSA of 2500 bits in the table of `TestR_SIG_006_ASigstoreSignatureVerifiesWithTheHashItsSignerUsed`; `TestR_SIG_012_TheEvidenceHoldsWhatAnEd25519KeySigns`, `TestR_SIG_007_ALogEntryOfAnRSAKeyOfAnySizeProvesItsTime`, `TestR_SIG_013_AnRSAKeyAboveTheBoundVerifiesNothing` | 0.03 s together | one RSA key the tests share, documents of about a kilobyte | none measurable |
| Unit, `signatures/scheme/sigstore` | `TestR_SIG_007_ARealEntryOfTheNewerLogByAP384KeyProvesItsTime` (SRF-REKORV2CURVE-1) | 0.05 s | three genuine bundles with their trusted roots, 43 KB in the repository | none measurable |
| Unit, `signatures/trust` | `TestR_SIG_012_AKeyGivesOneAnswerWhereverItIsKnown`, `TestR_SIG_012_AKeyThatCannotBeTriedSaysNothing` | 0.2 s together | one RSA key, bytes | 0.2 s in the job `unit` |
| Unit, `signatures/job` | two cases in `TestR_SIG_012_TheTrustStepPerSignature` | under 0.01 s | bytes | none measurable |

No client, no integration and no end-to-end case. With 25 formats nothing grows: the rule is the scheme's, not a format's.

## 353. What a find that outlives a failed check adds (SRF-FAILEDOVERINFECTED-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware`, `internal/api/edge`, `internal/bastionmain/catalogue` | `TestR_MAL_009_WhatLeavesAFindInForce`; two cases of a verdict's class; the member with a later check; one key more in the strip's check | under 0.01 s together | none | none measurable |
| Unit, `web` | one case each in `malware-status.spec.ts`, `malware-mark.spec.ts` and `malware-finds.spec.ts` | under 0.3 s together | the fakes' answers | none measurable |
| Integration, `malware` | `TestR_MAL_009_OnlyACleanCheckOrAReleaseLiftsAFind`: the store in process, no scanner | 2.8 s | one file of eight bytes | the same in the area's shard |
| Renders | no screen and no picture more: three seeded finds carry a later check | none | three rows of the seed | none |

No client and no end-to-end case. With 25 formats nothing grows: a verdict is the bytes', whatever format holds them.

## 354. What a login past the token it replaces adds (SRF-TFLOGINSTALE-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth` | `TestR_AUTH_036_ALoginIsNotStoppedByTheTokenItReplaces` | 0.01 s | bytes | none measurable |
| Unit, `internal/app` | `TestR_AUTH_036_ABastionsForwardIsOfferedNoCodeLogin`, one assertion more in `TestR_API_002_ThePublicOperationsAreTheDocumentsDeclarations` | under 0.01 s | bytes | none measurable |
| Integration, `endpoints` | four requests more in `TestR_AUTH_037_TerraformLoginOnAClosedInstallation`, no new installation | under 0.1 s of its 2.4 s | bytes, two rows | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the rule is that of one login.

## 355. What the findings of a copied version under a claimed name add (SRF-COPYFINDINGS-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `vuln/evaluate`, `vuln/enforce` | `TestR_VULN_010_AClaimMakesOnlyTheRepositorysOwnVersionsInternal`; one question more per case of `TestR_VULN_010_ClaimRule`; one name more in `TestR_VULN_015_AClaimedNameOfALocalRepositoryIsServedWithoutAdvisoryData` | under 0.01 s each | strings | none measurable |
| Integration, `vulnfindings` | `TestR_VULN_010_AClaimLeavesTheCopiesOfFetchedVersionsMatched` | 2.3 s | five tarballs of a few hundred bytes, two advisories | 2.3 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the rule lies below the formats, and one format shows it.

## 356. What the headers of a zip's member held to each other add (SRF-ZIPDESCRIPTOR-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `formats/untrusted` | `TestR_ARCH_028_AZipMembersHeadersAgree` (24 cases), `TestR_ARCH_028_ADataDescriptorIsOneRead` | under 0.01 s | archives of one member, 150 to 400 bytes | none measurable |

No client, no integration and no end-to-end case. With 25 formats nothing grows: the rules are tested once, in the reader the formats share.

## 357. What a failed check of a virtual member's stored file adds (SRF-VIRTUALCACHE502-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/virtual` | `TestR_REPO_019_AFailedCheckOfAStoredItemLetsTheWalkGoOn` (7 cases), one case more in `TestR_SIG_068_StoredAnswersTheFirstStoredHitWithoutServingIt` | under 0.01 s | strings | none measurable |

No integration, client or end-to-end case. With 25 formats nothing grows: the walk is the engine's, whatever the format.

## 358. What the block that waits for Valkey adds (SRF-BLOCKDELAY-1, SRF-BLOCKMARKERLOST-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/limits` | one request more in `TestR_LIM_025_TheBlock`; `TestR_LIM_025_ABlockValkeyDidNotTakeIsSetWithTheNextFlushThatReachesIt` (4 cases) | under 0.01 s | none | none measurable |

No integration, client or end-to-end case. With 25 formats nothing grows: the block is the same for every format.

## 359. What a Debian remote that takes releases past their Valid-Until adds (SRF-DEBVALIDUNTIL-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `formats/deb/release`, `formats/deb`, `formatdata/deb`, `repository` | `TestR_DEB_019_TheNameAndTheValidUntilAreJudgedApart`, `TestR_DEB_019_AReleasePastItsValidUntilIsRefusedUnlessTheRemoteTakesIt`, `TestR_DEB_020_R_UI_288_TheConnectionTestStatesTheValidUntil`, `TestR_DEB_025_AdmitReleaseHoldsAMemberReleaseToItsValidUntil`, `TestR_DEB_019_ARemoteIsToldToAcceptReleasesPastTheirValidUntil` | 0.01 s | releases of a few lines | none measurable |
| Unit, `web/` | one case each in `repository-detail.spec.ts` and `repository-create.spec.ts` | 0.2 s and 0.3 s | none | none measurable |
| Integration, `debremote` | `TestR_DEB_019_ARemoteOfAnArchiveServesReleasesPastTheirValidUntil` | 2.6 s, most of it the start of its stack | releases of 6.5 KB | the same in the area's shard |
| Integration, `debvirtual` | two builds more in `TestR_DEB_025_TheEarliestValidUntilIsCarriedOver` | within the noise of its 16 s | the stub's archive the test had | the same in the area's shard |
| Integration, `mirror` | `TestR_DEB_024_AMirrorPlansNothingOfAReleasePastItsValidUntilUnlessItIsTaken` | 3.0 s, most of it the start of its stack | one package of a kilobyte | the same in the area's shard |
| Renders | the screen `new-deb-remote-test` in two states, one state more of a Debian remote's settings | 8 s and about 5 s | none | the same in one of the six parts of `ui-renders` |

No client and no end-to-end case. With 25 formats nothing grows: the setting is Debian's own.

## 360. What the order of unchecked reads and the charge of a copy's job add (GAP-6, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob` | `TestR_STOR_055_AReadNobodyChecksTakesAVerifiedCopyFirst` (7 reads, a link) | 0.03 s | 1 KiB in two in-memory stores | none measurable |
| Unit, `internal/files` | `TestR_STOR_019_ACopyJobsFetchesAreChargedToWhoAskedForTheCopy` | under 0.01 s | none | none measurable |
| Unit, `internal/limits/httplimit` | `TestR_LIM_001_AJobIsChargedToTheSubjectOfTheRequestItContinues` (7 credentials) | under 0.01 s | none | none measurable |
| Unit, `internal/app` | `TestR_LIM_001_ACopyJobSpendsTheBudgetOfWhoAskedForIt` | under 0.01 s | in-memory counters | none measurable |
| Integration, `identity` | one read of a token's row in the test of R-AUTH-045 there was | one statement | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the rules are the same for every format.

## 361. What the levels of the malware walk below the third add (GAP-24, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | `TestR_MAL_007_AStreamBelowTheThirdLevelIsDecompressed`, `TestR_MAL_008_ASeventeenthLevelIsUnpackDepth`, `TestR_MAL_008_TheOpenStreamsHoldAtMostThreeWindows`; seven cases in `TestR_MAL_008_AFourthLevelIsUnpackDepth`, one more in `TestR_MAL_007_AZipInAZipIsReadMemberByMember` | 0.6 s together | nested archives of under 10 KiB, built by the test | 0.6 s in the job `unit` |
| Unit, `internal/malware/unpack` | `TestR_MAL_007_ContentThatOnlyLooksLikeATarIsHandedOnAsItIs`, `TestR_MAL_007_ATarIsOneHoweverItStatesItsChecksum` | under 0.01 s | bytes | none measurable |

No client, no integration and no end-to-end case: the walk is a function of a stream. With 25 formats nothing grows: the levels are the
walk's, whatever format holds the artifact. The survey of real archives and the runs for memory were measurements, run once
([Q-MAL-32960](../spec/malware-scanning.md#q-mal-32960--a-compressed-file-and-a-zip-below-the-third-level-are-opened)).

## 362. What the further archives of the malware walk add (GAP-25, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | the six tests of [inner_test.go](../../internal/malware/unpack/inner_test.go); six cases more in the table of broken files | 0.2 s together | archives of bytes, built by the test, two with 65 KiB of line breaks | 0.2 s in the job `unit` |
| Unit, `internal/formats/untrusted` | `TestR_MAL_007_TheFramesAndMembersOfAStreamAreReadOneAfterAnother`, `TestR_MAL_007_AStreamThatBreaksIsToldFromOneThatIsNotRead`, `TestR_MAL_007_ACompressStreamIsReadToItsEnd` | under 0.1 s together | one file of 5 KiB in the repository | none measurable |

No client, no integration and no end-to-end case: the walk is a function of a stream. With 25 formats nothing grows: a kind of archive is the
walk's, whatever format holds it. The survey of real archives was a measurement, run once
([Q-MAL-39080](../spec/malware-scanning.md#q-mal-39080--a-zips-member-is-opened-where-clamav-cannot-read-it)).

## 363. What a v3 package's files and a change of an Alpine remote's keys add (GAP-15, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk/adb` | `TestR_APK_004_APackagesDataAreTheFilesItsListNames`, `TestR_APK_004_AFileListIsWalkedWithinBounds`, one seed more of the fuzz target | under 0.01 s each | one package of 652 bytes, others of bytes | none measurable |
| Unit, `internal/formats/apk` | `TestR_APK_016_AStoredIndexTheNewKeysDoNotVerifyIsFetchedAgain`, the remote and the virtual | 0.02 s | indexes under 1 KiB | none measurable |
| Integration, `apkremote` | the subtest of the key change, with a fetch and without | 0.3 s of its 4.1 s | indexes under 1 KiB | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: both rules are apk's own.

## 364. What a copy, a move and a restore on a worker of its own add (SRF-WORKERCOPYHOST-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/app` | `TestR_ARCH_001_EveryRoleThatClaimsJobsHasAHostForTheirCaller` (every role; a host that cannot be built); the caller of a fetch in `TestR_LIM_001_ACopyJobSpendsTheBudgetOfWhoAskedForIt` | under 0.01 s | none | none measurable |
| Integration, `transfer` | `TestR_STOR_019_ALargeCopyAndMoveRunOnAWorkerOfItsOwn` | 11 s on a loaded host (one run), most of it the start of its stack | six files of one byte | the same in the area's shard |
| Integration, `npm` | `TestR_STOR_019_ACopyJobOnAWorkerChecksANameAsTheRequestDoes` | 10 s on a loaded host (one run), most of it the start of its stack | two tarballs of a few hundred bytes | the same in the area's shard |
| Integration, `helmremote` | `TestR_STOR_019_ACopyJobOnAWorkerFetchesWhatAVersionLacks` | 5.4 s on a loaded host (one run), most of it the start of its stack | two charts of about 300 bytes | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the host is the platform's, and Helm stands for the formats that name
files to fetch.

## 365. What the note of an unverified Go copy adds (SRF-GOCOPYLOOKUP-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go`, `internal/items`, `internal/api/v1` | `TestR_GO_009_ACopySaysWhatNoDatabaseVerifiedAndASecondOneBringsTheRecord` (6 cases), `TestR_STOR_019_EveryNoteOfACopierIsInTheAPIsList`, cases in `TestR_UI_013_ACopyReportsEachVersionItTook` | 0.1 s together | zips of a few hundred bytes | none measurable |
| Unit, `web/` | one case each in `copy-dialog.spec.ts` and `copy-model.spec.ts` | 0.1 s together | none | none measurable |
| Integration, `govirtual` | one step in its test, on the installation it has | 0.5 s of its 5.6 s | one module of a few hundred bytes | the same in the area's shard |
| Render | the screen `copy-go-unverified` (power user, every width, both schemes, also in German), two states of one dialog | 6.1 s in the English pass, 9.5 s in the German one | the seed's cached module; no copy runs | the same in one of the six parts of `ui-renders` |

No client and no end-to-end case. With 25 formats nothing grows: the seam is tested once, and a format that says a note adds its unit case.

## 366. What the names one edit away add (GAP-67b, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/textfold` | `TestR_API_062_AWordOneEditAway`; the numbers of `TestR_API_062_ANameLikeAText` | under 0.01 s | about twenty words | none measurable |
| Unit, `web/` | one case in `search-field.spec.ts` | under 0.3 s | one entry of each kind | under 1 s in the job `web` |
| Integration, `search` | two subtests, and texts in three there were | 0.15 s for the subtests, about 0.2 s for the texts | the area's fixture | the same in the area's shard |
| Integration, `ansiblelocal` | texts in the test of R-ANS-058 there was | a few requests, not measured apart | none more | none measurable |
| Renders | the state `search-similar` of the screen `search-field` | not measured apart | the seed | a few seconds in the leg of the renders |

`TestMeasureTheFileSearch` is a measurement and skipped without `QUADER_TEST_MEASURE_FILES` (2 to 3 minutes). No client and no end-to-end
case. With 25 formats nothing grows: a format adds nothing to a search.

## 367. What a caller's share of the spool for fetched files adds (SRF-ARRIVINGHOLD-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob` | `TestR_STOR_004_AReaderOfAnArrivingBodyPaysForItFromItsOwnShare`, `TestR_STOR_004_ACallerThatHoldsNothingIsAdmittedForOneBodyAboveItsShare`, `TestR_STOR_004_ABodyInMemoryCountsOnNoShare` | under 0.1 s | bodies of 1 to 6 KiB | none measurable |
| Unit, `internal/proxy` | `TestR_STOR_004_AFetchBeyondItsCallersShareOfTheSpoolIsRefused`, `TestR_STOR_004_AReaderBeyondItsShareOfTheSpoolWaitsForTheStoredFile`, `TestR_STOR_004_ABackgroundFetchCountsOnNoCallersShare`, `TestR_STOR_004_ADocumentRefusedForTheShareIsAnsweredFromItsStoredCopy` | 0.1 s | files of 256 KiB, nine in all | none measurable |
| Unit, `internal/formathost` | `TestR_STOR_004_ACallersFetchesCountUnderTheKeyOfItsUploads` (5 callers) | under 0.01 s | none | none measurable |

No integration, client or end-to-end case. With 25 formats nothing grows: the share is the spool's, whatever the format.

## 368. What SCIM as a route family, the audited requests of an issuance and the presets' hosts add (GAP-33, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/httpserver`, `internal/scim`, `internal/api/v1`, `formats/terraform` | `TestR_EP_005_AnEndpointServesSCIMAlone`, `TestR_EP_003_TheSCIMAddressesNameTheEndpointOfTheRequest`, `TestR_AUTH_039_TheSettingsPageNamesTheEndpointThatServesSCIM`, `TestR_TF_018_ThePresetsListTheHostsOfTheRegistriesAnswers` | under 0.01 s each | none | none measurable |
| Unit, `internal/config` | one subtest more in the test of the endpoints' configuration | 0.04 s | configurations of a few lines | none measurable |
| Chart | one render and two refusals more in `TestEndpoints` | three runs of `helm template`, 0.3 to 0.5 s each, beside the others | none | under a second in the job of the chart |
| Integration, `ci` | one request and two rows more in `TestR_CI_020_TheIssuanceRecordsAndTheBulkRevoke` | milliseconds | two audit events | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: two of the rules are of no format, the third is Terraform's own.

## 369. What the files address's walk past a member adds (SRF-FILESWALKON-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/files` | `TestR_REPO_019_TheFilesAddressWalksItsMembersByTheOneRule` (26 cases; one case of the test of R-STOR-012 replaced) | 0.01 s | none | none measurable |
| Unit, `internal/errs` | `TestR_REPO_019_AnItemHeldBackIsAnsweredByTheCodeOrTheMark` | under 0.01 s | none | none measurable |
| Unit, `internal/virtual`, `internal/formats/go` | one answer more in `TestR_REPO_019_NotFoundAndFailure`; the mark in the test of R-GO-012 there was | under 0.01 s | strings | none measurable |
| Integration, `goremote` | one `/files/` read more in the test of R-GO-012 and R-GO-014, through the virtual repository it has | milliseconds | one zip of a few hundred bytes | none measurable |

No client or end-to-end case. With 25 formats nothing grows: the rule lies below the formats.

## 370. What the sessions only a person keeps alive add (GAP-9, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth` | `TestR_AUTH_010_OnlyAPersonsRequestKeepsTheSessionAlive` (6 cases), `TestR_AUTH_038_TheStageThrottlesSessionCookiesByTheirAddress` | under 0.01 s | none | none measurable |
| Unit, `internal/auth/session` | `TestR_AUTH_038_ACookieThatNamesNoSessionCountsTowardItsAddress` | under 0.01 s | none | none measurable |
| Unit, `internal/auth/oidc`, `internal/config` | the counter's rule in the test of R-AUTH-048 there was; `TestR_AUTH_014_AReplicaWithoutTheAccountSaysWhatThatMeans` (3 cases); one refused configuration | under 0.01 s | none | none measurable |
| Unit, `internal/app` | `TestR_AUTH_009_AWorkerRepeatsTheEndOfRemovedProviders` (4 cases, milliseconds of wait), `TestR_AUTH_038_APageAsksForItsSessionUnderTheThrottleAndChangesNothing` | under 0.01 s | none | none measurable |
| Unit, `web/` | one case each in `interceptors.spec.ts` and `session-expiry.spec.ts` | 5 ms each | none | none measurable |
| Chart | one case of the values, one alert with its promtool cases | within the noise of the suite | none | none measurable |
| Integration, `login` | the counter's statement: seven sign-ins with a key more in the test of R-AUTH-048 there was | 0.4 s | none | the same in the area's shard |
| Integration, `coordination` | the providers other replicas list: a few rows more in the registry's test | 0.06 s | five rows | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: a sign-in and a session know no format.

## 371. What the signature gate's classification on the role `api` adds (SRF-GATECLASSIFYAPI-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/app` | `TestR_SIG_063_EveryRoleAsksTheFormatWhatTheGateJudges` (every role) | 0.03 s | none | none measurable |
| Integration, `signatures` | `TestR_SIG_063_TheRoleAPIJudgesWhatWebDoes` | 4.5 s, of which 0.4 s are its questions and the rest the start of its stack | two files, two manifests, a few bytes each | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the binding is the platform's, and each format's classification is tested
in its kit.

## 372. What a login per role of the dev object store adds (GAP-38, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/devprofile` | `TestR_BAK_015_EachRoleOfTheDevStoreHasALoginForItsOwnBucket` | 0.1 s | made-up keys of about 40 bytes | none measurable |
| End to end, `backup` | five refused writes, in parallel, in the Job `blob-check` that is there | 0.5 s with the same CLI against the same store on the development machine; not measured in the Job | none: each write is refused | about a second in the nightly's leg [I] |

No new set and no new Job. With 25 formats nothing grows: the store's roles are the platform's.

## 373. What the nightly fuzzing of the formats' readers adds (GAP-65, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V]; the job itself is derived [I] until its first run.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Nightly, the job `fuzz-formats` | 15 of 117 fuzz targets a night, each about 40 s with 8 workers | 12.0 min with an empty build cache [V], and about 3 min of checkout, Go and modules [I]: about 15 runner minutes on `self-hosted` | generated | nothing on a push; no lane of the nightly |
| Unit, `internal/tools/fuzzrotation` | five tests: the targets found, the round, the budget, a run that stands still, every format found | under 0.1 s, 1 s with the start of the binary | seven files of a few lines | the same in the job `unit` |
| Unit, `internal/tools/ciworkflows` | `TestR_ARCH_028_TheFormatsReadersAreFuzzedInOneJobOfAFixedTime` | one dry run of `make`, under 1 s | the workflow file | the same in the job `unit` |

With 25 formats, and with 50, the night costs the same: a format adds about four targets, which lengthen the round of eight nights by a
quarter of a night.

## 374. What the identity of a Go checksum record adds (SRF-GOCOPYRECORD-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/go` | `TestR_GO_014_ARelayCountsARecordOfItsOwnDatabaseAlone` (9 cases), `TestR_GO_009_ACopyBringsARecordOnlyWhereItIsTheTargetVersionsAndTheCallerMayChangeTheModule` (11 cases), cases in three tests there were | 0.02 s together | one module zip of a few hundred bytes | none measurable |
| Integration, `govirtual` | a second stub in the test process, a second remote, and copies in the step of the unverified copy | the step takes 3 s of the test's 13.5 s on a loaded host, 0.5 s before | one module of a few hundred bytes | about 2.5 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the record is Go's alone.

## 375. What a copy, a move and a restore handed over by the role `api` add (SRF-APICOPYUPSTREAM-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/files`, `internal/formathost`, `internal/virtual` | the hand-over of a copy, a dry run and a restore, the attempt of a job that may not ask; the seam without an engine; the unasked check | 0.1 s together | none | none measurable |
| Unit, `web/` | two cases in `trash.spec.ts`: the result of a restore's job | 0.1 s together | none | none measurable |
| Integration, `helmremote` | `TestR_STOR_019_ACopyThatHasToAskAnUpstreamIsHandedOverByTheRoleAPI` | 4.4 s, most of it the start of its stack | two charts of about 300 bytes | the same in the area's shard |
| Integration, `npm` | `TestR_REPO_048_TheRoleAPIHandsTheQuestionForANameToTheWorker` | 5.4 s, most of it the start of its stack | tarballs of a few hundred bytes | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the rule is the files layer's; Helm stands for the formats that fetch and npm
for those whose names are checked.

## 376. What the memory of the malware scanner's slots adds (SRF-SCANMEMPEAK-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | `TestR_MAL_007_OneFigureHoldsWhatAWalkMayHold` | under 0.01 s | none: a sum of constants, one template read | none measurable |
| Unit, `internal/malware/unpack` | `TestR_MAL_008_ThePartsNotedForAFurtherReadAreBounded` (six cases) | under 0.01 s | archives of up to 65 KiB, built by the test | none measurable |
| Unit, `internal/app` | one subtest of `TestMemoryLimit` (seven cases) | under 0.01 s | none | none measurable |
| Chart, `test/chart` | five renders in the checks of `TestR_HA_068_TheMalwareScannerAndClamd`, one in `TestR_HA_068_TheOtherSetupsGiveTheMalwareScannerTheChartsMemory` | 0.5 s together | none | the same in the job that runs `test/chart` |

No client, no integration and no end-to-end case. With 25 formats nothing grows: the walk is the same for every format. The runs for memory
(two slots at the bounds of the walk in a container, about 3 and 4 minutes) were measurements, run once
([Q-HA-19320](../spec/ha-and-helm.md#q-ha-19320--the-malware-scanners-memory-limit-holds-its-slots-at-the-bounds-of-the-walk)), as was the
survey of real files ([Q-MAL-45550](../spec/malware-scanning.md#q-mal-45550--what-is-noted-for-a-further-read-is-bounded)).

## 377. What the chat templates, NumPy and Keras files add (GAP-26, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/modelcheck` | the six tests of [forms_test.go](../../internal/malware/modelcheck/forms_test.go) and the seeds of its fuzz target | 0.02 s together | files of bytes, one zip of 160 KiB, built by the test | none measurable |
| Unit, `internal/malware` | three cases more of the signatures | under 0.01 s | none | none measurable |
| Unit, `web/` | one test in `malware-mark.spec.ts` | under 0.1 s | none | none measurable |

No client, no integration and no end-to-end case: the check is a function of a file's bytes, and how its verdict reaches the row is tested
with the forms there were. With 25 formats nothing grows.

What the new readers hold was a measurement, run once: the live heap above the one before the check, at each reader's bound.

| File | Held at most | The chart counts for a check |
|---|---|---|
| GGUF, a chat template of 1 MiB; 20 of them | 3.3 MiB; 3.8 MiB | 30 MiB |
| NumPy, a header of 1 MiB | 1.1 MiB | 30 MiB |
| `.npz`, 3,000 members with names of 60 KB | 9.1 MiB | 30 MiB |
| Keras, a `config.json` of 60 MiB | not measurable: read as a stream | 30 MiB |

An array of objects is walked within the bounds of every pickle and takes one of the two places for a check that holds much (Q-MAL-168).

## 378. What npm's tags and NuGet's listing after a restore add (GAP-3, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/npm` | `TestR_NPM_047_ATagAndADeprecationAreRepeatedOnlyOnTheEntrysBytes`, `TestR_NPM_047_AnEntryOfNoTagAndNoMessageIsSkipped` | under 0.01 s | entries of at most 2 KB | none measurable |
| Unit, `internal/formatdata/nuget` | `TestR_NUGET_033_AnEntryOfNoChangeOfAVersionIsSkipped` | under 0.01 s | the same | none measurable |
| Integration, `npm` | eleven rows more in `TestR_NPM_047_APostRestoreShowsEveryVersionAsTheSourceDid`, on its installation | the test takes 19 s to 34 s (three runs) where it took 15 s (one run), under changing load | 24 tarballs of a few hundred bytes | the same in the area's shard |
| Integration, `nuget` | six rows more in `TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid`, on its installation | the test takes 28 s where it took 25 s (one run each) | seven versions of a few hundred bytes | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: a format that journals such an act adds its rows to its own restore test.

## 379. What a copy's failed fetch adds (SRF-COPYFETCHSIDE-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_STOR_019_ACopysFailedFetchSaysWhoseItWasAndWhetherACopyCanHelp`, `TestR_STOR_019_ACopysFetchIsDoneWhenTheRemoteHoldsTheFile` | 0.01 s together | none | none measurable |
| Unit, `internal/files`, `internal/api/v1`, `internal/proxy` | `TestR_STOR_019_ACopysResultCarriesTheFailedFetch`, `TestR_API_027_ACopysRequestAndItsJobAnswerAFailedFetchAlike`; the reason of a cut answer in a test there was | under 0.01 s each | none | none measurable |
| Unit, `web/` | three cases in `copy-fetch-words.spec.ts`, one in `copy-dialog.spec.ts` | 1.0 s and 0.1 s; the first reads the German texts | none | about 1 s in the job `web` |
| Web states | `copy-dialog-fetch-failed` in `copy.states.spec.ts`, English and German | about 1 s each | none | `ui-states`: about 2 s |
| Integration, `helmremote` | one step in the case R-HELM-012 of `TestR_HELM_013_ARemoteServesAnUpstreamIndex`, on the installation it has | 0.09 s | none more | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the failure is classified and worded once, and a format that fetches has the
unit case of its own sentence.

## 380. What a fetch no client paces adds (SRF-FIRSTCLIENTPACE-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_REPO_026_TheFirstClientOfASpooledFileDoesNotPaceItsFetch`, `TestR_REPO_026_AFirstClientThatLeavesHoldsNoFile`, `TestR_REPO_026_AFirstClientThatOnlyTheStoredFileAnswersWaitsForIt` | 0.01 to 0.02 s each | one file of 256 KiB each | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_025_ATransferItsOwnClientSlowedIsNoFailureOfTheUpstream` (3 cases, a clock of the test) | 0.03 s | 256 KiB per case | none measurable |
| Unit, `internal/proxy` | `TestR_STOR_019_ACutAnswerOfAnArrivingFileNamesWhyItsFetchEnded` | 0.02 s | one file of 256 KiB | none measurable |
| Unit, `internal/formathost` | `TestR_LIM_006_AFileItsReadersOwnFetchPaidForIsNotAdmittedAgain` | under 0.01 s | none | none measurable |

No client and no end-to-end case. The tests of the leader's answer there were read the arriving file now, at the same cost. With 25 formats
nothing grows: the engine knows no format.

## 381. What the Git object hash, the ended location and the covering line add (GAP-17a, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/terraform` | `TestR_TF_017_AnObjectMadeForACollisionRefusesTheCommit` (two files read from the module cache, three packs) | 0.01 s | 640 bytes and a few lines | none measurable |
| Unit, `internal/formats/terraform` | `TestR_TF_017_ALocationThatRefusesTheFetchIsAskedForOnceMore` (6 cases) | 0.01 s | one archive of a few hundred bytes | none measurable |
| Unit, `internal/formats/terraform` | five answers more in `TestR_TF_016_ARemotesZipIsCoveredByTheUpstreamsSHA256SUMS` | under 0.01 s | documents of a few hundred bytes | none measurable |
| Unit, `internal/formatdata/terraform` | `TestR_TF_016_ALostDocumentIsKnownFromAStoreThatDoesNotAnswer` (3 cases) | under 0.01 s | none | none measurable |
| Integration, `terraformremote` | one case more in `TestR_TF_017_ARemoteFetchesModulesFromEverySource`, on the installation it has | 1.1 s | one archive of a few hundred bytes | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the three rules are Terraform's own.

The hash was measured once, on an Apple M1 Ultra over 64 MiB, the most a pack may hold: `sha1cd` 73 ms, `crypto/sha1` 29 ms, `sha1cd`
without its assembly 224 ms.

## 382. What the allow-lists of a Terraform remote's source keys add (GAP-17b, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_TF_017_WhatASourceKeyMayRead` (25 cases), `TestR_TF_017_AWiderListAsksForItsKeyAgain` (8 cases) | under 0.01 s | none | none measurable |
| Unit, `internal/repository` | `TestR_TF_017_TheListsOfASourceKeyAreChecked` (10 cases) | 0.19 s, most of it two RSA keys | none | none measurable |
| Unit, `internal/tfprovider` | one case more and three rows extended in the tests there are | under 0.01 s | none | none measurable |
| Unit, `internal/proxy/upstream` | `TestR_TF_017_AKeyReadsOnlyWhatItsListNames` (16 addresses) | under 0.01 s | none | none measurable |
| Unit, `web/` | one case more and three extended in `upstream-settings.spec.ts` | a few ms each | none | none measurable |
| Integration, `terraformremote` | one case more in `TestR_TF_017_ARemoteFetchesModulesFromEverySource`, on the installation it has | 0.4 s | one archive of a few hundred bytes | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: only Terraform has source keys.

## 383. What the files of archives and the split of a stored zip add (GAP-27, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/modelcheck` | the four tests of [archive_test.go](../../internal/malware/modelcheck/archive_test.go), two cases of a failed read, two seeds of the fuzz target | 0.1 s together | archives of bytes to 20 KiB, built by the test | none measurable |
| Unit, `internal/malware/scanner` | `TestR_MAL_046_TheScannerReadsAroundTheLargeMembersOfAZip`, two malformed calls | 0.04 s | zips of about 10 KiB | none measurable |
| Unit, `internal/malware/job` | one blob more in the test of a split tar | under 0.01 s | its size alone | none measurable |

No client, no integration and no end-to-end case: which file of an archive is malicious is a function of its bytes, and the way of a verdict
to the row is tested with a tar. With 25 formats nothing grows.

What a check of an archive holds was a measurement, run once: the live heap above the one before the check.

| Check | Held at most | The chart counts |
|---|---|---|
| Without one of the two places: a tar in xz with a window of 8 MiB | 25.5 MiB | 30 MiB |
| Without one, the other archives (gzip, zstd, LZ4, zips) | 14 to 22 MiB | 30 MiB |
| With one: a tar in xz with a dictionary of 64 MiB, in it a pickle at the bound of the stack, a zip and an LZ4 file | 118.4 MiB | 160 MiB |

What it costs a worker was measured over 67,716 files of the machine, 33 GB of wheels, jars, module and Conda packages, compressed tars and
arrays: 126 MB of an archive's size a second for each check, at a load of about 50 on 20 cores. Of a file in an archive that is no model the check
decompresses 512 bytes where it can leave the rest; before that rule the same files took 2.7 times as long.

## 384. What a PyPI copy's page that was not renewed adds (SRF-PYPICOPYSIDE-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_STOR_019_ADocumentACopyCouldNotRenewSaysWhoseFailureItWas` | 0.06 s, of it 10 ms for each wait that runs out | none | none measurable |
| Unit, `internal/proxy` | `TestR_STOR_019_ADocumentAnsweredWithoutItsRenewalSaysWhy` | 0.01 s | a document of two bytes | none measurable |
| Unit, `internal/formats/pypi`, `internal/items` | three cases in `TestR_PYPI_012_ACopyOutOfARemoteWhoseUpstreamDoesNotAnswerRefusesAStalePage`; one assertion in `TestR_OCI_059_AClosureItemTheSourceCannotGiveRefusesTheVersionPerItem` | about 0.01 s | files of a few hundred bytes | none measurable |
| Unit, `web/` | three assertions in two cases of `copy-fetch-words.spec.ts` | under 0.01 s | none | none measurable |
| Integration, `pypiremote` | assertions on the answers the case of the offline remote reads already | none more | none more | none |

No client and no end-to-end case. With 25 formats nothing grows: the classification is tested once, in section 379.

## 385. What a gem's yank of one platform and the connection test's index host add (GAP-61, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rubygems` | `TestR_GEMS_012_AYankTakesAVersionOrOnePlatform` (in place of the test of the refusal), `TestR_GEMS_013_ACopyKeepsAYankedPlatform` (3 cases), the stage `index` in the test of the facts there was | 0.01 s each | four gems of 4 KB | none measurable |
| Unit, `internal/proxy/upstream` | `TestR_GEMS_018_TheTestAsksTheIndexHost` (4 cases over loopback stubs) | 0.03 s | answers of at most 70 KB, longer than the 64 KiB read | none measurable |
| Unit, `internal/packages/view`; `web/` | two rows more in a test there was; the facts and the menu of a version | under 0.01 s; 5 ms each | none | none measurable |
| Integration, `rubygemslocal` | "yank of one platform", ten requests | 0.1 s | the gems the area holds | the same in the area's shard |
| Integration, `rubygemsremote` | the connection test's case: one test more | under 0.03 s | none | the same in the area's shard |
| Renders | one state more on two screens; the seed yanks one platform | about 2 s a pass | none | the same in one leg of `ui-layout` |

No client and no end-to-end case. With 25 formats nothing grows: the yank is RubyGems' own, and a format without a stage asks nothing more.

## 386. What one caller's part of the fetch slots adds (SRF-FETCHSLOTSHARE-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_REPO_040_OneCallersFetchesHoldAPartOfTheSlots` (the slots alone, 5 cases) | 0.07 s | none | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_040_ACallerAtItsPartDelaysNoOtherCallersFile` (2 cases), `TestR_REPO_078_ACallerAtItsPartTakesNoBackgroundFetchOver` | 0.02 s, 0.01 s | two files of 256 KiB a case; one of 80 KiB | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_040_AFileThatLiesInTheSpoolIsWrittenToItsClientWithoutASlot` (2 cases) | 0.01 s | two files of 80 KiB a case | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_040_AQueryRefusedForItsCallersPartIsNoAnswerForAnother`; one case more each in the tests of R-LIM-022 and of a document refused for a share | under 0.01 s | none | none measurable |
| Unit, `internal/config`, `internal/formathost` | the setting's default and bounds; whose part a query counts on | under 0.01 s | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the engine knows no format.

## 387. What the long advisory records and the lost worker of a sync add (GAP-29, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V]; the unit rows with the race detector and the
coverage of `make test`, whose counters are what a reader that looks at every byte pays for.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/vuln/osv` | seven tests of `DecodeStream`: what it keeps against `Decode` of the same record, its bounds, its refusals | 3 s (0.1 s without the counters) | records of 40 to 400 KiB and one of 2.5 MiB, whose size is what is refused, built in memory | about 3 s of one package in the unit job |
| Unit, `internal/vuln/sync` | a long record in the archive and fetched, one without some of its versions, one that breaks off; which ecosystem a lost run's failure belongs to | 0.7 s | one record of 100 KB, 22 of 20 KB, built in memory | under 1 s |
| Unit, `internal/jobs` | `TestR_ARCH_016_TheReaperTellsTheKindOfAJobItEndedFailed` | under 0.01 s | none | none measurable |
| Integration, `vulnsync` | `TestR_VULN_004_ARunWhoseWorkerDiedRecordsAFailure`; the tests of the record size there were now assert that the long record is applied | 3.2 s | two job rows | 3 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the reader and the hook know no format.

## 388. What NuGet's and pub's narrowed answers add (GAP-19, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/nuget`, `internal/formats/pub`, `internal/formathost` | `TestR_NUGET_023_APageLeavesOutTheInternalNames`, `TestR_PUB_020_AWithdrawalDatesTheAdvisoriesOnlyBesideOthers`, `TestR_NUGET_023_TheInternalNamesAreAnsweredWhileTheScanningIsOff` | under 0.01 s each | none | none measurable |
| Integration, `nuget` | `TestR_NUGET_010_AHiddenVersionDecidesNeitherThePlaceNorTheID`, on an installation of its own | 3.4 s to 10 s (four runs under changing load) | nine packages of a few hundred bytes | the same in the area's shard |
| Integration, `nuget` | one push and four reads more in `TestR_NUGET_023_TheUpstreamsVulnerabilityInformationThroughARemoteAndAVirtual`, on its installation | the test takes 1 s | one package of a few hundred bytes | none measurable |
| Integration, `publocal` | one withdrawn record more in `TestR_PUB_020_To_R_PUB_022_AdvisoriesAndAnEndpointOfALocal` | none measurable | one row | none |

No client and no end-to-end case. With 25 formats nothing grows: the rule of the internal names and the date of a withdrawal are the
host's, and a format that uses one has its own unit case.

## 389. What the next request of a client that was cut adds (SRF-CUTREJOIN-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it, with the race detector [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_REPO_041_ACutClientsNextRequestFetchesAnew` (2 cases) | 0.16 s | two transfers of 256 KiB, one more in the second case | about 0.2 s in the job "unit tests" |

No client and no end-to-end case. With 25 formats nothing grows: the engine knows no format.

## 390. What a scanner's full disk and one scanner's refusal add (GAP-16, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/clamd` | `TestR_MAL_007_ATemporaryFileClamdCannotWriteIsItsDisk` | 0.5 s, the wait for a refusal of the last bytes | streams of up to 192 KiB of zeros | none measurable |
| Unit, `internal/malware/scanner` | `TestR_MAL_005_AFullDiskOfTheScannerIsNoFailedScan` | 0.7 s, for the same wait | the same | none measurable |
| Unit, `internal/malware/job` | `TestR_MAL_010_OneScannersRefusalPutsNoSetBack`; one row more in the table of `TestR_MAL_038_AFailingReplicaRestsAndItsCallGoesElsewhere` | 0.01 s | none | none measurable |
| Unit, `internal/malware/database`, `internal/app` | `TestR_MAL_010_ARefusalOfOneScannerIsTold`, a case of the loader's test, `TestR_MAL_010_AnotherScannerThatCanScan` | under 0.01 s | containers of a few hundred bytes | none measurable |
| Unit, `web/` | assertions in two cases of the specs of the settings page and the scanners' table | under 0.01 s | none | none measurable |

No integration, no client and no end-to-end case. With 25 formats nothing grows: a call says nothing of a format. What the pinned ClamAV
1.5.5 answers on a full volume was a measurement, run once on volumes of 40 MiB: its texts are in `clamd.go`, and `Client.Room` told the
full, the small and the freed volume apart in under 0.4 s each.

## 391. What a RubyGems virtual that follows its members at once adds (GAP-59, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rubygems` | `TestR_GEMS_019_ANameIsServedFromTheMemberItsBuildChose`, `TestR_GEMS_019_ABuildKeepsTheMemberOfEachName`, `TestR_GEMS_020_AFirstBuildFetchesARemoteMembersVersions`, `TestR_GEMS_020_AChangeOfANestedVirtualIsAnotherState` | under 0.01 s each | rows and documents of a few hundred bytes in memory | none measurable |
| Unit, `internal/formatdata/rubygems` | `TestR_GEMS_020_AReadsBuildKeepsTheInterval`, `TestR_GEMS_020_ARefusedCopyAsksForNoBuild` | under 0.01 s each | none | none measurable |
| Integration, `rubygemsvirtual` | three subtests more in the one installation of the area: a new virtual repository built without a request (0.4 s), each change built without a request (0.8 s), a read keeps the interval and a push does not (0.7 s); the yank of one platform in the subtest of the yank (0.7 s) | 2.6 s | five more gems of 4 KB | the same in the area's shard |

No client and no new end-to-end case. With 25 formats nothing grows: the job, its table and its hooks are the format's own.

## 392. What the image's block, the analyser's version and the releases of Debian suites add (GAP-30, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/files`, `internal/formats/oci` | `TestR_VULN_015_ABlockedImagesManifestIsRefusedOnFiles`, `TestR_VULN_015_TheManifestPathsNameTheirImage` | under 0.01 s each | none | none measurable |
| Unit, `cmd/quader-grype`, `internal/vuln/imagescan`, `internal/scanreport` | `TestR_VULN_057_TheProgramNamesTheLibrariesItWasLinkedWith`, `TestR_VULN_057_AnotherAnalysisHasAnotherRevision`; cases more in tests there were | under 0.01 s each | none | none measurable |
| Unit, `internal/api/v1` | `TestR_VULN_056_ADebianVersionNamesTheReleasesOfItsSuites`; steps more in the index state's test | under 0.01 s | none | none measurable |
| Unit, `web/` | `repository-upstream-index.spec.ts` (4 cases), one case each in `repository-detail.spec.ts` and `version-metadata.spec.ts` | 0.2 s, 0.4 s, under 0.01 s | none | about 1 s in the job `web` |
| Integration, `vulnimage` | three requests more in `TestR_VULN_015_ABlockedImageIsRefusedInTheRegistrysShape` | the test takes 2.1 s | the image there was | none measurable |
| Integration, `debremote` | `TestR_DEB_014_ARemoteNamesTheSuitesItHoldsWithTheirReleases`; two steps more in the case R-DEB-037 (the version's releases, the Bastion's fingerprint of the package) | 1.0 s | suites of a few hundred bytes from the stub archive | the same in the area's shard |
| Renders | the screens `repository-settings-deb-remote-index` (two states) and `package-version-deb-releases` | 13 s together (3 s and 10 s), English; the same in the German pass | answered in the browser; the package the seed has | about 13 s in the legs of `ui-layout`, both colour schemes and three widths included |

No client and no end-to-end case. With 25 formats nothing grows: the block is decided once on a manifest's digest, and only a Debian suite
names a release.

## 393. What the shared limits add (GAP-46, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/limits` | `TestR_LIM_024_OneSubjectsTransfersHoldAtMostHalfOfAnEndpointsRequestSlots` (its wait runs on a test clock) | under 0.01 s | none | none measurable |
| Unit, `internal/formats/catalog`, `internal/formats/oci` | two refusals more in the registration's table, one member more in the presets' | under 0.01 s | none | none measurable |
| Unit, `internal/repository` | `TestR_LIM_015_TheCeilingARemoteStartsWith` (eight documents) | under 0.01 s | none | none measurable |
| Integration, `upstream` | the case `R-LIM-015` of `TestR_REPO_073_TheOperationsOfTheWellKnownRepositories`: the starting ceiling through the API and two runs of the migration, on the test's own database and replicas | 1.4 s | rows only | the leg of the set `upstream` 1.4 s |

No client and no end-to-end case. With 25 formats nothing grows: the limits know no format.

## 394. What a remote's file of unknown length adds (SRF-STAGEDNOLENGTH-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_STOR_118_TheRoomOfAFillGrowsWithinTheThreeBounds` (the bound alone) | under 0.01 s | none | none measurable |
| Unit, `internal/proxy` | `TestR_STOR_118_AFillOfUnknownLengthReservesWhatArrives`, `…AFillOfUnknownLengthAboveTheShareIsRemembered` | 0.01 s each | bodies of a few bytes | none measurable |
| Unit, `internal/uploads` | `TestR_STOR_118_AFillOfUnknownLengthAsksForRoomPartByPart` | 0.05 s | bodies of up to 48 bytes, parts of 16 | none measurable |

No client, no integration and no end-to-end case. With 25 formats nothing grows: the engine knows no format.

## 395. What a lookup that passes over a failed level adds (GAP-44, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/remotecuration/catalogue`, `internal/api/v1` | `TestR_CUR_007_ALookupPassesOverALevelWhoseReadFailedLately`, `TestR_CUR_007_AMissNamesTheLevelsItPassedOver` | under 10 ms each | a fake format of three levels | none measurable |
| Unit, `internal/remotecuration/queue` | assertions in `TestR_CUR_011_AReadOfTheIndexThatFailedAnswersTheNextStartForAnHour` | none more | rows in memory | none measurable |
| Unit, `web/` | two cases more in `remote-upstream.spec.ts` (a lookup past a failed level, a root read by its path), one rewritten | 0.13 s, 0.05 s and 0.08 s | canned answers | none measurable |
| Integration, `rpmremote` | one lookup more in the subtest R-CUR-007 | milliseconds | the stub's index, under 2 KB | none measurable |
| Renders | one picture more of each of the screens `repository-rpm-upstream-roots` and `repository-apk-upstream-directories` | about 1 s each | canned answers | none: the renders run in the lander's gate |

No client and no end-to-end case. With 25 formats nothing grows: the rule is the engine's, and a format adds its levels to kit check 22.

## 396. What a replica that protects itself adds (GAP-45, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/httpserver` | two cases of `TestR_ARCH_005_TheClientListenerCapsItsConnections`, one of `TestMemoryGuard` with a fake clock and heap | 0.01 s | five connections on the loopback | none measurable |
| Unit, `internal/app` | `TestR_OPS_001_AReplicaWhoseHeapGateStaysClosedOnRetainedMemoryIsNotLive`, with a fake clock and heap; the cap of a replica with a memory limit in `TestEndpointsOnOneReplica` | under 0.01 s | none | none measurable |
| Unit, `internal/bastion/server` | a second Bastion in the test of its connection cap | 0.02 s | none | none measurable |

No integration, client or end-to-end case. With 25 formats nothing grows: no format has a part in it.

## 397. What the kept zip directories, the list of versions and the paced mirror pass add (GAP-62, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted`, `internal/formats/vsx`, `internal/formatdata/vsx` | six cases of the kept directory: the ranged reads of a second member, the checksum, the bounds, the page | 0.03 s | archives built in the test, a few KB | none measurable |
| Unit, `internal/formats/vsx`, `internal/formats/all` | the list of versions over rows, its cases in the kit and the route tables | under 0.01 s | rows in memory | none measurable |
| Unit, `internal/mirror`, `internal/mirror/quota`, `internal/proxy`, `internal/proxy/upstream`, `test/stubkit` | ten cases of the pacing at a fixed clock and of the headers | 0.01 s | none; one document of two bytes | none measurable |
| Integration, `mirror` | `TestR_REPO_054_APassWaitsUntilALimitThatIsAlmostUsedUpIsRenewed`; a row of the fenced writes | 4.8 s, 3 of them the wait | 10 tarballs of a few hundred bytes | 5 s in the leg `integration` |
| Integration, `vsxremote`, `vsxlocal` | three lists of versions and two refused requests in cases that stood | under 0.1 s | none more | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the pacing and the kept directory are tested once.

## 398. What a crate's literal version and a RustSec record's licence add (GAP-77, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cargo` | `TestR_CARGO_025_ALiteralNamesAVersionWithItsBuildMetadata` (3 cases) | under 0.01 s | two crates of a few hundred bytes | none measurable |
| Unit, `internal/vuln/advisory`, `internal/vuln/osv` | `TestR_VULN_003_ARustSecRecordNamesItsOwnLicense`, `TestR_VULN_006_TheLicenseOfARustSecRecordIsKept` | under 0.01 s each | records of about 100 bytes | none measurable |
| Integration, `vulnapi` | one record written and read three times more in `TestR_VULN_020_Advisory`, on its installation | under 0.1 s | one row | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the licence is one source's, and a format that names versions in a form of
its own has its own unit case.

## 399. What the record of who obtains a file through a link adds (GAP-34, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/files` | `TestR_STOR_015_ADeployByChecksumIsADownloadOfItsSource` (seven cases) | under 0.01 s | rows in memory | none measurable |
| Unit, `internal/bastion/engine` | `TestR_BAS_139_AnEntryThatEndsItsCreatorsAccessDropsAKeptLinkAnswer`, in place of the test that held the opposite | under 0.01 s | one file of 4 bytes | none measurable |
| Unit, `internal/bastion/iface`, `internal/api/bastionmark` | eight values more in the tests of the subject header, one link more in the marking's | none more | none | none measurable |
| Integration, `files` | the downloads and the count of the source in the subtest of the explicit deploy by checksum | milliseconds | the 12 bytes it had | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: a link and a deploy by checksum are the same for every format.

## 400. What the marker of a running Bastion replica and the numbered usage reports add (GAP-5, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/downloads` | the five cases of `runs_test.go` (R-BAS-140), a moved clock | up to 0.01 s each | rows in memory | none measurable |
| Unit, `internal/bastion/cache` | `TestR_BAS_140_TheMarkerOfARunningReplicaIsRenewedListedAndRemoved`, a marker more in the test of the sealed names | under 0.01 s | empty files | none measurable |
| Unit, `internal/bastion/downloads`, `iface`, `bastionmain` | the tests of the usage's parts rewritten for numbered reports, one of `internal/bastion/usage` gone | none more | rows in memory | none measurable |
| Integration, `bastionreg` | three resends and two new reports in `TestR_LIM_045_ABatchsUsageAndStateAreStored` | five more statements of its 1.6 s [derived] | rows only | none measurable |
| Integration, `bastioncache` | the marker written, listed and removed in the test of two replicas on one bucket | a few requests of its 0.4 s [derived] | empty objects | none measurable |

No client and no end-to-end case. An answer lost between the two in process was measured in the area `bastion` and left out: 6 s for what
the reporter's unit test and `bastionreg` show. With 25 formats nothing grows: neither the marker nor the usage report knows a format.

## 401. What the users of a Helm chart in an OCI repository add (GAP-68, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/oci` | `TestR_API_086_AChartsDependenciesAreThoseInThisInstallation`, `TestR_API_086_TheImageNameAChartsAddressLeadsTo` | under 0.01 s each | the 600-byte config `helm push` wrote for a chart; strings | none measurable |
| Unit, `internal/formats/oci` | `TestR_API_086_ATagsCommitSettlesWhatItsVersionDependsOn`; 14 cases of a range in the kit's run; one assertion in the copy's test | under 0.01 s | manifests of a few hundred bytes in memory | none measurable |
| Unit, `internal/app` | `TestR_API_086_TheRegistryAddressesOfTheInstallation` | under 0.01 s | strings | none measurable |
| Unit, `web/` | one case in `package-version.spec.ts` | not measured: written without the web's packages installed | canned answers | none measurable |
| Integration, `oci` | `usedByOfCharts` in `TestR_OCI_042_AChartsPageShowsItsFactsReadmeAndValues`, on the stack that test starts: six pushes, three reads, one job more of the worker's run | 1.0 s | six charts of about 600 bytes | 1 s in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: only a chart in an OCI repository names its dependency by an address.

## 402. What Conan's revisions in bounds add (GAP-58, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/cleanup` | the four tests of `revisions_test.go` | under 0.01 s together | rows in memory | none measurable |
| Unit, `internal/formats/conan`, `internal/files` | `TestR_CONAN_014_ARepeatedFileIsAnArrival`, `TestR_CONAN_015_ACopyOutOfARemoteTakesWhatTheUpstreamLists`, `TestR_STOR_019_ACopyReadsTheUpstreamsListFirst` | under 0.01 s each | files of a few hundred bytes in memory | none measurable |
| Unit, `web/` | two cases in `cleanup.spec.ts`, assertions in `cleanup-model.spec.ts` | about 0.1 s | canned answers | none measurable |
| Integration, `conanlocal` | the subtest of the sweep; the subtest of the cleanup rule | 0.8 s; 1.3 s | revisions of a few hundred bytes | about 2 s in `integration` |
| Integration, `conanremote` | more assertions in the copy's subtest | milliseconds | one file of 11 bytes more | none measurable |
| Renders | the screens `cleanup-rule-conan` and `cleanup-editor-conan`, one rule more in the seed | 3 s and 4 s | two marked revisions the seed has | that time in one leg of `ui-layout` |

No client and no end-to-end case. With 25 formats nothing grows: only Conan's versions have revisions.

## 403. What the reads through a virtual repository add to kit check 21 (GAP-63, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Kit, every format | Check 21 serves each content case, `Remote` document and `Planned` read once more through a virtual repository over the host it has seeded already | 0.16 s over all 25 formats, the least of three runs each: apk 83 ms, Debian 14 ms, hex 14 ms, every other under 10 ms. Race build 1.0 s: Debian 0.23 s, apk 0.15 s, vsx 0.11 s, every other under 0.1 s | the fixture's own packages, bytes to a few kilobytes | the unit job: about 1 s of CPU, spread over the formats' packages |
| Unit, `testformat` | seven cases more in `TestR_BAS_086_KitCheck21` | 0.1 s | bytes | none measurable |
| Unit, `internal/formats/apk`, `internal/formats/nuget` | four `TestR_APK_019_…` cases of a caller whose grants name packages, `TestR_NUGET_022_AMembersRefusalIsAMissThroughAVirtualRepository` | under 0.1 s, but for the RSA key the first apk test of a run makes | two packages of about 600 bytes, no file | none measurable |
| Integration, `nuget` | five requests more in `TestR_NUGET_022_ARemoteAsksItsSymbolServerAndAVirtualRepositoryItsMembers` | not measured apart; the whole test 5.2 s | the 8 KB of its symbol package | under a second (estimated) |
| Integration, `apkvirtual` | one subtest of nine requests in `TestR_APK_018_R_APK_019_AVirtualRepositoryMergesSignsAndServesItsMembers` | 0.3 s | the packages it holds already | under a second |

No client and no end-to-end case. A format to come adds its own cases once more, 6 ms on average (40 ms in the race build), and at most one read of `Planned` per route its
cases do not serve through a virtual repository.

## 404. What the refusal of a rejected credential during an outage adds (SRF-GRACEINVALID-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | `TestR_BAS_027_ARejectedCredentialKeepsItsRefusalAtTheRegistrysSignInWhileTheMainInstallationIsUnreachable` (three routes) | 0.02 s with the race detector | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the routes are the registry root's, whatever the format.

## 405. What asking for a document's other forms adds to the format kit (SRF-BASKIT-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Kit, each format's conformance test | check 12: six requests more per compared case, seven or eight for npm and PyPI, on the Host the case was seeded on | npm's check 12 from 0.008 s to 0.011 s; NuGet's and PyPI's stay under 0.002 s | none more | none measurable |
| Unit, `testformat` | `TestR_BAS_013_ADocumentNamesTheHeaderItChoosesItsFormBy` (seven cases) | 0.06 s | bytes | none measurable |
| Unit, `formattest` | `TestR_BAS_013_EveryForwardedHeaderIsVariedAskedWithOrListed` | under 0.01 s | none | none measurable |

No client and no end-to-end case. A format adds the milliseconds of its own cases and nothing to another format's.

## 406. What the share of one Bastion's catalogue reads adds (SRF-CATSLOW-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/httpserver` | `TestR_ARCH_005_TheChargesOfOneHolderAreAShareOfTheGuard` (four cases) | 0.05 s, 0.04 of them two shortened waits | numbers only | none measurable |
| Unit, `internal/api/v1` | `TestR_BAS_101_ACatalogueReadIsChargedInItsRegistrationsName` (ten cases, in place of a test with six) | 0.12 s | documents of ten bytes | none measurable |
| Unit, `internal/workmem` | `TestR_ARCH_005_AChargeMayNameItsHolder` | under 0.01 s | numbers only | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the catalogue's reads know no format.

## 407. What the check times and the bounded documentation index of a Bastion add (BASTION-CATALOGUE, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastionmain/catalogue` | `TestR_BAS_105_ANewerCheckForVulnerabilitiesMovesTheVersionsState`, `TestR_BAS_105_ARunThatWaitsEndsTheStatesOfNewerChecks` | 0.1 s together | bytes | none measurable |
| Unit, `internal/app` | `TestR_BAS_104_TheBuildersReadsAreComputedNow`, `TestR_BAS_105_TheBuilderKnowsTheEcosystemsOfAFormat` | 0.01 s | none | none measurable |
| Unit, `internal/bastion/catalogue` | `TestR_BAS_125_TheIndexStaysBelowItsBound` | 0.2 s | 421 entries of a few words | none measurable |
| Chart, `make chart-test` | one case more for `QuaderBastionDocsIndexCut` | none measurable | none | none measurable |
| Integration, area `bastion` | one step in `TestR_BAS_109_TheBastionMirrorsTheCatalogueAndServesOnWhileTheLinkIsCut`: a later sync moves the time of a version's check | 1.0 s | none more | `integration` about 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the time of a check and the index know no format.

## 408. What the facts a Cargo and a Composer remote read at the fill add (GAP-75, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cargo` | `TestR_CARGO_015_AFillReadsTheCratesCargoTomlAndItsReadme`, `TestR_CARGO_023_ACratesReadmeIsTheFileItsManifestNames` | 0.01 s together | `.crate` files of about 500 bytes, one README of 64 KiB that packs to a few hundred | none measurable |
| Unit, `internal/formats/composer` | `TestR_COMPOSER_025_AFillReadsTheArchivesReadme`, `TestR_COMPOSER_016_ASecondReadOfAnEarlierArchiveKeepsTheRow` | under 0.01 s each | zips of a few hundred bytes | none measurable |
| Kit, check 39 | the second read of a marked file, now for Cargo and Composer too | under 0.01 s each | the kit's own packages | none measurable |
| Integration, `cargoremote` | one subtest: a fetched crate's page, README and search | 0.5 s | a `.crate` of 400 bytes | 0.5 s in the area's shard |
| Integration, `composerremote` | two assertions in the promotion's subtest | milliseconds | a README of 26 bytes in an archive the area has | none measurable |

No client and no end-to-end case. That the page shows the README of an archive above 16 MiB was run once with 17 MiB (1.3 s) and is no
test: the page reads the row, whatever the archive's size. With 25 formats nothing grows.

## 409. What the deadline of the shared tar reader adds (SRF-READERDEADLINE-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_ATarReadEndsWithItsContextInEveryCompression` | under 0.01 s | five archives of under 2 KiB | none measurable |
| Unit, `internal/formats/conda/condapkg` | `TestR_CONDA_004_AReadPastItsDeadlineIsRefusedWithTheTime` (its clock is a test's own) | 0.01 s | files of at most 1,071 bytes | none measurable |

No client, no integration and no end-to-end case. With 25 formats nothing grows: the rule is the shared reader's.

## 410. What the rollback floors of a Debian remote add (GAP-2, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/deb`, `internal/formatdata/deb` | `TestR_DEB_019_AReleaseOlderThanTheFloorIsRefusedWhereNoneIsStored`, `TestR_DEB_019_AReleaseRefusedAsOlderIsNamedToThePassAndTheBuild` | under 0.01 s each | releases of up to 200 bytes in memory | none measurable |
| Integration, `postgres` | one subtest in `TestDebMigrations` | 0.2 s | rows | none measurable |
| Integration, `debremote` | three requests more in `TestR_BAK_008_ARestoreWithoutRemoteCachesDeletesTheRowsOfADebianRemote` | not measured apart; the whole test 4.3 s | the stub's release of 6.5 KB | under a second (estimated) |
| Integration, `debvirtual` | one build more in `TestR_DEB_025_AReleaseOlderThanTheRecordedDateIsNotMerged` | 1.4 s; the whole test 21.7 s | the stub's release of 6.5 KB | about 1.5 s |
| Unit, `web/`; renders | one assertion in `repository-index-state.spec.ts`; one suite more in the screen `repository-settings-deb-virtual` | none measurable | canned answers | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: only a Debian remote has a floor.

## 411. What the bound of a configuration change's shadowing check adds (SRF-MEMBERPROBEWAIT-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/virtual` | `TestR_REPO_048_TheAskingOfAConfigurationChangeEndsAtItsBound`, `TestR_REPO_048_AReadIndexAnswersEveryNameOfAConfigurationChange` (test clocks) | under 0.01 s each | 120 names in memory | none measurable |
| Unit, `internal/repository`, `internal/formathost` | `TestR_REPO_048_OneBoundForTheAskingOfAConfigurationChange`, `TestR_REPO_048_TheRefusalCountsTheNamesNoRemoteAnsweredInTime`, one subtest more of the wait for an unread index (test clocks) | under 0.01 s each | none | none measurable |
| Unit, `web/` | one case more in `shadowing-dialog.spec.ts` | the file of six cases: 0.19 s | canned answers | none measurable |
| Dialog states, `web/` | one state more, `shadowing-dialog-late` | 1.5 s, in English and in German | eight names | about 3 s in the job `ui-layout-fixtures` |
| Integration, `virtual` | `TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent`: a replica of its own with a handler's bound of 10 s, and two waits of 5 s, half of that bound | about 16 s, the start of the replica included | two charts of about 200 bytes | the same in the area's shard |
| Integration, `proxy` | one subtest more of `TestProbe` | 0.06 s | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the check knows a format only by whether it has a package document.

## 412. What the second counter of a repository adds (SRF-GEMSBUILDTRIGGER-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository`, `internal/meta/postgres`, `internal/app` | `TestR_REPO_011_OnlyTheDescriptionAndTheNotesChangeNothingServed`, `TestR_REPO_011_EveryStatementThatRaisesTheVersionRaisesTheServingVersion`, `TestR_DEB_026_R_RPM_021_AVirtualsStateFollowsWhatIsServed` | under 0.01 s each | none | none measurable |
| Unit, `internal/formats/rubygems`, `internal/formats/conda` | `TestR_GEMS_020_ABuildFollowsWhatTheRepositoriesServe`, `TestR_CONDA_018_ARequestAsksForABuildOnceWhatIsServedChanged` | under 0.01 s and 0.3 s | a few names in memory | none measurable |
| Integration, `debvirtual`, `rpmvirtual`, `rubygemsvirtual` | `TestR_DEB_026_OnlyAChangeOfWhatIsServedStartsABuild` and the two of its name for RPM and RubyGems: job rows of a replica that runs no job | 2.5 s each, nearly all of it the stack's start | three repositories, no package, no upstream | about 2.5 s in each area's shard |

No client and no end-to-end case. With 25 formats a format whose virtual index a job builds adds one such case; the rule itself is tested
once.

## 413. What the expiry of a trust anchor's set adds (SRF-ANCHOREXPIRY-1, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Web unit, `anchor-expiry.spec.ts` | nine sets of members, the sentences, the table with one anchor of each state (with axe) | 0.26 s together | dates in memory | 0.3 s in the job `web` |
| Renders | three states in two walks that exist (`anchors-expired`, `anchor-expiry-tip`, `expired`), at 1,440 and 390 px | about 2 s for the administrator's list and 3 s per kind of user of the project's (German pass, one run before and one after) | answered in the browser | about 11 s, spread over the legs that render the two screens |

No new pair of screen and user, no server test. With 25 formats nothing grows.

## 414. What the facts of a role's archive add (GAP-100, 2026-12-26)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/ansible/docgen` | `rolearchive_test.go` (`TestR_ANS_056_…`, two tests, and `TestR_ANS_052_TheTextOfExpandedArgumentSpecsIsBounded`) | 0.02 s together | archives' files of bytes; the bounds with up to 1 MiB in memory | none measurable |
| Unit, `internal/api/v1`, `internal/bastion/catalogue` | `TestR_ANS_056_ARolesDocumentationHasTheNameOfTheRole`, `TestR_ANS_056_ARoleOfItsOwnIsNoHitOfTheDocumentationSearch` | 0.03 s | structs | none measurable |
| Unit, `web` | three cases of `ansible-role.spec.ts` | 0.26 s together | one version | none measurable |
| Integration, `ansibleremote` | `TestR_ANS_056_ARolesPageShowsWhatItsArchiveNames` | 5.8 s, starting the instance included | two archives of about 1 KiB | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the row is Ansible's own. The renders gain one key,
`package-version-ansible-role-doc`, since none showed the entry points of a role of its own.

## 415. What the order of a buffer's flushes adds (2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/items` | `TestR_STOR_015_R_REPO_012_AFlushWaitsForTheBatchTheLoopWrites`: both buffers over a transaction the test holds | 0.01 s | two counts in memory | none measurable |
| Unit, `internal/app` | `TestR_STOR_015_AStopKeepsTheBatchTheLoopWritesOrSaysWhatIsLost`: the shutdown's order, on the test's own clock | under 0.01 s | one count in memory | none measurable |

No integration and no end-to-end case. With 25 formats nothing grows: both buffers know no format.

## 416. What the case of a block the evaluation sets adds to the Bastion's area (GAP-8, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `bastion` | `TestR_BAS_015_AVersionAnAdvisoryMarksMaliciousIsRefusedWithinTheFeedsBound` | 7.7 s, of them 0.9 s from the block to the refusal at both replicas | the world's packages of a few hundred bytes, one advisory of three rows | about 8 s on the shard of the area |

No client and no end-to-end case. With 25 formats nothing grows: the block, the feed and the refusal are the same for every format, so npm shows them once.

## 417. What the judged end date, the compared trust root, the bound of a project's anchors and npm's validator add (GAP-28, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/anchors` | `TestR_SIG_015_AnOwnRootDoesNotContradictThePublicTimestampAuthority` (ten cases) | 0.01 s | certificates the test makes, a few kilobytes | none measurable |
| Unit, `internal/signatures`, `internal/signatures/gate`, `internal/signatures/scheme/notation` | six more cases in the tables of the badge and of the gate, one more signature read back | under 0.01 s | none; one signature the test makes | none measurable |
| Unit, `internal/formats/npm` | `TestR_SIG_050_ADocumentsValidatorNamesTheIdentitiesItsStatementRead` | 0.05 s | a document of a few hundred bytes | none measurable |
| Integration, area `signatures` | `TestR_SIG_015_AnOwnRootIsComparedWithThePublicRootInUse`; a subtest of `TestR_SIG_064_TheGateAtTheServePointOfFiles` for the end date; 32 anchors in `TestR_SIG_019_ProjectAnchorsApplyInTheirProjectOnly` | 1.6 s; 0.06 s; inside that test's 3.1 s | rows and generated certificates | about 2 s of the shard that runs the area |
| Integration, areas `ansiblelocal` and `signing` | two reads more in a test each has | milliseconds | none more | none measurable |
| Web unit | two cases in `signatures.spec.ts` | under 0.1 s | none | none measurable |
| Renders | the state `expired` of `package-version-signatures-oci` | 6 pictures in English and 6 in German | the profile's answer changed in the browser | a few seconds of one leg of `ui-layout` |

No client and no end-to-end case. With 25 formats nothing grows: the end date, the roots and the anchors know no format, and the validator is
npm's own.

## 418. What a save that waits for its repository adds (SRF-REPOSAVELOCK-1, 2026-12-27)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `repository` | `TestR_REPO_011_AChangeThatCannotTakeItsRepositoryInTimeSaysSo` (four cases: the wait and its end, and the bound of a save, a delete and a virtual repository's save, 500 ms each) | 2.1 s | a few rows, no payload | about 2 s in the `integration` job |
| Unit, `internal/repository` | `TestR_REPO_011_OnlyALockWaitThatRanOutIsRepositoryBusy` | under 0.01 s | none | none measurable |
| Unit, `web/` | one case more in `problem-messages.spec.ts` | under 0.01 s | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the lock is the repository's, whatever its format.

## 419. What telling the wait for a key's row from the operation's own adds (2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `api` | one subtest of `TestIdempotentCreate`, on the replicas it has: a create that waits for a lock, without and with a key | 0.24 s, 0.2 of them two lock waits of 100 ms | one row | about 0.3 s in `integration` |

No client and no end-to-end case. With 25 formats nothing grows: the key's layer knows no format.

## 420. What an RPM remote's folders, its keyless setup and a folder of the connection test add (GAP-31, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm` | `TestR_RPM_017_ARefusalEndsWithTheStateTheRemoteHolds`, `TestR_RPM_017_ARevisionIsATimeOrAName`; two setups more in `TestR_RPM_025_TheSnippetsOfEveryClassAndPreset` | 0.10 s with the race detector, the rest under 0.01 s | two keys and three signed `repomd.xml` of under 1 KiB; two goldens | none measurable |
| Unit, `internal/api/v1` | `TestR_RPM_025_ARemotesSetupSaysWhatItsMetadataRestsOn`, one repository more in `TestR_API_090_OnlyARepositoryWithAnIndexOfItsOwnHasAState` | under 0.01 s each | none | none measurable |
| Unit, `internal/repository`, `internal/formats/catalog` | the path of a format that probes in folders, the refused catalog entry | under 0.01 s | none | none measurable |
| Web unit | two cases more in `repository-upstream-index.spec.ts`, `repository-create.spec.ts` | under 0.2 s | none | none measurable |
| Integration, `rpmremote` | the state's rows, the refusal, the setup's comment and the folder's test inside the two tests there | the area takes 12 s as before | none more | none measurable |

No client and no end-to-end case. Another format adds nothing here: the offer of a folder is one fact of the catalog, and only a format whose
remotes name what they hold has rows.

## 421. What a badge read on its own endpoint adds (GAP-40, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `endpoints` | `TestR_API_087_ABadgeIsReadOnTheEndpointItNames`: two endpoints, the job's run | 6 s, 5 of them the environment and the replica | three npm packages of about 150 bytes | `integration` 6 s |
| Integration, `bastionreg` | one subtest of `TestR_BAS_134_TheDistributionIsStoredAndNarrowsInOneTransaction` | 0.02 s | none | none measurable |
| Unit, `internal/api/v1` | `TestR_BAS_134_AWellKnownRepositorysBastionsAreTheDocuments` | under 0.01 s | none | none measurable |
| Vitest | one Bastion more in the cases of the badge's snippet and panel | under 0.1 s | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the address and its key know no format.

## 422. What the screens of an apk repository add (GAP-78, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk` | `TestR_APK_021_TheLinesNameTheDirectoriesOfTheRepository`, `TestR_APK_022_AVersionNamesTheFactsOfEachFileThatDiffers`, `TestR_APK_015_ANoarchPackageIsRecordedUnderAnArchitecture` | 0.08 s, nearly all of it the four fills of the third | strings, two rows, packages of about 600 bytes | none measurable |
| Unit, `internal/api/v1` | `TestR_APK_021_ASetupNamesTheDirectoriesOfReadableMembersOnly` | under 0.01 s | none | none measurable |
| Unit, `web/` | `apk-facts.spec.ts`, three cases | 0.02 s | objects of two and three files | none measurable |
| Integration, `apklocal` | one subtest of three requests, more assertions in the version page's | 0.08 s | one package of about 600 bytes | none measurable |
| Integration, `apkvirtual` | one subtest of three requests | 0.12 s | one package of about 600 bytes, one token | none measurable |

No client and no end-to-end case, no render more. With 25 formats nothing grows: a format whose setup names no directory reads no unit.

## 423. What a document kept with its signature and the Erlang error shape add (GAP-57, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | three `TestR_BAS_023_…` tests of a pair (two readers, nine cases each; five states of the cache; eight clients at once), `TestR_HEX_026_TheBastionAnswersBelowAPIInErlangTerms` | 0.3 s | two documents of 20 bytes | the unit job: about 1 s in the race build |
| Unit, `internal/errs`, `internal/bastion/iface`, `internal/formats/catalog`, `internal/formats/hex` | the reader of the shape, the format table's and the catalog's pairs, the main installation's refusal | 0.07 s together | bytes | none measurable |
| Unit, `testformat`; kit, every format | one defect more in `TestR_BAS_058_KitCheck19`; the duty compares names with the routes' examples | 0.02 s; under a millisecond a format | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: a format that pairs documents declares two names, and the engine's tests know one pair.

## 424. What the rule on requests Quader ended itself adds (SRF-CANCELCAUSECIRCUIT-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | `TestR_REPO_029_ARequestItsCallerEndedCountsTowardNoCircuit`: a query and a probe, three ways a caller ends each, and three cases of a silent upstream that count, on a loopback stub | 0.2 s | none | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_029_WhoEndedARequestIsAskedInOnePlace` (a table) | 0.01 s | none | none measurable |
| Integration, `proxy` | `TestProbe`: one subtest changed, one more, in which a remote waits its own 200 ms for two silent answers | 0.6 s together, 0.5 s of it the new one | one tarball of bytes | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: the rule is the engine's and knows no format.

## 425. What the names a confirmation covers add (SRF-SHADOWTOKENRETRY-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `shadow_confirmation_test.go`, five tests | 0.25 s together, nearly all of it the bound of the length | 50,000 short names in memory | none measurable |
| Unit, `internal/tfprovider` | three rows more in two tests | none measurable | none | none measurable |
| Integration, `virtual` | one case more in `TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent`, on its replica: two waits of 5 s, beside those of the case of section 411 | 10 s, at the same time as that case | two npm packages of about 200 bytes | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the confirmation knows names, no format.

## 426. What one flush at a time in every buffer and the limits' loops through a drain add (2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/flushslot` | `TestR_ARCH_032_TheSlotIsHeldByOneFlushAtATime` | under 0.01 s | none | none measurable |
| Unit, `internal/proxy`, `internal/auth/token`, `internal/filelinks` | `TestR_REPO_046_…`, `TestR_AUTH_031_…`, `TestR_STOR_113_AFlushWaitsForTheBatchTheLoopWrites`: each buffer over a write the test holds | under 0.01 s each | one or two entries in memory | none measurable |
| Unit, `internal/limits/usage` | `TestR_LIM_028_AStopWaitsForTheBatchTheLoopWrites`, three cases on the test's own clock | under 0.01 s | one row in memory | none measurable |
| Unit, `internal/app` | `TestR_LIM_017_R_LIM_028_ADrainingReplicaKeepsFlushingItsLimits`, two cases on the test's own clock | under 0.01 s | one charge in memory | none measurable |

No integration and no end-to-end case. With 25 formats nothing grows: no buffer knows a format.

## 427. What the address of a Debian remote's rollback floor adds (SRF-DEBFLOORURL-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/deb` | `TestR_DEB_019_AReleaseOfAnAddressTheRepositoryHasLeftIsNotRecorded`; one case more of `TestR_DEB_019_APairIsServedOnlyWhenItsRecordIsStored` | under 0.02 s together | one release of 200 bytes in memory | none measurable |
| Integration, `postgres` | two steps more of the floor's case in `TestDebMigrations` | milliseconds | rows | none measurable |
| Integration, `debremote` | `TestR_DEB_019_TheRollbackFloorBelongsToTheAddressItWasVerifiedFrom`, three cases on one installation; 1.5 s of it is the answer the stub holds while the address changes | 7.9 s, of which 2.5 s after the installation's start | releases of about 2 KB | the same in the area's shard |

No client and no end-to-end case. With 25 formats nothing grows: only a Debian remote has a floor.

## 428. What the words for a wait behind another change add (2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/meta/postgres` | `TestR_ARCH_019_OnlyALockWaitThatRanOutIsBusy`, in place of the test of section 418 in `internal/repository` | under 0.01 s | none | none measurable |
| Unit, `internal/cluster` | `TestR_ARCH_019_EveryAdvisoryLockWordsItsWait` | under 0.01 s | none | none measurable |
| Integration, `repository` | `TestR_ARCH_019_AWaitForAnotherChangeSaysWhatItWaitedFor`: eight waits of 500 ms | 7.2 s, 6 of them the waits | a few rows, no payload | about 7 s in `integration` |
| Integration, `authz` | `TestR_ARCH_019_AGrantThatWaitsForAChangeOfWhatItNamesSaysSo`: three waits of 500 ms | 2.1 s | a few rows | about 2 s in `integration` |
| Integration, `endpoints` | one subtest of `TestR_EP_016_EndpointAndExposureAPI`: two waits of 1 s, one replica more | 2.9 s | one rule | about 3 s in `integration` |
| Unit, `web/` | one case more in `problem-messages.spec.ts` | under 0.01 s | none | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the locks know no format.

## 429. What the end of a wait for a failed index build adds (GAP-94, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/indexjob` | `TestR_API_090_AWaitEndsWhenTheBuildFailedAndNoneIsDue`, five cases | 0.5 s, two ticks of the poll | none | none measurable |
| Integration, `rpmlocal` | one step in the case of a local root's metadata | 0.02 s | one job row | none measurable |
| Integration, `coordination` | one case, a transaction that is rolled back | 0.02 s | six job rows | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: every format that builds its index shares the wait.

## 430. What the time of an audit event adds (SRF-FEEDLOOKBACK-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/meta` | one stage more in `TestR_REPO_023_ThePreCommitHooksRunStageByStage` | none measurable | none | none |
| Integration, `audit` | `TestR_OPS_015_ATransactionalEventCarriesTheTimeOfItsTransactionsLastStep` (the pool's transaction and the migration's), `TestR_OPS_015_AnEventOfUndoneWorkIsNotWritten` | 0.2 s each | eight events | `integration`: about 1 s |
| Integration, `bastioniface` | `TestR_BAS_015_AnEntryIsReturnedAfterItsCommitWhateverItsTransactionsLength` | 0.4 s | two events | `integration`: about 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the writer and the feed know no format.

## 431. What the binding of a PDB to its package adds (GAP-93, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/nuget/symbols` | `TestR_NUGET_021_AnAssemblyNamesThePdbADebuggerAsksFor`, `TestR_NUGET_021_ABrokenAssemblyNamesNothing` (21 files and a failing reader) | under 0.01 s | the 4 KB assembly that was there, crafted ones of about 600 bytes | none measurable |
| Unit, `internal/formatdata/nuget` | `TestR_NUGET_021_APdbIsPublishedOnlyIfAnAssemblyOfItsPackageNamesIt` (11 archives), `TestR_NUGET_021_AReadTheStoreFailedDecidesNothing`, `TestR_NUGET_021_TheAssembliesOfAPackageNameABoundedNumberOfPdbs` | under 0.01 s | archives under a kilobyte, one with 300 KiB of zeros in memory | none measurable |
| Integration, `nuget` | `TestR_NUGET_021_APdbNoAssemblyOfItsPackageNamesIsNotIndexed` | 2.2 s with its environment | the 8 KB package that was there, one under a kilobyte with a PDB of 10 KB | `integration` about 2 s |
| Integration, `nuget` | three tests whose packages now hold an assembly | none measurable | about 600 bytes a package | none measurable |

No client and no end-to-end case more: `TestNuGetSymbolsDotnetSymbol` packs its pair with the SDK. With 25 formats nothing grows: only NuGet
has symbol packages.

## 432. What the pages of a file's links add (GAP-97, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_API_088_TheLinksAreReadPageByPage` | under 0.01 s | rows in memory | none measurable |
| Integration, `files` | one subtest more in `TestR_STOR_112_ALinkOpensOneFileToWhoeverHoldsItUntilItIsRevokedOrTheFileIsDeleted` | 0.1 s | five links to a file the test has | none measurable |
| Unit, `web/` | five cases more in `file-link-dialog.spec.ts` | under 0.5 s | up to 60 rows in memory | none measurable |
| Render | the key `files-share-link-many`, three states, wide and narrow, English and German | 7 s in each language | 72 links, 68 of them written as rows | the renders' shard: about that |

No client and no end-to-end case. With 25 formats nothing grows: a link knows no format.

## 433. What the rule for the records of a PAX header adds (GAP-92b, 2026-12-28)

The shared tar reader refuses the forms of a PAX header that readers do not read alike, CRAN's reader every extension header, Alpine's an
entry of another type than `0` to `7` (architecture.md Q-ARCH-48930). Measured on the development machine (`darwin/arm64`) with other work
running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_ARecordThatReadersCutDifferentlyIsRefused` (8 archives), `TestR_ARCH_028_ARecordThatChangesNothingReadIsAdmitted` (9), one row in the global header's test | 0.02 s at most each, with the race detector | archives of 2 to 3 KiB, built in the test | none measurable |
| Unit, `internal/formats/apk/apkfile` | `TestR_APK_003_AMemberHoldsEntriesOfTheTypes0To7` (8 packages) | 0.02 s, with the race detector | packages below 1 KiB | none measurable |
| Unit, `internal/formats/cran/pkgfile` | two rows of `TestR_CRAN_004_Refusals` | 0.01 s each, with the race detector | packages below 1 KiB | none measurable |

A measurement, run once and not kept: the read of 939 real packages, whose counts are in Q-ARCH-48930. No client, no integration case and no
end-to-end case. With 25 formats nothing grows: the rule stands in the shared reader.

## 434. What following a link through the links of its archive adds (GAP-92a, 2026-12-28)

The shared tar reader follows a link's target through the other links of the archive and refuses one that leaves it (architecture.md
Q-ARCH-56650). Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/untrusted` | `TestR_ARCH_028_ALinkThatLeavesTheArchiveThroughAnotherLinkIsRefused` (14 archives), `TestR_ARCH_028_ALinkThroughALinkThatStaysInsideIsRead` (11, each in both orders), `TestR_ARCH_028_AWayOfLinksThatCannotBeFollowedIsRefused` (5) | 0.1 s at most each, with the race detector | archives of a few hundred bytes, the longest 42 links, built in the test | none measurable |
| Unit, `internal/formats/terraform` | one row of `TestR_TF_017_AnArchivesLinksAreHeldToTheSharedReadersRules` | under 0.01 s | an archive under 1 KiB | none measurable |

Measurements, run once and not kept: the read of 939 real packages, whose counts are in Q-ARCH-56650 (the most work one took is a thousandth
of the bound), and the worst archives within the bounds, of at most 9,990 links. The best of three runs:

| Archive | Time | Held | Ends at |
|---|---|---|---|
| Every way through 40 links, up and down 20,000 places | 0.25 s | 26 MiB | the bound of the names |
| Targets of letters that are not ASCII | 0.26 s | 15 MiB | the archive's end |
| 6,000 ways judged again for each spelling of one link | 0.17 s | 3 MiB | the bound of the work |
| One way through 30 links in a row | 0.14 s | under 1 MiB | the bound of the work |
| 9,900 links in one folder | 0.03 s | 4 MiB | the archive's end |

No client, no integration case and no end-to-end case. With 25 formats nothing grows: the rule stands in the shared reader.

## 435. What drift in the Terraform provider adds (GAP-32, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tfprovider` | `drift_test.go`: a replaced secret, a cleared member, a lost answer of each kind, an unmarked object of each kind, through the provider's protocol in process against a stub of the API | 0.8 s | objects of a few hundred bytes in memory | `make test`: under 1 s |
| Unit, `internal/repository` | `secret_version_test.go`: the version of a value stored, kept, dropped and refused | under 0.01 s | documents in memory | none measurable |
| Unit, `internal/api/v1` | `TestR_TFP_013_TheAnswerNamesTheCallersChoice` | under 0.01 s | none | none measurable |
| Integration, `tfprovider` | `TestR_TFP_013_AnImportedObjectGetsTheMarker`; two steps more in the password's test, one in the deploy target's, a lost replace in the lost create's | 5 s the new test, 1 to 3 s the steps; the area 43 s alone, 90 s under load | rows, no artifact | `integration`: about 9 s |
| Integration, `projects` | the theme in the two tests of the marker | milliseconds | one row | none measurable |
| Unit, `web/` | one case more in `general-settings.spec.ts` | 0.03 s | the fakes | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: a format's block is one row of the mapping's test, as before.

## 436. What a next signing key made before its transaction adds (SRF-KEYGENLOCK-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repokeys` | `TestR_REPO_080_ANextKeyIsGeneratedWithNoTransactionOpen`, `…_ARefusedRequestGeneratesNoKey`, `…_AKeyMadeForNothingIsCleared`, over the fake kind | under 0.01 s each | none | none measurable |
| Integration, `apklocal` | no case more: the next key of the co-signing case is asked for through the stack's setup helper | as before | as before | none |

No client and no end-to-end case. With 25 formats nothing grows: the custody is one for every format.

## 437. What the move after a change of the folder depth and the bound on cuts add (GAP-56, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/rpm` | `TestR_RPM_002_AMovedRowIsTheOneAnUploadWrites`, in place of the test over a batch boundary | under 0.01 s | a few entries of some hundred bytes | none measurable |
| Unit, `internal/formats/rpm` | `TestR_RPM_029_AReplicaRunsABoundedNumberOfCutsAtOnce` | under 0.1 s | one package, five views of its root | none measurable |
| Integration, `rpmlocal` | steps in `TestR_RPM_002_AChangeOfTheFolderDepth`: a held move, a failed one | 0.9 s | packages of a few hundred bytes | about 1 s in `integration` |
| Integration, `rpmlocal` | steps in `TestR_RPM_009_AFullFolderRefuses`: the bounds during a move | 0.3 s | rows with a recorded size | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: only RPM has a folder depth, and the bound is RPM's.

## 438. What the replay of tightened settings and of removed upstream keys adds (GAP-1a, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | the six tests of `narrowed_settings_test.go`: every tightened setting, the keys of five formats, the replay's judgement, the list no new setting escapes | 0.02 s | keys made at run time | none measurable |
| Unit, `internal/app` | one hook more in `TestR_HA_054_ARestoreOrAReplayTakesOverNoHookOfTheProcess` | none measurable | none | none |
| Integration, `backup` | `TestR_REPO_061_ATightenedSettingClosesTheRepositoryAndARemovedKeyIsGoneAgain` | 1.1 s | five repositories without content | `integration`: about 1 s |
| Integration, `hexremote` | one subtest in the case of a remote | 0.06 s | two stored documents | none measurable |
| Integration, `repository` | assertions in the subtest of a replaced password | none measurable | none | none |

No client and no end-to-end case. With 25 formats a format whose remotes verify with keys adds one row to the unit table.

## 439. What the description of a remote's RPM version adds (GAP-76, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/rpm` | `TestR_RPM_026_ACachedFileIsDescribedByItsHeader` | under 0.01 s | two packages of a few hundred bytes | none measurable |
| Unit, `internal/formats/rpm` | `TestR_RPM_026_ACachedVersionIsDescribedAsAnUploadedOne` | under 0.01 s | one package of a few hundred bytes | none measurable |
| Integration, `rpmremote` | steps in the subtest of the epoch: both architectures described, a file that is no package, the task `describe`, the catalogue's fingerprint, the rows gone with their files | 1.0 s, the whole subtest | four files of a few hundred bytes | `integration`: at most 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the job reads RPM headers only, and the task `describe` was there.

## 440. What the search of the long lists adds (GAP-69, 2026-12-28)

A project's members are searched and paged by the server, the drawer of the tab Files searches the repositories, an owner carries its own
picture, and a list declares the least width of its cards (api-and-ui.md Q-API-44100, Q-UI-43610 to Q-UI-43630, authorization.md
Q-AUTHZ-9100). Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_AUTHZ_026_TheMembersArePagedAndSearched`, `TestR_AUTHZ_019_AUserAmongTheOwnersIsDescribedToWhoIsToldThePeople`, `TestR_AUTHZ_019_WhoIsToldTheOwnersPeople` | 0.11 s together | two members, three owners, in memory | none measurable |
| Unit, `internal/tfprovider` | `TestR_TFP_006_AMemberOnALaterPageIsFound` | under 0.01 s | two pages of one member | none measurable |
| Integration `projects` | one subtest of `TestR_AUTHZ_026_Members`: the order of the matches, two pages, a text with a pattern's characters | 0.2 to 0.4 s | five users and a group | `integration`: under 0.5 s |
| Integration `authz` | one subtest of `TestR_AUTHZ_019_OwnershipOperationsOverHTTP` | 0.01 s | one owner | none measurable |
| Unit, web | two cases of `principal-field.spec.ts` (0.8 and 0.6 s), one each of `search-files.spec.ts` and `package-owners.spec.ts` | under 1 s each | answers of a few rows | `web`: about 2 s |
| States in a browser, web | one case of `data-table.states.spec.ts` | under 0.5 s | three rows | under 0.5 s |
| Renders, on the development machine only | the state `filters-repository` of `search-results-files` | about 1 s a reader | the seed's repositories | none |

No client and no end-to-end case. With 25 formats nothing grows: the lists are the same for every format.

## 441. What the checks of a restore, of a rotated store secret and of the lifecycle rules add (GAP-11, 2026-12-28)

Measured on the development machine (`darwin/arm64`, the Linux case in the Go image) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob/s3` | `TestR_STOR_031_ARotatedSecretSignsTheNextRequests`, `TestR_STOR_031_TheSignerFollowsTheSecretKey`, `TestR_HA_023_TheLifecycleRulesThatExpireNoncurrentVersions` | 0.03 s | requests without a body to a server in the process | none measurable |
| Unit, `internal/backup/platform` | one subtest of eleven rules | none measurable | none | none |
| Unit, `internal/meta/postgres` | `TestR_BAK_013_TheRestoresSessionOpensOrFailsWithinItsBudget`; on Linux `TestR_HA_015_TheRestoresConnectionDetectsAVanishedServer` | 0.2 s | none | none measurable |
| Integration, `postgres` | `TestR_BAK_013_ACancelledRestoreEndsWhileTheDatabaseDoesNotAnswer`, a statement and a `COPY` | 0.5 s | a few rows | `integration`: about 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the store, the restore's session and the checks know no format.

## 442. What the replay of the visibility settings and of external members adds (GAP-1b, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/visibility` | the two tests of `journal_replay_test.go`: what an entry names, what it makes of the restored settings | 0.01 s | none | none measurable |
| Unit, `internal/auth/principal` | the four tests of `journal_external_test.go` | 0.01 s | one list of 20,000 IDs in memory | none measurable |
| Integration, `backup` | `TestR_AUTH_044_WhoBecameExternalThroughAGroupStaysExternalAfterARestore` | 1.1 s | nine people, five groups | `integration`: about 1 s |
| Integration, `backup` | `TestR_AUTHZ_036_ANarrowedVisibilitySettingStaysNarrowAfterARestore` | 0.6 s | one row | `integration`: about 1 s |
| Integration, `projects` | one assertion more in the subtest of the restricted levels | none measurable | none | none |

No client and no end-to-end case. With 25 formats nothing grows: groups and the settings know no format.

## 443. What the alerts on PostgreSQL's base backups add (GAP-11b, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Chart, `prometheusrule_test.go` | `TestR_HA_023_TheBaseBackupAlertsReadTheBackupToolsMetric`: six renders beside each other | 1.2 s | rendered YAML | the chart job: about 2 s |
| Chart, `rules_test.yaml` | four groups of promtool: too old, none yet, taken in time, no metric | 0.3 s each | one to three series | in the row above |
| Unit, `internal/backup/platform` | one subtest of `TestR_HA_023_PlatformChecks` | none measurable | none | none |
| Integration, `backup` | one assertion in the case of the declared window | none measurable | none | none |

The four groups run against a window of 2 h. With 168 h promtool evaluates 10,000 minutes, which took 6 s for each group.

No client and no end-to-end case. With 25 formats nothing grows: the alerts know no format.

## 444. What the images of a chart held here add (GAP-72b, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/oci` | `TestR_OCI_060_AReference*`: how a reference is read, and in which remote it is found | under 0.01 s | texts of a few bytes | none measurable |
| Unit, `internal/packages/view` | `TestR_HELM_022_*`: the places a reference is looked for, over a topology in memory | under 0.01 s | none | none measurable |
| Unit, `web/` | `chart-images.spec.ts`, six cases; one case more in `package-version.spec.ts` | 0.4 s | the fakes | none measurable |
| Integration, `ociremote` | `TestR_HELM_022_AChartsImagesLeadToTheVersionsHeldHere`, one replica; the area 148 s, 145 s before | about 4 s | one chart, four images of a few hundred bytes | `integration`: about 4 s |

No client and no end-to-end case. With 25 formats nothing grows: only a chart names another format's artifacts.

## 445. What the tag filter, the failed signature check and the changelog's repository add (GAP-70, 2026-12-28)

The list by content takes a text, a signature check that failed is a state of its own, and a version's changelog is looked for in every
repository the reader may read (api-and-ui.md Q-API-51940, Q-UI-51470, Q-UI-51480, signatures.md Q-SIG-36110). Measured on the development
machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures` | two rows of `TestR_SIG_009_TheBadgeIsTheBestCountingSignature` | under 0.01 s | none | none measurable |
| Unit, `internal/api/v1` | `TestR_ANS_036_TheAnnouncementSaysWhetherAChangelogIsKeptInEveryState` with several holders | under 0.01 s | in memory | none measurable |
| Integration `oci` | `TestR_API_029_AnImageIsFoundByATagPastTheHundredItsEntryNames` | 1.5 s | one manifest of a few hundred bytes, 150 tags by SQL | `integration`: 1.5 s |
| Integration `packages`, `ansiblevirtual` | requests added to two tests that stood | under 0.1 s | none of their own | none measurable |
| Unit, web | three cases of `package-detail.spec.ts`, one each of `ansible-docs.spec.ts`, `package-version.spec.ts` and `signatures.spec.ts` | at most 0.6 s each | answers of a few rows, one of 100 names | `web`: about 1 s |
| Renders, on the development machine only | `package-oci-tags-beyond`, `package-version-signature-check-failed`, `ansible-doc-changelog-other` | a few seconds each a reader | the seed's packages, changed in the browser | none |

A measurement, run once and not kept: the list of one manifest with up to 100,000 tags, in
[packages.md](packages.md#the-list-by-content-q-api-432). No client and no end-to-end case. With 25 formats nothing grows: the filter is of
the formats whose versions name a content, and the badge's state is the same for all.

## 446. What the reads of claims by name add (BUNDLE-CLAIMS-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `postgres` | `TestR_REPO_023_AStatementThatAsksForOneNameReadsNoOtherAutomaticClaim`, `TestR_REPO_023_ClaimExactIsTheExactClaimOfAName` | 0.4 s together | ten repositories with 303 claims of some 20 bytes each; ten names | `integration`: about 1 s |
| Unit, `internal/repository` | `TestR_REPO_061_AReplayedAutoClaimIsDecidedByTheNameItProtects`, nine cases | none measurable | none | none |
| Integration, `backup` | one subtest in `TestR_REPO_061_AnAutoClaimIsCreatedAgain` with three repositories more, one replay more in `TestR_REPO_061_AForgedAutoClaimIsAnExactNameOfScopeMembers` | 0.1 s together | two entries | none measurable |
| Integration, `querybudget` | `TestR_REPO_023_RemovingClaimsCostsOneStatementWhateverTheirNumber` | 2.5 s, most of it a replica's start | two repositories with 42 claims of a few bytes, two requests | `integration`: about 3 s |
| Integration, `repository` | one request more in the subtest of a reservation's owners | none measurable | none | none |
| Integration, `vulnfindings` | three cases more in `TestR_VULN_011_TheCommitEvaluationReadsTheClaimsAndTheRepositoryInItsTransaction` | under 0.1 s | three claims | none measurable |
| Unit, `internal/journal`, `internal/authz`, `internal/ci` | three cases more in `TestApplyUpdate`, `TestR_HA_054_ASecondPassOverTwoNarrowingsChangesNothing`, `TestR_HA_054_AnEntryIsComparedByTheSettingsItNames`, one case more of the issuer comparator | none measurable | none | none |
| Unit, `internal/signatures/store` | what the replay makes of twenty-two anchors and one assertion more of what is journaled (both tests since replaced, SRF-ANCHORJOURNAL-1 below), `TestR_SIG_041_ASwitchedOffAnchorKeepsNoRemovedKey` | none measurable | keys and certificates made by the test, the shipped trust root | none |
| Integration, `backup` | one read and one entry more in `TestR_CI_020_IssuerAndMappingEntriesReplayIntoTheRestoredDatabase` | none measurable | one entry | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the claims and their replay know no format.

## 447. What the evaluation after a changed claim adds for Debian and Alpine (GAP-91, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/vuln/evaluate` | `TestR_VULN_010_OnlyAnEcosystemWithKeysAnswersForAClaim` | none measurable | none | none |
| Integration, `deblocal` | `TestR_VULN_010_AClaimChangeEvaluatesADebianPackageAgain` | 1.1 s | one package of 1 KiB, two advisory rows | `integration`: about 1 s |
| Integration, `apklocal` | `TestR_VULN_010_AChangedMemberListEvaluatesAnAlpinePackageAgain` | 1.8 s | one package of 575 bytes, one advisory row | `integration`: about 2 s |
| Integration, `vulnfindings` | `TestR_VULN_010_AClaimAsksForTheKeysOfTheVersionsItDecides`, without a replica | 0.2 s | 1,010 rows of a few bytes | `integration`: none measurable |

No client and no end-to-end case. With 25 formats nothing grows: a case belongs to a format whose advisories name another package than the
stored one.

## 448. What charging the large reads of the Alpine format adds (GAP-55, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy/upstream` | `TestR_REPO_024_AConnectionTestIsChargedToTheReplicasMemory`: room for all, for the body alone (a verifier, a stage of the format's own), for nothing, a small answer | 0.03 s | answers of 64 KiB from a server in process | none measurable |
| Unit, `internal/formats/apk` | `charge_test.go`: the connection test, a v3 package uploaded and fetched, a merge, a virtual repository's answer | 0.04 s together | packages of 200 bytes, 4,000 entries in memory | none measurable |
| Unit, `internal/formats/cran` | one case more in `TestR_CRAN_019_TheIndexStageCountsTheEntries`: a replica without room | microseconds | an index of some hundred bytes | none measurable |
| Unit, `internal/formats/apk/adb`, `apkindex`, `apkfile` | what a writer and a reader charge, and each charge refused | 0.06 s together | 10 KB, one block of 2 MB in memory | none measurable |
| Unit, `web/` | one code more in the case of the reasons in `server-texts.spec.ts` | none measurable | none | none |

No client, no integration case and no end-to-end case. With 25 formats nothing grows: the charge of a connection test is one for every format.

## 449. What the reach of a folder's change, the choice of sets and the filter by level add (GAP-66, 2026-12-28)

A recursive change of properties is counted before it is saved, a repository's manager sees every property set, the projects are filtered
by their level, and the effective read names the CI project that owns a name (storage.md Q-STOR-51500 and Q-STOR-51501, api-and-ui.md
Q-API-52000, Q-UI-51530 and Q-UI-51531, authorization.md Q-AUTHZ-17000). Measured on the development machine (`darwin/arm64`) with other
work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_API_057_TheProjectsAreFilteredByTheirLevel` | 0.12 s | five projects, in memory | none measurable |
| Unit, `internal/authz`, `internal/ci/claims` | `TestR_AUTHZ_024_AMappingOwnsThroughItsCIProjects`, `TestR_CI_010_MayAdmitJudgesTheOneClaimItKnows` | under 0.01 s each | conditions of one or two claims | none measurable |
| Integration `files` | one subtest of `TestR_STOR_020_ItemProperties` (the count) and steps in its subtest of the property sets | 0.14 s and under 0.3 s | the test's own files of a few bytes, two more users | `integration`: under 0.5 s |
| Integration `ci` | one subtest of `TestR_CI_015_APackageIsBoundToTheProjectThatFirstPublishesIt` | 0.15 s | the test's own package | `integration`: under 0.2 s |
| Unit, web | two cases each of `item-properties.spec.ts` and `projects-home.spec.ts`, one of `property-sets.spec.ts` | 0.3 s together | answers of a few rows | `web`: under 0.5 s |
| States in a browser, web | one case of `properties.states.spec.ts`, in both languages | 1.8 s each | one folder | `ui-layout-fixtures`: about 4 s |
| Renders, on the development machine only | the state `public` of `projects-details` | about 1 s a reader | the seed's projects | none |

No client and no end-to-end case. With 25 formats nothing grows: properties, projects and owners are the same for every format.

## 450. What one date for every replica adds (GAP-52, 2026-12-28)

The date of apk's merged and cut indexes and of Composer's documents comes from one table by the database's clock
([alpine.md](../spec/formats/alpine.md) Q-APK-45390, [composer.md](../spec/formats/composer.md) Q-COMPOSER-15390). Measured on the
development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk` | `TestR_APK_018_TwoReplicasDateAMergeAlike`: two hosts over one store in memory; one test of the replaced rule is gone | 0.1 s | two packages of about 600 bytes | none measurable |
| Unit, `internal/formats/composer` | `TestR_COMPOSER_005_TwoReplicasDateADocumentAlike`, as above; the old test of the dates lost what it says | under 0.01 s | rows of a few bytes | none measurable |
| Integration, `apkvirtual` | a case of the test that stood, with a second replica | 0.4 s | none of its own | `integration`: about 0.4 s |
| Integration, `composerlocal` | statements in a case that stood: the table's date in the answer, the second after it, the rows past their age | about 0.1 s | two rows of 64 bytes | none measurable |
| Integration, `postgres` | `TestR_APK_018_TheReplicaThatDatesTheSameBytesSecondTakesTheFirstOnesDate` | 0.1 s | one cloned database, one row | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: a format that dates documents this way embeds the port.

## 451. What the npm cache in a step of its own adds (SRF-NODESETUPHANG-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/ciworkflows` | the four tests of `npmcache_test.go`: no set-up of Node.js restores a cache, every job that installs the packages of `web/` restores the npm cache in its own step, a step that only restores a cache cannot end its job, the entry's key | at most 0.03 s each | the parsed workflows and one action file | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the formats' legs share one template.

## 452. What the Flutter SDK's preset adds (GAP-73b, 2026-12-28)

The generic format has a second preset, and the client setup of a remote of it has one line more (generic.md Q-GENERIC-11750). Measured on
the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/generic` | `TestR_GENERIC_026_ThePresets`, `TestR_GENERIC_031_TheFlutterLine` | under 0.01 s | strings | none measurable |
| Unit, `internal/formats/pub` | `TestR_PUB_025_TheGuideNamesTheRepositoryOfTheFlutterSDK` | under 0.01 s | strings | none measurable |
| Unit, `internal/wellknown`, `internal/api/v1`, `web/` | a row or an expectation more in tests that stood | under 0.01 s | none | none measurable |
| Integration, `genericremote` | `TestR_GENERIC_026_TheFlutterPreset`, one replica against the area's stand-in at the preset's address; the area 34 s | 1.4 s | two files of at most 64 bytes | `integration`: 1.4 s |

No client and no end-to-end case: the SDK is not installed, its downloads are plain GETs. With 25 formats nothing grows.

## 453. What the files in a layer add (GAP-72a, 2026-12-28)

The tab Files of an image and a model lists the files in an uncompressed tar layer (formats/oci.md R-OCI-041, Q-OCI-21020). Measured on the
development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/modelcheck` | four cases `TestR_OCI_041_*`: the pages, what is no tar, an entry with holes, the bounds | under 0.01 s each | tars in memory of at most 60 KiB | none measurable |
| Unit, web | `layer-files.spec.ts`, five cases; one case more in `package-version.spec.ts` | 0.3 s | the fakes | none measurable |
| Integration `oci` | requests added to `TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage`: one push, eight reads | under 0.5 s | one tar of 5 KiB | none measurable |
| Integration `ociremote` | three reads added to `TestR_OCI_040_ARemotesConfigurationIsReadOnceItIsStored` | under 0.1 s | none of its own | none measurable |
| Renders, on the development machine and in `ui-layout` | `package-version-oci-layer-files`, one reader, three pictures per width | a few seconds | two tars of the seed, 40 KiB and 130 KiB | one leg of `ui-layout`: a few seconds |

A measurement, run once and not kept: what one page allocates, in Q-OCI-21020. No client and no end-to-end case. With 25 formats nothing
grows: only an image has layers.

## 454. What the follow-ups of the Conda format add (BUNDLE-CONDA-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | `TestR_CONDA_018_TheBuildLogsWhatItLeftOut`: a virtual repository's build and a filtered remote's | 0.01 s | three packages of under a kilobyte | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_008_ACommitsShardIsCharged`, `TestR_CONDA_010_TheCompressorOfAStreamedIndexIsCharged` | 0.02 s and 0.2 s | packages and indexes of under a kilobyte | none measurable |
| Unit, `internal/proxy/upstream` | `TestR_CONDA_016_TheTestReadsWhereAChannelKeepsItsShards`: seven channels against loopback stubs | 0.1 s | one package of under a kilobyte each | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_016_TheStageIndexFailsAsAFillWould`: four answers and a full memory guard | 0.01 s | one package of under a kilobyte | none measurable |
| Renders, `new-conda-remote` | two states more, `test-index` and `test` | about 2 s | answered by the route | about 2 s in one leg of `ui-layout` |
| Integration, `condalocal` | one read more in `TestR_CONDA_007_R_CONDA_010_AnIndexPastWhatARequestHolds` | none measurable | none | none |

No client and no end-to-end case. With 25 formats nothing grows: every case belongs to the Conda format.

## 455. What asking the upstream at a first Alpine and Cargo publish adds (GAP-20, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cargo` | `TestR_REPO_048_ANameWithTwoSeparatorsIsAlsoAskedOfTheAPI`, `TestR_REPO_048_TheAPIsAnswerNamesTheCrate` | none measurable | answers of some bytes | none |
| Unit, `internal/formats/apk` | `TestR_APK_019_AnUploadsDirectoryWithoutAStoredIndexIsUnread` | none measurable | two rows in memory | none |
| Unit, `internal/formathost` | `TestR_REPO_048_AnUnreadDirectoryIsAskedOfTheUpstream`, the end of the wait on a fake clock; one subtest of `TestVirtualRemotesPopulate` | none measurable | none | none |
| Unit, `internal/virtual` | one subtest of `TestNameServersAnswerTheCheckOfAFormatWithoutADocument` | none measurable | none | none |
| Integration, `apkvirtual` | one subtest of `TestR_APK_018_R_APK_019_AVirtualRepositoryMergesSignsAndServesItsMembers`: three uploads, one user more | 1.8 s | four packages of about 600 bytes | `integration`: about 2 s |
| Integration, `cargoremote` | two publishes more in the subtest of the other spelling | the subtest took 0.48 s | two crates of about 300 bytes | `integration`: under 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the fetch of an index beside a published path is tested once, a format adds
the paths it names.

## 456. What the versions a mirror left out, a relocated Maven artifact and the list's latest add (GAP-71a, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/mirror` | `TestR_REPO_056_TheVersionsAPlanSkipsAreKeptWithTheirReason`, `TestR_REPO_056_AtMostAThousandSkippedVersionsOfAPackageAreKept` | under 0.01 s each | the memory store; 1,001 versions of a few bytes | none measurable |
| Unit, `internal/api/v1` | `TestR_REPO_056_TheVersionsAMirrorLeftOutAreListed` | under 0.01 s | three rows in memory | none measurable |
| Unit, web | `mirror-skipped.spec.ts` (four cases), `maven-moved.spec.ts` (three), one case more in `maven-facts.spec.ts` | 0.3 s together | answers of at most 21 rows | `web`: under 1 s |
| Integration, `mirrorapi` | `TestR_REPO_056_TheVersionsAPassLeftOutAreListed` | 1.0 s | four rows through the store, no pass | `integration`: 1 s |
| Integration, `postgres` | one subtest of `TestR_OCI_031_ACommitTagIsTheLatestOnlyOfAnImageThatHasNothingElse` | 0.06 s | six images of two or three tags | none measurable |
| Renders, on the development machine only | `mirror-skipped`, `package-version-maven-moved` | 7 s and 3 s in a language | answered in the browser | none |

A measurement, run once and not kept: the package list over 110,000 tags with and without the build cache's rule, in
[formats/oci.md](../spec/formats/oci.md#q-oci-357--a-commit-tag-is-an-images-latest-only-where-the-image-has-no-other-tag). No client and no
end-to-end case. With 25 formats nothing grows: the list of a mirror is the same for all.

## 457. What the held part of a v2 feed, the host of an upload and a deleted Hugging Face name add (GAP-71b, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/nuget` | two cases more in `TestR_NUGET_035_ALookupOnAV2UpstreamReadsThePagesTheRemoteHolds` | under 0.01 s | feeds of two entries | none measurable |
| Unit, `internal/formats/huggingface` | `TestR_HF_004_ANameTheUpstreamDeletedKeepsNoCommit`, twelve cases | under 0.01 s | documents of a few hundred bytes | none measurable |
| Unit, `internal/api/v1` | `TestR_EP_005_TheFormatListSaysWhereAScreenUploadIsServed`, five endpoints | 1.7 s, the first read of the API document; 0.01 s a case after it | none | none measurable |
| Unit, web | one case more in `repository-content.spec.ts`, assertions in `namespace-page.spec.ts` and `remote-upstream.spec.ts` | under 0.5 s together | the fakes | `web`: under 1 s |
| Integration, `nuget` | one lookup more in `TestR_NUGET_035_AGuardedLookupOfAV2IDReadsThePagesTheRemoteHolds` | under 0.1 s | none of its own | none measurable |
| Integration, `huggingfaceremote` | a case of `TestR_HF_004_ACleanupRuleKeepsTheCommitMainNames`, on its replica | 1.8 s | two files of a few hundred bytes | `integration`: 2 s |
| Renders, on the development machine only | `repository-rubygems-upload-elsewhere`, `namespace-ansible-upload-elsewhere`, one state more of `repository-npm-remote-upstream-refused` | a few seconds each in a language | the formats list changed in the browser | none |

No client and no end-to-end case. With 25 formats nothing grows: the host of an upload is one rule for every format, held by one test over the
catalog.

## 458. What one cache for the formats' readings adds (SRF-FORMATCACHE-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_ARCH_032_AReadingIsKeptWithinItsBudget`, `TestR_ARCH_033_AReadingInFlightIsReadOnce`: the weight, the budget, a flush, one read per key and its hand-over | under 0.01 s together | values of a few bytes with a weight given | none measurable |
| Unit, `internal/formats/cran` | `TestR_CRAN_015_RemotesOfOneContentShareItsReading`, `TestR_CRAN_015_AKeptReadingWeighsItsBytes`; `TestR_CRAN_015_ADocumentIsParsedOnceAtATime` is gone, `formathost` has it | under 0.01 s together | lists of about a kilobyte | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_012_AKeptShardIndexWeighsItsBytes`, `TestR_CONDA_014_AnIndexPastOneReadingIsKeptInParts`, `TestR_CONDA_017_AChoiceIsBoundedAndCharged`; three cases of the format's own cache are gone | under 0.01 s together | indexes of a few names, the bounds lowered | none measurable |
| Chart, `test/chart` | no case more: those of R-HA-029 count the fifth budget | none | none | none |

No integration, client or end-to-end case. With 25 formats nothing grows: the cache is tested once, and a format that keeps readings adds a
case for its weights.

## 459. What the verified ranged read of a Bastion's cache adds (GAP-4b, 2026-12-28)

A xorb of a kept file is read segment by segment, each verified before its bytes leave (bastion.md R-BAS-032, Q-BAS-60700). Measured on the
development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/cache` | `segments_test.go`: a replaced object, the windows and the reads they cost, concurrent first reads, a short object and a failed transfer, the bounds; one case of `integrity_test.go` less | 0.10 s together, 0.46 s under the race detector | one object of 700 KiB | `test`: under 1 s |
| Unit, `internal/bastion/engine` | `TestR_BAS_032_AXorbOfAReplacedFileIsServedFromTheMainInstallation` | 0.02 s | one file of 600 KiB | `test`: none measurable |

No integration case, no client and no end-to-end case. With 25 formats nothing grows: the cache reads the bytes of every format alike.

## 460. What the contact address for registries adds (GAP-79a, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy/upstream` | `TestR_REPO_11280_TheContactGoesOnlyToTheRegistryThatAsks` | 0.2 s | answers of a few bytes from servers in process | none measurable |
| Unit, `internal/sysstate`, `internal/outbound`, `internal/formats/catalog`, `internal/formats/composer` | the address's forms and the follower; one case more in `TestFactoryTimeouts`; two refusals of a registration; which preset asks | under 0.01 s each | none | none measurable |
| Integration `api` | one subtest of `TestR_OPS_025_SystemBanner`, on its three replicas | 0.07 s | one row | `integration`: none measurable |
| Integration `upstream` | one subtest of `TestR_REPO_073_TheOperationsOfTheWellKnownRepositories` | under 0.1 s | the test's own rows | `integration`: none measurable |
| Unit, web | two cases of `general-settings.spec.ts`, one of `upstream-registry.spec.ts` | under 0.5 s together | answers of a few rows | `web`: under 0.5 s |
| Renders, on the development machine and in `ui-layout` | `admin-settings-general-contact` (four states), `admin-upstream-registry-contact` | 7.7 s and 2.8 s, about 11 s a language | the profile's own answers | `ui-layout`: the same |

No client and no end-to-end case. With 25 formats nothing grows: a further registry that asks is one field of its preset and one assertion.

## 461. What a collection run that drops every row it deleted adds (SRF-GCSETTLEDRAIN-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `blob` | `TestR_STOR_024_TheSettleWaitEndsWithAPassAfterItsDeadline` collects three blobs instead of one | 1.2 s, of which the hold it had before is 0.55 s | three blobs of 2,000 bytes | `integration`: under 1 s |
| Integration, `blob` | `TestR_STOR_024_AShutdownEndsTheSettleWaitBetweenTwoPasses` | 0.5 s | three blobs of 2,000 bytes | `integration`: under 1 s |

The collector is tested against PostgreSQL only, so there is no unit case. With 25 formats nothing grows: collection knows no format.

## 462. What reading a staged file while it arrives adds (SRF-RANGESTAGED-1, 2026-12-28)

A file above one part is read from a window of the spool while it arrives (storage.md R-STOR-118, Q-REPO-77140). Measured on the development
machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob` | five tests of `window_test.go`: the ring, a reader beside a writer that wraps 400 times, the shares, the room given back, a volume that refuses | 0.03 s in all | at most 40 KB | none measurable |
| Unit, `internal/proxy` | five tests of `staged_window_test.go`, eleven cases, a part of 64 KiB and a window of 96 or 128 KiB | 0.1 s in all | 256 KiB a request | none measurable |
| Unit, `internal/config` | three rows more in the table of `staged_fills` | under 0.01 s each | none | none measurable |
| Integration, `proxy` | `TestR_REPO_026_AStagedFileIsReadFromItsWindowAndFromTheStore`: the real stager, commit and store | 1.1 s | one body of 5 MiB and 1 KiB, the least S3 takes as two parts | `integration`: 1.1 s |

No client and no end-to-end case. With 25 formats nothing grows: the engine reads for all of them.

## 463. What the end of a staged file's window adds (SRF-WINDOWSHARE-1, 2026-12-28)

A window ends when its file is stored, and a caller's own body takes it from that caller alone (repositories-and-proxy.md Q-REPO-77150).
Measured on the development machine (`darwin/arm64`) with the race detector and other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob` | two tests of `window_test.go`, one of four cases, and a second round of the reader beside a writer | 0.1 s in all | at most 100 KiB | none measurable |
| Unit, `internal/proxy` | two tests of `staged_window_test.go` | 0.06 s in all | 256 KiB a request, one body of 448 KiB | none measurable |

Nothing in the integration tier, no client and no end-to-end case. With 25 formats nothing grows: the spool and the engine are tested once.

## 464. What a filtered index kept under the caller's read set adds (GAP-53a, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/rowfilter` | `TestR_API_029_AFingerprintNamesWhatAFilterDecides` | under 0.01 s | filters of a few patterns | none measurable |
| Unit, `internal/authz` | one subtest more and one check more in `TestR_API_029_ReadScopeAgreesWithTheDecisionPoint`: names as an upstream writes Conda's, one fingerprint for one decision table | under 0.01 s | 17 names | none measurable |
| Unit, `internal/formathost` | `TestR_ARCH_012_TheReadSetOfACallerIsAValue`, `TestR_BAS_081_ReadSetsAreNotedAsTheRowsTheyStandFor`, over a decision point of one repository | under 0.01 s together | one policy | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_015_AFilteredIndexIsKeptPerReadSet`: three indexes with and without delivery rules, two of them waiting 0.25 s for a build | 0.5 s | two packages of under a kilobyte | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_015_CallersOfOneReadSetShareARender`, `TestR_CONDA_015_AFilteredIndexThatIsNotHeldIsStreamed`, `TestR_CONDA_015_AShardIsDecidedAsTheIndexListsIt` | 0.07 s together | the same two packages, the bound lowered | none measurable |
| Integration, `condaremote` | twelve reads more in the case of a caller who may read one name, and a second user | under 1 s | the stub's channel of a few names | none measurable |

No client and no end-to-end case. With 25 formats: the read set is tested once; a format that keeps a filtered document adds one unit case.

## 465. What the key of a read set's fingerprint adds (SRF-READSETVALIDATOR-1, 2026-12-28)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_ARCH_012_AReadSetsFingerprintIsKeyed`, over a decision point of two repositories | under 0.01 s | one policy | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_015_AFetchIsItsCallersOwn`: two requests of one shard index | 0.02 s | two packages of under a kilobyte | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_015_AReadOfTheStoredIndexIsItsCallersOwn`: two requests of each form of the classic index, twice | 0.02 s | the same two packages | none measurable |

No integration, client or end-to-end case: `condaremote`'s second user of one grant shows that the key reaches a replica's host. With 25
formats nothing grows: the fingerprint is made and tested once.

## 466. What an unreadable record of a Conda index adds (GAP-51b, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda/repodata` | [unread_test.go](../../internal/formats/conda/repodata/unread_test.go), two tests; one case of `TestR_CONDA_007_TheClassicReaderRefuses` went | 0.01 s together, 0.33 s under the race detector | documents of a few hundred bytes, six built in the test around a record at or just above its bound of 256 KiB | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_014_ARecordThatDoesNotReadCostsOnlyItself` | under 0.01 s | one index of about 300 bytes | none measurable |

No integration, client or end-to-end case. With 25 formats nothing grows: the index is Conda's own.

## 467. What one package of an official image through a virtual repository and the capped RateLimit wait add (GAP-43a, 2026-12-28)

The download limits' RateLimit field keeps the format's longest wait (usage-and-limits.md R-LIM-020), and the package of a response
through a virtual repository has cases of its own (bastion.md R-BAS-081). Measured on the development machine (`darwin/arm64`) with other
work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/api/v1` | `TestR_LIM_020_TheRateLimitFieldKeepsTheLongestWaitOfThePathsFormat`: four paths, a fixed clock, counters in memory | under 0.01 s | none | none measurable |
| Unit, `internal/api/bastionmark` | the cases of a virtual repository in `TestR_BAS_081_TheImageTheHandlersAuthorizeIsTheEnforcementPointsImage` | 0.03 s | the image that stood | none measurable |
| Integration, `ociremote` | a virtual repository and its token scopes in `TestR_OCI_025_APatternOfEitherSpellingDecidesAnOfficialImage`, which stood | 0.3 s (4.2 s against 3.9 s) | none of its own | `integration`: about 0.3 s |

No client and no end-to-end case. With 25 formats nothing grows: OCI alone has names with two spellings.

## 468. What a rule of a virtual repository read in the member's names adds (Q-OCI-29060, 2026-12-28)

A rule of a virtual repository is read in the names of the member it decides (formats/oci.md Q-OCI-29060). Measured on the development
machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/authz` | six tests of `spellings_test.go`: six rules of four virtual repositories for each kind of member, before a member is chosen, the compiled rows, the package's shape, the check, a member's view | under 0.01 s each | none | none measurable |
| Unit, `internal/repository` | `TestR_REPO_005_AVirtualRepositorysPatternsDecideEachMemberInItsNames` | under 0.01 s | none | none measurable |
| Unit, `internal/formats/oci` | `TestR_OCI_027_AnOfficialImageAndALocalImageOfTheSameNameThroughAVirtualRepository`: five rules, three images, every read of a pull | 0.02 s | manifests and layers of bytes | none measurable |
| Unit, `internal/formathost` | three tests of `virtual_spellings_test.go`: both models over eight topologies, a mount, a write | 0.01 s | none | none measurable |
| Unit, `internal/bastionmain`, `internal/formats` | one test each: the package typed, the view of a member's request | under 0.01 s each | none | none measurable |
| Unit, `internal/repository` | `TestR_REPO_023_AClaimOrAPinRuleKeepsANameWhateverThePatternsSay`, `TestR_REPO_019_AMemberItsPatternsRefuseShowsNotAdmittedAlsoWhereAPinOrAClaimLeavesItOut`, `TestR_OCI_027_APinRuleAndAClaimDecideAnImageUnderTheNameAsTyped` | under 0.01 s each | none | none measurable |
| Unit, `internal/app`, `internal/packages/view` | `TestR_EP_018_TheFilesViewReadsARuleInTheNamesOfTheRepositoryThatHoldsTheFile`, `TestR_REPO_005_AReferenceThroughAVirtualRepositoryIsPlacedWhereItsPatternsAdmitTheMember` | under 0.01 s each | none | none measurable |
| Web, Vitest | two cases of the rule editor | under 0.1 s each | none | none measurable |
| Renders | two states of `admin-endpoint-rule-new`, and its German pass | 8.5 s the whole screen in English, 21 s in German | two answers made in the browser | `ui-layout`: less than those times, in one of its parts |

No integration test, no client and no end-to-end case. With 25 formats nothing grows: OCI alone has names with two spellings.

## 469. What the gate of a nested virtual repository in a read scope adds (Q-AUTHZ-25210, 2026-12-29)

A listing's read scope states the gates of nested virtual repositories (authorization.md Q-AUTHZ-25210). Measured on the development
machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/authz` | a third run in `TestR_API_029_ReadScopeAgreesWithTheDecisionPoint`: seven subjects, three endpoints, four addressed repositories, three keys | under 0.01 s | none | none measurable |
| Unit, `internal/authz` | `TestR_AUTHZ_009_AReadScopeStatesTheNestedGateOnlyWhereItIsAsked` | under 0.01 s | none | none measurable |

No integration test, no client and no end-to-end case. With 25 formats nothing grows: the decision is the same for every format.

## 470. What a moved binding's running fill, refusal and copy add (SRF-BASTIONKEPTFOR-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | `TestR_BAS_057_AMovedBindingFollowsNoFillOfTheOldRepository`, three cases | 0.01 s, 0.03 s under the race detector | one blob of 4 KiB | none measurable |
| Unit, `internal/bastion/engine` | `TestR_BAS_057_AMovedBindingAnswersWithNoRefusalAndNoCopyOfTheOldRepository`, `TestR_BAS_139_ASecondReadOfALinkFollowsItsRunningFill` | under 0.01 s each | a few bytes, one file of 4 KiB | none measurable |

No integration case, no client and no end-to-end case. With 25 formats nothing grows: the engine judges what it kept alike for every format.

## 471. What a pass-through beside other callers adds (SRF-BASTIONPASSFLIGHT-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | `TestR_BAS_025_APassThroughHoldsNoOtherCallerOfItsKey`, four cases | 0.01 s, 0.06 s under the race detector | 4 KiB an answer | none measurable |
| Unit, `internal/bastion/engine` | `TestR_BAS_025_ADocumentServedFromMemoryHoldsNoOtherCallerOfItsKey`; one assertion more in `TestR_BAS_021_AHeadMissOfAnArtifactIsForwardedAsHeadAndKeepsAnswersOnly` | under 0.01 s | a few bytes | none measurable |

No integration case, no client and no end-to-end case. With 25 formats nothing grows: the engine passes the bytes of every format alike.

## 472. What the label of a kept answer adds (SRF-BASTIONLABEL-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V]. The times are each test's whole time, the cases it
had before included.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/bastion/engine` | `TestR_BAS_057_WhatAnAnswerLeavesIsKeptForTheRepositoryItNames`, seven cases | 0.02 s, 0.06 s under the race detector | one blob of 4 KiB, documents of a few bytes | none measurable |
| Unit, `internal/bastion/engine` | two cases more in `TestR_BAS_057_AMovedBindingFollowsNoFillOfTheOldRepository`, the anonymous caller in `TestR_BAS_057_AMovedBindingAnswersWithNoRefusalAndNoCopyOfTheOldRepository`, one case more in `TestR_BAS_139_ASecondReadOfALinkFollowsItsRunningFill` | 0.04 s together, 0.08 s under the race detector | 4 KiB a fill | none measurable |
| Unit, `internal/bastion/engine` | four cases more in `TestR_BAS_025_APassThroughHoldsNoOtherCallerOfItsKey`; `TestR_BAS_025_AKeyThatWasPassedThroughIsKeptAgain`, `TestR_BAS_025_ALeaderThatKeepsNothingLeavesItsWaiterAFetchOfItsOwn`, `TestR_BAS_024_ACallerThatWaitedIsAnsweredFromTheNegativeEntry` | 0.03 s together, 0.09 s under the race detector | 4 KiB an answer, documents of a few bytes | none measurable |

No integration case, no client and no end-to-end case. With 25 formats nothing grows: the engine labels and compares what it keeps alike for
every format.

## 473. What the match spec and a version's facts of Conda add (GAP-60, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda/version` | `TestR_CONDA_023_ASpecIsWrittenWithoutItsParentheses`, twelve rows more in `TestR_CONDA_023_AVersionSpecIsReadAsCondaReadsIt` | under 0.01 s | literals of at most 256 bytes | none measurable |
| Unit, `internal/formatdata/conda` | five rows more in `TestR_VULN_038_ACondaVersionDeclaresThePythonOfItsFiles` | under 0.01 s | literals | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_023_AVersionTellsWhatItsNewestFileWithFactsTells`, `TestR_CONDA_002_NoKeyIsTheStartOfACredential` | 0.01 s together | three packages of under a kilobyte | none measurable |
| Integration, `condalocal` | one case more: two publishes, a delete, a restore | 0.17 s | two packages of under a kilobyte | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: the match spec and the facts are Conda's own.

## 474. What a refusal that stays with its own request adds (SRF-READINGWAITER-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) under the race detector, with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/errs` | `TestR_ARCH_023_AnErrorOfOneRequestIsMarkedAndReadsAsBefore` | under 0.01 s | none | none measurable |
| Unit, `internal/formathost` | `TestR_ARCH_012_ACallerThatWaitedIsNotAnsweredWithAnothersRefusal`: a reading and a rendition, with and without a budget | under 0.01 s | none | none measurable |
| Unit, `internal/proxy` | `TestR_LIM_022_ABudgetMetAtTheDiscoveryDocumentIsItsCallersOwn`, `TestR_REPO_025_AReadOfALostDocumentAnswersItsOwnRequest`, against a loopback upstream | 0.05 s together | bodies of bytes | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_015_AReadOfTheStoredIndexIsItsCallersOwn`, adapted | 0.06 s | two packages of under a kilobyte | none measurable |
| Unit, `internal/proxy`, `internal/remotecuration/catalogue` | `TestR_REPO_026_AQueryThatPanicsLeavesItsKeyFree`, `TestR_CUR_008_AReadThatPanicsLeavesItsKeyFree` | 0.02 s together | none | none measurable |
| Unit, `internal/formats/rpm` | `TestR_RPM_029_ACutFileIsKeptForCallersOfOneFillRight`, `TestR_RPM_019_TheFillRightOfARootIsDecidedOnItsRepomd` | 0.06 s together | three packages of a few hundred bytes | none measurable |

No integration, client or end-to-end case. With 25 formats nothing grows: the join is the host's, and a format tests nothing of it.

## 475. What a second replica's following of a fetch adds (SRF-RANGEOTHERREPLICA-1, 2026-12-29)

A replica whose fetch outlasts the wait of another says so on its flight lock, and a whole download there fetches beside it
(repositories-and-proxy.md Q-REPO-85320). Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | three tests of `beside_test.go`, on a clock and a timer of the test | 0.2 s in all | at most 80 KiB a body | none measurable |
| Unit, `internal/cluster/kv` | one test of `valkey_flight_test.go`, on the manual clock | 0.1 s | none | none measurable |
| Integration, `proxy` | one test of `largefiles_test.go`: two replicas, a wait bound of 1 s | 3.5 s | two files of 256 KiB, one fetched twice | `integration (proxy)` that much |

No client and no end-to-end case. With 25 formats nothing grows: the engine is tested once.

## 476. What keeping the wait bound beside a fetch that goes on adds (SRF-HOLDERPACE-1, 2026-12-29)

Only a whole download follows the mark of a client's fetch on another replica; every other request keeps the wait bound
(repositories-and-proxy.md Q-REPO-85320). Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy` | eight cases more in `beside_test.go`, and one test of three cases in `takeover_wait_test.go` | 0.2 s in all, 0.5 s with the race detector | at most 80 KiB a body, three staged bodies of 8 MiB in memory | none measurable |
| Unit, `internal/cluster/kv` | one test of `valkey_flight_test.go`, on the manual clock | 0.03 s | none | none measurable |
| Integration, `proxy` | the test of section 475, its second file staged now | 2.9 to 5.5 s in place of 3.5 s | 256 KiB and 5 MiB, each fetched twice | `integration (proxy)`: at most 2 s |

No client and no end-to-end case. With 25 formats nothing grows: the engine is tested once.

## 477. What a coverage directory per test binary adds (SRF-COVERFLAKE-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with the race detector and other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/tools/covermerge` | `TestTwoProgramsOfOneHashThatEndAtOneClockReadingKeepTheirCoverage`: one build of the fixture's two binaries, a run of each, two shell stubs | 1.1 s, in parallel with the package's other test of 4.7 s | a few KB | none measurable |

A run of the integration tier makes one directory a binary and one meta-data file more for each binary that shares another's hash. No
integration, client or end-to-end case. With 25 formats the test does not grow: its fixture is a module of its own.

## 478. What the space after a list and a template's label add (GAP-80, 2026-12-28)

The renders have one layout check more, `box-apart`, and the lint of R-UI-045 reads the templates' labels (api-and-ui.md Q-UI-59600,
Q-UI-59601). Measured on the development machine (`darwin/arm64`) with other work running beside it [V]; what a leg gains is derived.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Lint, `web/scripts` | `brokenTemplateLabels` over the translation source; one case in `lint-rules.test.mjs` | under 0.1 s | strings | none measurable |
| Layout fixtures, Chromium, Firefox and WebKit | four cases `R-UI-176` of `box-apart` | 0.1 to 0.3 s each, 2.1 s in all | fixture pages of a few hundred bytes | `ui-layout-fixtures`: about 2 s of its workers' time |
| Renders | `box-apart` in every picture: 7.4 s over the 11,507 pictures of a whole English pass (all checks together 358 s) | 0.64 ms a picture | none of its own | a leg of `ui-layout` that renders a sixth of all screens: about 1.2 s of its workers' time |

No screen, no picture and no client is added. With 25 formats a picture still costs 0.64 ms; the check grows only with the number of
pictures, as every layout check does.

## 479. What asking the upstream at a first Conda publish adds (GAP-20, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | `TestR_CONDA_016_AnUploadsSubdirWithoutAStoredIndexIsUnread` (since then another test, [section 480](#480-what-naming-every-index-set-of-a-first-publish-adds-gap-20-2026-12-29)) | under 0.01 s | three indexes of under a kilobyte in memory | none measurable |
| Integration, `condavirtual` | one subtest of `TestR_CONDA_017_AVirtualRepositoryTakesEachNameFromOneMember`: three uploads | 0.3 s | four packages of 600 to 900 bytes | `integration`: under 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the fetch of an index beside a published path is tested once
([section 455](#455-what-asking-the-upstream-at-a-first-alpine-and-cargo-publish-adds-gap-20-2026-12-28)); a format adds the paths it names.

## 480. What naming every index set of a first publish adds (GAP-20, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_REPO_048_EverySetAFormatNamesIsAskedOnce`, nine cases, those that pass time on a fake clock; three rows more in `TestR_REPO_019_TheMembersRulesAnswerBeforeItsCacheIsRead` | 0.01 s | none | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_016_AFirstPublishHasEverySubdirRead` (in place of `TestR_CONDA_016_AnUploadsSubdirWithoutAStoredIndexIsUnread`), `TestR_CONDA_016_AReadThatFailsLeavesTheNameOpen`, `TestR_CONDA_016_TheCheckAndAClientShareAReading`, `TestR_CONDA_016_AFailedReadOfAStoredIndexIsTheChecksOwn` | 0.01 s together | indexes of under a kilobyte in memory | none measurable |
| Integration, `condavirtual` | the subtest of [section 479](#479-what-asking-the-upstream-at-a-first-conda-publish-adds-gap-20-2026-12-29), rewritten: four uploads | 0.5 s | four packages of 600 to 900 bytes | `integration`: under 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the host is tested once with a format of the test's own, and a format with
indexes beside its packages adds the sets it names.

## 481. What holding a directory in doubt and the reading that stayed the same add (SRF-SHADOWDOUBT-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_REPO_048_ASetThatWasNotSettledIsHeld`, fifteen cases on a fake clock; `TestR_REPO_048_AProbeOfAnIndexIsTheUpstreamsAnswer` | 0.01 s together | none | none measurable |
| Unit, `internal/formathost` | `TestR_REPO_048_NotServedNeedsAReadingThatStayedTheSame`, eight cases | under 0.01 s | none | none measurable |
| Integration, `condavirtual` | one subtest of `TestR_CONDA_017_AVirtualRepositoryTakesEachNameFromOneMember`, beside a remote of its own: three uploads | 0.2 s | two packages of under a kilobyte | `integration`: under 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the host is tested once with a format of the test's own.

## 482. What comparing a first Alpine upload with the named directories adds (SRF-APKSHADOWDIR-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk` | `TestR_APK_019_AFirstPublishHasTheNamedDirectoriesRead`, ten cases (in place of `TestR_APK_019_AnUploadsDirectoryWithoutAStoredIndexIsUnread`) | under 0.01 s | a few rows in memory | none measurable |
| Unit, `internal/formathost` | `TestR_REPO_048_TheQuestionCarriesTheRemotesSettingsAndUpstream` | under 0.01 s | none | none measurable |
| Integration, `apkvirtual` | the subtest of a first upload, one step rewritten: four uploads and two changes of a setting | 0.4 s | six packages of about 600 bytes | `integration`: under 1 s |

Measured once, no test: the first upload beside a new remote whose named directories list 28,500 packages (1.7 MB, served on the same machine)
took 1.4 s, and the next one sent no request.

No client and no end-to-end case. With 25 formats nothing grows: the two fields of the question are tested once in the host, and a format
that reads them adds one unit case.

## 483. What comparing a restore from the trash as an upload adds (SRF-SHADOWRESTORE-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/files` | `TestR_STOR_023_ARestoreHandsTheShadowingCheckItsFirstFilesPath`; an assertion more in `TestR_STOR_019_TheShadowingCheckRunsOncePerNameAndRefusesItsUnits` | under 0.01 s | none | none measurable |
| Unit, `internal/formathost` | an assertion more in `TestR_ARCH_001_TheSeamOfAHostWithoutAnEngineSaysThatAnotherReplicaAsks` | none measurable | none | none measurable |
| Integration, `apkvirtual` | one subtest: two uploads, a deletion, a restore, two changes of a setting | 0.4 s | three packages of about 600 bytes | `integration`: under 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the files layer hands the path on for every format, and which directories it
names is the format's unit case.

## 484. What a named directory of one segment and the restore's rule for an Alpine remote's directories add (SRF-APKSHADOWDIR-2, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/apk` | four cases more in `TestR_APK_019_AFirstPublishHasTheNamedDirectoriesRead`, two in `TestR_CUR_007_AReadOfAnApkIndexNamesOneDirectory`, one in `TestR_CUR_007_AnApkLookupBeforeAnyIndexIsReadSaysSo` | under 0.01 s | none | none measurable |
| Unit, `internal/repository` | two cases more in `TestR_REPO_061_ATightenedSettingIsAPartOfTheEntry`, two in `TestR_REPO_061_ALooserRestoredSettingClosesTheRepository` | under 0.01 s | none | none measurable |

No integration case, no client and no end-to-end case. With 25 formats nothing grows.

## 485. What a reported list of directories after a restore and the memory of a restore job add (SRF-SHADOWHELDMEMBER-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | six cases more in `TestR_REPO_061_ALooserRestoredSettingClosesTheRepository`, one in `TestR_REPO_061_ATightenedSettingIsAPartOfTheEntry`, `TestR_REPO_061_AReportedSettingIsTheEntrysNote` (the outcome, the list as it reads, the note beside a suspension) | under 0.01 s | none | none measurable |
| Unit, `internal/files` | `TestR_STOR_023_ARestoreJobKeepsARefusedNameRefused` | under 0.01 s | thirteen rows in memory | none measurable |
| Unit, `internal/formats/apk` | `TestR_APK_017_TheSettingsSchemaTakesTheDirectoriesTheLevelTakes` | under 0.01 s | none | none measurable |
| Integration, `condavirtual` | two assertions changed in one subtest | nothing added | none | none |

No client and no end-to-end case. With 25 formats nothing grows.

## 486. What the contents of a Conda record's members add (GAP-95, 2026-12-29)

An upload is refused for an entry of `constrains`, `extra_depends`, `purls` or `noarch` that is none (formats/conda.md Q-CONDA-60790).
Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda/condapkg` | `TestR_CONDA_005_AMemberIsHeldToItsContent`, `TestR_CONDA_005_WhatPackagesHoldIsTaken`, one case more of `TestR_CONDA_005_WhatARecordKeepsAndLeavesOut` | 0.02 s together with the race detector | literals | none measurable |
| Unit, `internal/formats/conda` | `TestR_CONDA_005_TheContentOfAMemberIsCheckedAtTheUploadAlone` | 0.01 s with the race detector | one package of under 1 KB | none measurable |

No integration, client or end-to-end case; the run over the public indexes was a measurement and is no test. With 25 formats nothing grows.

## 487. What the copy of a Conda version adds (GAP-60, 2026-12-29)

A copy and a move into a local Conda repository ([conda.md](../spec/formats/conda.md) Q-CONDA-60770). Measured on the development machine
(`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | `TestR_CONDA_001_ACopyIsListedAsItsUploadWouldBe`, `TestR_CONDA_001_ACopyTakesTheFilesOfItsVersionAlone` (four paths), `TestR_CONDA_001_ACopyTellsOnlyOfTheFilesItBrought`, `TestR_CONDA_009_ACopyIsRefusedWhereAnUploadIs` (six cases), `TestR_CONDA_008_ACopysShardIsCharged`; the kit's check 31, no longer skipped | 0.04 s together, 0.2 s with the race detector | at most four packages of under a kilobyte a case | none measurable |
| Unit, `internal/httpserver` | one case more in `TestR_ARCH_005_WorkMemoryIsChargedToTheGuard` | under 0.01 s | numbers | none measurable |
| Integration, `condalocal` | one case more: three publishes, a copy, a move | 0.5 s | three packages of under a kilobyte | `integration` that much |
| Integration, `condaremote` | two cases more: a copy of a stored file, and of one an upload is refused for | 0.2 s | two packages of under a kilobyte | `integration` that much |

No client and no end-to-end case. With 25 formats nothing grows: the copy engine is tested once, and a format adds its own copier's cases.

## 488. What keeping a virtual Conda repository's indexes per caller adds (GAP-53b, 2026-12-29)

A virtual repository keeps the indexes it makes for a caller under the caller's reads of its members (conda.md Q-CONDA-60750). Measured on the
development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | seven tests of `virtual_kept_test.go`: the three roads per caller, a claim, a changed classic index, a commit during the merge, a partial view, two callers at once, the bound | 0.33 to 0.37 s in all, 1.7 to 2.5 s with the race detector | six packages of a few hundred bytes | none measurable |
| Integration, `condavirtual` | nine requests more in the test of the caller who reads some names | about 0.1 s, within the spread of 0.5 to 0.7 s of its case | none more | none measurable |

No client and no end-to-end case. With 25 formats nothing grows.

## 489. What merging a virtual Conda repository's classic index for a caller who reads by name, and sealing its marks, add (SRF-CONDABUILTCHOICE-1, 2026-12-29)

The stored build is served to a caller who reads every member whole (conda.md Q-CONDA-8280), and the host seals the marks of a kept index
(architecture.md Q-ARCH-88660). Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | three tests more in `virtual_kept_test.go`: who gets the build, by `GET` and `HEAD` in both forms, an index named by its bytes, a host that seals nothing | 0.04 to 0.05 s in all | the fixture's six packages of a few hundred bytes | none measurable |
| Unit, `internal/formats/conda` | one caller more in the table of section 488's first test; the cases that became the same road run once | no more than before | none more | none measurable |
| Unit, `internal/formathost` | `TestR_ARCH_012_AFormatsMarksAreSealedWithTheKeyOfTheReadSets` | under 0.01 s | none | none measurable |

No integration, client or end-to-end case. With 25 formats nothing grows: the seal is tested once, at the host.

## 490. What keeping CRAN's and RubyGems' filtered lists per caller adds (GAP-54, 2026-12-29)

CRAN's lists and RubyGems' `versions` and `names` are kept under what a caller reads (cran.md Q-CRAN-21610, rubygems.md Q-GEMS-28260). Measured on
the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cran` | two tests of `kept_test.go`: the four lists of a local and a remote per read set, a caller who may not fill the remote among them, and of a virtual per reads of the members, a member of which nothing is read among them | 0.11 s in all, 0.5 s with the race detector | packages of a few hundred bytes | none measurable |
| Unit, `internal/formats/rubygems` | nine tests of `kept_test.go`: a remote per read set, its tail, the bound, two callers at once, a build per reads of the members, a build older than a change, a build made with a member that left (ten cases, 0.01 s), a remote's build, the exposure | 0.05 s in all, 0.1 s with the race detector | files of a few hundred bytes, no gem | none measurable |
| Integration, `rubygemsremote`, `rubygemsvirtual`, `cranlocal` | ten requests more in cases that exist | under 0.2 s in all | none more | none measurable |

No client and no end-to-end case. With 25 formats nothing grows.

## 491. What the reason of an untrusted badge adds (SRF-BADGEEXPIRED-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures` | `TestR_SIG_009_AnUntrustedBadgeSaysWhy`, the rule over one and several signatures | under 0.01 s | none | none measurable |
| Unit, `internal/api/v1` | `TestR_SIG_034_EveryAnswerWithTheBadgesStateSaysWhyItIsUntrusted`, seven answers in four trust states | under 0.01 s | rows in memory | none measurable |
| Unit, `internal/statusbadge`, `internal/bastion/gui` | two pictures more in the sheet; `TestR_SIG_079_ABastionsBadgeSaysWhyASignatureIsNotTrusted` | under 0.01 s | two pictures of about 1 KB | none measurable |
| Unit, `web` | cases more in `signatures.spec.ts` and `status-badge-looks.spec.ts` | under 0.1 s | none | none measurable |
| Integration, `signatures` | assertions more in three tests: the reason in the badge's reads, a refused file's report, and an Alpine package past its end date in four answers | three requests and three statements; their share is not measured apart, the Alpine test takes 5.9 s with them | the package already there, 1,268 bytes | `integration`: under 1 s |
| Renders | one state more, `expired` of `bastion-files-file-signatures`, 6 pictures and 6 in German; the state `expired` of `package-version-signatures-oci` reads a seeded signature in place of a changed answer; three signatures more in the seed | about 2 s | three rows | `ui-layout`: about 2 s in one part |

No client and no end-to-end case. With 25 formats nothing grows: the reason is computed once, whatever the format.

## 492. What the check of what moves at a load adds (SRF-RELOADSETTLE-1, 2026-12-29)

A load animates no size and no place, and the renders hold it (api-and-ui.md Q-UI-8320 to Q-UI-8322). Measured on the development machine
(`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `web/src/app/app.spec.ts` | one case `R-UI-002`: the side bar over the viewer's acts, a bare screen, a session read anew and the pinned width | 0.12 s | the spec's own session | none measurable |
| Unit, `disclosure.spec.ts` | one case `R-UI-067`: a fold its data opens, the viewer's toggle, a control elsewhere that opens it; the nav groups, the Bastion's card and the two openers are lines in cases that were there | 0.01 s | two fixture folds | none measurable |
| States in the browser, `disclosure.states.spec.ts` | one case `R-UI-067`: whole height at once when data opens it, a slide at each press | 0.6 s in each language, 1.2 s in all, most of it the 200 ms of motion waited for twice | a fixture section | `ui-layout-fixtures`: about 1.2 s of its workers' time |
| Layout fixtures, Chromium, Firefox and WebKit | five cases of `load-moved` in `presses.spec.ts` | 0.1 to 0.4 s each, 3.5 s in all | fixture pages of a few hundred bytes | `ui-layout-fixtures`: about 3.5 s of its workers' time |
| Renders | `load-moved` in every document: listeners, nothing waited for | none measurable | none | none measurable |
| Renders | one `settleAct` more in the walk of `sidebar-admin`, at 390 px | about 0.1 s | none | none measurable |

The reach was measured once, in one English pass of every screen at three widths: 1 h 15 min on three workers. With 25 formats nothing grows: a format's walks need no line and no wait of their own after a load.

## 493. What the directories a configuration change reads add (SRF-SHADOWCONFIGSETS-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formathost` | `TestR_REPO_048_AConfigurationChangeHasTheDirectoriesOfHeldNamesRead` | milliseconds | none | none measurable |
| Unit, `internal/virtual` | `TestR_REPO_048_AConfigurationChangeCountsADirectorysListsAmongItsProbes`; a case of `TestR_REPO_048_TheAskingOfAConfigurationChangeEndsAtItsBound` for a reading that takes the time, on a test clock | milliseconds | none | none measurable |
| Unit, `internal/repository` | `TestR_REPO_048_ARemoteMemberIsAskedAsItIsStored`, `TestR_REPO_048_TheRefusalSaysWhyANameIsUnchecked`; a case of `TestR_REPO_014_BatchRules` for a batch that asks nothing | under 0.01 s | none | none measurable |
| Integration, `apkvirtual` | one subtest: a remote member enabled beside held names, with stored settings, with an address or a password of the same change and with those of an earlier batch entry, and enabled by an earlier batch entry | 1.9 s | two indexes, three packages, bytes | `integration` about 1.9 s |

No client and no end-to-end case. With 25 formats nothing grows.

The reading costs seven to eight statements a name, eight names at a time. A change over a local member of several thousand names can end at
the time bound before every name was read; those names are then listed as not checked. A question to a format for many names at once would
need a change of its contract.

## 494. What asking at the enabling of a virtual repository adds (SRF-SHADOWVIRTUALENABLE-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_REPO_048_AVirtualRepositorySwitchedOnIsAskedAsOneCreated`, `TestR_REPO_048_TheBasisOfAFirstPublishHoldsADisabledVirtualRepository` | under 0.01 s | none | none measurable |
| Integration, `virtual` | one subtest of `TestR_REPO_048_ConfigurationChangesThatShadowAskFirst`: a virtual repository created disabled, switched on, off and on again | 1.0 s | none beyond the names the test holds | `integration` about 1 s |

No client and no end-to-end case. With 25 formats nothing grows.

## 495. What saying what a version runs adds (SRF-INSTALLSCRIPTS-1, 2026-12-29)

A version's answer has the member `runs`, and kit check 11 asks every format for it (api-and-ui.md R-UI-221). Measured on the development
machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, every format's conformance test | the `Runs` cases of the fixture in check 11 (npm, NuGet, Debian, PyPI, CRAN, Composer, Hex, Conan: two to six each), or the reason why the format's packages run nothing | under 0.01 s a format | one row in memory a case | none measurable |
| Unit, `internal/formats/formattest` | `TestR_UI_221_Check11Runs`: ten fixtures the check passes or refuses | 0.06 s | rows in memory | none measurable |
| Unit, `internal/formats/all` | `TestR_UI_221_TheFormatsWhosePackagesCodeIsNotReadYet` | 0.33 s | none | none measurable |
| Unit, `internal/packages/view` | a copy's answer for a version that does not know its own | under 0.01 s | none | none measurable |
| Unit, `internal/api/v1` | the contract's kinds against the API's; not known and nothing apart | 0.08 s | none | none measurable |
| Unit, web | two tests of `version-metadata.spec.ts`; the cases of `package-version.spec.ts` read the answer's member instead of the file list | under 0.05 s | none | none measurable |
| Integration, `npm`, `nuget`, `deblocal`, `debremote`, `pypilocal` | an assertion more in cases that exist, in `pypilocal` with one request more | under 0.05 s in all | none more | none measurable |
| Renders | one screen more, a Composer plugin, as the plain user | about 8 s of one page | one package of a few hundred bytes | one render leg about 8 s |

No client and no end-to-end case. With 25 formats a further format adds the two to six cases of its fixture, each a call of `Describe` over one row
in memory, or one sentence.

## 496. What saying it for a gem's extensions and a crate's build script adds (SRF-INSTALLSCRIPTS-6, 2026-12-29)

A gem's version says that its installation builds a native extension, a crate's that it has a build script or is a procedural macro (rubygems.md
Q-GEMS-8430, cargo.md Q-CARGO-8430). Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/cargo/crate` | `TestR_CARGO_007_WhatOfACrateRunsAtABuildIsRead`: eighteen manifests and archives | 0.01 s | `.crate` files of a few hundred bytes | none measurable |
| Unit, `internal/formats/rubygems/gemfile` | `TestR_GEMS_004_TheExtensionsOfASpecificationAreKept`: eight specifications | under 0.01 s | gems of a few hundred bytes | none measurable |
| Unit, `internal/formats/cargo`, `internal/formats/rubygems` | a publish, a push and a fill keep the fact (two tests, and a case that exists) | 0.02 s | two `.crate` files, one gem of 4 KB | none measurable |
| Unit, the two conformance tests | five and eight `Runs` cases in check 11 instead of a reason | under 0.01 s | one version in memory a case | none measurable |
| Unit, web | four sentences, a fact and two rows in tests that exist | under 0.01 s | none | none measurable |
| Renders | two screens more, a gem with an extension and a procedural macro, as the plain user | about 8 s of one page each | two packages of a few hundred bytes | one render leg about 8 s each |

No integration, client or end-to-end case. With 25 formats nothing grows.

## 497. What keeping the scripts of a package file in one place adds (SRF-INSTALLSCRIPTS-2, 2026-12-29)

The scripts of a package file are kept in two tables of the host for every format, with one operation and one part of the page (api-and-ui.md
R-UI-221, Q-UI-68050). Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/scripttext`, `internal/packages/scripts`, `internal/formats` | five tests: what is kept of a script, the names, a file whole or not at all, a version's scripts over its files, which file is answered; two of them moved there from Debian's packages | under 0.01 s each | texts in memory, the longest just over 128 KiB | none measurable |
| Unit, `internal/formats/formattest` | kit check 40 for a format that declares scripts (today Debian and the kit's own), a skip with its reason for the others; checks 36 and 39 compare the kept scripts too | under 0.05 s a format | one package file of under a kilobyte | none measurable |
| Unit, `internal/formats/formattest/testformat` | `TestR_UI_221_KitCheck40`: a format the check passes and one it refuses | 0.06 s | rows in memory | none measurable |
| Unit, `internal/bastionmain/catalogue` | the scripts travel in the document of a file's contents | 0.02 s | one row | none measurable |
| Unit, web | `package-scripts.spec.ts` in place of `deb-scripts.spec.ts` with two cases more, one test more in `package-version.spec.ts` | under 0.1 s | none | none measurable |
| Integration, `postgres` | a file's scripts are replaced whole; the migration keeps Debian's scripts, in a database of its own | 0.2 s and 2.6 s | three rows of a few bytes | `integration` about 3 s |
| Integration, `deblocal`, `debremote`, `backup` | cases that exist ask the new operation; one assertion more after the restore | under 0.05 s in all | two rows more in the backup | none measurable |

No client and no end-to-end case. With 25 formats a further format that keeps scripts adds the fixture of check 40: one small package file.

## 498. What the journal and the replay of a trust anchor's change add (SRF-ANCHORJOURNAL-1, 2026-12-29)

An anchor's change is journaled unless it only adds, and the replay cuts the anchor (signatures.md Q-SIG-8420). Measured on the development
machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/store` | six tests of `journal_anchor_test.go`: thirty changes at the writer, thirty-six at the replay with a second pass, the chain of a key removed while its anchor is off, every pair of twenty materials, every member of the material, the bound of an entry. They replace the two older tests of what is journaled and of what the replay makes of an anchor | 0.2 s in all, 2.4 s with the race detector, half of it the pairs | keys and certificates made by the test, the shipped trust root, one document of 1 MiB in memory | `unit`: about 2 s |
| Unit, `internal/openpgp` | `TestR_SIG_015_OneCertificateIsAlwaysArmoredAlike` | under 0.01 s, 0.2 s with the race detector | a certificate of five user IDs, about a kilobyte | none measurable |
| Integration, `backup` | one anchor and one entry more in `TestR_SIG_041_WhatNarrowedTrustIsReplayedIntoARestore` | under 0.1 s of its 0.3 s | two public keys of about 180 bytes | none measurable |

No client and no end-to-end case. With 25 formats nothing grows: an anchor and its replay know no format.

## 499. What the lock of a repository's settings adds (SRF-REPOSAVEGATE-1, 2026-12-29)

A save of a repository waits for who decided by its settings alone (architecture.md Q-ARCH-97070). Measured on the development machine
(`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/cluster` | `TestR_ARCH_017_TheSettingsLocksAreTakenInOneOrder`; the category in the tests of the lock list and of the source scan | under 0.01 s | numbers | none measurable |
| Unit, `internal/proxy`; web unit | one case more in `TestR_CUR_011_TheFailureOfAnExchangeInPreciseWords`; one sentence more | under 0.01 s | none | none measurable |
| Integration, `repository` | `TestR_REPO_011_AChangeWaitsOnlyForWhoDecidedByTheSettings` (five cases, in place of the test of the wait that ran out, 2.1 s), `TestR_REPO_011_WritersAndSavesOfARepositoryNeverWaitInACycle` (publishes, upload starts and saves side by side for 2 s) and the rows of a bulk operation in `TestR_REPO_048_FirstPublishMeetsAConfigurationChange` | 2.4 s, 2.6 s and 0.1 s | a dozen repositories, rows without content | `integration` about 3 s |
| Integration, `hexremote` | one case: a fill that meets a change of the keys | 0.4 s | one release of under a kilobyte | `integration` that much |
| Integration, `rpmlocal` | an open upload beside the change of the depth, in a test that exists | under 0.1 s | one row | none measurable |
| Integration, `deblocal` | an open upload into a new suite beside the change of the architectures, in `TestR_DEB_009_ASuitesArchitecturesAreBounded` | under 1 s | three rows | `integration` under 1 s |

No client and no end-to-end case. With 25 formats nothing grows: the lock is the repository's, whatever its format.

## 500. What the list of the settings' readers adds (SRF-SETTINGSREADERS-1, 2026-12-29)

A statement that reads a repository's settings says how it is ordered with a save (architecture.md Q-ARCH-105540). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/meta/postgres` | `TestR_REPO_011_EveryReaderOfTheSettingsSaysHowItIsOrderedWithASave`, over the SQL files, the catalog and the headings of `docs/security` | 0.1 to 0.8 s, 1.5 s with the race detector | the repository's own files | none measurable |
| Unit, `internal/meta/postgres` | `TestR_REPO_011_AReaderThatIsNotListedAsItIsFails` (22 cases) | under 0.01 s | statements of one line | none measurable |

The test imports every format for the catalog: the package's test binary, built alone, links in 6.8 s instead of 2.9 s (one run each). `make test`
links every package into every test binary already (`-coverpkg=./...`). No integration, client or end-to-end case. With 25 formats the list
grows by a few lines a format.

## 501. What the second plan of the reconcile adds (SRF-RECONCILEPLANLOCK-1, 2026-12-29)

`quader migrate` plans the well-known repositories again under the locks of the rows it writes (repositories-and-proxy.md Q-REPO-93830).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/wellknown` | `TestR_REPO_067_TheReconcilePlansAgainUnderItsLocks` (six cases, a store in memory) | 0.01 s, 0.4 s with the race detector | the declarations of the binary | none measurable |
| Integration, `upstream` | one case more in `TestR_REPO_073_TheOperationsOfTheWellKnownRepositories`, over the replicas that test has started | 0.2 s | one address and one account | `integration` that much |

No client and no end-to-end case. With 25 formats nothing grows.

## 502. What reading a retention again in every removal adds (SRF-SWEEPRETENTIONREAD-1, 2026-12-29)

A saved retention holds for the next removal of a run (architecture.md Q-ARCH-114060). Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/maven`, `internal/formatdata/oci`, `internal/remotecache` | one table test each: the stored retention against the run's | under 0.01 s | numbers | none measurable |
| Integration, `mavenlocal` | one case in the installation of `TestR_MVN_002_ALocalRepositoryOnOneInstallation` | 0.4 s | six POMs of under 300 bytes | `integration` that much |
| Integration, `ocilocal` | two cases in the installation of `TestR_OCI_018_AnUntaggedImageGoesAfterTheWindowUnlessPulledByDigest`: the repository's own retention, the installation's | 0.4 s | six manifests of a few bytes | `integration` that much |
| Integration, `cleanup` | one case in the installation of `TestR_REPO_046_TheCacheCleanupRemovesTheDocumentsNoClientUsed` | 0.3 s | three files and three entries of one byte, as rows | `integration` that much |

No client and no end-to-end case. With 25 formats nothing grows: only a run that removes by a retention of its own has a case.

## 503. What asking a remote member as it is stored adds (SRF-SHADOWCONFIGSTORED-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/virtual` | `TestR_REPO_048_AConfigurationChangeAsksARemoteMemberAsItIsStoredOrNotAtAll`; two names more in `TestR_REPO_048_AConfigurationChangeCountsADirectorysListsAmongItsProbes`, of a remote member disabled beside the change and of one without an entry | milliseconds | none | none measurable |
| Unit, `internal/repository` | three rows more in `TestR_REPO_048_ARemoteMemberIsAskedAsItIsStored`; `TestR_REPO_048_ACredentialValueOfAChangeCountsAsChanged`; `TestR_REPO_048_AVirtualRepositorySwitchedOnIsAskedAsOneCreated` goes through `shadowCandidates` itself | under 0.01 s | none | none measurable |
| Integration, `virtual` | one subtest of `TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent`, on its replica: a remote member enabled with another address, header, password or proxy or with the stored password sent again in the same request, with another address in an earlier entry of its batch, and alone | 1.0 to 2.5 s | one npm package of about 200 bytes, two upstreams and a proxy that count | `integration` about 1 to 2 s |
| Integration, `repository` | two subtests of `TestR_REPO_048_FirstPublishMeetsAConfigurationChange`: a first publish during and before the enabling of a virtual repository | 0.3 s | two package rows | `integration` about 0.3 s |

No client and no end-to-end case. With 25 formats nothing grows.

## 504. What building a client only for the stored configuration version adds (SRF-CLIENTCREDVERSION-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/proxy/upstream` | `TestR_REPO_033_AClientIsBuiltOnlyForTheStoredVersion`: a remote with a stored secret, without one and with a declared account, against a store that answers another version, no row and the version held; the saved test's sentence | 0.04 s | none | none measurable |
| Unit, `internal/proxy/upstream` | `TestR_REPO_033_ABuildAChangeOvertookIsNotKept`: a change of the repository, of another one, a second application, a deletion and a flush, each applied during a build | 0.01 s | none | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_033_ARunsRefusedReadIsNotAnsweredFromTheStore`, on `metadataAnswer` with a stored copy | 0.01 s | none | none measurable |
| Unit, `internal/mirror` | `TestR_REPO_033_APassGoesOnWithTheStoredVersion`, on the fakes of the pass | under 0.01 s | none | none measurable |
| Unit, `internal/formathost` | `TestR_REPO_033_ARunGoesOnWithTheStoredVersion`, on fakes | under 0.01 s | none | none measurable |
| Integration, `repository` | `TestR_REPO_033_TheVersionIsReadWithTheSecrets`: the version beside the secrets after a create, a new value and the start of a deletion, and the read of the stored row on a replica that has not taken a change | 0.4 s | one repository, bytes | `integration` about 0.4 s |

No client and no end-to-end case. With 25 formats nothing grows: no format's code is on the road.

A build of a client costs one statement, also for a remote without a secret; a request that finds a kept client costs none.

## 505. What the question of another upstream address adds (SRF-SHADOWADDRESSCHANGE-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_REPO_048_AnotherAddressOfARemoteMemberAsksForTheNamesInFrontOfIt`, `TestR_REPO_048_AnAnswerCountsForTheRemoteAsItWasAsked`, `TestR_REPO_048_AConfirmationOfAnotherAddressCountsForThatAddressAlone`; more rows in `TestR_REPO_048_TheRefusalSaysWhyANameIsUnchecked` | under 0.01 s | none | none measurable |
| Unit, web | one case of the shadowing dialog's test | milliseconds | none | none measurable |
| Dialog states, web | two states: another address with a few names and with many | about 1.6 s each in a language | none | `ui-layout-fixtures` about 3 s a language |
| Integration, `virtual` | one subtest of `TestR_REPO_048_ConfigurationChangesThatShadowAskFirst`: another address of a remote member refused and confirmed, the first address's confirmation refused for a third, and another timeout, which asks nothing | 0.5 s | none beyond the names the test holds | `integration` about 0.5 s |

No client and no end-to-end case. With 25 formats nothing grows.

No test holds a local member of many names in front of the remote: the names of such a change are listed and audited as those of a
remote member added beside the local one, and nothing about their number is asserted.

## 506. What the firing of the Sentinel alert and Podman's mirror with a path add (GAP-64, 2026-12-29)

`TestAlerts_R_OPS_046_ValkeyOutage` holds its outage until `QuaderValkeySentinelsDegraded` fires, and Podman pulls through a mirror whose
location carries a path. The seconds are derived [I], not measured: neither set was run for this section.

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| End-to-end, set `alerts` | one more wait in a test that exists: the outage ends when the rule's `for` of 5 minutes has passed and the alert fires, no longer after a fixed 5 minutes | 339.7 s before; under a minute more: a probe (5 s), a scrape (10 s), an evaluation and a poll (5 s) beyond the `for` | none | none on a push; the nightly's `alerts` under a minute |
| End-to-end, set `oci` | one subtest of `TestOCIVirtual`: a login, a `registries.conf`, a `podman pull`, an inspect, on the repositories and the client pod the test has | about 2 s: the six subtests there take 10 s with more commands each | one image of the test upstream, kilobytes | `e2e (oci)` about 2 s, on a push that changes OCI's own paths and in the nightly |

No new set, leg, client image or repository. With 25 formats nothing grows: the alert knows no format, and the mirror is Podman's.

## 507. What clearing a repository's ownership rows after its row adds (SRF-DELETELATEOWNER-1, 2026-12-29)

The removal of a repository runs a hook after the row has gone (authorization.md Q-AUTHZ-33690). Measured on the development machine
(`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_AUTHZ_018_TheRemovedHookRunsForTheHooksThatHaveOne` | under 0.01 s | none | none measurable |
| Integration, `repository` | one case more in `TestDelete`, on its two replicas | 0.2 to 0.4 s | one repository, three rows without content | `integration` that much |
| Integration, `deblocal` | one case more in `TestR_AUTHZ_018_OwnershipHoldsForUploadAndCoordinates`, on its replica | under 0.1 s | none more | `integration` that much |

No client and no end-to-end case. With 25 formats nothing grows: the hook and the lock are the repository's, whatever its format.

## 508. What the hold of the public trust roots after a restore adds (SRF-TRUSTROOTRESTORE-1, 2026-12-29)

A refresh that takes something away is journaled, and the replay holds the restored root or npm's keys out of use (signatures.md Q-SIG-8430).
Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/signatures/store` | two tests of `roots_hold_test.go`: what the replay makes of an entry with a second pass, what a release ends | under 0.01 s | literals | none measurable |
| Unit, `internal/signatures/upload` | `TestR_SIG_041_ARefusalSaysThatThePublicRootIsOutOfUse` | 0.01 s, 0.04 s with the race detector | two attestations of a few kilobytes made by the test | none measurable |
| Unit, `internal/api/v1` | one assertion more in the case of the settings | none | none | none |
| Unit, `internal/bastionmain` | four cases of the feed's table for `signature.trust_root.updated`: with and without something taken away, a `narrowed` that is no list, no details | none | literals | none |
| Vitest, `web/` | one case of `signature-settings.spec.ts`: the sentence for the root, npm's keys and both, and none without a hold | 0.1 s | four settings answers | none measurable |
| Integration, `signatures` | `TestR_SIG_041_ARestoreHoldsAPublicRootThatARefreshNarrowed`, in process without a replica: what is journaled, the replay with a second pass, the end by a refresh and by a release; one case more of npm's provenance | 1.1 s with its database, 0.01 s | the shipped documents (about 9 KB) with an entry removed | the shard of `signatures`: about 1 s |
| Integration, `backup` | two entries more in `TestR_SIG_041_WhatNarrowedTrustIsReplayedIntoARestore`: a refresh that narrowed the root, one that only let a version go | under 0.1 s | two entries of about 200 bytes | none measurable |

No client and no end-to-end case; the render walk of the section **Public Sigstore root** shows two states more. With 25 formats nothing grows.

## 509. What the lock pass of a batch adds (SRF-BATCHLOCKORDER-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository` | `TestR_REPO_014_TheLockPassOfABatch`: the locks of eleven batches in their order, and what an entry is granted | under 0.01 s | none | none measurable |
| Integration, `repository` | `TestR_REPO_014_ABatchTakesItsLocksBeforeItsFirstEntry`, six cases on one replica | 1.0 s | eleven repositories, rows alone | `integration` about 1 s |
| Integration, `repository` | `TestR_ARCH_019_ABatchInACycleOfWaitsRunsAgainByItself`, three cases on one replica, with the database's `deadlock_timeout` at 50 ms | 1.0 s | nine repositories, rows alone | `integration` about 1 s |
| Integration, `repository` | three loops of batches more in `TestR_REPO_011_WritersAndSavesOfARepositoryNeverWaitInACycle`, in its 2 s | none more | rows alone | none |

No client and no end-to-end case. With 25 formats nothing grows: no format's code is on the road.

## 510. What naming the scripts of an RPM package adds (SRF-INSTALLSCRIPTS-3, 2026-12-29)

A version's page names the scriptlets and triggers of an RPM package and shows their text (formats/rpm.md R-RPM-8530). Measured on the
development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/rpm/rpmfile` | four tests: every kind of script, also of a header marked as a source package; those of the two fixtures rpmbuild made; entries that do not fit together, a trigger's moments and the sum of the kept texts among them; a long list of watched names | 0.02 s together, the sum a few milliseconds of it | headers of under 3 KiB made by `rpmtest`, two of about 320 KiB in memory for the sum | none measurable |
| Unit, `internal/formats/rpm`, `internal/formatdata/rpm` | four tests: when "none" is said, the labels and which source package is left out, which file is the first, `runs` with up to 32 names and with more; kit checks 11 and 40, which were skipped; the job's answers in a test that exists, three of them for an architecture no upload could have | under 0.01 s each | headers of under 3 KiB | none measurable |
| Unit, `internal/formats/scripttext`, `internal/bastionmain/catalogue` | a file's scripts whole or not at all; an RPM package's scripts in the contents document | under 0.01 s, 0.05 s | texts of up to 512 KiB in memory; one row | none measurable |
| Unit, `internal/formats`, `internal/archtest` | a case more in the test of the file answered; `TestR_UI_221_OnlyTheFacilityWritesAFilesScripts`, a fixture and the tree, on the package's one typed load of the tree | under 0.01 s; 0.05 s for the fixture | three labels; a fixture of five small packages | none measurable |
| Unit, web | three cases in `package-scripts.spec.ts`, three in `package-version.spec.ts`, more assertions in `version-metadata.spec.ts` | under 1 s | none | none measurable |
| Integration, `postgres` | `TestR_UI_221_AReadingWaitsForAReplacedContent`, `TestR_UI_221_AJobHoldsTheItemBeforeItsRows` | 0.3 s each | one row of a few bytes each | `integration` under 1 s |
| Integration, `rpmlocal`, `rpmremote` | cases that exist upload one architecture more and ask for the scripts | under 0.5 s in all | one package of under 3 KiB | none measurable |
| Renders | two screens, `package-version-rpm-scripts` and `-no-scripts`, and the opened rows of `package-version-rpm-details` | 11 s of one worker | the seed's packages of a few KiB | `ui-layout` 11 s of one worker over its shards |

Reading the 16 scripts of the largest real set takes 0.17 ms and 28 KiB; the largest header measured, of 5.0 MB,
takes 10 ms, the scripts included. No client and no end-to-end case.

## 511. What the drop of the indexes with the upstream address adds (SRF-SHADOWOLDEVIDENCE-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) with other work running beside it [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/repository`, `internal/formathost`, `internal/cluster/kv` | cases of `TestRemoteURL` and `TestFlightKey`, `TestR_REPO_024_ABackgroundRunNamesTheUpstreamAddressAsItIsStored` | under 0.01 s | none | none measurable |
| Unit, `internal/repository`, `internal/app` | `TestR_REPO_011_AnUpdateSaysWhetherTheAddressChanged`, `TestR_REPO_011_AnotherAddressDropsTheDocumentsOfAFormatWithANameServer` | under 0.01 s | none | none measurable |
| Integration, `proxy` | `TestR_REPO_048_AnAnswerOfAnAddressTheRepositoryLeftIsNotStored`: a fill and a renewal whose answer comes after the address changed, of an adapter bound to the address and of one that is not | 2.4 to 7.4 s with the load beside it, most of it the replica's start | documents of 5 bytes | `integration` about 3 s |
| Integration, `proxy` | `TestR_REPO_028_A404CountsForTheAddressThatAnsweredIt`: a remembered `404` on two replicas, one on its way, one for a stored document | 1.4 to 2.2 s, most of it the start of two replicas | documents of 5 bytes | `integration` about 2 s |
| Integration, `helmremote`, `apkremote`, `cranremote`, `condaremote` | one subtest each on the index the test stored: another address, then the check's answer, the rows and a stored package file | 0.06 to 0.2 s each | none beyond the index the test holds | `integration` about 0.4 s |
| Integration, `rpmremote` | one subtest: the roots, the record of a root the upstream lacks, and a pair of the address before | 0.6 s | none beyond the tree the test holds | `integration` about 0.6 s |
| Integration, `debremote` | one subtest over the records of two suites; two cases of the floor's test changed | 0.4 to 1.8 s | a few rows | `integration` about 1 s |
| Integration, `virtual` | one subtest of `TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent`, on its replica: the whole path with Helm | 0.6 to 3.2 s | two indexes of one chart | `integration` about 1 to 3 s |

No client and no end-to-end case. A further format with a `NameServer` adds one subtest below a second to its own area; a format without one
adds nothing. With 25 formats that is about 3 s more in `integration` at most.

## 512. What remembering a rejected token adds (SRF-THROTTLEREPEAT-1, 2026-12-29)

The unit rows are measured on the development machine (`darwin/arm64`) [V]; the integration row is an estimate from the poll interval of
the change log, not a measurement [J].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/auth/token` | seven tests of `rejections_test.go`: a rejected token (also a Bastion's) read and counted once a window, in parallel too, different ones one each, what is not remembered, what ends a rejection, an entry without one; on a fake database and a faked clock | under 0.01 s each | none | none measurable |
| Unit, `internal/auth/token` | `TestR_AUTH_038_TheMemoryOfRejectionsIsBounded` | 0.03 s | 4,097 hashes of 32 bytes | none measurable |
| Unit, `internal/auth`, `internal/auth/token` | `TestR_AUTH_038_ACredentialRefusedWithoutALookupCountsNothing`, `TestR_AUTH_038_ARegistryTokenRefusedByItsMACCountsNothing`; each takes the place of a test that asserted the count | under 0.01 s | none | none measurable |
| Integration, `identity`, `bastionreg` | an assertion more in the tests of a declared SCIM token, a declared Bastion token and a key registered again: a value refused before it was stored is accepted afterwards | estimated: at most one poll of the change log (1 s by default) for each value a waiting assertion covers | none | `integration` a few seconds at most, estimated |

No client and no end-to-end case. With 25 formats nothing grows.

## 513. What reading the other index of a folder adds (SRF-INDEXFORMREFUSED-1, 2026-12-29)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda`, `internal/formats/apk`, `internal/formats` | a form of the index refused: the gate, a client's request, a virtual's member, the catalogue, the note and its end; a refused folder beside a read one, for a name asked for and for a mirror pass | 0.7 s | one to six packages of under a kilobyte | none measurable |
| Unit, `internal/proxy`, `internal/formathost` | the mark of a `403`, through `Metadata` and the catalogue's `Document`; a refused subdir beside a read one; the one request for a stale copy, seventeen cases of two formats | 0.5 s | indexes of under 200 bytes | none measurable |
| Integration, `condaremote` | two subtests: a channel that answers `403` for the indexes it does not have, and a search of it once the stored index is past its period | 0.4 s | two packages of under a kilobyte | `integration` about 0.4 s |

No client and no end-to-end case. With 25 formats the same: Alpine has no integration case, since the engine's part is shown once.

## 514. What a contained panic in every job and the order of a cleanup run's locks add (SRF-PANIC-1, SRF-CLEANLOCK-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Integration, `cleanup` | two subtests of `TestR_STOR_040_DeleteRulesTimesAndTheGate`: a run's end waits for the held gate and holds no run's row meanwhile; a run's end and the disable-all do not wait for each other | 0.05 s and 0.08 s | three rules and three runs, rows only | `integration` under 0.2 s |
| Unit, 15 packages of the worker's jobs and what requests share with them (`internal/vuln`, `internal/signatures`, `internal/signing`, `internal/blob`, `internal/ci`, `internal/backup`, `internal/jobs`) | 33 tests `TestR_ARCH_028_*`: a panic in one item's work is that item's failure, the others finish, the slot is given back | 0.4 s together, of which 0.2 s wait for a copy's first progress report and 0.05 s for a timer | the packages' own fakes; objects of bytes to 1 KiB, one archive of 200 entries of bytes, 500 list entries in memory | the unit job under 1 s |
| Unit, `internal/proxy` | one test: a panic in a timer of the engine is logged and ends that look alone | under 0.01 s | none | nothing measurable |
| Unit, `internal/panics` and `internal/archtest` | a case for `Try`; the parse of seven more trees and cases for a `WaitGroup`'s `Go` and for the callbacks of timers and contexts | under 0.5 s | source files | the unit job under 0.5 s |

No client and no end-to-end case. With 25 formats nothing grows: no format is named.

## 515. What the first client of a staged file adds (SRF-STAGEDPACE-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/blob` | four tests of a led window: who the writer waits for, what frees it, every byte of a ring with a waiting writer, and the caller's part of the spool | 0.06 s | at most 64 KiB | none measurable |
| Unit, `internal/proxy` | eight tests of the first client, in the world of the window's tests | 0.15 s | 256 KiB a request | none measurable |
| Unit, `internal/proxy` | two cases more in `TestR_REPO_078_TheTimeToStoreIsLearnedWhereNoClientPacesTheFetch` | 0.1 s | 8 MiB each from memory, the least file that teaches | none measurable |
| Unit, `internal/proxy` | `TestR_REPO_025_ABackgroundFillTheObjectStoreRefusesReturnsTheError` | 0.01 s | 5 bytes | none measurable |
| Integration, `proxy` | `TestR_REPO_026_TheFirstClientOfAStagedFileReadsItsWindow`: a file of three parts of the least size and a window of 1 MiB | 1.3 s | 15 MiB from memory | `integration` about 1.3 s |

No client and no end-to-end case. With 25 formats nothing grows: a staged fill is the same for every format.

## 516. What the streamed build of the Debian indexes adds (SRF-DEBBUILDMEM-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/indexjob` | `TestR_REPO_081_AFileOfABuildGoesThroughTheSpool`, `TestR_REPO_081_ASpoolThatFailsStopsTheWriter` | 0.1 s | 4 MiB written once | none measurable |
| Unit, `internal/formatdata/deb` | `TestR_DEB_010_ABuildHoldsNoIndex`: the live heap of a build of 500 and of 5,000 files | 0.4 s, 4.8 s with race and coverage | generated paragraphs of 2 KiB | `unit` about 5 s |
| Unit, `internal/formatdata/deb` | `TestR_DEB_011_APublishedSuite`, `TestR_DEB_010_EveryWayOutEmptiesTheSpool`, `TestR_DEB_010_ParagraphsAreReadInBatches`, `TestR_DEB_016_AKeyWithdrawnDuringABuildSignsNothing`, `TestR_DEB_016_ARepositoryWithoutAKeySpoolsNothing`, `TestR_DEB_016_AKeyMadeAfterTheSnapshotSigns` | under 0.1 s | a few paragraphs | none measurable |
| Integration, `deblocal` | `TestR_DEB_014_ASuiteNamesTheComponentsItsIndexLists` uploads a package of `all` too and reads four indexes | about 1 s more | a few hundred bytes | `integration` about 1 s |

No client and no end-to-end case. With 25 formats nothing grows. The stand-in of a build's publication port (`indexjobtest`) is shared:
another format's build adds its own case and no fixture.

## 517. What the streamed build of the RPM metadata adds (SRF-RPMBUILDSTREAM-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formatdata/rpm` | `TestR_RPM_012_ABuildHoldsNoList`: the live heap of a build of 500 and of 5,000 packages | 0.1 s, 0.3 s with race and coverage | one frame of 2 KiB, written 16,500 times | none measurable |
| Unit, `internal/formatdata/rpm` | `TestR_RPM_021_AMergeHoldsNoList`: the live heap after a merge of 120 packages | 0.1 s, 1.5 s with race and coverage | 1.5 MiB of generated metadata, merged twice | `unit` about 2 s |
| Unit, `internal/formatdata/rpm` | `TestR_RPM_012_APublishedRoot`, `TestR_RPM_012_EveryWayOutEmptiesTheSpool`, `TestR_RPM_006_AKeyWithdrawnDuringABuildSignsNothing`, `TestR_RPM_021_AFaultOfTheSpoolIsNoMembersFault` | under 0.1 s | packages of a hundred bytes | none measurable |
| Integration, `postgres` | the pages of a root in `TestR_RPM_012_TheSumsOfARoot` | under 0.1 s | the rows the test holds | none measurable |

No client and no end-to-end case. With 25 formats nothing grows.

## 518. What a sparse entry past the bound adds (SRF-SPARSECHECK-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/unpack` | `TestR_MAL_007_ASparseEntryPastTheBoundIsNotExpanded`, `TestR_MAL_008_ASparseEntryPastTheBoundOfTheBlobsOwnTarIsTold`, `TestR_MAL_007_ATarWithASparseEntryPastTheBoundThatBreaksIsHandedOnOnce`; two cases more in `TestR_MAL_008_ASparseEntryAndAnEntryThatBreaksOffAreBounded` | 0.03 s | tars of 3 to 5 KiB, one blob of 70 KiB; the holes are never made | none measurable |
| Unit, `internal/malware/scanner` | `TestR_MAL_007_ASparseEntryPastTheBoundDoesNotEndTheCheck`, against the fake `clamd` | 0.03 s | seven blobs of at most 5 KiB | none measurable |

No client and no end-to-end case. With 25 formats nothing grows. The pinned ClamAV's answer for such a tar was measured once by hand
(malware-scanning.md R-MAL-030).

## 519. What a joblib file of before 0.10 that lies open adds (SRF-OLDJOBLIB-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/modelcheck` | `TestR_MAL_044_AnArrayWrapperOfBeforeJoblib010IsJudgedByTheFileItNames`: 20 pickles for each of the two module paths, open and in a zip; `TestR_MAL_044_AFileNamedAsAnArrayIsWalkedAsAPickle`: five files; two walks more in `TestR_MAL_044_ManyStringsLeaveRoomForTheImports` | 0.01 s together | pickles of under 200 bytes | none measurable |

No client and no end-to-end case. With 25 formats nothing grows.

## 520. What a clean verdict that outlives one check without a result adds (SRF-CLEANFAILED-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/job` | `TestR_MAL_009_WhatLeavesAVerdictInForce`, in place of `TestR_MAL_009_WhatLeavesAFindInForce`: each verdict, each end of a check, each code | under 0.01 s | none | none measurable |
| Unit, web | one case more in `malware-status.spec.ts` and in `malware-mark.spec.ts` | milliseconds | none | none measurable |
| Integration, `malware` | `TestR_MAL_009_ACleanVerdictOutlivesOneCheckWithoutAResult`: the store in process, no replica; one step more in `TestR_MAL_009_OnlyACleanCheckOrAReleaseLiftsAFind`: the file's answer | 0.2 s | one row without content | `integration` about 0.2 s |
| Integration, `malware` | one subtest more in `TestR_MAL_001_WhatACommitStoresIsScannedOnce`: a disabled holder, one run of the task and one scan | 0.1 s | none: two blobs the test already holds | `integration` about 0.1 s |
| Integration, `malware` | one subtest more in the same test: an only holder disabled and enabled again, five runs of the task, two scans | 1.6 s | two files of about 20 bytes | `integration` about 1.6 s |
| Renders | no screen and no picture more: a seeded clean file carries a later check, and the shot `malware-settings` counts its row | none | one row of the seed | none |

No client and no end-to-end case. With 25 formats nothing grows.

## 521. What a zip of arrays with a file that is none adds (SRF-NPZMEMBER-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/malware/modelcheck` | `TestR_MAL_044_AZipOfArraysHoldsNothingElse`: six zips, each as a blob, as a tar's entry, in a compressed tar and as a stream; one case fewer in `TestR_MAL_044_ANumPyFilesObjectsAreWalkedAsAPickle` | 0.01 s | zips of under 2 KiB | none measurable |

No client and no end-to-end case. With 25 formats nothing grows.

## 522. What the search of a platform without a shard index adds (SRF-CONDALOOKUP-1, 2026-12-30)

Measured on the development machine (`darwin/arm64`) [V].

| Tier | What | Run time | Data | Every CI leg gains |
|---|---|---|---|---|
| Unit, `internal/formats/conda` | a case more in `TestR_CONDA_016_ARefusedSubdirIsReadBesideShardedOnes`: a subdir that has a classic index alone beside one with shards | under 0.01 s | two indexes of under a kilobyte | none measurable |

No integration case, no client and no end-to-end case. With 25 formats the same.
