# A development machine

What a fresh Mac needs to build, test and land Quader, and what of the old machine has to travel by hand. Everything else is in
the repository or is written again by a make target. The pages it links hold the details; this page is the checklist.

## What to have in your head first

- **Two kinds of checkout.** The main checkout is the one you clone; builders work in git worktrees of it. The shared local
  state, the integration stacks, the UI profile's claims and the ClamAV signature cache, belongs to the main checkout's `.dev/`, and
  `make integration-up` runs there only ([build-and-test.md](build-and-test.md#integration-stack)).
- **`.dev/` is never in git** (`.gitignore`). It holds state the make targets write, and one file of the owner's that no target
  writes: the Docker Hub account ([below](#what-travels-by-hand)). Plans that are still open live in
  [docs/projektplan/plans/](../projektplan/plans/), not in `.dev/`.
- **One version per tool.** A local tool matches its pin; where they differ, the older side moves to the newer version, on the
  machine or in the pin, never a second version beside it ([build-and-test.md](build-and-test.md#tool-pins)). `make versions-check`
  is the proof.

```mermaid
flowchart LR
  brew["Homebrew core: go, node, kind,<br/>kubernetes-cli, helm, gh, jq, yq,<br/>trivy"] --> vc{"make versions-check"}
  dd["Docker Desktop<br/>+ buildx at BUILDX_VERSION"] --> vc
  make[".bin/ by make: golangci-lint, gocyclo,<br/>promtool, oasdiff, shellcheck, ..."] --> vc
  vc --> gates["make build, make test,<br/>make lander-gate"]
  dev[".dev/ written by make targets"] --> gates
```

## Tools

| Tool | Where the pin is | How it gets on the machine |
|---|---|---|
| Go | the `go` line of [go.mod](../../go.mod) | `brew install go`; must print the pinned version. The `godebug` line below it keeps `SSL_CERT_FILE` of your shell from replacing macOS's trust store ([tls.md](tls.md#the-system-roots), [Q-REPO-680](../spec/repositories-and-proxy.md#q-repo-680--the-system-roots-are-the-platforms-own-trust-store)) |
| Node.js and npm | [web/.nvmrc](../../web/.nvmrc) | `brew install node` when Homebrew's version is the pin, otherwise the pinned release; a linked `node@<n>` hides it (`brew unlink node@<n> && brew link --overwrite node`); `web/` uses `npm ci`, no pnpm (pnpm appears only as a client in the npm e2e image) |
| kind, kubectl, Helm | `KIND_VERSION`, `KUBECTL_VERSION`, `HELM_VERSION` in [tools/versions.env](../../tools/versions.env) | `brew install kind kubernetes-cli helm` |
| trivy | the tag of `TRIVY_IMAGE` in [tools/versions.env](../../tools/versions.env) | `brew install trivy` from Homebrew core, not a vendor's tap; optional, but `versions-check` compares it when it is on `PATH` |
| k6 | `K6_VERSION` | only for the load of the kind profile's e2e sets; compared when on `PATH` |
| Docker Desktop with Buildx | `BUILDX_VERSION` | Docker Desktop ships an older Buildx and puts it back into `~/.docker/cli-plugins` when it updates: `brew install docker-buildx` and add `"cliPluginsExtraDirs": ["/opt/homebrew/lib/docker/cli-plugins"]` to `~/.docker/config.json`, a directory the CLI searches before its own |
| bash, gh, jq, yq, python3 | none | `brew install bash gh jq yq` (macOS's `/bin/bash` 3.2 runs none of the scripts, which need bash 4 or newer); python3 (the Xcode command line tools' or Homebrew's) runs the lander's scripts; `gh auth login` for [watch.sh](../../hack/lander/watch.sh) |
| golangci-lint, gocyclo, govulncheck, oasdiff, osv-scanner, promtool, oxipng, shellcheck, Terraform, OpenTofu | [tools/versions.env](../../tools/versions.env) | nothing to install: the make targets build or fetch them into `.bin/`, named by version; a `terraform` or `tofu` on `PATH` is compared by `versions-check` and must be the pin or absent |
| sqlc, oapi-codegen | the `tool` directives of [go.mod](../../go.mod) | `go tool …`, nothing to install |
| Playwright's browsers | `web/package-lock.json` | after `make web-ci`: `cd web && npx playwright install chromium firefox webkit` |

Homebrew core over a vendor's tap: a tap's formula of the same tool is a second version beside core's (trivy's tap carried
0.69.3 while core had 0.77.0 on 2026-12-07).

## Docker

| Setting | Value on the development machine (2026-12-08) | Why |
|---|---|---|
| CPUs | 20 | the integration stacks, the UI profile's containers and the kind clusters share them |
| Memory | 15.8 GiB | one integration instance takes about 1.8 GiB ([Instances and their ports](build-and-test.md#instances-and-their-ports)) |
| amd64 emulation | once, on Apple silicon: `docker run --privileged --rm <DEV_BINFMT_IMAGE> --install amd64`, the image from [tools/versions.env](../../tools/versions.env) | the kind profile's images are `linux/amd64` only ([local-profile.md](local-profile.md)) |

The values are those of the machine the project grew on, not a measured minimum.

## Disk

| What | Size on the development machine (2026-12-08) | Bounded by |
|---|---|---|
| Go's build cache (`go env GOCACHE`) | 72 GiB | nothing in Go: it trims only entries unused for five days, so with many worktrees a day it grows without bound (about 1.6 TiB on 2026-11-24, the disk full). A periodic trim, [below](#go-build-cache) |
| `.dev/ui-dev/scanners` (the image scanner's database) | 3.7 GiB | one copy per UI instance |
| `.dev/clamav-signatures` | about 110 MiB | one cache per machine, fetched at most once a day |
| `.dev/branch-archive-*.bundle` (old machine only) | about 155 MiB | kept by the owner's decision |
| Docker Desktop's disk image | grows with the images of the e2e clients and the stacks | `docker system df`, `docker builder prune` |

## Setting up, in order

```sh
git clone https://github.com/guided-traffic/quader.git && cd quader   # the main checkout
make web-ci && (cd web && npx playwright install chromium firefox webkit)
make versions-check                    # every local tool against its pin; fix what it names before anything else
make build && make test                # the binaries, then the unit tests as CI runs them
make integration-up                    # instance 1 of the integration stack, in the main checkout only
make integration-up INSTANCE=2         # more instances for builders running side by side (up to 9)
make integration-run ARGS=./test/integration/smoke/   # one area on a free instance, from any worktree
make ui-dev-up && make ui-dev-backend  # the UI profile, terminal 1; it fetches ClamAV's signatures on its first start
make ui-dev-web                        # terminal 2: https://localhost:4200/ui/
make dev-charts && make dev-up         # the kind profile, only for the e2e sets
```

The UI profile and its instances: [web-ui.md](web-ui.md#local-ui-development); the kind profile: [local-profile.md](local-profile.md);
the integration stacks: [build-and-test.md](build-and-test.md#integration-stack).

## What `.dev/` holds and what writes it

| Entry | Written by |
|---|---|
| `integration/`, `integration-<n>/`, `integration*.lock` | `make integration-up [INSTANCE=<n>]` ([up.sh](../../test/integration/up.sh)), and again by [locked.sh](../../test/integration/locked.sh) when the instance's recorded `definition` is no longer the main checkout's ([build-and-test.md](build-and-test.md#an-instance-follows-the-pins-by-itself)); the locks by locked.sh |
| `ui-dev/`, `ui-dev-<n>/` | `make ui-dev-up`, then `make ui-dev-backend` ([deploy/ui-dev/](../../deploy/ui-dev/)) |
| `ui-dev-claims/`, `ui-dev-claims.lock` | a worktree's claim of a UI instance ([instance.sh](../../deploy/ui-dev/instance.sh)) |
| `clamav-signatures/`, `clamav-signatures.lock` | `make ui-dev-backend` ([malware.sh](../../deploy/ui-dev/malware.sh) `signatures`, at most once a day) |
| `charts/` | `make dev-charts` ([charts.sh](../../deploy/dev/charts.sh)) |
| `pki/`, `logs/`, a worktree's `kubeconfig` | `make dev-up` ([up.sh](../../deploy/dev/up.sh)) |
| `silo/` | `make silo-up` |
| `credentials/upstream-registries.env` | **nobody**: the owner's file, [below](#what-travels-by-hand) |

## What travels by hand

- **The Docker Hub account** of the development profiles: `<main checkout>/.dev/credentials/upstream-registries.env` with the keys
  `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN`, the file `0600` in a directory `0700`. Carry it over a private channel or create
  a new read-only token; without it `upstream/docker-hub` pulls anonymously and says so in one line
  ([local-profile.md](local-profile.md#the-docker-hub-account)). It never enters git, a commit or a log.
- **`gh auth login`** and the git identity of the machine.
- **Optional, the old machine's branch archives** (`.dev/branch-archive-*.bundle`): bundles of deleted branches, kept until the
  owner decides; `git fetch <bundle> 'refs/heads/*:refs/archive/*'` reads one back.

## Go build cache

A LaunchAgent trims the cache every 30 minutes. Its shape on the development machine: delete what no build used for a day, then,
while the cache is over 150 GiB, what none used for 6 and then 3 hours, and empty it when less than 50 GiB stay free on the volume.
Go marks an entry used by its modification time (at most once an hour), so "unused" is `find -mmin`, and a deleted entry is only a
cache miss for a running build.

`~/.local/bin/go-cache-trim` (`chmod +x`):

```zsh
#!/bin/zsh
set -u
GO=/opt/homebrew/bin/go   # your `command -v go`; launchd's PATH has no Homebrew, a lookup finds nothing
CACHE=$($GO env GOCACHE)
BUDGET_KB=$((150 * 1024 * 1024))   # 150 GiB
FLOOR_KB=$((50 * 1024 * 1024))     # leave at least 50 GiB free
LOG=$HOME/Library/Logs/go-cache-trim.log
log() { print -r -- "$(date '+%F %T') $*" >> $LOG }
size_kb() { du -sk "$CACHE" 2>/dev/null | cut -f1 }
free_kb() { df -k "$CACHE" | awk 'NR==2 {print $4}' }
[[ -d $CACHE && $CACHE == */go-build ]] || { log "no cache at '$CACHE'"; exit 0 }
before=$(size_kb)
find "$CACHE" -type f -mmin +1440 -delete 2>/dev/null
for age in 360 180; do
  (( $(size_kb) > BUDGET_KB )) || break
  find "$CACHE" -type f -mmin +$age -delete 2>/dev/null
done
(( $(free_kb) < FLOOR_KB )) && { $GO clean -cache; log "free space low: cache cleared" }
log "cache $((before / 1048576)) GiB -> $(( $(size_kb) / 1048576 )) GiB, free $(( $(free_kb) / 1048576 )) GiB"
```

`~/Library/LaunchAgents/local.go-cache-trim.plist`, with your home directory in the two paths, loaded with
`launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/local.go-cache-trim.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>local.go-cache-trim</string>
  <key>ProgramArguments</key><array><string>/Users/YOU/.local/bin/go-cache-trim</string></array>
  <key>StartInterval</key><integer>1800</integer>
  <key>RunAtLoad</key><true/>
  <key>Nice</key><integer>10</integer>
  <key>LowPriorityIO</key><true/>
  <key>ProcessType</key><string>Background</string>
  <key>StandardErrorPath</key><string>/Users/YOU/Library/Logs/go-cache-trim.err</string>
</dict>
</plist>
```

The log `~/Library/Logs/go-cache-trim.log` gets one line per run.

## Landing

The lander's scripts and its gate are in [hack/lander/](../../hack/lander/README.md) (`make lander-gate IT=…`, which renders the screens the change shows); the rule block
every builder's brief carries is [builder-brief.md](../projektplan/builder-brief.md).

## Not verified

- The setup was not run on a second machine: each command is checked against the Makefile and the scripts, not executed from a
  fresh clone.
- The sizes and Docker settings are the development machine's, not a measured minimum.
