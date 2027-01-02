# perf

Inputs of the performance and end-to-end tests that are data rather than code, and the load scripts of R-ARCH-027. The P-12
driver and the scripts of the other formats join this directory with the work packages that need them.

```
perf/
├── README.md                    this file
├── vuln/                        the performance run of the vulnerability scanning (R-VULN-028, V-1 to V-9), see below
├── k6/
│   └── npm.js                   the targets of R-ARCH-027 an npm client meets (P-1, P-3, P-5, P-7, P-8), against one web replica
├── nuget/
│   └── reference/               the NuGet reference solution (Reference.sln, Reference/Reference.csproj, nuget.config), see below
└── npm/
    ├── reference.sh             writes the reference project below (make npm-reference)
    └── reference/
        ├── package.json         the reference project: root dependencies chosen from the corpus
        └── package-lock.json    its lockfile (lockfileVersion 3), 707 entries today
```

## The vulnerability scanning run

[vuln](vuln) is a Go test package (build tag `integration`) that measures the scenarios V-1 to V-9 of R-VULN-028. It seeds 100,000
stored versions in SQL (90,000 npm in 9,000 packages across `npm-local` and `npm-remote`, 10,000 NuGet in `nuget-local`), each with the
sort key and pre-release answer of its format's view adapter as the host's package writer stores them (R-API-029), and each package
with the folds of its names (`packages.Folds`, Q-HA-511), which only the search reads, no scenario of the run; it starts the
test advisory source ([test/osvstub](../test/osvstub)) with 231,000 npm and 7,400 NuGet records, which are the frozen dumps (the
generator is deterministic), and every other ecosystem of the source with its fixture records alone, and runs one `web` and one
`worker` replica of the composition root against the integration stack. The
package names are those of the filler records, a NuGet package's name its lower-cased ID and its display name the declared ID, as
a push stores them, so version 1.0.0 of every package has one finding: 10,000 findings, 9,000 npm and 1,000 NuGet. Runs before
2026-11-05 seeded the NuGet names in mixed case, which no advisory name matches, and found 9,000.

| File | What it is |
|---|---|
| `vuln/env_test.go` | the report (`.out/perf-vuln.json`), the percentile and histogram helpers, the count of a download after the refills R-ARCH-027 exempts (V-5b, `refills`), the publish body |
| `vuln/perf_test.go` | `TestR_VULN_028_PerformanceRun`: V-1 to V-9 in order |
| `vuln/seed_test.go` | `TestR_VULN_028_TheSeededInstallation`: the shape of the seeded installation |

```shell
make integration-up
set -a; . .dev/integration/env; set +a
go test -count=1 -p 1 -tags integration -timeout 115m -run 'TestR_VULN_028' ./perf/vuln/...     # reports
QUADER_PERF_GATE=1 go test -count=1 -p 1 -tags integration -timeout 115m -run 'TestR_VULN_028' ./perf/vuln/...   # a miss fails
```

