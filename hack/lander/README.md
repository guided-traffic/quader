# The lander's scripts

The lander takes builders' commits onto `main`: it stacks their series on a landing branch, runs one gate on the tip and pushes.
These scripts are what it runs; they assume the root of a checkout as the working directory and write only below `.out/lander/`.

| Script | What it does |
|---|---|
| [gate.sh](gate.sh) (`make lander-gate`) | Every check of a landing once, each to its end, a log per check and a summary in `.out/lander/gate.txt`; exit 1 when one failed |
| [pick.py](pick.py) | Cherry-picks a series, keeps both sides of a conflict in a docs page or the migration checksums, merges the German translations unit by unit, writes the generated files again; stops on anything else |
| [xlf_merge.py](xlf_merge.py) | The three-way merge of `web/src/locale/messages.de.xlf` by unit that `pick.py` calls |
| [watch.sh](watch.sh) | Follows the workflow run of a pushed commit on `main` job by job: the first red job, Semantic Release's result, the end |

## The gate

```sh
make lander-gate IT="./test/integration/npm/ ./test/integration/files/" GREP="admin-storage|repository-files"
make lander-gate                       # no integration area, no renders
STOP=1 make lander-gate IT=...         # stop at the first failed check
```

| Order | Check | Needs |
|---|---|---|
| 1 | `make build`, `make web-ci`, `make generate-check`, `make lint`, `make cyclo`, `make versions-check` | the pinned tools ([workstation.md](../../docs/developer/workstation.md)) |
| 2 | `go run ./internal/tools/coverage -check` and `-links` | nothing |
| 3 | `make web-test`, `make web-lint`, `make web-i18n-check`, `make ui-layout-test`, `make ui-states` | Playwright's browsers |
| 4 | `make test` (race detector, coverage), `make chart-test` | promtool (fetched by make) |
| 5 | `test/integration/run.sh $IT` when `IT` is set | a running integration stack of the main checkout |
| 6 | `make ui-renders GREP=$GREP`, English and German, when `GREP` is set | the checkout's own instance of the UI profile |

`IT` names the integration areas a landing touches ([Which areas a changed answer needs](../../docs/developer/build-and-test.md#which-areas-a-changed-answer-needs));
`GREP` the screens it touches: the owner's rule of 2026-12-07 renders only those, and CI's layout legs check every screen after the push.
`make test` takes the longest of the checks; the gate's run time was not measured as a whole.

## A landing, in order

```sh
git switch -c landing origin/main
python3 hack/lander/pick.py <commit>...    # a stop names the files to resolve; then run it again without arguments
make lander-gate IT="..." GREP="..."
git push origin landing:main
hack/lander/watch.sh "$(git rev-parse HEAD)"
```
