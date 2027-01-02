# What the tests cost

What a push, a nightly and a format cost in CI, how the integration areas and the renders are cut into parallel jobs, and the
measurements of the product that other pages rest on. The rule behind it is "Tests stay runnable" of [CLAUDE.md](../../CLAUDE.md):
a behaviour is tested once at the cheapest tier, a format adds a constant, and a measurement is not a test.

Every figure has its day. Nothing keeps the figures current: who measures again writes the new figure and the new day in place of the
old ones. What a single change adds to the tests stands in the body of its commit, not here. A new format adds one row to the
[table of the formats](#17-what-a-format-costs-per-tier-2026-12-09).

Marks: **[V]** read from a job record, a test report or a log. **[I]** computed from such values by a stated rule. **[J]** a judgement.
A workstation is a developer's machine under other work, so its seconds are an upper bound.

## 0. The result in short

Runner minutes are the wall clock of each job, summed.

| What | Runner minutes | Day, source |
|---|---:|---|
| A push of shared code, with npm's leg | 300 to 330 | 2026-11-23 [V] |
| A push that starts no format's leg | 273 | 2026-11-23 [V] |
| A push of one format's code | 284 to 298 | 2026-11-23 [I] |
| A push that starts every format's leg (five formats) | 444 to 453 | 2026-11-23 [V] |
| A nightly of every leg (five formats with a set) | 764, in 284 minutes of wall | 2026-11-22 [V] |
| What the nightly gained since: 18 formats' sets, the docs search's index, two fuzz jobs, every screen, pods in the platform matrix | about 378 | 2026-12-27 [I: 162 + 12 + 42 + 140 + 22] |

* **More than half of an e2e leg is set-up.** On 2026-11-20, 95 of the 173 e2e minutes of a push were cluster, images, test upstreams and
  teardown [I]. `make dev-up` alone takes 2.5 to 3.5 minutes a leg [V].
* **A format's own leg runs only for that format's own code**
  ([which e2e legs a change runs](releasing.md#which-e2e-legs-a-change-runs)). Shared code starts npm's leg alone, so a further format
  adds to most pushes its unit tests, its integration areas and its budget of screens, and no leg.
* **The formats added since the first five are much smaller**: a leg of 6 to 10 minutes against a mean of 18, and 18 to 68 s of
  integration tests against a mean of 225 ([the table](#17-what-a-format-costs-per-tier-2026-12-09)).
* **A release waits for runners, not for tests.** On 2026-12-14 two releases came 32.3 and 30.7 minutes after their push; 19 and 17 of
  these minutes were waits for a runner [V]. Of the jobs that gate a release, the unit tests are the longest.

The medians of single jobs from the pushes of 2026-12-13 to 2026-12-16 [V]. Code Linting and GoSec are from before the
[Go build cache of the day](../spec/architecture.md#q-arch-1303--the-lint-and-gosec-jobs-share-a-go-build-cache-of-the-day), which was expected to
take 3 to 5 and 1 to 3 minutes off them [I].

| Job | Minutes | Job | Minutes |
|---|---:|---|---:|
| `e2e (bastion)` | 25.4 | unit tests | 15.3 |
| UI layout checks, each of the six screen parts | 25.6 | Code Linting | 13.7 |
| `e2e (access-long)` | 22.0 | Container Scan (the built images) | 13.2 |
| `e2e (push)` | 18.6 | GoSec | 7.8 |

## 1. Method (repeatable)

1. **Jobs:** `gh api repos/guided-traffic/quader/actions/runs/<id>/jobs --paginate`. A job's minutes are `completed_at - started_at`, a
   step's the same on the step. The time in the queue is `created_at` to `started_at` and counts apart.
2. **Tests:** `gh run download <id> -p 'test-*' -p 'e2e-*report*'`. The Go reports are `go test -json` streams; a top-level test's
   `Elapsed` is its time. Unit packages run side by side, so their seconds do not add up to wall time.
3. **Steps of an e2e leg:** the tests are the step `make e2e`; what that step takes beyond its top-level tests is the driver, the client
   pods and the test upstreams. Every other step is set-up or teardown.
4. **Locally:** `test/integration/run.sh -json ./test/integration/<area>/` for an area, alternating runs of before and after for a
   comparison. Give the load of the machine beside the figure.
5. **One run is one sample.** The runners share their nodes: the loss of one node doubled the time of Code Linting, GoSec and the
   container scan on 2026-12-12 [V]. Compare medians of many green jobs.

## 17. What a format costs, per tier (2026-12-09)

A new format's work states its own numbers against this table and writes its row; a figure above today's largest says why.

* **Unit** and **kit**: package seconds of `internal/formats/<format>/...` and `internal/formatdata/<format>` with race detector and
  coverage, and of the kit's plain run. The first five are from CI on 2026-12-09 [V], the others from a workstation on the day their leg
  was built [V].
* **Integration**: the sum of the format's areas in [weights.txt](../../test/integration/weights.txt) as of 2026-12-21. Down to
  Maven these are CI seconds of 2026-12-14; from RPM on, one local run each. † An area the file does not name counts as its default of
  27 s.
* **Leg**: the median of the green legs on `main` up to 2026-12-09 for the first five; single runs or [I] for the others.
* **The set**: `make e2e SET=<format>` on a workstation with the cluster up: the driver, the stub, the client image and the tests.
* **Client image**: unpacked, `linux/arm64`.
* **Nightly**: the minutes of the format's job in `nightlyMinutes` of
  [lanes_test.go](../../internal/tools/ciworkflows/lanes_test.go), which says which of them a nightly measured; NuGet's job runs
  outside the lanes and is from the nightlies up to 2026-12-08.

| Format | Unit, s | Kit, s | Integration, s | Leg, min | The set, s | Client images, MB | Nightly, min |
|---|---:|---:|---:|---:|---:|---:|---:|
| npm | 135 | 0.5 | 221 | 24 | – | – | 24 |
| NuGet | 115 | 0.5 | 128 | 18 | – | – | 20 |
| OCI | 50 | 0.1 | 301 | 22 | – | – | 20 |
| Debian | 47 | 0.8 | 364 | 12.5 | – | – | 11 |
| Ansible | 95 | 0.6 | 110 | 14 | – | – | 15 |
| **mean of these five** | **88** | **0.5** | **225** | **18** | | | **18** |
| Terraform | – | 0.3 | 66 | 7.1 to 8.7 | 57 to 69 | 193, 235, 250 | 10 |
| Hugging Face | 1.7 | 0.04 | 68 | 7.2 to 8.6 | 58 to 110 | 222, 886 | 8 |
| Ollama | 1.8 | 0.04 | 42 | 9 [I] | 34 to 38 | 144 | 8 |
| PyPI | 6.8 | 0.12 | 41 | 7.2 | 79 | 323 | 9 |
| Helm | 6.8 | 0.06 | 33 | 6.4, 8.5 | 33 to 38 | none | 9 |
| Go | 9.7 | 0.13 | 37 | 8 [I] | 26 to 46 | none | 6 |
| Maven | – | – | 30 | 9 [I] | 108, and about 50 for sbt's case | 674 | 15 |
| RPM | 14.6 | 0.28 | 45 † | 10 [I] | – | 541 in three | 11 |
| apk | 21 | 0.5 | 43 † | 9 [I] | 72 | 13 to 16 each | 10 |
| conda | 15 | 2.0 | 43 † | 9 [I] | 65 to 103 | 669 | 10 |
| Cargo | 13.8 | 0.45 | 22 | 9 [I] | 58 | 877 | 9 |
| Composer | – | – | 18 | 8 [I] | 76 | 223 | 8 |
| RubyGems | – | – | 18 | 8 [I] | 49 | 205 | 8 |
| pub | – | – | 21 | 9 [I] | 40, 95 with the image's load | 980 | 9 |
| Conan | – | – | 61 † | 8 [I] | 79 | 204 | 8 |
| CRAN | – | – | 19 | 10 [I] | 114 | 995 | 10 |
| VS Code extensions | – | – | 44 † | 9 [I] | 87 | 712 | 7 |
| Hex | – | – | 42 | 9 [I] | 68 to 84 | 344 | 7 |

"–" is not measured apart. The generic format has no leg and no client; its areas `files`, `genericremote` and `genericvirtual` take
146 s.

**Screens** (2026-12-09 [V] for the counts, [I] for the minutes): npm has 123 pairs of screen and kind of user, OCI 100, Ansible 71,
Debian 49, NuGet 37. At about 9.7 s a pair a mean format costs 13 runner minutes where every screen is rendered: in the nightly and on a
push that changes the format. Every other push renders the format's budget of screens
([which screens a push renders](web-ui.md#which-screens-a-push-renders)).

**What a format of the mean size adds to a push that does not touch it** [I]: about 20 s of the unit job's wall time and 225 s of
integration tests spread over four shards. The formats after the first five add 18 to 68 s of integration tests.

### 4.4 Mean and projection to 25 formats under today's structure

The projection of 2026-11-20 [I] is why a format's leg is tied to its own code
([Q-ARCH-540](../spec/architecture.md#q-arch-540--a-formats-e2e-leg-runs-on-a-push-only-when-that-formats-own-code-changed)). It took the
mean of the five formats with a client, 28.6 runner minutes a push (12.6 of set-up, 7.2 of the format's own client, 8.7 of behaviour that
every format repeats), and added it 19 times:

| Runner minutes | Five formats, 2026-11-20 [V] | 25 formats, every leg on every push | 25 formats, a leg only for its own code |
|---|---:|---:|---:|
| A push of shared code | 396 | 939 | about 508 |
| A nightly | 683 | 1,244 | about 1,104, with one set of 17.9 minutes a format |

With 24 formats in the tree the last column is an upper bound: the formats that came since cost less in every tier than the mean it
assumes.

**The nightly's wall clock** is its longest lane. At most three `large` legs run at once. By `nightlyMinutes` lane 1, which holds no
format's set, takes 260 minutes, lane 2 takes 230 and lane 3 takes 225 [I, 2026-12-22]. A new format's set joins the lane that ends first;
lanes_test.go fails when a format's set would make a lane the longest. About 65 minutes are left, which is six or seven more formats of
today's size.

## 43. The integration shards cut by their areas' seconds (2026-12-13)

The integration tier runs in four jobs with a stack each. [shards.sh](../../test/integration/shards.sh) places every area by its seconds
in [weights.txt](../../test/integration/weights.txt), the heaviest first, into the shard that holds the fewest seconds so far
([Q-ARCH-1219](../spec/architecture.md#q-arch-1219--the-integration-shards-are-cut-by-the-seconds-their-areas-took-in-ci)).

* `make integration-shards` prints the plan. Today it puts 1,485 to 1,487 s of areas into each shard; shard c starts with 60 s for the OCI
  conformance suite.
* An area the file does not name weighs the median of the areas, 27 s, so a new area needs no edit.
* [weights.sh](../../test/integration/weights.sh) writes the file from the reports of a green run. It was last read from CI on 2026-12-14;
  the areas that came later carry the seconds of one local run.
* When a shard passes 35 minutes green, the weights are read again; when one still does, the matrix gets a fifth shard. The limit of 45
  minutes is not raised.

**What a shard spends outside its tests** (2026-12-13): 43 to 134 s of set-up [I], 84 to 218 s for the build of its test binaries, beside
which the stack starts, and 22 to 24 s after the tests [V]. The binaries are linked once (`go test -o`): 12 packages pause 0.1 to
0.3 s between each other in all, where a link per package took about 35 s.

**The heaviest areas** in seconds: `backup` 352, `bastion` 269, `ci` 234, `coordination` 223, `npm` 221, `mirror` 197, `postgres` 177,
`proxy` 174. `backup` is work, not waiting: most of its tests restore into a fresh installation, about 3 s each, half of it the schema's
steps [V, 2026-12-12].

**What one installation costs** (`testenv.NewStack`, one replica; 2026-12-09 [V], medians of 12 on a workstation): 0.03 s for the clone of
the migrated template, 0.12 to 0.14 s for the start, of which 0.04 s are the object store's start check, and 0.03 s for stop and cleanup.
On a runner it is about 0.6 s [I]. Most integration tests build their own.

## 3.5d The parts of the render set (Q-ARCH-1071, 2026-11-26)

The screens render in six jobs of every sixth pair of screen and kind of user
([releasing.md](releasing.md#ci), [web-ui.md](web-ui.md#renders-of-every-screen)).

| Pass | Pairs | Pairs a job | Runner minutes |
|---|---:|---:|---:|
| A push that changes no format | 630 | 105 | about 109 |
| A push of shared code or of `web/` (npm's screens whole) | 742 | 124 | about 120 |
| The nightly: every screen | 969 | 162 | about 140 |

Counts of 2026-12-09 [V]; minutes [I] at 5.8 s of a job a pair (17.5 s of a browser, three browsers side by side) and 8 minutes a job that do
not depend on its screens. Measured a week later over 214 green jobs: 151 screens a job at 12.3 s of a browser each, 172 s until the
servers run, 265 s for the seed, 863 s for the screens, 25.6 minutes for the job (medians, 2026-12-14 to 2026-12-16 [V]).

* A job whose render step passes 30 minutes gets one more number in the matrix; the timeout of 45 minutes is not raised.
* `make ui-renders-parts-check` compares the parts' lists with the whole pass and renders nothing: about 5 s.
* The fixtures of the layout checks and the dialogs' states run once a push, in a job of their own: about 7 minutes [I]. A dialog's state
  costs about 0.18 s in both windows together, and the German pass costs as much again [V, 2026-12-03].
* The layout checks themselves take 13.6 ms a light picture, 140 s over the 10,301 pictures of the English set [V, 2026-12-19].
* A picture costs 0.38 s on average [I, 2026-11-20]. A screen of many states or a long list takes minutes: on 2026-12-12 the longest were
  the screens of an npm remote with 87 pictures (108 s) and of the malware settings (114 s) [V].

## 5. The largest candidates

Where the runner minutes were on 2026-11-20, ranked by what was at stake
([Q-ARCH-1063](../spec/architecture.md#q-arch-1063--where-the-minutes-of-the-suite-are-each-of-the-six-ranked-costs-decided)
decides the first six). Other pages name
a candidate by its number.

| # | Candidate | Per push | Per nightly | What would have to be true to move it to a cheaper tier |
|---|---|---:|---:|---|
| 1 | The fixed cost of every kind leg: cluster, images, test upstreams, teardown | 95 of 173 e2e min | 241 of 658 | a format's cases need no cluster of their own, or formats share one without growing each other's leg |
| 2 | Drain, switchover, failover and pod crash under a client's load, in 12 legs | – | 331 | one platform leg runs each scenario once with one load; a format adds one case of its client |
| 3 | Behaviour that is the same for every format, inside the formats' legs | 21 | – | the in-process test or the kit asserts the same thing; the leg keeps what only a client can show |
| 4 | The formats' integration areas | 30 | – | the cases that repeat a check of the format contract's kit move into the kit |
| 5 | The rendered screens | 33 | – | a format renders what its own pages add; shared components are walked once |
| 6 | Blocks of the vulnerability tests through drains and failovers | – | 50 | a cheaper tier asserts the block, and the drain is not repeated per feature |
| 7 | The client images loaded per leg | 12 | 24 | no leg loads the image of a format it does not test |
| 8 | The alerts' leg | – | 44 | it is not driven by formats |
| 9 | A skipped leg that still takes a runner | 2 | – | the decision falls before the runner is taken |
| 10 | The start of the integration stacks | 3 | – | not worth moving |

## 14. The three measurements section 7 left open, from the runs of 2026-11-20 to 2026-11-23 (read on 2026-11-24)

They decided [Q-ARCH-1060](../spec/architecture.md#q-arch-1060--a-push-that-touches-one-format-runs-that-formats-leg-and-the-tiers-below-it-whole).
Read from the 71 pushes to `main` and the two nightlies of those days.

**A push that touches one format does not happen in practice.** None of the 71 pushes did [V]. Of 682 commits, 464 start no format's leg
(documents, tests, `web/`), 209 are shared code and 9 touch one format alone [V]. Such a push costs 273 runner minutes and the format's leg:
Debian 10.8, Ansible 13.1, NuGet 19.6, OCI 19.9, npm 24.2 [V]. A second format adds nothing to the first one's push.

**The unit tests of a format** are about 21 s of the job's wall time [I]. The five formats' packages were 479 of 2,309 package seconds,
and the job keeps about 4.5 packages busy at once [V]. The format contract's kit runs once for all.

**The nightly** took 747 and 764 runner minutes in 272 and 284 minutes of wall [V]. The formats' own sets were 80 and 89 of them, 11.6 to
23.4 minutes each.

**Who runs beside a nightly:** of the 23 `large` legs of 2026-11-22, 21 had e2e legs of a push beside them, the red ones among them [V].
Each leg writes its neighbours itself
([Q-ARCH-1062](../spec/architecture.md#q-arch-1062--a-nightly-leg-records-the-jobs-of-test-and-release-that-ran-beside-it-and-nothing-holds-a-push)).

## Measurements of the product

Each was run once and is no test. They stand here because a setting, a bound or a decision counts with them.

### 12. The million of R-REPO-045, measured once (2026-11-23)

R-REPO-045's first criterion: an invalidation with an empty path returns within one second over 1,000,000 cached metadata entries
([Q-REPO-481](../spec/repositories-and-proxy.md#q-repo-481--the-million-entries-of-r-repo-045s-criterion-are-a-measurement-the-test-holds-the-invalidations-shape-with-2000)).
Measured with `QUADER_TEST_INVALIDATION_ENTRIES=1000000 test/integration/run.sh -run TestInvalidationAtScale -v ./test/integration/repository/`
on a workstation [V]:

| Step | Time |
|---|---:|
| Seed 1,000,000 entries and `VACUUM (ANALYZE)` | 15.8 s |
| `Invalidate` with an empty path: one row, one count | **46 ms** (the bound is 1 s) |
| The fold with the product's batch of 5,000, every entry expired | 70 s |

The test holds the shape with 2,000 entries in 0.5 to 0.9 s. Not measured: the call on the PostgreSQL of the reference environment, and
the fold beside a cache that serves requests.

### What a worker's slots and model checks hold

The live heap above the idle process at its peak [V]. The chart's memory check counts with the last column
([Q-HA-584](../spec/ha-and-helm.md#q-ha-584--the-chart-refuses-more-slots-than-a-workers-memory-holds),
[Q-HA-8270](../spec/ha-and-helm.md#q-ha-8270--the-two-largest-model-checks-count-in-a-workers-memory)).

| Queue (2026-12-21) | What was run | Peak | Counted |
|---|---|---:|---:|
| `index` | RPM: `primary.xml.zst` of Fedora 43, 16 MB, 77,664 packages | 45.3 MiB | 46 MiB |
| `index` | Debian: `Packages.xz` of trixie main amd64, 9.2 MiB, 68,829 packages | 21.8 MiB | |
| `downloads` | four at once of 48 MiB each: a body goes to the spool | 1 MiB each | 46 MiB: a run may read a remote's index first |
| `mirror` | a pass of 2,000 npm packages, eight fetches at once | 31 MiB | 32 MiB |
| `contents` | a `.deb` of 12,000 files and 200 MB in `xz -9`, the largest dictionary the reader admits | 69.3 MiB | 70 MiB |

| Model check | What was read | Peak | Counted |
|---|---|---:|---:|
| one of the two that hold a place among the heavy checks | a walk at its bounds inside an xz or lzma file whose dictionary is at its bound (2026-12-25) | 157.3 MiB | 160 MiB |
| the same | a tar in xz with a dictionary of 64 MiB, in it a pickle at the bound of the stack, a zip and an LZ4 file (2026-12-27) | 118.4 MiB | |
| the same | the walk alone; a safetensors header of 16 MiB (2026-12-25) | 93.2 MiB; 48 MiB | |
| every other | a pickle in LZ4 with blocks of 4 MiB, as a tar's entry (2026-12-25) | 28.7 MiB | 30 MiB |
| every other | a tar in xz with a window of 8 MiB; gzip, zstd, LZ4 and zip archives (2026-12-27) | 25.5 MiB; 14 to 22 MiB | |
| every other | a pickle alone, or in zlib or gzip; in bzip2 (2026-12-25) | 19.2 to 20.2 MiB; 23.2 MiB | |
| every other | a GGUF file with 20 chat templates of 1 MiB; a NumPy header of 1 MiB; an `.npz` of 3,000 members with names of 60 KB (2026-12-27) | 3.8 MiB; 1.1 MiB; 9.1 MiB | |

One check reads about 126 MB of an archive a second, measured over 67,716 files at a load of about 50 on 20 cores (2026-12-27 [V]).

### The slowest accepted pictures

The CPU time of the whole of `Process` of [internal/avatar](../../internal/avatar), both PNGs included, the least of seven runs at 1,024 x 1,024
pixels (2026-12-23 [V]). The budget is 1 s; the slowest keeps a margin of 4.2. `make test-performance` holds the budget in the nightly.

| Input | CPU |
|---|---:|
| PNG, 8-bit RGBA, interlaced, Paeth filter | 236 ms |
| PNG, 16-bit RGBA, interlaced, Paeth filter | 230 ms |
| PNG, 16-bit RGBA, Paeth filter | 143 ms |
| PNG, noise of 16 colours | 128 ms |
| JPEG, baseline, noise | 125 ms |
| JPEG, progressive, three components, 46 scans | 107 ms |
| WebP, lossless, one bit a pixel | 90 ms |

The encoder runs at its default level: at the best compression an icon of 256 x 256 pixels of noise costs 0.12 to 2.15 s, at the default 5
to 12 ms. Icons of real photos and drawings are 2 to 6 % larger for it, one flat banner 22 %.

### What an archive's links cost

The worst archives the shared tar reader admits, the best of three runs on a workstation [V]
([Q-ARCH-1597](../spec/architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links),
[Q-ARCH-56650](../spec/architecture.md#q-arch-56650--a-link-is-followed-through-the-other-links-of-its-archive-and-refused-when-its-way-leaves-it)).

| Archive | Time | Held |
|---|---:|---:|
| 4,000 names of 4 KB, 2,040 folders deep, without a link (2026-12-24) | 0.17 s | 19 MiB |
| The same with one link; with names in capital letters; with names that are not ASCII | 0.61 s; 0.75 s; 1.29 s | 19 MiB |
| Every way through 40 links, up and down 20,000 places (2026-12-28) | 0.25 s | 26 MiB |
| One way through 30 links in a row, to the bound of the work | 0.14 s | under 1 MiB |
| 9,900 links in one folder | 0.03 s | 4 MiB |

### Single figures

| What | Measured [V] | Day |
|---|---|---|
| The parse of Debian stable's `main/binary-amd64` into PostgreSQL: 68,829 paragraphs in 14 batches | 3.8 to 4.1 s; 14.7 MiB of live heap; the parse after a cut in batch 11 takes 2.8 s | 2026-12-21 |
| The longest transaction of such a parse, 70,000 paragraphs | 141 to 637 ms | 2026-12-21 |
| A download of 640 MiB in parts of 16 MiB, cut by a drain in the 31st part | 77.5 % is not fetched again; recording a part takes 3 ms | 2026-12-21 |
| The tar guard over 10,000 entries of 10 bytes, gzip included; the same with a PAX header each | 32 ms; 61 ms | 2026-12-24 |
| A dry run of a copy of 2,001 files in one request | 16 to 18 s, about a sixth of it the gates | 2026-12-23 |
| `sha1cd` over a Git pack of 64 MiB, the most a pack may hold; `crypto/sha1` | 73 ms; 29 ms | 2026-12-27 |
| The read of an OCI config of 4 MiB in the shape of a BuildKit cache | 21 MiB allocated, 64 MiB at worst | 2026-12-25 |
| A push and a pull of an image of 1,531 tiny layers through a further endpoint | 25 s; 14 s | 2026-12-25 |
| A save of 1,000 new claims beside 21,000 claims of other repositories; the removal of 10,000 automatic claims | 0.11 s; 0.15 s | 2026-12-31 |
| The names claimed beside 200,000 findings of 40,000 packages: 1,000 exact and 1,000 prefix claims; one claim that covers 11,111 packages | 5 ms; 89 ms | 2026-12-31 |
| The first upload beside a remote whose named directories list 28,500 packages | 1.4 s; the next one sends no request | 2026-12-29 |
| A model file of 200,000 arrays of one element (11 MB), checked twice over | 0.9 s | 2027-01-01 |
| The addresses of a document the object store did not take, an index of 200,000 paths (22 MB) | 1.9 s the first time, 1.05 s once the rows stand; the same bytes without an address 0.17 s, a stored document 2.6 s | 2027-01-02 |