It runs in the job `vuln-perf` of [HA and Performance (nightly)](../.github/workflows/performance.yml) with the gate on, and never in
Test and Release. Every value of a run is in `perf-vuln.json` (artifact `vuln-perf`, 30 days); a miss opens an issue. The
environment is the integration stack with the replicas in the test process, not the reference environment of R-ARCH-027
([H-491](../docs/security/vulnerability-scanning.md#h-491--the-performance-run-is-not-the-reference-environment)).

### Reading a run

Each row of `perf-vuln.json` has an `outcome`. Only a `measured` value is compared with its target (`met`); the gate fails the run on a
measured value above its target, and a scenario that does not finish fails it with or without the gate.

| Outcome | When | `value` |
|---|---|---|
| `measured` | the scenario ran to its end | the measurement |
| `not finished` | its wait ran out, or the job it waits for ended without the result (V-1: the full sync ended and npm is not `complete`; V-3: the incremental sync ended other than `succeeded`) | the time it waited, in minutes |
| `not finished` | it failed before it measured (a request answered otherwise than expected) | `null` |
| `not measured` | a scenario it needs did not finish; it did not run | `null` |

| Scenario | Needs | Why |
|---|---|---|
| V-1 | nothing | the import into empty tables |
| V-2 | V-1 | its clock starts when the import completed, and the full evaluation is the one that completion requests |
| V-9 | V-1 | the size of the tables after the import |
| V-3 to V-8 | V-1 and V-2 | each measures an installation that is imported and evaluated; V-3 is an incremental sync only on a complete ecosystem, a full one otherwise |

V-5b ([Q-VULN-98](../docs/spec/vulnerability-scanning.md#q-vuln-98--v-5b-is-counted-in-the-replicas-by-request-not-from-the-databases-commit-counter),
[Q-VULN-99](../docs/spec/vulnerability-scanning.md#q-vuln-99--v-5b-is-the-largest-count-of-a-download-after-the-refills-r-arch-027-exempts-not-the-mean-of-the-transactions-of-a-window))
is counted in the two `web` replicas, not in the database: `testenv.RequestTransactions` is the tracer of their request pools and gives a
statement to the download whose request ID (the answer's `X-Request-Id`) its context carries. The refills R-ARCH-027 exempts are taken
out by name (`refills` in [vuln/env_test.go](vuln/env_test.go): the token check's caches `auth_tokens` and `auth_principals`, each at most
once per `auth.tokens.cache_ttl` and replica). What is left of every download, its statements or its transactions where they are more,
must be exactly 1, the item lookup; the value is the largest over both replicas. A download that is not exactly 1 fails the run with or
without the gate, and the failure names the replica, the request ID, the statements that counted and the refills taken out, for example
`web-1 (scanning on), request <id>: 2 statements and 1 transactions after the refills (GetLiveItem, DatabaseNow; refills none)`: either the
download path gained a statement, which is the cost to remove, or a refill R-ARCH-027 exempts is not on the list yet. The note gives per
replica the largest count, how many downloads were not exactly 1 and how many ran a refill, the mean statements and transactions of a
download before the refills are taken out, and every statement by name; a run on the integration stack reads for each replica about
`GetLiveItem x2000, IdentityGroupsOfMember x1, IdentityPrincipalByID x1, IdentityTokenBySecret x1` (one or two downloads ran the refill;
the token's and the principal's can fall to two downloads). The note ends
with the count of runs before 2026-11-06, the database's commits over the window minus an idle window: it includes the database's
background and lags by up to 10 s, so it moved between 0.72 and 1.07 from run to run; it compares with those runs and is not the
value.

The regression issue lists every row that does not meet its target with its outcome and the note (`its wait ran out after 40m0s`,
`V-1 did not finish`). A wait that gives up logs, in the test output: the advisory source state of each ecosystem (`state`,
`failures`, `last_error`, `attempted_at`, `synced_at`, `records`), every job of the scanning (state, attempt of max attempts, `run_at`,
`locked_until`, progress, checkpoint, error), the rows queued for evaluation and the names an unfinished sync left in
`vuln_sync_touched`, and the last 80 lines of each replica's log that are WARN or ERROR, from the components `vulnerabilities` and
`jobs`, or requests to the advisory source. Each replica's whole log up to that moment, and again at the end of a failed run, is in
`.out/perf-vuln-logs/<replica>.log`, which the workflow uploads with the report.

Runs before 2026-11-05 do not compare with later ones on V-1, V-8 and V-9: the test source then kept every filler record numbered
10,000 or above when the NuGet filler was lowered from 231,000 to 7,400, so NuGet held 228,403 records instead of 7,403. V-1 included
their import (NuGet runs before npm), V-8 served a page of the 228,403 (28,569,143 bytes, computed with the page's renderer; the page
of 7,403 is 903,143 bytes), and V-9 counted 459,415 advisories. `TestR_VULN_028_TheSeededInstallation` checks the sizes of the dumps.

Runs from 2026-12-10 to 2026-12-16 do not compare with others on V-1, V-2 and V-9: the test source gave its 231,000 filler records to
every ecosystem of its fixture, which gained Debian on 2026-12-10, PyPI on 2026-12-12 and Go and Maven on 2026-12-13, so the run
imported five dumps of npm's size (the nightlies of 2026-12-15 and 2026-12-16: V-1 3.323 and 4.389 min, V-9 0.609 GiB, V-2 0.461 and
0.841 min, against V-1 0.69 to 0.71 min, V-9 0.153 GiB and V-2 1.08 to 1.47 min from 2026-12-06 to 2026-12-09). From the change of
2026-12-16 the filler fills npm alone again (a local run after it: V-9 0.153 GiB with 238,419 advisories)
([Q-VULN-383](../docs/spec/vulnerability-scanning.md#q-vuln-383--the-performance-runs-filler-fills-the-npm-dump-alone)).

V-4 publishes names the npm dump holds and has since its first run (2026-11-03): nine in ten are the first publish of a name, which
records the dump's advisory of the name as a claimed-name match, one in ten the next version of a stored package. Until 2026-12-16 the
code called those names "not in the dump"; the description changed, the measurement did not
([Q-VULN-382](../docs/spec/vulnerability-scanning.md#q-vuln-382--v-4-measures-the-first-publish-of-a-name-the-npm-dump-holds-with-its-claimed-name-match)). From
2026-12-16 the claimed-name match is written in the round trip of the reads, so V-4 measures one round trip where it measured two;
values before and after do not compare
([Q-VULN-384](../docs/spec/vulnerability-scanning.md#q-vuln-384--the-commit-hook-writes-the-claimed-name-matches-with-its-reads-and-takes-them-back-where-the-claims-rule-decides-otherwise)).

From 2026-12-25 V-4 discards a warm-up round before its three, and V-5a is the median of three rounds in place of one round's value.
The first round had been the slowest every night, so V-4 reads lower than before for the same code: compare it with the
second and third round in an older run's note.

From 2026-12-30 the gate reads V-4's median; the p99 stands in the note, per round and as the median of the three rounds
([Q-VULN-41210](../docs/spec/vulnerability-scanning.md#q-vuln-41210--v-4-is-asserted-as-a-round-trip-and-a-median-and-its-p99-is-recorded)).

The nightlies' p99 of V-4 rose in December 2026, from about 2.6 ms until 2026-12-08 to 4.3 ms from 2026-12-17 (without the first round).
Both ends were run on 2027-01-02 on a quiet development machine, four times each in turn, a fresh stack for each run:

| | 5df1cd1ed8 | 94c952fd16 |
|---|---|---|
| V-4, p99 of the second and third round | 0.92 to 1.22 ms | 0.76 to 1.03 ms |
| V-4, median | 0.61 to 0.65 ms | 0.49 to 0.50 ms |
| V-7a | 10.9 to 15.5 ms | 13.5 to 18.4 ms |

V-4's rise did not show there; its median fell by a fifth. So nothing points to the code or the pins of that span, and the runner was not
tested. V-7a was higher in three of the four pairs, far below its 300 ms.

## The npm load scripts

[k6/npm.js](k6/npm.js) runs five k6 scenarios one after the other against one `web` pod's listener, from inside the cluster: P-1 (time
to first byte of a 1 MiB tarball), P-3 (a document of `npm-local`), P-5 (a document of `npm-all`), P-7 (documents at 2,000 requests/s)
and P-8 (a 50 KiB tarball at 1,000 requests/s). Its inputs are the token file `/secrets/token` and a fixture file in `/out`, which `TestNPMPerf`
([test/e2e/npm_perf_test.go](../test/e2e/npm_perf_test.go)) writes; the result is `/out/perf-npm.json`, with every answer of a
scenario counted by status, as `shed` (the replica's own `503 server_busy`) or by the error class of a request without an answer. Without `GATE=1` it reports, which
is how the nightly job `npm-ha-soak` and the closing run run it on the dev profile; with `GATE=1` the targets are k6 thresholds, for the reference environment of
R-ARCH-027 (roadmap E5.3, [Q-ROAD-9](../docs/coverage/roadmap.md#q-road-9--what-wp28-builds-of-r-arch-027s-load-scripts-and-where-they-run)).
How it is started: [e2e.md](../docs/developer/e2e.md#the-load-scripts-of-r-arch-027).

## The npm reference project

Exit criterion E2.2 of [the roadmap](../docs/coverage/roadmap.md) runs three clients at once, each `npm ci` with an empty
cache, against this lockfile through the virtual repository `npm-all`. At least 500 packages are required; the lockfile has
707 entries (541 distinct package names; some appear nested in more than one version), all from the synthetic corpus of
[test/npmstub/corpus](../test/npmstub/corpus), so the counting test upstream serves every one of them.

| File | What it is |
|---|---|
| `reference/package.json` | `private`, `dependencies` only (59 roots whose closure by package name covers at least 540 packages), no scripts. Written by `npmstub reference` from `corpus.Reference`; the choice is deterministic |
| `reference/package-lock.json` | Resolved by the npm bundled in the pinned Node image against the stub: `npm install --package-lock-only --ignore-scripts`. `resolved` is `https://localhost:8080/api/npm/e2e/npm-all/<name>/-/<file>.tgz` (the `npm-all` of the project `e2e`), `integrity` is the corpus's |

### Regenerate

```shell
make npm-reference          # builds the stub image, resolves, overwrites the two files
```

It needs Docker and Go, not a cluster and not the internet: the script starts the stub image on a throwaway Docker
network with a throwaway CA and runs `npm` from `NODE_BUILD_IMAGE` ([tools/versions.env](../tools/versions.env),
the Node of `web/.nvmrc`; the script refuses an image whose version differs) with the stub as its registry.
The writer is therefore always that image's npm (11.21.3 at Node 26.14.0), never a host npm.

When to regenerate: after any change of the corpus generator (its digest test fails first), of the Node image pin, or of
`corpus.ReferenceMinNames`. Commit the files with the change.

### Checks that do not need Docker

`TestReferenceLockfileMatchesTheCorpus` ([test/npmstub/lockfile_test.go](../test/npmstub/lockfile_test.go)) runs in
`make test`: `package.json` equals the corpus's reference project, every locked package exists in the corpus with the
corpus's integrity and the `npm-all` address, no entry has an install script, and there are at least 500 entries.

## The NuGet reference solution

Exit criterion E3.2 runs three clients at once, each `dotnet restore --no-cache`, against this solution through the virtual
repository `nuget-all`. At least 100 packages are required in its restore graph; the graph has at least 120, all from the generated
package set of [test/nugetstub](../test/nugetstub), so the counting test upstream serves every one of them
([Q-NUGET-27](../docs/spec/formats/nuget.md#q-nuget-27--the-reference-solution-of-e32-how-it-is-built-and-checked)).

| File | What it is |
|---|---|
| `nuget/reference/Reference.sln` | one project |
| `nuget/reference/Reference/Reference.csproj` | `net10.0`, `PackageReference`s on eight roots of the set, each at its latest stable version |
| `nuget/reference/nuget.config` | `<clear />` and one source, the `nuget-all` of the project `e2e` (`https://localhost:8080/api/nuget/e2e/nuget-all/v3/index.json`); the e2e tests pass `--source` instead |

Written by `go run ./test/nugetstub/cmd/nugetstub reference -out perf/nuget/reference`; `-check perf/nuget/reference` compares.
The files are deterministic. `TestR_NUGET_027_ReferenceSolutionIsCurrent` fails when they differ from a regeneration, and
`TestR_NUGET_027_ARestoreOfTheReferenceSolution` walks the graph through the stub the way a restore does (every dependency is
the range `1.0.0`, every version of a package has the same dependencies, so the walk and the client agree) and requires at
least 100 packages with one request per `.nupkg`. Whether the real client resolves the same graph is what E3.2's e2e run shows.
No lock file is committed: the .NET SDK is not part of this change's tooling.

## What is not here yet

The pnpm workspace of R-NPM-040 (3 internal and 300 public packages) is not generated: it belongs to the e2e work package
that runs pnpm. Yarn and pnpm lockfiles are produced at test time, not committed. No job regenerates the npm lockfile to
compare it: the test above and the corpus's digest test hold it
([Q-ARCH-1107](../docs/spec/architecture.md#q-arch-1107--the-reference-lockfile-is-held-by-a-unit-test-not-by-a-regeneration-in-docker)).
