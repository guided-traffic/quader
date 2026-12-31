# The lander's scripts

The lander takes builders' commits onto `main`: it stacks their series on a landing branch, runs one gate on the tip and pushes.
These scripts are what it runs; they assume the root of a checkout as the working directory and write only below `.out/lander/`.

| Script | What it does |
|---|---|
| [gate.sh](gate.sh) (`make lander-gate`) | Every check of a landing once, each to its end, a log per check and a summary in `.out/lander/gate.txt`; exit 1 when one failed |
| [pick.py](pick.py) | Cherry-picks a series, keeps both sides of a conflict in a docs page or the migration checksums where both only added lines (stops where both changed the same lines), merges the German translations unit by unit, writes the generated files again; stops on anything else |
| [xlf_merge.py](xlf_merge.py) | The three-way merge of `web/src/locale/messages.de.xlf` by unit that `pick.py` calls |
| [watch.sh](watch.sh) | Follows the Test and Release run of a pushed commit on `main` job by job, and with it the run Release Docker & Helm of the version it published ([below](#what-the-watch-follows)) |
| [sweep.sh](sweep.sh) | Removes the landed builders' worktrees with their UI instance, kind cluster, images and local branch, and what removed worktrees left behind; keeps and names a worktree with changes or with a commit not on `main` |

## The gate

```sh
make lander-gate IT="./test/integration/npm/ ./test/integration/files/"   # the renders the change shows, derived
make lander-gate GREP="admin-storage|repository-files"                     # these screens instead
make lander-gate                       # no integration area; the derived renders
STOP=1 make lander-gate IT=...         # stop at the first failed check
```

| Order | Check | Needs |
|---|---|---|
| 0 | When `IT` names the area `tfprovider`: the pinned Terraform CLI is an executable file; if not, the gate stops at once with exit 2 and names it | `make terraform`, or a copy of `.bin/terraform-<pin>` from another worktree ([Q-ARCH-64490](../../docs/spec/architecture.md#q-arch-64490--the-landers-gate-asks-for-the-terraform-cli-before-its-first-check)) |
| 1 | `make build`, `make web-ci`, `make generate-check`, `make lint`, `make cyclo`, `make versions-check` | the pinned tools ([workstation.md](../../docs/developer/workstation.md)) |
| 2 | `go run ./internal/tools/coverage -check` and `-links` | nothing |
| 3 | `make web-test` (with the pipeline's `WEB_TEST_MEMORY=10Gi`, so 3 workers as in CI), `make web-lint`, `make web-i18n-check`, `make ui-layout-test`, `make ui-states` | Playwright's browsers |
| 4 | `make test` (race detector, coverage), `make chart-test` | promtool (fetched by make) |
| 5 | `test/integration/run.sh $IT` when `IT` is set | a running integration stack of the main checkout |
| 6 | `node web/scripts/render-selection.mjs` when `GREP` is empty: the screens and docs shots the change from `origin/main` shows, a line per reason in the gate's output and in `.out/lander/selection/selection.txt` | `web/node_modules` (check 1) |
| 7 | `make ui-renders`, English with the selection's English grep (or `GREP`), German with its German one (or `GREP`); a language with nothing to render is skipped. The renders reuse the checkout's instance: the seed seeds a cleanup rule again whose run a reused instance's schedule replaced, so a reused instance shows what CI's fresh one shows. If the seed is refused because the instance holds an older seed's data, the gate ends the instance's data and runs the renders once more; the main checkout's instance 1 keeps its data | the checkout's own instance of the UI profile |

`IT` names the integration areas a landing touches ([Which areas a changed answer needs](../../docs/developer/build-and-test.md#which-areas-a-changed-answer-needs)).
The renders are the screens the landing shows (the owner's rule of 2026-12-07: renders of the touched screens only, CI's layout legs
check every screen after the push). Without `GREP` they follow from the change ([Which screens a landing
renders](../../docs/developer/web-ui.md#which-screens-a-landing-renders)): every screen whose page, shell, stylesheet rule, words or
render walk the change touches, within a budget of 20 minutes of rendering; past it the screens made to show what changed come first,
then each reason renders one screen at least and the rest of the budget a spread of the screens that were cut. `near-left.txt` beside
`selection.txt` names those of the first kind the budget left out: render the ones that matter. Every docs shot of those screens renders besides, outside the budget, since a
stale shot turns the push red; the gate prints their minutes on a line of their own. A `GREP` chosen by hand missed screens twice (CI
runs 48408451589 and 48451818771); it is for a rerun of one screen, and its English pass still compares every docs shot the change
reaches ([web-ui.md](../../docs/developer/web-ui.md#which-screens-a-landing-renders)).
`make test` takes the longest of the checks; the gate's run time was not measured as a whole.

## A landing, in order

```sh
git switch -c landing origin/main
python3 hack/lander/pick.py <commit>...    # a stop names the files to resolve; then run it again without arguments
make lander-gate IT="..."
git push origin landing:main
hack/lander/watch.sh "$(git rev-parse HEAD)"
hack/lander/sweep.sh <worktree>...         # once the run has passed its gating jobs: the chain's builders' worktrees
```

## What the watch follows

`watch.sh` reads both runs every 60 s and ends when both have ended
([Q-ARCH-1536](../../docs/spec/architecture.md#q-arch-1536--the-lander-watches-a-pushs-release-to-its-end-not-its-tests-alone)):

| It sees | It says | Exit |
|---|---|---|
| A failed, cancelled or timed-out job of either run | `RED: <jobs>` or `RED in the release of <version>: <jobs>`, at once | 1 |
| Semantic Release's end | its result with the version, or `no new version`: then there is no second run and none is waited for | |
| A release without a run after 20 minutes | `RED: <version> started no run of Release Docker & Helm` | 1 |
| GitHub does not answer | gh's message; the poll is made again, a failed read is never a run without a failed job | |
| Both runs ended without a failed or cancelled job | a line per run | 0 |

A failed release has no image or no chart: `gh run rerun <release run> --failed`, then `hack/lander/watch.sh --run <release run>`.
