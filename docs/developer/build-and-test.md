# Build, test and lint

Everything runs through the GNU Makefile at the repository root (GNU Make 3.81 is enough, the version
macOS ships). `make help` lists the targets. This page describes what exists today; targets whose
script another work package provides are marked.

## Tool pins

One version per tool (E0.2, R-ARCH-003). Each pin lives in exactly one place, and the Makefile and CI
read it from there.

| Tool | Pinned in | Notes |
|---|---|---|
| Go | the `go` line of [go.mod](../../go.mod) (`1.27.5`) | `make versions-check` fails when `go version` differs |
| sqlc, oapi-codegen | the `tool` directives of [go.mod](../../go.mod) | run as `go tool sqlc …`, `go tool oapi-codegen …`; `versions-check` compares the running version with the module version |
| The docs search's model stack (hugot, GoMLX, the granite revision) | [go.mod](../../go.mod) and [model.sums](../../internal/docssearch/granite/model.sums) | `versions-check` ([check-docs-search-pins.sh](../../tools/check-docs-search-pins.sh)) fails when the measurement's [hack/docs-search-measure](../../hack/docs-search-measure/go.mod) requires another hugot or GoMLX version or downloads another revision |
| golangci-lint, kind, kubectl, Helm, k6, CloudNativePG chart | [tools/versions.env](../../tools/versions.env) | `KEY=value` lines; the Makefile `include`s the file and exports its keys, CI appends it to `$GITHUB_ENV` |
| Container images (PostgreSQL, PgBouncer, Valkey (one pin, `VALKEY_IMAGE`, the newest line), SeaweedFS (one pin, `SEAWEEDFS_IMAGE`), the release base image, the dev-profile images) | [tools/versions.env](../../tools/versions.env), each with its digest; `make versions-check` ([check-server-pins.sh](../../tools/check-server-pins.sh)) refuses a second Valkey or SeaweedFS pin, a PostgreSQL version of the dev profile other than the integration stack's (Q-ARCH-1280), a major of the docs search's pgvector image (`DOCS_SEARCH_POSTGRES_IMAGE`) other than the stack's and an image of the Valkey operator, the secret generator, cert-manager, HAProxy Ingress or Envoy Gateway other than its chart's release (Q-ARCH-1290, Q-ARCH-1291) | `docker buildx imagetools inspect <tag>` prints the digest to pin |
| BuildKit | `BUILDKIT_IMAGE` in [tools/versions.env](../../tools/versions.env), by version and digest | the image Buildx starts for every build with a builder of its own, in CI and in `make sbom-generator-check`; `make versions-check` checks its form |
| openssl | `OPENSSL_IMAGE` in [tools/versions.env](../../tools/versions.env), a container image with its digest | never the host's openssl (LibreSSL on macOS, 3.x on Ubuntu). [certs.sh](../../test/integration/certs.sh) runs it in a container that mounts nothing (the CA in on stdin, a tar of the new files out on stdout): under load, Docker Desktop's file sharing still showed a removed `ca.srl` to the next container. The e2e probes ([e2e.md](e2e.md)) run it with `docker run --rm --user "$(id -u):$(id -g)" -v <dir>:<dir> -w <dir>`, so the files belong to the caller |
| Angular packages, Node.js | `web/package-lock.json`, `web/.nvmrc` | owned by the web workspace, see [web-ui.md](web-ui.md) |

golangci-lint is built from source with `go install` into
`.bin/golangci-lint-<version>-<go version>`. The file name carries both inputs, so a change of the pin
or of the Go toolchain builds a new binary and a stale one is never reused. `.bin/` is ignored by git.
`make versions-check` also compares the installed kind, kubectl, Helm and k6 (when present on `PATH`)
with their pins and fails on a difference; a tool that is not installed is not an error there.
It also runs [check-pins.sh](../../tools/sbom-generator/check-pins.sh), which keeps one syft version for the SBOMs of every image the release builds (every build step of build.yml must set `sbom` to the generator and have its SPDX file written by `SYFT_IMAGE`; a `syft` on `PATH` must be `SYFT_VERSION`; the generator's Containerfile and build.yml must not carry a version of their own, [Q-HA-166](../spec/ha-and-helm.md#q-ha-166--the-sbom-attestation-of-the-image-comes-from-a-generator-that-runs-the-pinned-syft)).

## Targets

| Target | What it does |
|---|---|
| `build` | `CGO_ENABLED=0 go build -trimpath` into `bin/quader`, with version, commit and date set through `-ldflags` in [internal/buildinfo](../../internal/buildinfo) |
| `generate` | `go generate` in two passes: first the directives that write Go source other directives compile (`GENERATE_SOURCES`: sqlc, the copy of the API description, oapi-codegen), then every other package: the configuration schemas, the Bastion's formats, the documentation's generated reference and typed page list ([manual.md](manual.md#the-generated-reference)). A single pass in import-path order ran the tool of `internal/bastion/settings` before sqlc, so a new query broke the first run; then `web-generate` when `web/node_modules` is installed |
| `generate-check` | `generate`, then `git diff --exit-code`, a check for untracked generated files and, with `web/node_modules`, `web-i18n-check`: every file of [Generated files](#generated-files) against a fresh generation (about 10 s without the web's part, 31 s with it, most of it the translation extraction). Without `web/node_modules` it checks the Go side alone and prints a line that says so: a Go-only checkout needs no `npm ci`, and CI's job `web` checks the rest |
| `web-generate`, `web-generate-check` | The web workspace's generators ([generate.mjs](../../web/scripts/generate.mjs), about 2 s, no network, no browser), after a check that `node_modules` holds their packages at the lock file's versions (else: run `make web-ci`); `web-generate-check` then diffs their files alone (CI: the job `web`) |
| `lint` | `goimports -l` over every Go file ([goimports](#goimports)), then pinned golangci-lint over `./...` with the build tags `integration`, `e2e`, `compat` and `chart`, so every test tier is linted (configuration in [.golangci.yml](../../.golangci.yml)), then `go vet`. Its one time limit is `LINT_TIMEOUT` (default 20 minutes; `.golangci.yml` sets none, and golangci-lint v2 has none by default): the CI job took 2.2 to 2.6 minutes, a development machine at a load of 70 more than ten, and 20 stays below the 30 of the step `make lint` in CI, so a hung run there ends with the linter's own message. It runs with `--allow-serial-runners`: a second golangci-lint on the machine (another worktree, `make gosec`) waits for the lock of the first instead of ending at once with "parallel golangci-lint is running", and make says so before it starts (`LINT_WAIT`, which looks for a process of the pinned binary under `.bin`, never a shell whose command names a run). A run started with `--allow-parallel-runners` takes no lock, so one beside it does not wait. Its cache is the checkout's own, `LINT_CACHE`, which a new worktree starts as a clone of `LINT_SEED` ([below](#the-lints-cache)) |
| `lint-seed` | makes the checkout's lint cache the seed a new worktree's first lint starts from (`LINT_SEED`, the main checkout's); the landing runs it after its lint passed ([below](#the-lints-cache)) |
| `gosec` | the same golangci-lint with only gosec enabled, with the same limit and the same wait (CI: GoSec Security Scan) |
| `vuln` | pinned govulncheck over `./...`, then over `cmd/quader-grype` through [govulnaccept](../../internal/tools/govulnaccept/main.go), which accepts the advisories without a fix that [govulncheck-accepted.yaml](../../cmd/quader-grype/govulncheck-accepted.yaml) lists ([releasing.md](releasing.md#accepted-advisories-of-govulncheck)) |
| `cyclo`, `cyclo-report` | pinned gocyclo: fails above `CYCLO_THRESHOLD`; the report lists the most complex functions, tests included |
| `shellcheck` | pinned shellcheck (`SHELLCHECK_VERSION`, fetched into `.bin` and checked against the SHA-256 of the platform, never the copy on `PATH`) over every committed `*.sh` with [.shellcheckrc](../../.shellcheckrc), in parallel; a script with neither a shebang nor a `# shellcheck shell=` directive (the Terraform provider's import examples) as sh. About 5 s on 20 cores, 26 s on one |
| `actionlint` | actionlint from `PATH` (refused unless it is `ACTIONLINT_VERSION`, with or without the leading `v`; `go install` at the pin) over `.github/workflows`, with the pinned shellcheck over every `run:` script |
| `malware-scan-db`, `malware-scan` | `freshclam` of `CLAMAV_IMAGE` into `.out/clamav-db` (the day's differences after the first run), then its `clamscan` over the source tree mounted read-only; needs Docker (R-MAL-031) |
| `versions-check` (continued) | also compares the Node.js of `PATH` with `web/.nvmrc`, the tag of `GO_BUILD_IMAGE` with the `go` line of `go.mod` and `-alpine`, that of `NODE_BUILD_IMAGE` with `web/.nvmrc` and `-trixie-slim`, and `docker buildx` with `BUILDX_VERSION`; and the analyser's one version (Q-HA-381): `TRIVY_IMAGE` carries a digest, no `TRIVY_VERSION` or `TRIVY_SHA256_*` line and no `trivy` stage or `TRIVY_*` build argument in the Containerfile remain, the binary of `make trivy` (on Linux) and a `trivy` on `PATH` say the tag of `TRIVY_IMAGE`; the chart's `trivy.image` is held to the pin by the chart test |
| `fmt` | `goimports -w` over every Go file ([goimports](#goimports)), then the formatters of `.golangci.yml` (gofumpt) over `./...`; this rewrites files, so run it on your own working tree |
| `cores` | prints the cap of the cores every target runs with (`LOCAL_CORES`, default 6; `LOCAL_CORES=` lifts it, [The cap of the cores](#the-cap-of-the-cores)) |
| `versions-check` | the E0.2 checks listed above; also `.bin/terraform-<pin>`, `.bin/tofu-<pin>` and a `terraform` or `tofu` on `PATH` against `TERRAFORM_VERSION` and `TOFU_VERSION`, and `.bin/shellcheck-<pin>` and a `shellcheck` on `PATH` against `SHELLCHECK_VERSION` |
| `terraform`, `tofu` | fetch Terraform (releases.hashicorp.com) and OpenTofu (its GitHub release) at their pins of [tools/versions.env](../../tools/versions.env) into `.bin/`, each checked against the SHA-256 of the platform; the area `tfprovider` runs `.bin/terraform-<pin>` ([terraform-provider.md](terraform-provider.md)) |
| `test-tfprovider-tofu` | the area `tfprovider` with `.bin/tofu-<pin>` as `TF_ACC_TERRAFORM_PATH` and `TF_ACC_PROVIDER_HOST=registry.opentofu.org` against the running stack; the nightly's latency job runs it; `.out/test-tfprovider-tofu.json` |
| `test` | `go test -race ./...` with a coverage profile of the unit tier (`.out/coverage/unit.out`, one line per block, [Coverage](releasing.md#coverage)) and a limit of `UNIT_TIMEOUT` per test binary (default 20 minutes, below the unit job's own 30; see [The unit run's time](#the-unit-runs-time)); the `go test -json` stream goes to `.out/test-unit.json`, which the coverage generator reads. It runs without the host's AWS configuration (`UNIT_ENV` in the Makefile: no `AWS_*` region, profile or keys, no `~/.aws` files), as on the CI runner; a bare `go test` reads them and can pass where CI fails |
| `test-kit-bounds` | the conformance kit (`-run 'TestR_ARCH_010\|_Conformance$' ./internal/formats/...`: the kit's own tests and every format's kit test) without the race detector and with the flags of `build` (`CGO_ENABLED=0`, `-trimpath`), so its time bounds (R-ARCH-028) hold for the code as it ships; after `build` it compiles only the test files. CI runs it in the job `build-no-node` ([Q-ARCH-1278](../spec/architecture.md#q-arch-1278--the-conformance-kits-time-bounds-run-after-the-plain-build-not-after-the-unit-run)); `TestR_ARCH_028_EveryFormatsKitTestRunsInTheKitsTimeBounds` names a kit test the pattern misses ([Q-ARCH-1396](../spec/architecture.md#q-arch-1396--every-formats-kit-test-runs-in-make-test-kit-bounds-and-an-architecture-test-holds-the-names-to-its-pattern)) |
| `unit` | the packages of `test` with the same `UNIT_ENV` and `UNIT_TIMEOUT`, `go test -count=1`, without the race detector and the coverage profile and without the JSON stream: the unit run before a push, minutes where `test` takes about a quarter of an hour. A bare `go test ./internal/... ./cmd/...` reads the host's AWS configuration and leaves out the packages under `test/` and `tools/` that `PKGS` holds |
| `integration-up`, `integration-down` | start and stop the integration stack, `INSTANCE=2..9` another instance beside instance 1, see [Instances and their ports](#instances-and-their-ports) |
| `integration-run` | `ARGS='<packages and flags>'`: one `go test` run on whichever instance of the stack is free, under its lock ([run.sh](../../test/integration/run.sh), see [Integration stack](#integration-stack)) |
| `lander-gate` | the lander's gate on the checkout: every check of a landing once, each to its end, a log each and a summary in `.out/lander/`; `IT='<integration packages>'` adds an integration run; the renders in English and German are the screens the change shows ([Which screens a landing renders](web-ui.md#which-screens-a-landing-renders)), or `GREP='<screens>'` ([hack/lander](../../hack/lander/README.md)) |
| `test-integration` | `go test -tags integration ./test/integration/...` with the environment of the main checkout's `.dev/integration/env`, or of `.dev/integration-<n>/env` with `INSTANCE=<n>` (a worktree uses the stacks the main checkout started; the target takes no lock, so a builder runs it as `test/integration/locked.sh make test-integration`, which takes a free instance, see [Integration stack](#integration-stack)); the JSON stream goes to `.out/test-integration.json`, the profile, one line per block, to `.out/coverage/integration.out`; `SHARD=a\|b\|c\|d` runs one of the four CI legs' packages ([Integration shards](#integration-shards)) and adds `-<shard>` to both names, an instance other than 1 `-i<n>`; it first builds the test binaries and the quader binary the tests run (`integration-bin`) |
| `test-performance` | the P-13 and P-14 latency tests of the integration tier, the propagation bounds of R-OPS-021 (`TestInvalidationPropagation`) and R-CI-019 (`TestR_CI_009_ACachedMappingSetFollowsTheChangeAreaOnEveryReplica`, 100 mappings), the slowest call of a non-blocking audit `Record` (`TestR_OPS_015_AsyncEventsDoNotBlockWhileTheTableIsLocked`), the medians of five first pages and searches of the findings list at 100,000 findings (`TestR_VULN_020_TheFirstPageAtScale`, `TestR_VULN_028_TheSearchesOfTheDashboardAtScale`; V-7, [Q-ARCH-1394](../spec/architecture.md#q-arch-1394--a-tail-or-a-median-of-an-integration-test-is-enforced-with-the-switch-and-a-push-checks-the-mechanism)), R-NPM-030's 100 runs of a publish read through a virtual repository on another replica (`TestR_NPM_030_APublishToTheTarget…`, skipped without the switch), the Debian delay bounds `TestR_DEB_010_DelayBound` (R-DEB-010, Q-DEB-59; its mode without Valkey is skipped without the switch) and `TestR_DEB_026_TheDelayOfAVirtualBuildOverALargeIndexStaysWithinItsBound` (70,000 paragraphs; skipped without the switch) and `TestR_EP_013_CeilingPerformance` of `internal/authz` and the wall-clock takeover bound of `TestFlightLockWait` (R-ARCH-033) of `internal/cluster` (skipped without the switch: per change the takeover is asserted on a manual clock, [valkey.md](valkey.md#flightlock)) and the decode time of the slowest accepted avatars (`TestR_API_055_TheWorstCaseInputsAreAccepted` and `TestR_API_055_TheSlowestAcceptedImagesDecodeInsideTheDeadline` of `internal/avatar`, Q-UI-173; both skip under `-race`, so only this target runs them) with `QUADER_PERF_GATE=1`, which enforces their p99 bounds (for the avatar tests only the least CPU time of seven decodes: the wall time of a decode on a shared runner is the runner's load, so it is logged and not judged) (with Valkey for the first; `test-integration` and `make test` log them only); the JSON stream goes to `.out/test-performance.json`. Run by the nightly workflow "HA and Performance (nightly)" ([releasing.md](releasing.md#ha-and-performance-nightly)) |
| `silo-up`, `silo-down`, `s3-conformance` | Silo at `SILO_IMAGE`, served over TLS, and the conformance tests against it ([test/integration/silo.sh](../../test/integration/silo.sh)) |
| `coverage-report` | merges `.out/coverage` into `coverage.txt`, `summary.md` and the badge `coverage.json` ([test/coverage/report.sh](../../test/coverage/report.sh)) |
| `test-release-tooling` | `npm ci`, `npm audit signatures`, and [hack/verify-release-tooling.mjs](../../hack/verify-release-tooling.mjs) |
| `pins-test` | the unit tests of [hack/pins/fill-checksums.mjs](../../hack/pins/fill-checksums.mjs), Renovate's post-upgrade task that writes a moved Maven or Gradle pin's checksum, and of [the check of the Conan client image's Dockerfile](../../test/e2e/conanclients/dockerfile.mjs) (`node --test`, no network, under a second); CI: a step of the job `versions` |
| `web-ci`, `web-lint`, `web-test`, `web-embed`, `web-embed-test` | `npm ci` or the clone of the main checkout's packages ([web-ui.md](web-ui.md#the-packages-of-the-workspace)), the lint script, the Angular unit tests and `npm run build:embed` in `web/`; `web` is `web-ci` and `web-embed`; `web-embed-test` runs the Go tests that need the built UI (R-UI-001, R-BAS-116) and writes `.out/test-web-embed.json` |
| `web-audit` | the advisories of `web/package-lock.json`, grouped by what reaches a browser; asks the npm registry (after `web-embed`; [audit-report.mjs](../../web/scripts/audit-report.mjs)) |
| `ui-states` | `ng run web:states`: the states of the dialogs and the overlays in headless Chromium (Vitest's browser mode, the provider `@vitest/browser-playwright` of the workspace's Vitest and the locked Playwright's Chromium), each measured at 390 and 1440 px by the render set's layout checks, in English, then in German (`ng run web:states:de`); no stack, about 1.5 minutes; `UI_STATES_PICTURES=1` writes their pictures into `.out/ui-states` (the German ones into `de/`), light and dark ([web-ui.md](web-ui.md#dialog-states)). CI: a step of the job `ui-layout-fixtures` |
| `docs-diagrams`, `docs-shots` | The documentation's illustrations (R-UI-276, [manual.md](manual.md#illustrations)): `docs-diagrams` draws every Mermaid block of `docs/manual` into `docs/manual/_diagrams` in the pinned Chromium and `mermaid` (seconds, no stack); `docs-shots` takes the screenshots of `web/e2e/renders/docs-shots.ts` from the render seed into `docs/manual/shots` (`GREP=<id>`; the profile of `ui-renders`, about 3 s a shot after the seed) as lossless WebP, encoded by the libwebp the pinned Playwright carries ([Q-UI-2548](../spec/api-and-ui.md#q-ui-2548--the-manuals-pictures-are-lossless-webp-encoded-by-playwrights-libwebp)). Both write committed files; run twice, they write the same bytes |
| `web-i18n`, `web-i18n-check` | The translation files against a fresh `ng extract-i18n`: `web-i18n` writes the source file and the German file's units and location notes, `web-i18n-check` only checks ([web-ui.md](web-ui.md)) |
| `image` | builds the release image for `linux/<arch>` (`IMAGE`, default `guidedtraffic/quader:<DEV_TAG>`, `dev` in the main checkout and `dev-<worktree>` in a worktree, [local-profile.md](local-profile.md#one-image-tag-per-checkout)) with the [Containerfile](../../Containerfile): the Angular build, the Go build of `quader` and of `quader-grype` (its own module, [cmd/quader-grype](../../cmd/quader-grype), copied to `/usr/local/bin/quader-grype`) and the distroless base with the two (no Trivy: an installation that scans with Trivy copies it from `TRIVY_IMAGE` in the scanner pods), no Node.js on the host. The binary's version is `VERSION`: a `v0.*` tag on `HEAD`, else `dev`, else what the caller passes (CI passes `VERSION=dev`). A commit hash is never a version: the binary would not become ready. The image carries the label `quader.build=make-image`, and after the build the target removes the untagged images with that label, which earlier builds under the same tag left (`docker image prune --filter dangling=true`; images of other builds, and one a container uses, stay; a failed prune does not fail the target) |
| `image-docs-search`, `image-docs-search-program`, `docs-search-index` | the docs search's two images for `linux/<IMAGE_ARCH>` ([docs-search.md](docs-search.md)): `image-docs-search` the binary and the pinned model (`IMAGE_DOCS_SEARCH`), `image-docs-search-program` the same without the model, `docs-search-index` the database image with the index of the working tree's manual, embedded with the real model on this machine as the release does (`IMAGE_DOCS_SEARCH_POSTGRES`; 3.6 to 5.5 minutes and 43 to 46 CPU-minutes in Docker on the development machine) |
| `<format>-stub-image` | builds the format's counting test upstream (`test/<format>stub/cmd/<format>stub`; Hugging Face's `hf-stub-image`, `test/hfstub`) for `linux/<IMAGE_ARCH>` on the release base image, tag `<FORMAT>_STUB_IMAGE` (default `quader-e2e-<format>stub:<DEV_TAG>`); one per format with an e2e set. What each upstream serves: the format's section of [e2e.md](e2e.md) |
| `<set>-clients-image` | builds the client images of the e2e set `<set>` (`test/e2e/<set>clients/build.sh`, npm's `test/e2e/clients/`; every base image, archive and package at its pin of [tools/versions.env](../../tools/versions.env)) into the local Docker; one per set of [client-images.sets](../../.github/scripts/client-images.sets), whose names `deploy/dev/e2e.sh` loads. Which clients each set holds: [e2e.md](e2e.md) |
| `npm-reference` | writes the reference lockfile `perf/npm/reference` with the npm of the pinned Node image (`NODE_BUILD_IMAGE`) against the stub; needs Docker, see [perf/README.md](../../perf/README.md). `TestReferenceLockfileMatchesTheCorpus` of `make test` holds the committed files ([Q-ARCH-1107](../spec/architecture.md#q-arch-1107--the-reference-lockfile-is-held-by-a-unit-test-not-by-a-regeneration-in-docker)) |
| `oidc-stub-image` | builds the GitLab-shaped OIDC issuer double (`test/oidcstub/cmd/oidcstub`) for `linux/<IMAGE_ARCH>` on the release base image, tag `OIDC_STUB_IMAGE` (default `quader-e2e-oidcstub:dev`); see [e2e.md](e2e.md#the-oidc-issuer-double) |
| `oidc-fixtures` | re-records `test/oidcstub/testdata` from a real GitLab (`QUADER_GITLAB_URL`, `QUADER_GITLAB_TOKEN` of an administrator, optional `QUADER_GITLAB_CA_FILE`), then runs the double's fixture tests; manual, never in CI; see [e2e.md](e2e.md#validating-the-double-against-a-real-gitlab) |
| `nuget-vectors`, `nuget-vectors-check` | write, or check against a regeneration, the golden vectors of the NuGet version, range and ID rules ([tools/nugetvectors](../../tools/nugetvectors)) with the pinned .NET SDK image and NuGet.Versioning; need Docker (`DOTNET=local` runs a local `dotnet`) |
| `nuget-reference-check` | fails when [perf/nuget/reference](../../perf/README.md) differs from a regeneration by the counting NuGet test upstream (`nugetstub reference -check`, no Docker); CI runs it in the job generate |
| `oci-conformance-build`, `oci-conformance` | build the OCI distribution conformance suite (`OCI_CONFORMANCE_TAG`, default `v1.1.1`: the tag is resolved to its commit, the module `github.com/opencontainers/distribution-spec/conformance` is downloaded into `.out/oci-conformance/mod` and compiled with the repository's Go to `.out/oci-conformance/conformance.test`), and run it against a replica of the integration stack (`make integration-up` first) through a local and a virtual repository; the reports go to `.out/oci-conformance/{local,virtual}/` (`junit.xml`, `report.html`, `output.txt`). CI runs it in shard c of the integration job; see [oci.md](oci.md#the-protocol-tests-and-the-conformance-suite) |
| `osv-stub-image` | builds the test advisory source (`test/osvstub/cmd/osvstub`) for `linux/<IMAGE_ARCH>` on the release base image, tag `OSV_STUB_IMAGE` (default `quader-e2e-osvstub:dev`); see [e2e.md](e2e.md#the-test-advisory-source) |
| `osv-real-refresh` | fetches the real OSV records frozen in `test/osvstub/testdata/real` again from `api.osv.dev` (`test/osvstub/cmd/osvfreeze`); needs network, manual, never in CI |
| `fuzz-nuget` | runs each NuGet fuzz target (`NUGET_FUZZ_TARGETS`, `package:Target` pairs, the package below `internal/`) for `NUGET_FUZZTIME` (default 5m): the format's readers and rules under `formats/nuget/`, and the reader of a NuGet signature (`signatures/scheme/nugetcms:FuzzSignatureP7s`, `signatures/scheme/rawkey/pki:FuzzDefinite`, [signatures.md](signatures.md#what-the-tests-hold-of-it)); a failing input stays in the package's `testdata/fuzz`. CI runs one target per leg for 30 minutes, on the closing run only ([releasing.md](releasing.md#ci)). Every fuzz target of the Makefile (`fuzz-npm`, `fuzz-nuget`, `fuzz-stored-format`) shrinks a new input for at most `FUZZMINIMIZETIME` (default 5 s) instead of Go's minute, which stalled a target with large seeds |
| `fuzz-readers` | fuzzes a day's share of the readers' fuzz targets within one budget ([fuzzrotation](../../internal/tools/fuzzrotation/main.go)): `READERS_FUZZ_TARGETS` (default 15) of the targets below `READERS_FUZZ_DIRS` (default `internal`) without `READERS_FUZZ_SKIP` (default the stored format's, which `fuzz-stored-format` runs) in `READERS_FUZZ_BUDGET` (default 12m, builds included), the share of `READERS_FUZZ_DAY` (default today, UTC); a new input is shrunk for 100 ms. The nightly runs it ([formats.md](formats.md#fuzzing)) |
| `coverage` | `go run ./internal/tools/coverage`, see [coverage.md](coverage.md) |
| `chart-lint`, `chart-test` | call `test/chart/lint.sh` and `test/chart/test.sh`; provided by the chart work package |
| `ui-dev-up`, `ui-dev-backend`, `ui-dev-web`, `ui-dev-down` | UI work with hot reload: backing containers, one Quader on the host with a sign-in provider of its own, the Angular dev server on `https://localhost:4200/ui/` ([local UI development](web-ui.md#local-ui-development)) |
| `ui-renders` | Every screen as pictures, as the three kinds of user, light and dark, at 1440, 1024 and 390 px, with a contact sheet in `.out/ui-renders/` and the layout checks of every picture ([renders](web-ui.md#renders-of-every-screen)); `SHARD=i/n` renders one part, as each of the five legs of CI does on every push |
| `ui-renders-parts-check` | The parts of `make ui-renders SHARD=i/n`, in which CI renders the screens, against the whole pass from Playwright's lists: each screen in exactly one part; seconds, nothing rendered |
| `ui-layout-test` | The layout checks of the renders on their own fixture pages in Chromium, Firefox and WebKit, and what a failed browser journey leaves ([e2e.md](e2e.md#what-a-failed-journey-leaves)), without the UI stack, in seconds |
| `osv-expected`, `osv-real-refresh`, `osv-reference-refresh` | Freeze the results of the pinned osv-scanner over the real OSV records of `internal/vuln/match/testdata`; fetch those records again; record the public npm bulk answer for the reference lock file again (the last two need network) |
| `readme-banner` | draws the README's two banners into `docs/images` with [web/scripts/readme-banner.mjs](../../web/scripts/readme-banner.mjs) and recompresses its PNGs losslessly with oxipng, fetched into `.bin` at `OXIPNG_VERSION` of [tools/versions.env](../../tools/versions.env) and checked against the SHA-256 of the platform ([design-language.md](design-language.md#logo)) |
| `test-analysers` | runs the unit tests of `cmd/quader-grype` (a module of its own, which `./cmd/...` of the unit tier does not reach; about 2 s once built), puts `quader-grype` into `.bin` (out of the local image `GRYPE_IMAGE=<reference>`, or without it built as the Containerfile builds it, without cgo) and runs the two real-analyser tests of [real_test.go](../../internal/vuln/imagescan/real_test.go) with `QUADER_TEST_GRYPE_BIN` and `QUADER_TEST_TRIVY_BIN`: the pinned Grype and the pinned Trivy analyse the Alpine image the test builds (four packages) and detect its two known vulnerabilities against their fixture databases (Grype's made by [dbfixture](../../cmd/quader-grype/dbfixture), a few KiB); a few seconds once both binaries exist; Linux only, as `trivy` is; the container scan job runs it with `GRYPE_IMAGE=quader:scan`. Without the two variables the tests skip |
| `trivy`, `trivy-dir` | takes the analyser's binary out of `TRIVY_IMAGE` of [tools/versions.env](../../tools/versions.env) (the image the chart's init container copies into every scanner pod, [R-HA-070](../spec/ha-and-helm.md#r-ha-070--the-analyser-from-its-own-image-and-the-database-in-the-scanner-pod)): `docker create --platform linux/<arch>` by the index digest, `docker cp` of `/usr/local/bin/trivy` into `.bin/trivy-<tag>-<12 hex of the digest>/`, and a check that the copy says the pin's tag; Linux only (amd64, arm64), on macOS it refuses with a message that names the image, which then runs as `docker run --rm <TRIVY_IMAGE> …`. `trivy-dir` prints the directory, which the container scan job puts on `PATH`, so the scan of the release image runs the scanner's own analyser |
| `dev-up`, `dev-down`, `dev-failover`, `dev-valkey-failover`, `dev-valkey-kill`, `dev-valkey-outage` (`DURATION=60s`), `dev-drain`, `dev-valkey-stop`, `dev-valkey-start`, `e2e` | call `deploy/dev/<name>.sh` (`up`, `down`, `failover`, `valkey-failover`, `valkey-kill`, `valkey-outage`, `valkey-stop`, `valkey-start`, `drain`, `e2e`); the Valkey scripts are in [deploy/dev/](../../deploy/dev/); the other scripts of the list were not checked in this pass |

### Generated files

Every generated file is committed and something regenerates and compares it. `make generate-check` holds the first two groups
before a change lands; the web's group only where `web/node_modules` is installed (the generators' packages at the lock file's
versions, else it fails with `make web-ci`).

| Files | Generator | Held by |
|---|---|---|
| `internal/api/v1/openapi.yaml`, `internal/api/v1/gen/`, `internal/tfprovider/gen/client.gen.go`, `internal/meta/postgres/q/`, `internal/config/schema.json`, `bastion.schema.json`, the Bastion chart's `values.schema.json` and `chart-managed-keys.yaml`, `docs/manual/reference/`, the reference part of `docs/manual/nav.yaml`, `web/src/app/core/docs-pages.generated.ts`, `web/src/app/features/repositories/setting-texts.generated.ts` | `go generate` (copy, oapi-codegen, sqlc, schemagen, refdocs, pagesgen, settingtexts) | `generate-check`; CI: `generate` |
| `web/src/app/api/generated/schema.d.ts`; `web/public/brand/`, the favicons, `mark-geometry.ts`; `internal/statusbadge/drawing.json`; `docs/images/banner-{light,dark}.svg`, `banner-bastion-{light,dark}.svg` | `web-generate`: openapi-typescript, [brand-logo.mjs](../../web/scripts/brand-logo.mjs), [status-badge-drawing.mjs](../../web/scripts/status-badge-drawing.mjs), [readme-banner.mjs](../../web/scripts/readme-banner.mjs) `--svg-only` | `generate-check` with `web/node_modules`; CI: `web` (`web-generate-check`) |
| `web/src/locale/messages.xlf`, `messages.de.xlf` | `ng extract-i18n` (`make web-i18n`) | `web-i18n-check`, also in `generate-check` with `web/node_modules`; CI: `web` |
| `docs/images/banner-{light,dark}.png`, `banner-bastion-{light,dark}.png` | `make readme-banner` (Chromium, oxipng) | none: the pixels are the platform's. A changed source changes the SVGs, which fail the check, and `make readme-banner` writes them all |
| `internal/statusbadge/verdana.json` | `status-badge-drawing.mjs --verdana <font file>` | none: the font is not in the workspace; the widths change only with it |
| `docs/manual/_diagrams/` | `make docs-diagrams` (Chromium) | the `internal/manual` tests: a block without its drawing, a drawing no block has, another Mermaid version ([manual.md](manual.md#illustrations)) |
| `audit-actions.fixture.ts`, `snippet-ids.fixture.ts` of `web/src/app/features/` | the Go tests their headers name | those tests |
| `docs/coverage/`, the indexes of `decisions.md` and `security/README.md` | `go run ./internal/tools/coverage` | `coverage -check` ([coverage.md](coverage.md)) |

### What make lint reads

`make lint` reads what `make fmt` writes, so a `make fmt` after a passed `make lint` changes nothing: golangci-lint's `run` reads
the root module's packages with the default build tags, so `make lint` also runs it over the module of the Grype analyser
(`cmd/quader-grype`, shipped in the image) and checks with `fmt --diff` every Go file `fmt` formats, other build tags included
(`hack/`'s measurements). The two runs add about 18 s on the development machine; the CI job downloads that module's `go.sum` too.

### goimports

`make lint` checks the imports with the `goimports` command (`GOIMPORTS_BIN`) and not with golangci-lint's formatter, and `make fmt`
writes them with it. golangci-lint v2.15 calls `imports.Process` without options for every file, and x/tools builds a new process
environment for each call; the command builds one. It is built at the `golang.org/x/tools` version the pinned golangci-lint was
built with, read from that binary (`go version -m`), so one goimports formats and checks. It reads every Go file git tracks or would
add, but the paths `.golangci.yml` excludes and the files with Go's marker of generated code, with `-local` set to the module path.

| Measured on the development machine, 2026-12-12, 6,392 files, no finding | Wall | CPU |
|---|---|---|
| golangci-lint with goimports as its only formatter, empty cache | 1 min 59 s | 553 s (57 s user, 496 s system) |
| the `goimports` command, one process | 42 s | 42 s |
| the check of `make lint` (`xargs -P 6`) | 5.5 s | 54 s |
| golangci-lint with every linter, empty cache, goimports among them (a load of about 20) | 9 min 46 s | 2 h 58 min of analysis |
| the same without goimports (a load of 25 to 30, at `nice 10`) | 1 min 16 s | 25 min of analysis, 350 s of process CPU |

The formatter cost more than its own share: a `go` process per file slowed every other analysis of the run beside it.

### The lint's cache

`make lint`, `make gosec` and `make fmt` give golangci-lint the checkout's own cache, `LINT_CACHE` (default
`<checkout>/.out/golangci-lint-cache`), through `GOLANGCI_LINT_CACHE`; golangci-lint's own default is one directory for every
checkout of the machine. On 2026-11-27 a run in one worktree reported a finding in a file of another worktree, and a rerun with a
cache of its own was clean (W36-P8). It was not reproduced: golangci-lint 2.15 keys its cache by the content of a package's files
and their module-relative names and stores a finding's position relative to the module, so two checkouts of the same content
share entries and each reads them at its own path (a module copied to a second directory and linted with one cache printed each
copy's own path); a `make lint` of this checkout over the shared cache of the night's worktrees printed `0 issues`. A cache that
belongs to the checkout removes the question whatever caused it, and goes with the worktree. The lock stays one for the machine
(above).

What it costs, measured on the development machine on 2026-11-27 at a load average of about 25 with a render run beside it: the
first run of a checkout with an empty cache took 9 min 12 s of linting, the next 3.6 s; the cache held 62 MB. In CI the checkout's
`.out/` is new in every job: cold, the lint took 2.2 to 2.6 minutes in November and 15 minutes and more on the small runners of
2026-12-13, where it ran past the job's 25 minutes. So the lint job restores the newest cache of its golangci-lint
and Go from the Actions cache and saves it once a day, under a key that moves with the day
([Q-ARCH-1271](../spec/architecture.md#q-arch-1271--ci-keeps-the-lints-cache-from-one-run-to-the-next)). That cache alone does not make a run
warm: golangci-lint loads the packages through the go command's build cache, and with that cold a lint of the tree took 105 s on the
development machine against 4.5 s with both warm. So the lint and GoSec jobs also restore one Go build cache of the day, which the
first lint of the day trims to the files it used and saves ([go-build-cache](../../.github/actions/go-build-cache/action.yml),
[Q-ARCH-1303](../spec/architecture.md#q-arch-1303--the-lint-and-gosec-jobs-share-a-go-build-cache-of-the-day)).

### The lint's memory

`make lint`, `make gosec` and `make fmt` run golangci-lint with `GOMEMLIMIT` of `LINT_MEMLIMIT` (default `7GiB`). Its live heap
stays near 4 GB, but at Go's default `GOGC` the heap grows to twice that before a collection: on 2026-12-14 that held a small
runner's pod at its 10 GiB limit until the job lost its runner or ran out of time. Measured on the development machine, the same
cache misses each time (a comment appended to `internal/errs`):

| `GOMEMLIMIT` | Resident at most | Heap at its peak | Time |
|---|---|---|---|
| none | 10.5 GB | 9.6 GB | 38 s |
| `7GiB` | 7.5 GB | 6.7 GB | 49 s |

`make cores` prints the limit beside the concurrency.

A new worktree's cache therefore starts warm: when the checkout has no cache yet, `make lint`, `make gosec` and `make fmt` first
clone `LINT_SEED` into `LINT_CACHE` (default: the main checkout's `.out/golangci-lint-cache`; `cp -c` on APFS, which copies no
data, a copy elsewhere). After that start the cache is the checkout's own, as above. `make lint-seed` makes a checkout's cache the
seed; the landing runs it after its lint passed, so the seed holds `main`'s content. In the main checkout and in CI the seed is the
cache itself and nothing is cloned. Cold runs had made the machine's one lint lock a queue: on 2026-12-12 a new builder worktree's
first lint held it for 47 minutes (38 CPU-minutes at a load of about 20) while three other runs waited.

| Step, development machine, 2026-12-12, load about 15 to 20 | Time |
|---|---|
| `make lint-seed` (130,000 files, 513 MB) | 45 s |
| a new worktree's first `make lint`: the clone | 39 s |
| its linting from a seed of the same content: every analysis from the cache, the time is loading the packages at the new path | 38 s |
| its linting from a seed one landing behind, whose landing changed `internal/formats` | 9 min 46 s, as cold |
| a second run in the same checkout | 5 s |

The seed helps as far as its content is `main`'s: a package's key is its module-relative files and the keys of everything it imports
(`computePkgHash` of golangci-lint 2.15), so a change of a package that most of the module imports (`internal/formats`,
`internal/formathost`) analyses most of it again, in any cache. Where the CPU goes in such a run: 2 h 58 min of analysis over 10
minutes, the most in golangci-lint's `goimports` (43 min, since moved out, above), `gosec` (20), the IR and SSA builds (18), `revive` (11), `gofumpt` (6) and `unused` (6).

Go commands exclude `web/` from `./...` through the `PKGS` variable: npm packages in
`web/node_modules` can ship Go files, which `./...` would otherwise compile. Plain `go test ./...`
on a checkout with an installed `node_modules` therefore picks them up; use `make test`.

## Test tiers

| Tier | Where | Needs | Run with |
|---|---|---|---|
| Unit | `*_test.go` next to the code | nothing | `make test`; before a push `make unit` |
| Architecture | [internal/archtest](../../internal/archtest) | `go` on `PATH` (it runs `go list -deps -json ./...` and loads the packages with type information) | part of `make test` |
| Integration | [test/integration](../../test/integration), build tag `integration` | the stack below | `make integration-up && make test-integration`; one area: `test/integration/run.sh ./test/integration/<area>/` |
| Compatibility | [test/compat](../../test/compat), build tag `compat` | the git history and the release tags (`git fetch --tags`), oasdiff at its pin (the target builds it) | `make compat-check`; its CI job `compat` is switched off until the first stable release ([releasing.md](releasing.md#switched-off-until-the-first-stable-release), Q-ARCH-340) |
| HA and Performance (nightly) | `make test-performance`: the latency tests of [test/integration/coordination](../../test/integration/coordination), the tails and medians of `ci`, `audit` and `vulnapi` named above, and `TestR_EP_013_CeilingPerformance` with the p99 gate; on kind clusters the e2e sets `failover`, `npm-ha`, `npm-ha-soak` and `ci-ha` ([releasing.md](releasing.md#ha-and-performance-nightly)) | the stack below; a kind cluster for the e2e sets | `make integration-up && make test-performance`; `make dev-up && make e2e SET=failover` (or `npm-ha`, `npm-ha-soak`) |
| End to end | `deploy/dev`, `test/e2e` | a kind cluster | `make dev-up && make e2e`; `SET=access` runs the access-core scenarios (`test/e2e/e1_*`, `m1_env_test.go`), `SET=npm` the npm tests and `SET=npm-ha` the drain and failovers under npm load ([e2e.md](e2e.md#drain-and-failover-under-npm-load)). CI runs `SET=push`, `access-long`, `npm`, `nuget` and `ci` per change (`SET=ci` is the GitLab CI reference pipeline, [e2e.md](e2e.md#the-ci-tests)); `failover`, `npm-ha` and `npm-ha-soak` run nightly and on dispatch (owner, 2026-11-01; [releasing.md](releasing.md#ha-and-performance-nightly)), and `npm-ha-crash` by hand only. `make dev-valkey-stop` and `make dev-valkey-start` hold a Valkey outage across a criterion of unknown length |

A test that verifies a requirement carries the requirement ID in a subtest name, for example
`t.Run("R-ARCH-002 forbidden import names the edge", …)`. The coverage generator reads the IDs from the
`go test -json` stream ([coverage.md](coverage.md)). Go replaces spaces by underscores in the name; the
ID survives. A function name may carry it in the underscore form, `TestR_API_053_Name`, which names
`R-API-053` ([coverage.md](coverage.md#implementation-status-the-test-naming-rule)). A test name never carries a
decision's number (`Q-…`, `Q_…`, `ADR-…`): it names the requirement the test holds, or the behaviour alone when it holds
none, and a decision is cited in a comment. `go test ./internal/tools/coverage/` fails on a Go test name that breaks it.

A helper that stops a test stops the test it was handed. `testing`'s `FailNow` (behind `Fatal`) ends the goroutine it runs on and
marks the test it is called on, so a subtest that calls a helper bound to its parent's `t` ends with "subtest may have called
FailNow on a parent test" and its message stands under the parent. A subtest therefore takes its own view of every helper that keeps
a test before it calls one ([Q-ARCH-1327](../spec/architecture.md#q-arch-1327--a-subtest-takes-its-own-view-of-every-helper-that-keeps-a-test-and-a-check-names-a-call-on-the-parents)):

```go
t.Run("R-API-055 a replacement gets a new URL", func(t *testing.T) {
	e := e.at(t)    // an area's env: a copy with t and the views of the helpers it holds
	st := st.For(t) // testenv.Stack; also stack.Env, stack.Replica, stack.Cluster and ollamaclient.Client
	…
})
```

| A helper type | Its view | What the views share |
|---|---|---|
| of another package | `For(t)`, exported | the state behind a pointer (`testenv.Stack`'s `stackState`) |
| an area's env, fixture or replica | `at(t *testing.T)`: a copy, `t` rebound, the helpers it holds rebound | what a helper changes after the env is made (a counter, a turn, a lock, the lists a cleanup reads), behind a pointer |

A view of nil is nil (`if e == nil { return nil }` opens every `For` and `at`): a helper whose field holds no stack or no source yet
still takes the view of it. What a view's helper starts (a replica, a server, a temporary directory) ends with the subtest. An env
whose later subtests use what an earlier one started keeps `owner`, the test that made it, and registers that stop on it
(`e.owner.Cleanup`, which is allowed from a subtest's goroutine; the areas `login` and `coordination`).

`TestSubtestHelpersReportAgainstTheSubtest` of `internal/archtest` names a call of a parent-bound helper inside a subtest, and a
parent's helper handed to a function that calls one of its parent-bound methods (`wantFile(t, st, …)` takes `st.For(t)`). It cannot
see a later subtest that reads only through the database what an earlier subtest's view started (a replica's row), because ending
with the subtest is no call. A goroutine that is no test's sends its request itself and hands the result back.

A latency target in microseconds is not a per-change assertion on a shared machine: the per-change run asserts the
allocations, and the median where the race detector is off (`make test` runs with it, so there only the allocations), and the p99 is enforced with `QUADER_PERF_GATE=1` by `make test-performance` (for example
`TestR_EP_013_CeilingPerformance`, [Q-ARCH-250](../spec/architecture.md#q-arch-250--a-p99-bound-in-microseconds-is-a-nightly-gate-and-the-per-change-test-asserts-allocations-and-the-median)).
The same holds for a tail (a p99, the slowest of several samples) or a tight median of an integration test: it is enforced with the
switch only, and the test names itself in `make test-performance`; per change it asserts what a stalled runner cannot explain, the
mechanism ([Q-ARCH-1394](../spec/architecture.md#q-arch-1394--a-tail-or-a-median-of-an-integration-test-is-enforced-with-the-switch-and-a-push-checks-the-mechanism)):

| The bound is carried by | Per change | Helper |
|---|---|---|
| a notification, the poll far above the bound | at most one sample in ten past a fifth of the poll | `testenv.CheckWoken` |
| a poll | at most one sample in ten past the poll plus its work | `testenv.CheckPolled` |
| an index | the rows the statement reads, planned again with the values the replica sent | `Stack.RowsRead`, `Stack.SubPlanLoops`, `RequestTransactions.Ran` |
| a call that must not wait | a count of slow calls, one stall stops one | the test's own |
| a call that a timer of the product ends | the time the process ran while the call waited, its stalls left out | `testenv.WatchStalls`, `Stalls.Ran` |

`testenv.CheckTail` logs the tail on a push and fails it with the switch. The switch (`perfgate.On`) and the percentile
(`perfgate.Percentile`, the nearest rank) are in the leaf [test/perfgate](../../test/perfgate/perfgate.go), standard library only, so
that every test reads them there: the unit tests of `internal/`, the end-to-end tests and their drivers, and through `testenv.PerfGate`
and `testenv.Percentile` the integration tests and `perf/vuln` ([Q-ARCH-1397](../spec/architecture.md#q-arch-1397--the-performance-switch-and-the-percentile-are-a-leaf-under-test-that-every-test-reads)). Samples taken in
parallel share a stall, so a one-in-ten rule does not fit them: their bound keeps a margin per change (`TestIdempotentCreate`) or leaves
the stall out (`TestR_HA_057_SlowValkeyBoundsEachRequest`,
[Q-HA-12860](../spec/ha-and-helm.md#q-ha-12860--a-call-under-a-slow-valkey-is-held-to-command_timeout-by-the-time-the-process-ran)).

A wait in a test is a guard or a budget, and only a budget may be tight. A guard bounds a wait for something that happens on its
own (a replica that starts, a writer that retries, a loop that repeats) and fails only when it never happens; it is generous (30 to 60 s:
`startGuard` in [internal/app](../../internal/app/app_test.go), `settle` in [internal/audit](../../internal/audit/writer_test.go)),
because a CI runner with a CPU limit and the race detector took tens of times as long as an idle machine. A test waits for a condition
(poll it) and does not sleep for a fixed time and count what happened in it. A fake clock that a test advances is advanced inside the
wait, because the code under test reads it at a moment the test does not see. A test that compares a fixed date with the clock turns red
on some later day. Take the date from the same clock. The evidence: the start-up tests of `internal/app` failed in
50 of 300 processes run at once on 20 CPUs before this rule and in none after it.

### The cap of the cores

A local gate runs on 6 cores: the Makefile's `LOCAL_CORES ?= 6` exports `GOMAXPROCS` and `-p=6` in `GOFLAGS` to every Go command
of a target and passes the `GOMAXPROCS` it runs with to the pinned lint as `--concurrency`, and [run.sh](../../test/integration/run.sh) does the same for an
integration run called without `make`. On 2026-11-23 four builders' gates beside each other took the development machine to a load
above 100, and tests failed by it; the cap keeps four gates inside the machine's 20 cores. A `GOMAXPROCS` or a `-p` the caller sets
stays (`GOMAXPROCS=1 test/integration/run.sh …` to show that a test holds on a starved host). `make cores` prints what a gate gets.

To lift it for a single run on an idle machine: `LOCAL_CORES= make unit`, `LOCAL_CORES= test/integration/run.sh ./test/integration/<area>/`.
The pipeline's workflows set `LOCAL_CORES: ""`, so a job keeps its own `GOMAXPROCS` (8) and the lint runs 8 analyses at once, not
one per core of the node; `TestEveryJobThatRunsACappedTargetLiftsTheCap` ([localcores_test.go](../../internal/tools/ciworkflows/localcores_test.go)) fails on a
job that runs `make` or the integration runner without it, and `TestTheMakefileCapsTheCoresUnlessLifted` holds what `make cores`
prints (milliseconds and about a second).

The image build has a cap of its own, the build argument `GO_BUILD_WORKERS` (8; `make image` and its siblings pass `LOCAL_CORES`), since
a container does not see the job's settings; `TestEveryGoStageOfTheImageBoundsItsWorkers`
([imageworkers_test.go](../../internal/tools/ciworkflows/imageworkers_test.go)) fails on a stage that compiles Go without it.

### The web tests' memory

`make web-test` (and `npm test`) and `make ui-states` start as many Vitest workers as three quarters of the memory the run may use
holds, never more than the cores less one: [test-workers.mjs](../../web/scripts/test-workers.mjs), read by
[vitest.config.mts](../../web/vitest.config.mts) and [vitest.states.config.mts](../../web/vitest.states.config.mts). A run prints the
count and where its memory came from; `VITEST_MAX_WORKERS=<n>` overrides the count for one run.

| The memory a run may use | Where it applies |
|---|---|
| `WEB_TEST_MEMORY` (`10Gi`) | the jobs `web` and `ui-layout-fixtures`: a runner pod's limit sits on the pod's cgroup, above the runner's container, which does not see it |
| the least `memory.max` from the process's cgroup (v2) up to the root it sees | a container with a limit of its own |
| the machine's memory | everywhere else |

The spec files of a worker share it (`isolate: false`), and a worker keeps growing with every file it runs, so fewer workers save
less than their share. The unit tests on Linux in a cgroup, resident anonymous memory, 2026-12-19, beside other builders' runs (a
load of 25 to 45 on 20 cores, so the times are rough):

| Workers | Peak of the run | Vitest's own time |
|---|---|---|
| 2 | 5.0 GB | 214 s |
| 3 | 6.1 GB | 119 s |
| 4 | 7.8 GB | 81 s |
| 8 | killed at an 8 GiB limit; a pod of 10 GiB lost its runner (2026-12-19) | – |

So a unit-test run costs 2.25 GiB and 1.5 GiB a worker: 3 workers in a 10 GiB pod, the cores less one (19) on the development
machine. The lander's gate ([gate.sh](../../hack/lander/gate.sh)) runs the unit tests with `WEB_TEST_MEMORY=10Gi`, the pipeline's 3
workers, about 80 s against 20 s with 19: which files share a worker decides whether a test that changes a module's fixture fails a later
file, and on 2026-12-19 a Composer test that renamed the shared Ansible collection was green with 19 workers and red with the pipeline's 3.
A fixture adds a copy of its package. The dialog states cost 3 GiB and 0.25 GiB a page of their one Chromium, at most 8 pages (as
fast as 12). Both costs are
written in `test-workers.mjs`; `TestEveryJobThatRunsVitestStatesItsMemory`
([vitestmemory_test.go](../../internal/tools/ciworkflows/vitestmemory_test.go), milliseconds) fails on a self-hosted job that starts
Vitest without `WEB_TEST_MEMORY` and on a workflow that sets `VITEST_MAX_WORKERS`.

### Tests that hold on a loaded host

A test waits for the state it stands for, and does not depend on the host's speed
([Q-ARCH-702](../spec/architecture.md#q-arch-702--a-test-waits-for-the-state-it-stands-for-and-does-not-depend-on-the-hosts-speed)): four builders' gates beside each other take
the development machine to a load of 30 to 130, and a runner starves the same way. What the tests that once failed by it wait for, as examples for a new one:

| Test (area) | What it waits for |
|---|---|
| **A clock of the test's own** | |
| `TestR_AUTH_038_E1_8_ThrottleAcrossThreeReplicas`, `TestR_AUTH_038_RevocationByValueCountsInTheFlowStartBudget` (`identity`) | the limiters' clock stands still (`replicaOpts.limiterNow`); Valkey gets 10 s for a count, and a failure prints how often a replica decided on its share |
| `ColdAndWarmCache` (`bastion`) | the revalidation period is the default minute, and the Bastion's clock moves past it (`b.clk.Advance`) |
| `TestR_CI_003_StaleAndUnreachable` (`ci`) | the test sets `fetched_at` from its own clock, the replicas' clock, and waits until that instant plus `max_stale`, and until its last fetch plus `unknown_kid_refresh_interval` |
| A refusal at once (`internal/limits` R-LIM-024, unit) | the engine's clock stands, so a waiting download is never refused; a context of 10 s ends a wait |
| `TestHandle`, the lease is renewed only while the run makes progress (`internal/backup`, unit) | the subtest runs on its own clock (`testing/synctest`), so every heartbeat has ended before the test looks |
| `TestR_COMPOSER_001_Conformance`, check 36 (`internal/formats/composer`, unit) | the kit hands its clock to an in-memory twin that takes one (`formattest.Clocked`), as the data port reads the database's |
| `TestR_TFP_007_ADestroyWaitsForItsJob`, the wait ends first (`internal/tfprovider`, unit) | a wait of 45 minutes, never spent: the sleep after the read "running" ends at once, as at the deadline, and the test checks the deadline the wait set |
| `mirror-status.spec.ts` (polling), `search-field.spec.ts` (R-UI-097's pauses), `bastions.spec.ts` (R-BAS-075) (web, unit) | the panel and the field run on the test's clock, stepped to the millisecond (`vi.useFakeTimers`, `steppedClock` of the field's spec), at the product's real intervals; a test that names a date takes every instant once |
| Every act of a web spec that the in-memory fakes answer (web, unit) | the act runs on the test's clock and its answer is awaited with no time passing (`answerOf` of [testing/screen.ts](../../web/src/app/testing/screen.ts)); an answer that needed a timer fails at once. A component's own pause is stepped by its constant (`answerOf`'s third argument, `steppedClock`), from both sides where the pause is what is tested. The clock fakes `setTimeout` and `setInterval`, and the window's frames are drawn on the host's clock ([Q-ARCH-1115](../spec/architecture.md#q-arch-1115--the-unit-tests-window-draws-its-animation-frames-on-the-hosts-clock-whatever-a-spec-fakes)) |
| `package-version.spec.ts`, the Debian files' filter (web, unit) | the filter waits `SEARCH_DEBOUNCE_MS`, the search fields' pause; the test steps it 1 ms short (no query) and then on time (one query) |
| **A state, not a pause** | |
| `TestR_HA_011_UploadsDuringARolloutRestart` (`files`) | the listener has the request (`Server.Active`) before the server stops; the committing case runs with a commit grace of a minute |
| `TestJobs`, 100 coalesced enqueues (`coordination`) | the rebuild lasts until the burst has returned |
| `TestR_BAS_039_TheDrainSpoolsTheBufferDuringAnOutageAndAnotherReplicaDeliversIt`, `…TheDrainSendsTheBufferWhenTheMainInstallationIsUp` (`internal/bastion/server`, unit) | the download buffer records (`downloads.Reporter.Enabled`): the link says `Handshaken` before its watchers have told the buffer |
| `TestR_BAS_025_TheBudgetAndCollapsedMisses`, the budget (`bastion`) | the forwards are held at the main installation until the ten requests beyond the two slots have answered `busy`; then the two are served |
| `TestBurstBesideEmptyCaches` (`overload`) | every download is in flight or answered; the replica runs with the product's `database.retry.max_elapsed` of 30 s, and a refused download prints its body and the pool's waits |
| `TestR_MAL_014_APendingDownloadIsServedWhenItsVerdictArrives` and its neighbours (`internal/malware/gate`, unit) | the gate's wait is an hour where its bound is not the subject; the test's own bounds tell an answer at once from the whole wait (10 s against 25 s) |
| `TestShutdownOpsListener` (`internal/app`, unit) | one scrape larger than the socket buffers (a metric with a help text of 16 MiB), so the write stalls inside the handler; the test waits until a goroutine that runs a handler is parked in a write (`awaitStalledWrite`), and adds the measured stalls to its bound |
| `TestR_ARCH_005_TheClientListenerCapsItsConnections`, the oldest idle connection (`internal/httpserver`, unit) | the server has marked each connection idle (`idleMarks`, a wrapper of `ConnState`): `net/http` marks a connection after writing its answer |
| `TestR_BAS_136_AMarkThatAppearsLaterClosesTheBastionsClient` (`internal/cluster`, unit) | the server has seen every connection close, and finds no command after the `GET` that found the mark |
| `TestR_BAS_140_AReportWaitsWithItsIDUntilTheMainInstallationTookIt`, `…AReplicaCountsItsServedDownloadsPerContentAndReportsThemEveryMinute` (`internal/bastion/downloads`, unit) | at least as many reports as the test reads, and three reads of the replica's clock, which every flush reads. Every wait of `eventually` is for a state that stays, and its guard is 30 s |
| `TestListenerTLSWiring`, a rotation that does not load (`internal/app`, unit) | the refused pair's counter shows 1 (guard `startGuard`), then the old pair on `/readyz` |
| `TestDrainResumesFromCursor` (`coordination`) | the other worker claims only once the released job's row and cursor are read (`replicaOpts.ready`); the first run stops counting at half of its steps and waits for the shutdown |
| `TestReadPastTheBoundWithoutADatabase` (`internal/meta/postgres`, unit) | the pooler's bounds begin with the read's first statement, whatever the set-up takes |
| The choice of a person (`choosePrincipal` of [testing/screen.ts](../../web/src/app/testing/screen.ts)) in every component test that makes one (web, unit) | no list is `aria-busy` (`waitUntil`, `principalSearchAnswered`): the field's list is busy from the pause until the lookup answers |
| `repository-files.spec.ts`, the two upload tests (web, unit) | the state they assert (`waitUntil`): the checksum before an upload is the host's work (`crypto.subtle.digest`), not a timer |
| `TestCollapse`, 100 concurrent misses (`proxy`) | the upstream holds its answer, then the second half of the body, until every transaction open at that moment has ended (`transactionsEnd`): one held across the wait for the upstream cannot end, a short one always does |
| `TestR_REPO_078_ARangeOfAFileAWorkerDownloadsWaitsForTheDownload` (`proxy`) | the holder's first mark; a second download is allowed only where Valkey lost the lock or gave a call up, which the test then says |
| `TestR_RPM_019_R_RPM_020_R_RPM_021_R_RPM_022_AVirtualMergesItsMembersUnderItsOwnKey` (`rpmvirtual`) | the remote serves the new `repomd.xml`; it remembers a missing file for an hour |
| The load beside a backup (`backup`, `scenario_1_test.go`) | the backup starts after eight publishes and two collections, and is held once its hold is pinned until as many more have run |
| `TestValkeyClientFollowsASentinelFailover` (`smoke`), `failover` of the area `valkey` | before a failover no Sentinel's last look found the replica a primary (`testenv.WaitFailoverReady`, within bounds read from the Sentinels' own settings, `testenv.SentinelBoundsOf`), and after it the old primary is a replica before the client's write is judged: a write it still took is lost at its resync. A failover started too early is turned back by the Sentinel that looked before, and aborts at its timeout ("the primary is still … after 60s"). Every test that fails over returns the stack to its initial layout (`testenv.KeepValkeyLayout`, [below](#an-instance-whose-valkey-roles-a-failover-swapped-is-recreated)) |
| **One poll, one round, one epoch** | |
| The waits for a change to reach a replica (`ci`: `declared`, `exchange_errors`, `exchange_mappings`, `issuers`, `mappings`, `use`) | one change-log poll (`PollNow`) and the state asserted at once; the grant of a policy waits for each replica's grant index (`grantsSettled`); where the test stands for the bound of Q-CI-51, it waits one `cluster.epoch_poll_interval` after the replica's last read of the issuers and asserts once |
| The changed limits of `ociremote` and `npm` (`TestR_LIM_037_…`, `TestR_REPO_065_…`) | `Stack.AwaitLimits` waits until every replica's `quader_limits_index_epoch` has reached the area's epoch ([Q-LIM-111](../spec/usage-and-limits.md#q-lim-111--a-replica-reports-the-epoch-of-the-limits-it-decides-with)); a refused download is awaited by its outcome in `quader_remote_downloads_total` |
| `TestR_LIM_025_RefusedRequestsBlockTheBudgetKeyAndNothingElse` (`limits`) | `awaitBlock` waits for the third round of the charge buffer: two bring the count to Valkey, the block's marker is set one later ([Q-LIM-112](../spec/usage-and-limits.md#q-lim-112--a-replica-counts-the-rounds-of-its-charge-buffer)) |
| The claimed names' events (`vulnfindings`, `TestR_VULN_010_…`) | an event of another claimed name, published afterwards: a replica writes its events in order, so the count is taken behind every one before it (`claimedNameEvents`) |
| The probes, the counts and the signature fetches of `ociremote` | the probe's decision in `quader_remote_downloads_total`, which counts it after a row would have been queued; a counted pull and a fetch of another image, made afterwards; the last bytes are those of every file of the image |
| The scheduler, the leases, the jobs and the replica list of `coordination` | the scheduler's asks for its schedules, the tries for a lease in `pg_stat_activity`, the refused asks for the readiness, the attempts ended in `quader_jobs_completed_total` and the heartbeat's time are counted; where the time is the point, a comment says so |
| `TestR_DEB_038_039_AnUploadedPackageShowsWhatItTellsAboutItself` (`deblocal`) | no run of `describe` is queued or running before the test deletes what it read |
| `TestR_ANS_057_CollectionsAreFoundAsOnGalaxy` (`ansiblelocal`) | the fixture is a settled verdict (not due, judged under the current epoch), the stack fetches no Sigstore root, and the test runs `signature-verify` itself after the fixture |
| The tests that count journal entries (`signatures`, `debremote`, `npm`, `repository`, `vulnfindings`) | the journal's entries wherever they stand, the outbox and then the objects of the journal (`Stack.Journal`): the shipper's queue ([Q-HA-544](../spec/ha-and-helm.md#q-ha-544--the-revocation-journals-shipper-has-a-queue-of-its-own)) empties the outbox beside the test |
| **Counts of the test's own work** | |
| `TestR_ARCH_027_*` (`querybudget`), `TestR_VULN_015_*` (`vulnblock`) | the statements that ran with the request's ID ([Q-ARCH-700](../spec/architecture.md#q-arch-700--a-statement-budget-counts-the-statements-that-ran-with-the-requests-id-not-the-databases-log-of-a-window)), not a window of the database's log |
| `TestR_CI_003_*` (`ci`) | the replica's own reads counted by a tracer; `FOR SHARE NOWAIT` and an answer while the lock is held |
| `TestR_CI_017_ARevocationReadsOnlyTheUnexpiredRecords` (`ci`) | the revocation's transaction reads its own counts (`pg_stat_xact_user_tables`): 1 and 5 tuples where a scan reads 3,001 |
| `TestConcurrentWritersOnOnePath`, R-STOR-003 (`files`) | 80 rounds per writer, not a number of seconds |
| A fetch's slot at once (`internal/proxy` R-REPO-040, R-REPO-055, unit) | the fetch did not queue (`onWait` was not called) |
| The converters' linear time (`TestR_ANS_039_…`, `TestR_ANS_053_…` in `internal/formats/ansible/docgen`), `TestR_AUTHZ_015_PatternMatchGrowsLinearlyWithTheInput` (`internal/repository`) (unit) | the CPU time of the test's thread ([`cputime.Thread`](../../test/cputime)), not two wall clocks; a quadratic one still shows 63 to 73 times as long for eight times the input, 12.6 to 15 for four times |
| `TestR_NPM_007_ASlowPublishIsStreamed` (`npm`) | the live heap after a forced collection, a few times a second, at most 40 MiB more for 64 MiB. A publish that holds the body or the tarball shows 110 and 158 MiB, a streamed one 5 to 23 MiB |
| **A bound the product has, and room beside it** | |
| The Bastion's tests that do not cut the link (`bastion`) | the product's link bounds (5 s, 10 s, 30 s); the short ones only for a Bastion of `bastionOptions{CutsLink: true}` |
| `TestGCKilledAtRandomPoints` (`blob`) | the helper `garbage` retries a busy commit as a client does, for at most two minutes, and says the window when it gives up |
| `TestGarbageCollection`, the grace period (`blob`) | `gcFast` leaves a claim 9.85 s to reach its delete; the two tests that wait for a hand-over set `gcHandover` (1.2 s) and retry their runs |
| `TestInvalidationAtScale` (`repository`) | 2,000 entries and a fold batch of 250; the million is a measurement ([test-cost.md](test-cost.md#12-the-million-of-r-repo-045-measured-once-2026-11-23), [Q-REPO-481](../spec/repositories-and-proxy.md#q-repo-481--the-million-entries-of-r-repo-045s-criterion-are-a-measurement-the-test-holds-the-invalidations-shape-with-2000)) |
| `migrated` of `postgres`, and the databases of the other areas | a clone of the template (`testenv.MigratedDatabase`), 0.22 to 0.25 s (2026-12-16); the tests of the migration itself migrate a database of their own (`newDatabase`, then `postgres.Migrate`) |
| `TestR_STOR_017_ADeployHoldsEveryAncestorOfItsPath` (`files`) | the test's transaction retries a deadlock as a client does; three rounds for one that shows the recreation |
| `TestRead`, R-ARCH-019 (`postgres`) | the backends are killed after every fourth read that succeeded, so a read meets at most one round of kills. The reads run under the product's `database.retry.max_elapsed` of 30 s; the test of that bound keeps 3 s on a handle of its own |
| `TestR_REPO_054_SlowDownWithoutAHintBacksOffExponentially` (`mirror`) | the wait's end against its floor, measured from the refused request, and the sleep against its ceiling |
| "At once" against a bound (`internal/httpserver` `TestLingerHoldEnds`, a peer's reset, `internal/authz` R-AUTHZ-032's 412, `internal/blob/s3` the open circuit, `internal/cluster` the open breaker of the negative cache, unit) | the bound the answer stands against is a minute and the guard 10 s; the negative cache's breaker stays open an hour |
| `TestR_STOR_011_APartUploadCannotOutliveItsClaim` (`internal/uploads`, unit) | the part's context, read in the store, ends at most 300 ms (three quarters of the lease) after the part was handed over |
| `TestR_API_055_StopsAScanHeavyDecodeAtItsDeadline` (`internal/avatar`, unit) | the decode's context is over after a number of questions, so the decode ends at a read |
| `TestGracefulShutdown`, `TestFirstReadinessWaitsForValkey` (`internal/app`, unit) | the measured stalls are added to each bound (`measureStalls`); the guards are 30 s |
| The setup requests of `deblocal` and `debvirtual` | a setup request the handler's bound cuts is asked again, up to three times (`Stack.DoSetup`, `CutByBound`); a conflict with the key a cut attempt stored or promoted (`409 signing_key_state`) is that attempt's work done |
| `TestR_RPM_012_BuildsUnderLoadAndAStoppedBuild`, fifty uploads in parallel (`rpmlocal`) | the area's client has no timeout; what bounds a request is the replica's database budget of 30 s, which the area sets |
| `TestR_BAS_027_AMainInstallationThatAnswersNothingBeginsUnreachableAtUnreachableAfter` (`internal/bastion/link`, unit) | the test's transport ends the requests of that case with the error of a timeout, at once (`maintest.Faulty.SetSilent`), and the client keeps the rig's timeout |

Show that a repair holds by running the one test with `GOMAXPROCS=1` under `taskpolicy -c background` (the lowest CPU class of macOS), or with the pause
it must survive planted in the product, never by starving the machine for everyone and never by a `-count` loop.

### Checks of a list or a convention

A check that fails when a change makes a list longer (a new format, a sealed column, a table that references a repository, a
revision column) runs where every builder runs it
([Q-ARCH-701](../spec/architecture.md#q-arch-701--a-check-of-a-list-or-a-convention-runs-where-every-builder-runs-it-the-unit-tier-or-the-area-conventions)):
in the unit tier when it needs no database (`TestR_API_053_EveryFormatNamesItsClients` in `internal/formats/all`,
`TestR_ARCH_021_TheReencryptionWalksEverySealedColumn` in `internal/app`), in the area
[conventions](../../test/integration/conventions/conventions_test.go) when it reads the migrated schema. That area builds like any
other and runs its tests in under a second on one clone of the template: every builder and every landing runs
`test/integration/run.sh ./test/integration/conventions/` beside the areas of the change. A new check of the kind goes there, not into
the area of the format or component that made the list.

### Which areas a changed answer needs

A change of an answer of the management API is followed by the areas whose tests name the changed member, whatever the change's
subject ([Q-ARCH-703](../spec/architecture.md#q-arch-703--a-landing-names-the-areas-whose-tests-name-a-member-the-change-made-to-an-answer)).
[apiareas](../../internal/tools/apiareas/main.go) lists them in about a second:

```sh
go run ./internal/tools/apiareas -base main                         # the working tree against main
go run ./internal/tools/apiareas -base 6b8eae484~1 -head 6b8eae484   # example: a change that landed
```

It prints one line per property a schema of `api/openapi.yaml` gained, lost or changed, with the areas whose test files name it as a
quoted string, and a last line `areas: …` for `run.sh`. On the change that put `disabled` into the consumer view (6b8eae484) it names
`transfer` among eleven areas, the one whose test then failed in shard b. A common name (`kind`, `id`) is named by many areas; the
line says how many, and the landing decides. It does not see a format's own routes, a key a test builds from parts, or an error code;
for those the search of the test tree for the changed field or code stays the rule.

A change of *when* a transaction writes a row (from its body into a pre-commit step, or a hook's order) changes no answer, and
`apiareas` names nothing for it. It also runs the areas of every reader of that row in the same transaction: such a reader sees the row
before the change and not after it. Example: the automatic name claim moved into the commit step (1e2436435, 2026-12-10); the claim's
areas were green, and `TestR_VULN_001` failed in CI, because the vulnerability evaluation reads the claims in the publish's body. Search the tree for the readers of the table before choosing the areas.

### The unit run's time

`make test` runs every package under the race detector with the coverage of the whole module (`-coverpkg=./...`), eight
packages at a time on the CI runner (`GOMAXPROCS: 8`). Go ends a test binary after `-timeout`, 10 minutes by default; the
Makefile sets `UNIT_TIMEOUT` to 20 minutes. The job's median on the runners is 15.3 minutes (measured on 2026-12-16). It is bound by the
runner's eight CPUs, not by the order of its packages: the slowest started first slow each other, and the tests' window stays the same.
What a test costs the job is its CPU time, user and system, its subprocesses included: a test that waits costs little, and a test made
parallel saves nothing unless it does less work. The slowest packages in that mode on a workstation (2026-12-12, `GOMAXPROCS=8`, a warm
build cache, other builders' load; the whole run about 1,200 CPU seconds):

| Package | CPU s |
|---|---|
| `internal/archtest` | 101 |
| `internal/tools/ciworkflows` (half of it system time: the git and shell it starts) | 48 to 53 (2026-12-13) |
| `internal/api/v1` | 74 |
| `internal/formats/formattest/testformat` | 56 |
| `internal/authz` | 47 |
| `internal/tools/coverage` | 39 |

How a heavy test stays cheap without asserting less; a new test does it the same way. CPU seconds of the test (or package) in that mode:

| Rule | Where | CPU s |
|---|---|---|
| A `go build` the test starts takes the test binary's own race detector, coverage mode and cgo setting, so it reuses the packages the job compiled | `buildFixture` of [serve_process_test.go](../../cmd/quader/serve_process_test.go) | 39 |
| The dependencies' types come from their sources without function bodies, not from `go list -export`, which compiles the graph; the SQL rules and the case-fold rule read the tree once, and a rule's expression runs only on text that holds one of its words | `LoadTyped`, `CheckSQLSourcesAndCaseFold` of [internal/archtest](../../internal/archtest) (`TestRealTree`, no build cache) | 79 |
| A case that reads one check of the kit runs that check alone (`EvaluateChecks`); the test format's fixture is built once per test binary and copied | `checkMessages`, `sharedFixture` of [kit_test.go](../../internal/formats/formattest/kit_test.go) and [format_test.go](../../internal/formats/formattest/testformat/format_test.go) | 19 (package), 42 (`TestR_ARCH_010_Defects`) |
| An expression run over the whole documentation runs only on the lines that hold its literal, and the tests that run the coverage generator on the real documentation, or on a copy of it, share one reading of it | the coverage generator ([parse.go](../../internal/tools/coverage/parse.go), [decisions.go](../../internal/tools/coverage/decisions.go)), `realDocs`, `runOnRealDocs` of [coverage_test.go](../../internal/tools/coverage/coverage_test.go) | 38 (package) |
| A crafted archive of gigabytes the test reads whole is held compressed in memory (`crafted.TarGzBomb`); an archive two cases read is built once | [Ansible's archive_test.go](../../internal/formats/ansible/collection/archive_test.go), [npm's tarball_test.go](../../internal/formats/npm/tarball/tarball_test.go) | 4, 17 |
| A timing loop whose bound the race run does not hold takes 100 samples there, 2,000 without the race detector | `TestR_EP_013_CeilingPerformance` of [exposure_test.go](../../internal/authz/exposure_test.go) | 3 |
| A helper renders nothing its caller does not read | `IDs` of the [OSV stub](../../test/osvstub/stub.go) | 5 |
| A scan of the source tree runs its expression only on the files or lines that hold its literal | [locks_scan_test.go](../../internal/cluster/locks_scan_test.go), [areas_scan_test.go](../../internal/cluster/areas_scan_test.go), [outbound_test.go](../../internal/outbound/outbound_test.go) (`TestNoOtherClients`) | 2, 1 |
| A gzip bomb is one compressed block repeated (`crafted.GzipZeros`), not 300 MiB compressed | [mirror_bound_test.go](../../internal/formats/nuget/mirror_bound_test.go) | 1 |
| A test binary writes the coverage blocks of the packages it links, not every block of the module (`go test -exec` [exec.sh](../../test/coverage/exec.sh)); the merged profile holds the same blocks | `make test` | 1,220 (the whole run) |
| A test that reads the embedded document as YAML decodes it from one parse per test binary, and a test that only reads the server's document takes the shared one | `decodeEmbedded`, `testDocument` of [v1_test.go](../../internal/api/v1/v1_test.go) and the package's tests | 74 (package) |
| An input of millions of entries that several checks of the kit read is generated once per test binary; each reader of a generated stream reads the bytes the first one generated | `zipEntries`, `tarGzEntries` of [kit.go](../../internal/formats/formattest/kit.go), `TarGzEntries` of [crafted.go](../../internal/formats/formattest/crafted/crafted.go) | 56 (`testformat`) |
| A typed load keeps the dependencies' syntax trees (without function bodies) for the next load of the same test binary, in one file set | `LoadTyped` of [state.go](../../internal/archtest/state.go) | 101 (package) |

**The unit run's memory.** The CI runner's pod has 10 GiB for everything in it, and a run that passes them ends with its runner, without
a log. `make test` runs eight packages at a time, so the largest test binaries count together when they meet. Under the race detector a
byte of the heap costs about one more of shadow memory, which stays resident after a collection. Peak resident memory of a test binary in
`make test` (the Linux image, arm64, a container of 10 GiB, `GOMAXPROCS=8`, 2027-01-01):

| Package | GiB | What keeps it there |
|---|---|---|
| `internal/archtest` | 4.6 | the load of the test trees stands first and is dropped before the module's typed tree is loaded, which stays; the dependencies' syntax is dropped after the load; the package collects garbage at half of Go's default growth |
| `internal/formats/formattest/testformat` | 1.4 | the format that breaks the kit's heap bound holds its 640 MiB for one kind of upload, not for every crafted input, and does not write them |
| `internal/authz` | 1.3 | the typed load of `TestR_VULN_028_CoordinateVersionIsReadByTheExposureOnly` drops the bodies of the dependencies' functions |

The whole run holds 7.5 GiB of anonymous memory at its peak. A new test that loads the
module with types belongs in `internal/archtest`, on the tree `realTyped` shares. The job `unit tests` prints what its run held
([memory-peak.sh](../../.github/scripts/memory-peak.sh)): read the number that cannot be given back. `memory.peak` counts the page cache
of the linked binaries too and stood at the limit in each run measured.

What a test in `internal/api/v1` uses, so a new one costs milliseconds and not seconds (a parse of the OpenAPI document takes about 0.85 s, a validator
of its own about 8 s):

| For | Use | Not |
|---|---|---|
| The embedded document as the server reads it | `testDocument(t)`: parsed once per test binary, read-only | `LoadDocument(EmbeddedYAML())` |
| A server with its chain | `newSetup(t, opts, authn)`: it takes the shared document | a router and `New` of its own, unless the test needs a different document |
| A response validator | `newValidator(t)`: a validator of the test's own (what it saw, `Uncovered`, is the test's) on a spec parsed once per test binary; `apitest.New(t, EmbeddedYAML())` shares the process's one parse as well ([Q-ARCH-580](../spec/architecture.md#q-arch-580--a-test-process-parses-the-api-document-for-its-response-validators-once)) | `apitest.Parse(EmbeddedYAML())` of its own |
| The document as kin-openapi reads it | `specDocument(t)` | `apitest.LoadDocument(EmbeddedYAML())` |
| The embedded document as YAML, into a value of the test's own | `decodeEmbedded(t, &v)`: decodes from one parse per test binary | `yaml.Unmarshal(EmbeddedYAML(), &v)` |
| A changed document (a load that must fail, an operation removed from the table) | `LoadDocument` or `apitest.LoadDocument` of the changed bytes: it pays a parse, so one per case that needs it | changing the shared document, which every later test reads |

The helpers live in [v1_test.go](../../internal/api/v1/v1_test.go) and [apitest.Spec](../../internal/api/v1/apitest/apitest.go);
the variables that hold the shared parses are in a `_test.go` file, so they are test state and not package state of a replica
([R-ARCH-032](../spec/architecture.md#r-arch-032--no-state-between-requests-on-one-replica-inv-18)). A test still builds a server per
caller where the caller is part of the setup (`authn`). A table of cases runs against one server where no case changes what
the server holds. The package's tests do not run in parallel (`t.Parallel`), because many share fakes and counters by design:
running them in parallel is a change of its own, test by test.

What shortens the job is less work in its tests: the list of the slowest is in the [test-unit artifact](releasing.md#coverage) of a run.

### A render walk's waits

`settle` of the renders waits until no call of the app's API is open and no finite animation runs, at most 15 s a wait
([web-ui.md](web-ui.md#renders-of-every-screen)): a call an animation's end begins falls into its quiet. Its line of a timeout names
each call still open, how long it is open and the steps the browser's `request.timing()` reports (`callTiming` of
[settle.ts](../../web/e2e/renders/settle.ts)). Chromium reports the steps only with the answer, so an unanswered call reads
`connected -, sent -, first byte -` whether it waits in the browser, at the dev server or at quader; a failed pass keeps quader's log
([web-ui.md](web-ui.md#renders-of-every-screen)), whose record of the call tells. quader counts `duration_ms` from its access-log stage
([requestlog.go](../../internal/observability/requestlog.go), stage 3 of [chain.go](../../internal/httpserver/chain.go)), after
the accept, TLS and the request's headers: a call that waited before it has a short `duration_ms` and a `time` at the wait's end. A
backend stopped for 20 s under a held call logged it with 35 ms. A walk that holds a call open to picture a busy state holds it with `holdCalls` of
[routes.ts](../../web/e2e/renders/routes.ts), which `settle` leaves out; held by a promise of the walk's own, every wait of the
state runs out its 15 s.
A walk that routes a read the screen polls (a job's progress) keeps the route until the run ends it: a poll
after an unroute reaches the server, which answers 404 for an invented job and fails the screen (`registryCacheWalk`).

A screen's time is mostly the number of its waits: one per state and per round of growing the window to the page's length, 63 to 105 on the screens with the
most states (2026-12-12). The next sections say what each of them waits for.

#### The layout checks' fixtures' time

`make ui-layout-test` (the step "Check the layout checks on their fixture pages" of `ui-layout-fixtures`, bound at 5 minutes) takes about 26 s on the
development machine at a load under 20 (2026-12-13). Its time is the browsers' new pages, not the checks: a new page costs 45 to 60 ms in Chromium, 160 to
730 ms in Firefox and about 200 ms in WebKit, a case's document and checks 20 to 40 ms. So each worker keeps one browser and one
page for the cases of all three files, and each case writes a new document into it after a blank one (a new window: nothing a case
before it declared or laid out is left, `fixture-page.ts`; held by the pair "a case starts on a blank document of its own in the
project's window"); only the cases that follow a page's own requests open one. Two workers: a third is 18 % faster on the development
machine, but the runner's pod is promised one CPU. On a runner a case takes 1.7 to 10.5 times its local time.

#### The render walks' resizes

A grown picture costs two resizes: the light picture grows the window to the page's length, and the window shrinks back after the
state's pictures ([without a wait](#the-shrinks-wait)). A change of the window's height begins no call of the API, so a resize waits for three frames in a row without a change
to the document, then for an animation that ran in them and three such frames again, then the fonts (`resizeAndSettle` of
[settle.ts](../../web/e2e/renders/settle.ts)), counted from the page's resize event, which may come after the window has its size:
what the event starts comes in it or in a frame after it. It waits as `settle` does when the resize began a call, when a call
is open, or when the page does not count its calls. `watchCalls` of [requests.ts](../../web/e2e/renders/requests.ts) counts fetch
and XHR in the page, because Playwright's request events can arrive after an evaluate's answer. Five cases of requests.spec.ts hold
it: a resize whose layout begins a call, and the call its answer begins; one whose event comes 300 ms late; a layout that runs over
eight frames; a call open before the resize; a fade whose end begins a call. A resize's wait takes 49 ms (median of 58 on
`repository-npm-remote-upstream`, 2026-12-13).

#### A walk's acts

After a walk's act (a click, a key, a load the walk awaited) and a tab's click, `settleAct` of [settle.ts](../../web/e2e/renders/settle.ts) waits for three frames in a row without a change to the
document, every timer of the document due within 500 ms and every idle callback, and then the fonts and the animations. When a finite
animation ran at a look of that wait or still runs after it, all of it once more, at most five looks: what its end begins is the act's.
An animation that ended during the frames is no longer listed after them, and its end event comes a frame later, so only the next
look's frames show what the event began.

```mermaid
flowchart LR
  act["act"] --> look["look: 3 still frames,<br/>timers, idle callbacks"]
  look -->|"call began or open,<br/>file loads"| settle["as settle"]
  look --> anim{"finite animation ran<br/>or still runs?"}
  anim -->|no| frames["frames"]
  anim -->|"yes: wait for it,<br/>at most 5 looks"| look
```

`watchCalls` of [requests.ts](../../web/e2e/renders/requests.ts) keeps the timers,
the idle callbacks and the calls in the page. It waits as `settle` does when a call began or is open, when a file of the page (a module
a view loads) is open or began or ended, when the first paint shows or the document loads, when the document changed for 3 s, or on
a page that does not watch its calls. A load waits as [the next section](#a-screens-loads) says. Each rule is a case of
`requests.spec.ts` in the three engines (one second each, no stack):

| Case | Waits |
|---|---|
| An act that begins no call, its document changed over eight frames | frames |
| An act whose call the walk awaited answered | frames |
| A poll started by the act, its first read 5 s away | frames, no call begun |
| A call still open | as `settle` |
| A search that asks 300 ms after the last key | as `settle`, for the call the pause ends in |
| A read in the sixth idle moment | as `settle` |
| A dialog that loads when its animation of 300 ms has ended | as `settle` |
| A module that arrives after 300 ms and then begins a call | as `settle` |

The server of the cases holds the call of the last five, and the one a resize finds open, until `settle` has looked at it eight times,
which is longer than its quiet (`answerLate`), so no case depends on how fast the machine comes to its look. A call answered before the
first look, with its answer shown, waits for the frames by the rule above.

An act waits 60 to 110 ms for frames (medians, 2026-12-13); 7 to 13 of 229 acts waited as `settle`: a preview's poll due within the 500 ms, a
search or a lookup still open, a module of the failures' screen. The screens' totals vary with the host's load.

#### A screen's loads

A screen's load at each width (`page.goto`) waits with `settleLoad` of [settle.ts](../../web/e2e/renders/settle.ts): as `settle` does until no call
of the API and no file of the page is open and the first paint is gone, looked at every 20 ms. Then it waits for the frames as
`settleAct` does. If a call begins, a file loads or the first paint shows in that time, it waits for that and the frames again, at
most five rounds. It waits as `settle` does when the document changed for 3 s, timers kept coming, a call is held (`holdCalls`), the
page does not watch its calls, or after the fifth round. Each rule is a case of `requests.spec.ts` in the three engines (half a
second to a second and a half each, the chain of twenty 2.5 to 3.5 s, no stack):

| Case | Waits |
|---|---|
| A load whose call answers after 200 ms | frames |
| A load whose answer begins a second call 150 ms later | frames, after the second call |
| A load of a module that arrives after 300 ms and then begins a call | frames, after the call |
| A first paint that stands for 1.2 s | frames, after it |
| A load whose twenty calls each begin 100 ms after the answer before | as `settle`, after five rounds |
| A call the walk holds | as `settle`, which leaves it out: within 5 s, not 15 s |
| A page that does not watch its calls | as `settle` |

The chain has twenty calls because a round ends when the next call begins: on a busy host a call begins and is answered between two rounds, so a round
can span two calls, and a shorter chain would end within the five rounds.

A load waits 356 ms (median of 81, 964 ms at most; 2026-12-13), all of them for frames, in one round.

**A walk's reload with a changed answer.** A walk that shows a state the seed does not hold calls `reloadWith` of
[reload.ts](../../web/e2e/renders/reload.ts): it changes the server's own answer to a GET in the browser, loads the page again, waits for
that answer and then as `settleLoad` does, 105 to 191 ms a reload (medians of four screens, 2026-12-31). Waiting for `networkidle` instead costs 500 ms
without a request each time.

#### The shrink's wait

The waits of a state in [render.spec.ts](../../web/e2e/renders/render.spec.ts), and the fact each waits for:

| Wait | When | What it waits for |
|---|---|---|
| `settleLoad` | once per width, after `page.goto` | the screen's calls and modules, the first paint gone, still frames |
| `settleAct` | each state, after the walk's act or a tab's click | what the act began: calls, timers due within 500 ms, frames, animations |
| `resizeAndSettle` | each round the light picture grows the window (one, two at most seen) | the layout in the taller window, and a call the height began |
| none | the dark picture | nothing: it is taken in the window light grew to, one layout for both schemes |
| none | the shrink after a grown state's pictures | nothing of its own: the next state's `settleAct` or the next width's `settleLoad` waits for what it began, and a walk's act between waits for its element as Playwright's acts do |

A full pass of `make ui-renders` (2026-12-14, an instance of its own, three workers, the 20-core development machine at a load of 9 to 46):

| | |
|---|---|
| Pairs of screen and kind of user | 1,179 |
| States (light pictures), of them grown | 8,652, 5,053 |
| Pictures | 17,193 |
| The screens' summed time | 7,988 s |
| The run (Playwright's wall time) | 47.0 min |

Two passes differ in the sizes and URLs of some pictures by what the instance holds and not by the wait: a relative date or a rate limit's time that
wraps, the replicas the system page lists, the IDs a run makes.

#### The anonymous screens and the rate limit

The anonymous screens' visitors share one client address, 127.0.0.1, and so one bucket of `api.rate_limits.anonymous` (R-API-016). The render instance's
profile gives that class the budget of its `read`, 200 a second with a burst of 800 ([config.sh](../../deploy/ui-dev/config.sh),
[Q-UI-686](../spec/api-and-ui.md#q-ui-686--the-ui-development-profile-gives-an-anonymous-address-the-budget-of-a-signed-in-reader)); the product's default
(5 a second, burst 20) is unchanged, and the limiter's own tests hold the class. A pass of the 82 anonymous screens sends about 1,040 requests in 146 s, at most 225 in
4 s, when three pages open at once (2026-12-14, three workers).

#### A new document's first call in Firefox

Firefox reports a new document's first call before the document's commit.
A watched page's call carries its document's time origin (the header `x-quader-renders-document`); at a commit the tracker reads
the new document's and drops only the calls of an earlier one, also one reported after the commit. A case of `requests.spec.ts` holds that order without a
browser. The documentation's screenshots run in Chromium, which reports a commit first.

#### A call between two looks of `settle`

`settle` looks every 100 ms, and a call can begin and answer between two looks. At each look it
also reads how many calls the page's document began (`watchCalls` of [requests.ts](../../web/e2e/renders/requests.ts), counted in the
page) and takes a changed count for a call. The documentation's screenshots (`docs-shots.spec.ts`) watch their calls as the renders do,
so `settle` counts there too. Two cases of `requests.spec.ts` hold it with the chain of twenty calls, one for `settle`, one for `settleLoad`.

#### A timer a starved page runs late

The quiet of `settle` passes by the test's clock, and each look waits for the page's thread: while the page is starved, a timer a chain sets between
two calls runs late, or is set late, after a look that found no call begun and none open. So the
quiet ends only when no timer of the document is due within `SOON_MS` (500 ms) or overdue and no idle callback waits, as the frames'
wait of `settleAct` asks; what the timer begins is waited for as any call
([Q-UI-2376](../spec/api-and-ui.md#q-ui-2376--settle-of-the-renders-ends-its-quiet-only-when-no-timer-of-the-page-is-due-soon)).

```mermaid
flowchart LR
  look["look every 100 ms"] -->|"call began or open,<br/>first paint, animation"| reset["quiet from now"]
  look -->|"400 ms quiet"| timer{"timer due within 500 ms,<br/>overdue, or idle callback?"}
  timer -->|yes| look
  timer -->|no| still["fonts, finite animations:<br/>the screen stands still"]
```

The case "settle waits for a timer of a chain that a starved page runs late" (`/load/starved` of `requests.spec.ts`) starves its page
twice for 700 ms, each 300 ms after an answer, when a look has seen that call begin: once while the next call's timer waits, which then
runs 600 ms late, and once before the page sets the next call's timer. It takes 3.4 to 4.4 s an engine. The app
polls every 3 s at the fastest, so a poll's timer holds a wait at most until it has run.

#### The start and the seed of a layout leg

[renders.sh](../../deploy/ui-dev/renders.sh) starts the dev server first, since it needs only the instance's certificates, and it builds beside Quader and the Bastion. The seed
([seed.ts](../../web/e2e/renders/seed.ts)) uploads the 246 files of the generic repositories and the 120 layers of the facts' image eight at a time (`pooled`), and the versions and tags whose
order a screen shows one after the other. From Quader's start to the first screen a leg takes 243 to 452 s on the runners (two pushes of 2026-12-13); the seed's waits are
the product's jobs (the descriptions, the catalogue).

- **The seed's link:** a replica writes a link's downloads every 30 s (R-STOR-113). `seedFileLinks` of [file-links.ts](../../web/e2e/renders/file-links.ts)
  returns the wait for the two downloads to be counted, and the setup collects it at the seed's end.
- **The npm remote's queries:** three states of `repository-npm-remote-upstream` (`lookup`, `budget`, `too-large`) change the page's query in place with `requery` of
  [upstream.ts](../../web/e2e/renders/upstream.ts), as Back and Forward hand it to the router: the tab searches or looks up again and keeps the capabilities it read at its load.

A small runner requests no CPU, so nothing keeps the scheduler from placing five legs on one node; a node that five legs render on starves the shard beside them.

#### The tests of the CI scripts

`internal/tools/ciworkflows` runs the scripts of CI against git repositories of its own, and half of its CPU time is system time. What keeps the package at about 50 CPU seconds in
the unit job's mode (2026-12-13):

| Rule | Where |
|---|---|
| A case's commits are written by one `git fast-import`, not by a checkout, an add and a commit each | `TestE2ELegsOfAPush` and its neighbours, `TestPublishCoverageRecord…`, `TestFetchE2EReportsChoosesByCommit` |
| The script is asked once for several names (`e2e-legs.sh --owner`), not once per name | `TestE2ELegsOwnEveryFormatsJobAndClientsPins` |
| The other job's publish is the remote's `receivepack` of the racing runs, not a shell in front of every git call | `TestPublishCoverageRecordRetriesARaceAndNothingElse` |
| The first shard's `make` lists the packages; the others take the list on their command line, so `go list -tags integration` runs once | `TestEveryIntegrationPackageRunsInExactlyOneShard` |
| The formats' routes are one expression, read once over a journey | `TestAFormatsBrowserJourneysRunInItsOwnLeg` |
| The workflows are parsed once per test binary; each caller gets a deep copy it may change, held by `TestEveryCallerOfLoadWorkflowsGetsACopyOfItsOwn` | `loadWorkflows`, every test that reads the workflows |

#### The slowest integration areas

A test's time goes to waits and seeds. What keeps the slow ones short (seconds of the test, 2026-12-13, at a load of 11 to 51):

| Test (area) | s | What keeps it there |
|---|---|---|
| `TestFailover` (`valkey`) | 24 to 25 | The two clients (one hears `+switch-master`, one whose Sentinel user may not subscribe moves by its poll) watch the same two failovers, there and back, as parallel subtests timed from the same announcement. Each failover first waits about 20 s for every Sentinel to see the one before (`testenv.WaitFailoverReady`). |
| `TestCollapse` (`proxy`) | 35 to 43 | Each environment is a clone of the migrated template. About 23 s are what its cases measure: the flight lock's TTL of 3 s, `fetch_wait_timeout` of 5 s (asserted between 4 and 8 s), a document that expires after a second with a refresh timeout of 2 s, a body sent in chunks over 6 s to be cancelled mid-body. |
| `TestR_VULN_028_TheSearchesOfTheDashboardAtScale` (`vulnapi`) | 5.5 to 6 | The seed writes `package_fold` as every writer of a finding does, and checks one row against `store.PackageFold`; `ThePackagePrefixReadsItsIndex` runs the fill of `quader migrate`. |
| `TestR_VULN_028_TheFirstPageOfAPatternGrantAtTheShapeOfTheRun` (`vulnapi`) | 6 to 9 | It sends ten requests; the page's statements are asserted on the first, a middle and the last. Its p99 is `perf/vuln`'s V-7b. |
| `TestR_VULN_020_TheFirstPageAtScale` (`vulnapi`) | 12 to 13 | Its seed of 100,000 findings and the pattern grant's 50 requests at about 140 ms each; each of the ten sorts needs its five requests, since its bound is on their median. |
| `TestR_DEB_025_UnchangedInputsPublishNothingNew` (`debvirtual`) | 12 to 14 | It waits for the refresh's build to end (`buildsEnded`) and asserts that one ended after the refresh. |
| `TestR_BAS_104_TheCatalogueFollowsPublishesLevelsAndTheSwitch`, `TestR_BAS_109_TheBastionMirrorsTheCatalogueAndServesOnWhileTheLinkIsCut` (`bastion`) | 20 to 25 | A change enqueues the catalogue's builder 5 s later (`catalogueDebounce`, R-BAS-105), the product's constant: the first test waits for three debounced runs, the second for two. The world's replicas poll for jobs every 200 ms (`QUADER_JOBS_POLL_INTERVAL`), and the Bastions of `TestR_BAS_109` run their catalogue round every second, the least `bastion.gui.poll_interval` takes. |
| `TestR_BAK_021_Resumption`, `TestR_BAK_021_KillNine` (`backup`) | 18 to 24, 28 to 54 | The nine points of the resumption and the three kills run side by side, each into an empty database of its own, at most four at a time (`restoreSlot` of [restore_rig_test.go](../../test/integration/backup/restore_rig_test.go)): a restore's load locks every table in one transaction (1,784), and the server's lock table holds 12,800. A restore migrates its empty destination, which is what it tests, so no template stands in. |
| `TestR_BAK_026_TargetSSE`, `TestR_BAK_002_TargetAdapterConformance` (`backup`) | 1 to 6 together | The refusal of an SSE-S3 write, a store that ignores the headers and one that encrypts are tested at the unit tier (`TestR_BAK_026_ThePreflightReportsTheEncryptionOrNamesTheMode`); the area asks the store once with one attempt (`probeSSE`). |
| `TestChangePropagation`, `TestJobPickup`, `TestReplicaLostWithDefaults` (`coordination`) | 45, 31, 30 | The first two are the spread of the samples whose bounds hold without the gate (the share of woken changes, the p99 of the modes without Valkey: the maximum of 30 and 40 samples); the third asserts the shipped 30 s, so it waits them out. |
| `TestR_HA_021_UpgradePreparation` (`postgres`) | 14 | It tests the migrations, so it migrates. |

**An environment's database is a clone.** `newEnv` and `stack.New` of every area, and the installations and journal twins of `backup` (`newInstall`, `newTwin`), clone the test process's migrated
template (`testenv.MigratedDatabase` of [template.go](../../test/integration/testenv/template.go), tens of milliseconds); a migration from scratch takes 2 to 4 s under load. The template has an audit
retention of 365 days. What keeps a migrated database of its own: a restore's destination, which starts empty (`StackOptions.Empty`), three tests of `audit` that read the partitions
the migration creates (`newMigratedEnv`), and the tests of the migration itself.

The shards run their packages one after the other, so a shard saves what its area saves, and the stage ends with its slowest shard; they are cut by
`test/integration/weights.txt` ([Integration shards](#integration-shards)).

#### A job, a feed, a pool and a retry instead of a clock

Four more patterns of a wait for the state a test asserts
([Q-ARCH-702](../spec/architecture.md#q-arch-702--a-test-waits-for-the-state-it-stands-for-and-does-not-depend-on-the-hosts-speed)):

| Test (area) | What it waits for |
|---|---|
| `TestR_VULN_034_APushedImageIsScannedWhenItsScanDelayEndsWithoutTheSchedule` (`vulnimage`) | the scanner's ready row first, then the push's run followed until it has discovered the image (`Stack.WaitJob`), then one read; the area's advisory sources are all off |
| `TestR_OCI_040_AConfigurationLeftUnreadIsDescribedFromWhatTheRepositoryHolds` (`oci`) | each run followed by its job's ID until it succeeds; its result says how many `oci-describe` it queued (1, then 0) |
| `TestR_BAS_015_R_BAS_026_AFeedResetDropsEveryAnswer`, `…ARestoreMakesABastionBeforeItStartAgain` (`bastion`) | the replica's reads of the feed, recorded by the test's front: the counter once a read begun after the change was answered and applied (without a reset by then the wait fails at once); two answered reads after the reset |
| `TestMemoryAdmission` (`overload`) | the product's `database.retry.max_elapsed` of 30 s, as `TestBurstBesideEmptyCaches`: admitted downloads queue for the five connections of the harness's pool |

**The stack's advisory sources.** The default URLs of a stack's advisory sources name `closedAddr` (`127.0.0.1:1`, [Q-ARCH-1270](../spec/architecture.md#q-arch-1270--the-harnesss-advisory-sources-name-a-closed-port-on-the-loopback-address)): the default
egress policy refuses it before a connection, and in an area that admits the loopback for its stub the port refuses it; both at once and
without a lookup, which a runner's resolver may leave open for seconds. No schedule of a stack runs those syncs
([Q-ARCH-1277](../spec/architecture.md#q-arch-1277--a-stack-schedules-no-sync-of-an-advisory-source-or-a-scanners-database)), since each refused sync leaves a failed job and its log lines ahead
of a failed test's own errors.

### Architecture test

[internal/archtest](../../internal/archtest) turns the structural rules of the specification into tests.
Each rule is a function over the package graph or the source tree, and each has a test that feeds it a
synthetic violation and asserts that the offending edge is named.

| Rule | Requirement | Function |
|---|---|---|
| A lower layer never imports a higher one; every package under `internal/` has a layer | R-ARCH-002 | `CheckLayers` ([layers.go](../../internal/archtest/layers.go) holds the table) |
| pgx only in `meta/postgres` and `cluster`; valkey-go only in `cluster/kv`; the AWS SDK only in `blob/s3` (and its backup half `blob/s3/s3target`) | R-ARCH-002 | `CheckImportBans` |
| `database/sql` and the pgx stdlib adapter nowhere | R-ARCH-026 | `CheckImportBans` |
| One YAML module, `go.yaml.in/yaml/v3`: no file of the repository, tests and files behind a build tag included, imports `gopkg.in/yaml.v3` | R-ARCH-002 | `CheckYAMLModule` ([imports.go](../../internal/archtest/imports.go)) |
| Formats import no infrastructure package | R-ARCH-008 | `CheckModuleImportBans` |
| `internal/api/login` never imports `internal/api/v1` (edges inside one layer: the list `moduleBans` in [imports.go](../../internal/archtest/imports.go)) | R-ARCH-002 | `CheckModuleBans` |
| `http.Client{` and `net.Dial` only in `internal/outbound` and `_test.go` files | R-ARCH-002, R-ARCH-022 | `CheckOutbound` |
| No package-level variable of map, slice, pointer or `sync.Map` type outside `cache`, `cluster`, `cluster/kv`, `observability` and the start-up registries | R-ARCH-032 | `CheckPackageState` |
| Nothing below `internal/blob` imports the Valkey client or uses a session-level advisory lock | R-STOR-046 | `CheckStorageValkey`, `CheckSourceBans` |
| `internal/proxy` and `internal/virtual` use no `pg_advisory*` call | R-ARCH-033 | `CheckSourceBans` |
| No bare `go` statement, no function given to a `sync.WaitGroup`'s `Go` and no bare callback of `time.AfterFunc` or `context.AfterFunc` in the trees that serve requests, run a format's code or hold a job of the worker (`GoroutineTrees`): a goroutine starts through `panics.Go`, a callback runs its work through `panics.Contain`; a loop of the replica's life, a pure wait or a callback that only cancels, signals, sets a flag, a gauge or its own timer, or takes an entry out of a set stays bare only with its reason in `GoroutineAllowed`, and an allowance that names nothing fails | R-ARCH-028 | `CheckBareGoroutines` ([goroutines.go](../../internal/archtest/goroutines.go)) |
| A file is created, written or moved only in the packages of `FileWritesAllowed`, each listed with the names it writes under; never under a name from an archive or a client | R-ARCH-028 | `CheckFileWrites` ([filewrites.go](../../internal/archtest/filewrites.go)) |
| No `Split` or `SplitAfter` of a whole text at its line breaks in the formats' packages (`WholeSplitTrees`): the count comes first (`untrusted.WalkText`) or the text is walked with `SplitSeq`; an exception stands in `WholeSplitAllowed` with its reason, and one that names nothing fails | R-ARCH-028 | `CheckWholeSplits` ([wholesplit.go](../../internal/archtest/wholesplit.go)) |
| No function of `internal/formatdata` that takes a transaction reads a stored blob, itself or through a function it calls: what a hook needs of a stored document is read before the transaction | R-ARCH-019 | `CheckNoBlobReadInTx` ([blobintx.go](../../internal/archtest/blobintx.go)) |
| An xz, LZMA or Zstandard decoder is opened only in `internal/formats/untrusted`, which bounds the dictionary or window a stream declares; `DecodersAllowed` lists the other files with their reasons, and an entry that names nothing fails | R-ARCH-028, Q-ARCH-1560 | `CheckDecoders` ([decoders.go](../../internal/archtest/decoders.go)) |
| The option `WithoutArchiveRatio` of the shared tar reader is taken by the packages of `ArchiveRatioAllowed` alone, conda's `condapkg` with what was measured; an entry that names nothing fails | R-ARCH-028, Q-ARCH-219290 | `CheckArchiveRatio` ([archiveratio.go](../../internal/archtest/archiveratio.go)) |
| Every call of `formattest.Run` stands in a test function the `-run` pattern of `make test-kit-bounds` selects, in a package it tests; a call from a helper is named. It reads the pattern from the Makefile and every test file that names `formattest` (0.3 to 0.9 s) | R-ARCH-028, Q-ARCH-1396 | `CheckKitBounds` ([kitbounds.go](../../internal/archtest/kitbounds.go)) |
| A value named like a secret is never compared with `==`, `!=`, `bytes.Equal` or a like function; `ConstantTimeAllowed` lists the names that hold no secret | R-AUTH-023 | `CheckConstantTime` ([consttime.go](../../internal/archtest/consttime.go)) |
| A download gate (`GatePackages`: malware, signatures, vulnerability block, delivery rules) imports neither `net/http` nor the server's request helpers | R-MAL-013 | `CheckGateImports` ([gates.go](../../internal/archtest/gates.go)) |
| A sealed value of a remote is opened by the build of its client and by the store of the repository's secrets only: `secretOpeners` lists the files that may name `repository.OpenSecret` or the sealed column | R-REPO-033 | `CheckSecretOpeners` ([secretopeners.go](../../internal/archtest/secretopeners.go)) |
| Every key of `config.Config` is read by code `cmd/quader` links, every key of `config.BastionConfig` by code `cmd/quader-bastion` links; `ConfigTrees` lists a key whose effect is in the validation or the defaults | R-HA-029 (Q-HA-77060) | `CheckConfigKeysRead` ([configkeys.go](../../internal/archtest/configkeys.go)) |
| Only `internal/vuln/imagescan` starts a process | R-VULN-036 | `CheckProcesses` ([processes.go](../../internal/archtest/processes.go)) |
| A template is parsed from a constant, an embedded file or a template field of the format contract, which only a format writes | R-API-030 | `CheckTemplates` ([templates.go](../../internal/archtest/templates.go)) |
| The Bastion's binary `cmd/quader-bastion` and `internal/bastion/**` link of this module only the platform packages of `bastionAllowed` and the scoped allowances, transitively and with no exception: what an allowed package imports must be allowed too; a package written later, a format's among them, is refused until it is listed | R-BAS-001 | `CheckBastionBinary` ([bastion.go](../../internal/archtest/bastion.go)) |
| The Bastion's binary contains none of the third-party libraries of `bastionModuleBans` (PostgreSQL's driver, the backups' encryption, the signing libraries, the management API's, `bbolt`), followed through third-party code, with no exception | R-BAS-001 | `CheckBastionModules` (reads the whole graph of the same `go list`, `ListGraph`) |
| `cmd/quader` links of `internal/bastion/**` only `iface` and `cataloguebounds`, with no exception (the Bastion runs only from its own image); nothing else imports `internal/bastion/server` | R-BAS-001 | `CheckProductHoldsNoBastion` |
| The Bastion's web interface reaches neither the main installation's client, nor the handover, nor the engine | R-BAS-116 | `CheckBastionGUIImports` |
| The documentation site's binary `cmd/quader-docs` links only `docsSiteAllowed`, and no product package imports it | R-ARCH-039 | `CheckDocsSiteImports` ([docsite.go](../../internal/archtest/docsite.go)) |
| Inside `t.Run`'s function, no method that reaches a test its receiver keeps is called on a value from outside that function, and no such value is handed to a function that calls one (followed through the functions it is handed on to); the subtest takes its view first. It reads the test files of `test/` and `perf/` with the tag `integration` (`LoadTests`, the bodies of every other file dropped: about 2 s) | Q-ARCH-1327 | `CheckSubtestHelpers` ([subtests.go](../../internal/archtest/subtests.go)) |
| A job kind is declared (`jobs.DeclareKind`, or a function returning a `jobs.Kind` that wraps it) only in a package-level `var` initialiser, never in a function, `init`, a method or a function literal | R-ARCH-016 | `CheckKindDeclarations` ([kinddecl.go](../../internal/archtest/kinddecl.go)) |
| `Decide(…).Allowed()` and `Decide(…).Outcome` stand nowhere in `internal/api/v1` and `internal/files` (`DecisionTrees`): what a read shows is asked by a question, an act returns its refusal | R-AUTHZ-029, Q-AUTHZ-52950 | `CheckDecisionsAreNoQuestions` ([heldquestions.go](../../internal/archtest/heldquestions.go)) |
| The scripts of a stored file are written by `packages/scripts.Beside` (a job) and `PackageWriter.SetScripts` (a commit): no other package names `scripts.Put` or a statement behind it | R-UI-221 | `CheckScriptWrites` ([scriptwrites.go](../../internal/archtest/scriptwrites.go)) |
| A function of a data port that opens a stored blob, itself or through `stored.Row.Read`, is a line of `blobReaders` with what calls it, and a line without its function is taken out | R-ARCH-008 (Q-ARCH-149870) | `CheckBlobReaders` ([blobreaders.go](../../internal/archtest/blobreaders.go)) |
| A format fetches through `Remote().Artifact` into the client's response alone; what it reads itself it fetches with `FetchOwn`, whose callers the check's test names one by one | R-STOR-015 (Q-STOR-79970) | `CheckClientWriters` ([clientwriter.go](../../internal/archtest/clientwriter.go)) |
| The `Kind` of every `jobs.EnqueueSpec` in `internal/formats` and `internal/formatdata` is a constant some package declares, directly or through a parameter its callers fill with one; a kind it cannot read is a violation (Q-ARCH-1513) | R-HA-054 | `CheckEnqueuedKindsDeclared` ([enqueuedkinds.go](../../internal/archtest/enqueuedkinds.go)) |
| A format whose data port raises index units (`indexjob.Raiser`) withholds them after a restore: it sets `Replay`, calls `Raiser.Left` and `indexjob.HoldPending`, and its format calls `indexhold.Check` (Q-ARCH-1534, Q-ARCH-1535) | R-REPO-081 | `CheckIndexesWithheld` ([indexholds.go](../../internal/archtest/indexholds.go)) |
| A statement of `internal/meta/postgres/queries` that holds a cursor (`after…`, `cursor…`) compares it, strictly, with exactly the terms of the ORDER BY of its page, in their order and directions; `keysetExempt` names a statement whose keyset the check cannot read (an expanded OR, a CASE order) with its reason, and an exemption that names nothing fails. That the last term is unique is read in review | R-API-010 | `CheckKeysetOrders` ([keyset.go](../../internal/archtest/keyset.go)) |

The checks that need types share one typed load of the tree per test process (`realTyped`). `LoadTyped` type-checks the
standard library and the modules from their sources without function bodies, so the load compiles nothing; the SQL rules and
the case-fold rule share one read of the tree (`CheckSQLSourcesAndCaseFold`).

To add a package: give it a layer in `layerTable`. A package under `internal/` without a layer fails the
test and says so. The trees `internal/archtest`, `internal/tools`, `test`, `tools`, `perf`, `web`,
`deploy` and `hack` (the measurements, which no replica runs) are not checked. The state check also leaves out the test support `internal/api/v1/apitest`, which no production package
imports and which keeps one parse of the API document per test process ([Q-ARCH-580](../spec/architecture.md#q-arch-580--a-test-process-parses-the-api-document-for-its-response-validators-once)).

Two behaviours of the state check are decisions, not accidents. Variables whose type is an interface (an
error sentinel, `var _ I = (*T)(nil)`) are not state of the forbidden kinds. A pointer to `regexp.Regexp`
is exempt, because a compiled expression is immutable; every other pointer is reported. Generated files
and variables with a `go:embed` directive are skipped.

The fixtures are small modules under [internal/archtest/testdata](../../internal/archtest/testdata);
they are real Go modules, so `go list` and the type loader run on them unchanged.

## Integration stack

`make integration-up` runs [test/integration/up.sh](../../test/integration/up.sh), which (for instance 1; another instance
uses its own directory, names and ports, [Instances and their ports](#instances-and-their-ports))

1. creates a throwaway CA and one server certificate per service in `.dev/integration/certs`
   ([certs.sh](../../test/integration/certs.sh); every certificate covers `localhost`, `127.0.0.1`, `::1`
   and the compose service names; openssl runs from `OPENSSL_IMAGE`, the script needs only Docker);
2. starts [test/integration/compose.yaml](../../test/integration/compose.yaml) with `docker compose up --wait`;
3. creates the view of `pg_stat_statements` in the database `postgres` ([Statement statistics](#statement-statistics));
4. creates the buckets (`go run ./test/integration/cmd/seed`);
5. writes `.dev/integration/env`;
6. records the definition it started the instance from in `.dev/integration/definition`
   ([An instance follows the pins by itself](#an-instance-follows-the-pins-by-itself)).

**Several stacks, each under its own lock.** The stacks belong to the machine: they are started in the main checkout, and every
worktree of the repository uses them. One stack takes one run at a time (see [Why one stack takes one run at a
time](#why-one-stack-takes-one-run-at-a-time)), so several instances of it can run side by side, each with a lock of its own
(see [Instances and their ports](#instances-and-their-ports)). [run.sh](../../test/integration/run.sh) is the one command for
a run, from the main checkout and from any worktree alike: it tests the current directory's code against the main checkout's
stacks.

```sh
make integration-up                    # instance 1, in the main checkout (the pipeline's stack)
make integration-up INSTANCE=2         # a second instance beside it

test/integration/run.sh ./test/integration/coordination/                                  # one area
test/integration/run.sh -run 'TestR_ARCH_027' ./test/integration/npm/ ./test/integration/nuget/   # several, with flags
test/integration/run.sh -timeout 60m ./test/integration/backup/                           # a longer bound
QUADER_TEST_INSTANCE=1 test/integration/run.sh ./test/integration/smoke/                  # pinned to instance 1
make integration-run ARGS=./test/integration/smoke/                                       # the same through make
test/integration/locked.sh make test-integration                                          # all, on a free instance
```

`run.sh` runs `go test -count=1 -p 1 -tags integration -timeout 30m <arguments>` through
[locked.sh](../../test/integration/locked.sh); `-timeout 30m` is left out when the arguments carry a `-timeout` of their own,
and the exit code is `go test`'s. `locked.sh` runs any command the same way. It finds the main checkout as the parent of
`git rev-parse --git-common-dir` and takes as candidates the instances whose env file exists there. It takes the first whose
lock is free without waiting; when every one is taken it tries them all again every two seconds, so it takes whichever becomes
free first, not a fixed one. `QUADER_TEST_INSTANCE=<n>` pins an instance, whose lock it then waits for without a timeout. It
says on stderr which instance it took and how long it waited, for example:

```text
locked.sh: 2026-11-23 04:07:30 took instance 1 (quader-it) after waiting 0 s (pid 12548): go test -count=1 -p 1 -tags integration -timeout 30m ./internal/qname/
locked.sh: 2026-11-23 04:07:32 waiting for a free instance of the integration stack (instances 1 2 are all taken)
locked.sh: 2026-11-23 04:07:40 took instance 2 (quader-it2) after waiting 8 s (pid 12604): go test -count=1 -p 1 -tags integration -timeout 30m ./internal/qname/
```

Then it loads that instance's env file and runs the command in the current directory. An instance's lock is an flock on
`<main checkout>/.dev/integration.lock` (instance 1) or `<main checkout>/.dev/integration-<n>.lock` (flock(1) on Linux,
lockf(1) on the descriptor on macOS); the file is never removed. The command inherits the locked descriptor, so the lock is held
until the command and every process that kept the descriptor (the test binaries and the quader processes they start) have
ended, also when the wrapper is killed. A bare `lockf <file> <command>` is not a substitute: it removes the file when its command
ends, so a process still waiting on the removed file and one that creates it anew both run, and a killed `lockf` leaves its
command running without the lock. A candidate is an instance whose env file exists: `make integration-down` removes it, but a
stack whose containers stopped some other way (a restart of Docker) keeps it. So once it holds an instance's lock, `locked.sh`
asks Docker for the containers of the instance's compose project (one `docker ps`, about 50 ms): an instance with a container
that is gone, stopped or failing its health check is let go and skipped for the rest of the run, with a line that names those
containers and the way back; a pinned instance, or the only one, that does not serve ends the script with exit 1, and so does a
run whose every candidate does not serve. A check still starting counts as serving.

```text
locked.sh: 2026-11-28 01:28:15 skipping instance 8 (quader-it8) does not serve, its env file stands: valkey-sentinel-2 exited (0), …, seaweedfs exited (137), net exited (143); take it down and up again in /Users/hfi/repos/quader (make integration-down INSTANCE=8 && make integration-up INSTANCE=8)
locked.sh: 2026-11-28 01:28:15 took instance 9 (quader-it9) after waiting 0 s (pid 88330): sh -c echo "ran on instance $QUADER_TEST_INSTANCE"
```

`make test-integration` reads the env file of `INSTANCE` (default `QUADER_TEST_INSTANCE`, then 1) of the main checkout by
itself, also from a worktree, but takes no lock: the pipeline starts one stack per job and runs it that way, unchanged.
The scripts' own variables carry the suite's prefix, because the tests start quader processes with the environment they
inherited and a quader process refuses every other `QUADER_` variable that is not a setting: `locked.sh` exports
`QUADER_TEST_INSTANCE` (the instance it took, which `make test-integration` and `rotate-cert.sh` then use) and
`QUADER_TEST_LOCK_HELD` (the lock file, so that a command it runs can call it again without waiting on itself), and reads
`QUADER_TEST_STACK_ROOT` (another checkout whose stacks and locks to use instead of the main checkout's). Every env file
carries `QUADER_TEST_INSTANCE` too, so a shell that sourced one by hand is pinned to that instance.

**Every connection is TLS (INV-20, R-HA-063).** PostgreSQL runs with `ssl=on` and a
[pg_hba.conf](../../test/integration/conf/pg_hba.conf) that has `hostssl` lines only, so a client without TLS is
refused. PgBouncer takes clients with `client_tls_sslmode = require` and talks to PostgreSQL with
`server_tls_sslmode = verify-full` against the stack's CA. The SeaweedFS S3 gateway serves HTTPS only
(`-s3.cert.file`, `-s3.key.file`); a plaintext request to its port is answered with a 400 by the TLS
server and never reaches the S3 handler. Valkey and the Sentinels were TLS-only already. The tests verify the
servers from the host (`sslmode=verify-full`, Quader's `ssl_mode: verify-full` with `ssl_root_cert_file`,
`storage.connections[].ca_file`) and no integration config uses `allow_insecure`, `allow_insecure_endpoint` or
`ssl_mode: disable`, with two deliberate exceptions that test the refusal itself: the Valkey test
"R-HA-056 the data node accepts TLS only" configures a client without TLS to prove it never connects,
and the PostgreSQL test "R-HA-015 ssl_mode disable without allow_insecure is refused" proves the
configuration check. Every `TestMain` of a suite calls `testenv.Main`, which fails the whole package before
any test when a `QUADER_TEST_*` endpoint is plaintext or unverified or the CA file is missing; the smoke tests
`TestPostgresIsTLSOnly` and `TestS3IsTLSOnly` prove the refusal against the running stack.

What is not covered: the SeaweedFS master, volume and filer talk to each other plaintext inside the one
container (loopback, not published on the host); the Unix socket of PostgreSQL inside its container
uses `trust` for the image's init; and the certificates are RSA 2048 signed for 365 days,
fine for a test stack and not a model for production.

PostgreSQL runs under Docker's init and its health check without a shell: as PID 1 it adopted the `pg_isready` of a check that timed out
and restarted when that ended with 2 ([Q-ARCH-1541](../spec/architecture.md#q-arch-1541--postgresql-is-never-pid-1-of-a-compose-files-container-and-a-test-says-that-its-connection-was-lost)).

**A container that does not end.** `make integration-down` failed once in CI (2026-12-24) with "PID 1114 is zombie and can not be killed"
for SeaweedFS. The kernel lets a container's main process go only when nothing else is left in the container:

| What is left | Holds the main process | With `init: true` |
|---|---|---|
| a zombie whose parent is in the container, as a killed health check's `valkey-cli` | no, the kernel collects it | does not arise, the init collects it |
| a process Docker started from outside (a health check, `docker exec`) that its parent there has not collected | yes, the message above | yes, "did not receive an exit event" |

The second row was measured with a parent frozen on purpose; which process held the container in CI is not known.
[compose-down.sh](../../test/integration/compose-down.sh), which `down.sh` and the UI profile's `down.sh` call, therefore prints the
host's zombies and hanging threads and tries once more: Docker then finds the main process dead and removes the container. A second
failure fails the target.

Valkey is the pin `VALKEY_IMAGE`. When its line changes, `up.sh` recreates the stack, because Sentinel rewrote the configuration of the
data nodes.

| Service | Container (instance 1) | Host address (instance 1) | Notes |
|---|---|---|---|
| PostgreSQL 18 (the version under test, Q-ARCH-219) | `quader-it-postgres` | `127.0.0.1:15432` | user `quader`, database `quader`, superuser; initialized with `LC_COLLATE` and `LC_CTYPE` `C` (R-HA-013, `up.sh` refuses a cluster of other settings); data on tmpfs (`PGDATA` set in the compose file); TLS only (`hostssl`) |
| PgBouncer | `quader-it-pgbouncer` | `127.0.0.1:16432` | `pool_mode = transaction`, a catch-all database entry, `max_prepared_statements = 100`; the admin console is the database `pgbouncer`; TLS in (`require`) and out (`verify-full`) |
| Valkey primary, replica | `quader-it-valkey-primary`, `quader-it-valkey-replica` | `127.0.0.1:16379`, `:16380` | `port 0`, `tls-port`, `tls-replication yes`, ACL file with the users below |
| Sentinels | `quader-it-valkey-sentinel-{1,2,3}` | `127.0.0.1:26381` to `:26383` | TLS only, password-protected, monitor name `quader`, quorum 2, `down-after-milliseconds 30000` (no test stops the primary; a shorter bound let the Sentinels fail over on their own when the host stalled, [below](#an-instance-whose-valkey-roles-a-failover-swapped-is-recreated)) |
| The Bastion's Valkey | `quader-it-bastion-valkey` | `127.0.0.1:16381` | standalone, TLS only, no volume; the users of [conf/users-bastion.acl](../../test/integration/conf/users-bastion.acl); the Bastion's areas only, never the main installation's (R-BAS-034) |
| SeaweedFS (S3 gateway) | `quader-it-seaweedfs` | `https://127.0.0.1:18333` | HTTPS only, path-style, static credentials; buckets `quader-blobs` (versioning on) and `quader-backups`; `-volume.max=100` (a bucket is a collection that grows several volumes, so a low count runs out after a few runs of the 500 MiB upload test; every suite removes what it wrote when its test ends, through `testenv.RemoveObjectsAtCleanup`, so a stack kept up through many runs keeps only what an aborted run left behind, and `-master.vacuumDeleteEmptyAfterSeconds=600` deletes a volume the vacuum left empty, which frees its slot; once all 100 volumes are full, every PUT answers 500 and every package after that point fails: `make integration-down integration-up` starts it empty), set in `compose.yaml` only: `make integration-up` is the one way the stack starts, locally and in CI. |

Two Valkeys, as in production: the main installation's and the Bastion's own, with nothing between them.

```mermaid
flowchart LR
  main["main installation<br/>(test process)"] -->|Sentinel discovery| sent["valkey-sentinel-1..3"]
  sent --> prim["valkey-primary"] --> repl["valkey-replica"]
  main --> prim
  bast["Bastion replicas<br/>(areas bastion, bastionshared)"] -->|standalone| bv["bastion-valkey"]
```

**How a client on the host follows a failover.** The main installation's five Valkey processes run in separate containers
that share one network namespace (the container `quader-it-net`), and every port is published on the host
under the same number. `replica-announce-ip` and `sentinel announce-ip` are `127.0.0.1`, so the addresses
that Sentinel returns are valid inside the stack (replication, monitoring) and on the host (the tests).
There is no name resolution to configure. A process can still be stopped on its own
(`docker stop quader-it-valkey-primary`), which is how a failure is simulated. Stopping `quader-it-net`
takes all five down.

**Valkey users** (test constants; the `default` user is off on both servers; the Sentinels carry the password from the env file):

| Server, ACL file | User | Rule, use |
|---|---|---|
| main installation's, [conf/users.acl](../../test/integration/conf/users.acl) | `quader` | R-ARCH-031's least-privilege example rule on `quader:` |
| | `ops` | everything: replication, Sentinel monitoring, the tests' inspection |
| the Bastion's, [conf/users-bastion.acl](../../test/integration/conf/users-bastion.acl) | `bastion` | the same commands without `EVAL`, on `quader-bastion:` (R-BAS-034), and a read of the installation mark (R-BAS-136); `up.sh` restarts `bastion-valkey` when this file changed, because the container reads it only at start |
| | `ops` | everything (another password): the tests' inspection |

The environment file holds these variables; [test/integration/testenv](../../test/integration/testenv)
reads them and fails the test with a message that names the variable when one is missing. Integration
tests never skip.

| Variable | Meaning |
|---|---|
| `QUADER_TEST_INSTANCE` | the instance the file describes, 1 to 9 |
| `QUADER_TEST_CA_FILE` | absolute path of the stack's CA certificate (`.dev/integration/certs/ca.crt`) |
| `QUADER_TEST_CERT_DIR` | the directory of the stack's certificates and keys |
| `QUADER_TEST_PG_DSN`, `QUADER_TEST_PG_PGBOUNCER_DSN` | PostgreSQL direct and through PgBouncer, `sslmode=verify-full&sslrootcert=<CA>` |
| `QUADER_TEST_PG_HOST`, `_PORT`, `_PGBOUNCER_PORT`, `_USER`, `_PASSWORD`, `_DATABASE` | the same, split up |
| `QUADER_TEST_VALKEY_LINE` | the line of `VALKEY_IMAGE`, `9.2` today |
| `QUADER_TEST_VALKEY_SENTINELS`, `QUADER_TEST_VALKEY_NODES` | comma-separated `host:port` of the Sentinels and the data nodes |
| `QUADER_TEST_VALKEY_PRIMARY_NAME` | the Sentinels' monitor name, `quader` |
| `QUADER_TEST_VALKEY_USERNAME`, `_PASSWORD` | the least-privilege user |
| `QUADER_TEST_VALKEY_SENTINEL_PASSWORD` | the Sentinels' password |
| `QUADER_TEST_VALKEY_ADMIN_USERNAME`, `_ADMIN_PASSWORD` | the unrestricted user |
| `QUADER_TEST_VALKEY_CA_FILE` | absolute path of the CA certificate (the same file as `QUADER_TEST_CA_FILE`) |
| `QUADER_TEST_VALKEY_KEY_PREFIX` | `quader:`, the prefix the ACL rule allows |
| `QUADER_TEST_VALKEY_CONTAINERS` | container names, for `docker stop` and `docker start` |
| `QUADER_TEST_BASTION_VALKEY_ADDRESS` | `host:port` of the Bastion's Valkey (`testenv.BastionValkeyConfig`; its CA is `QUADER_TEST_CA_FILE`) |
| `QUADER_TEST_BASTION_VALKEY_USERNAME`, `_PASSWORD`, `_ADMIN_USERNAME`, `_ADMIN_PASSWORD` | its users `bastion` and `ops` |
| `QUADER_TEST_S3_ENDPOINT` (`https://127.0.0.1:18333`), `_REGION`, `_ACCESS_KEY`, `_SECRET_KEY`, `_FORCE_PATH_STYLE` | the S3 gateway |
| `QUADER_TEST_S3_BUCKET_BLOBS`, `QUADER_TEST_S3_BUCKET_BACKUPS` | bucket names |

`QUADER_TEST_` is a reserved prefix of the configuration loader (see
[configuration.md](configuration.md)), so sourcing the file in a shell does not make `quader` reject its
environment.

**Certificate layout** in `.dev/integration/certs` (keys are world-readable on purpose, the stack protects
nothing):

| Files | Used by |
|---|---|
| `ca.crt`, `ca.key` | the CA; `ca.crt` is `QUADER_TEST_CA_FILE` |
| `server.crt`, `server.key` | the main installation's five Valkey processes and the Bastion's Valkey |
| `postgres.crt`, `postgres.key` | PostgreSQL (copied by [conf/postgres.sh](../../test/integration/conf/postgres.sh) to a directory owned by `postgres` with mode 0600, which the server insists on) |
| `pgbouncer.crt`, `pgbouncer.key` | PgBouncer, client side |
| `s3.crt`, `s3.key` | the SeaweedFS S3 gateway |

Every certificate has the SANs `localhost`, `127.0.0.1`, `::1` and the service names, so one name list
verifies from the host and between containers.

**Helpers for tests.** `testenv.CAFile`, `testenv.CertDir`, `testenv.RootCAs`, `testenv.TLSConfig` and
`testenv.HTTPClient` give a client that trusts exactly the stack's CA; `testenv.PgDSN(tb, database)` and
`testenv.PgBouncerDSNFor` build verify-full DSNs; `testenv.SecureDatabase` and `testenv.SecureS3` set
Quader's `database.ssl_mode`/`ssl_root_cert_file` and the object-store client's `endpoint`/`ca_file` (`testenv.Connection` writes them into an element of `storage.connections`). A new suite starts with
`func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }`.

**Rotating a certificate in place.** [rotate-cert.sh](../../test/integration/rotate-cert.sh)
`<postgres|pgbouncer|valkey|s3> [days]` re-issues that service's certificate with a new key and serial from
the existing CA and makes the running service serve it: PostgreSQL by `pg_reload_conf()`, PgBouncer by
SIGHUP, Valkey by `CONFIG SET tls-cert-file` on the primary, the replica and `bastion-valkey` (all serve the same pair) and by a
restart of each Sentinel in turn (a Sentinel has no `CONFIG SET`; two of three keep the quorum), and the S3 gateway by a container restart
(SeaweedFS reads the pair at start only; the script waits for health). The CA does not change, so clients
keep verifying. Pass a short `days` to test expiry. A test shells out to the script from the repository
root, as the Valkey tests do with `docker`. The script acts on the instance `QUADER_TEST_INSTANCE` names (every env file
carries it, and `locked.sh` exports it) and on the certificates of `QUADER_TEST_CERT_DIR`, so a test rotates the certificate of
the stack it runs against.

The smoke tests in [test/integration/smoke](../../test/integration/smoke) check one thing per
dependency: PostgreSQL 18 direct (including a session advisory lock), PgBouncer in transaction mode,
Valkey discovery through Sentinel over TLS with the ACL user, TLS-only ports, the example ACL rule
(`ACL LOG` stays empty, commands outside the rule are refused), two forced failovers that a host-side
client follows, and put, get and versioning in SeaweedFS with the AWS SDK. The failover test returns the
stack to its original layout by failing over twice.

Packages under `test/` may import pgx, valkey-go and the AWS SDK directly: the architecture test does not
check them.

`make integration-down` removes the containers, volumes and `.dev/integration/env` (`INSTANCE=<n>`: those of instance
`n` and `.dev/integration-<n>/env`); the certificates stay. A stack created before the per-service certificates existed is recreated by `make integration-up`
(`certs.sh` sees the missing files and issues a new set). SeaweedFS does not end on Docker's signal and is killed after the one second
`stop_grace_period` gives it; a stop of the stack takes two to three seconds. The UI profile keeps its data and Docker's ten seconds.

### Instances and their ports

`make integration-up INSTANCE=<n>` (`test/integration/up.sh <n>`) starts instance `n` of 1 to 9; without the variable,
instance 1. [instance.sh](../../test/integration/instance.sh) derives every name of an instance from its number:

| | Instance 1 | Instance n (2 to 9) |
|---|---|---|
| Compose project, container prefix | `quader-it` (`quader-it-postgres`, ...) | `quader-it<n>` (`quader-it2-postgres`, ...) |
| Volumes | `quader-it_<service>` | `quader-it<n>_<service>` |
| State (certificates, env file, Valkey line) | `.dev/integration/` | `.dev/integration-<n>/` |
| Env file | `.dev/integration/env` | `.dev/integration-<n>/env` |
| Lock | `.dev/integration.lock` | `.dev/integration-<n>.lock` |
| Host ports | the table below | instance 1's plus `(n - 1) * 100` |

Each instance has its own CA. Start
every instance in the main checkout: `run.sh` looks for env files there only, and a second checkout that starts the same
instance number would take the same container names and ports.

The ports of every local profile of the repository, and the instances' (all on `127.0.0.1` unless noted):

| Profile | Service | Port |
|---|---|---|
| Integration stack, instance 1 | PostgreSQL, PgBouncer | 15432, 16432 |
| | Valkey primary, replica | 16379, 16380 |
| | Sentinels | 26381, 26382, 26383 |
| | the Bastion's Valkey | 16381 |
| | SeaweedFS S3 | 18333 |
| Integration stack, instance 2 | PostgreSQL, PgBouncer, Valkey, Sentinels, the Bastion's Valkey, S3 | 15532, 16532, 16479, 16480, 26481 to 26483, 16481, 18433 |
| Integration stack, instance n | the same | 15432, 16432, 16379, 16380, 26381 to 26383, 16381, 18333, each plus `(n - 1) * 100` (instance 9: 16232, 17232, 17179, 17180, 27181 to 27183, 17181, 19133) |
| UI development profile, instance 1 ([web-ui.md](web-ui.md#local-ui-development)) | Angular dev server, quader, ops listener, sign-in provider | 4200 (`localhost`), 19080, 19081, 19090 |
| | quader's scan listener, `vuln-scanner-grype` (`UI_VULN_PORT`), its ops listener, its loader's ops listener | 19082, 19083, 19084, 19085 |
| | `malware-scanner-clamav` (published by Docker from its container), its ops listener; `malware-updater-freshclam`, its ops listener ([malware.sh](../../deploy/ui-dev/malware.sh)) | 19086, 19087, 19088, 19089 |
| | the profile's Bastion's client listener (its web interface and package routes, `localhost`) and operations listener ([bastion.sh](../../deploy/ui-dev/bastion.sh)) | 19091, 19092 |
| | PostgreSQL, Valkey, SeaweedFS S3 | 25432, 26390, 28333 |
| UI development profile, instance n (2 to 8, claimed by a checkout or named by `UI_INSTANCE`, [web-ui.md](web-ui.md#instances-one-per-builder)) | the same | each plus `(n - 1) * 100` (instance 2: 4300, 19180, 19181, 19190, 19182 to 19189, 19191, 19192, 25532, 26490, 28433; instance 8: 4900, 19780, 19781, 19790, 19782 to 19789, 19791, 19792, 26132, 27090, 29033) |
| Development profile on kind ([local-profile.md](local-profile.md)) | the edge (HTTPS NodePort 30443 of the kind node) | 8080 (`QUADER_DEV_HTTP_PORT`) in the main checkout, a port kind picks in a worktree ([local-profile.md](local-profile.md#one-cluster-port-and-kubeconfig-per-checkout)), and the kind API server on a port Docker picks |
| S3 conformance (`make silo-up`) | Silo S3, console | 9000, 9001 |
| In-process harness, e2e port-forwards, throwaway Valkey of the `valkey` area | every listener | a port the kernel picks (`:0`) |

The step of 100 keeps the instances apart from each other and from every port above. Instance 10 would take instance 1's
PgBouncer port (15432 + 900 + 100 = 16432), so the number stops at 9. All ports stay below 32768, under the ephemeral range of
Linux (32768 to 60999) and of macOS (49152 to 65535). The main installation's Valkey processes listen inside their shared network namespace on the
same numbers as on the host, so the addresses Sentinel announces stay valid on the host; a Sentinel derives the port of its
instance's primary from its own port by the same step ([conf/sentinel.sh](../../test/integration/conf/sentinel.sh)).

**What one instance takes.** Read with `docker stats --no-stream` on 2026-11-23 from instance 1 after two days up: SeaweedFS
1.36 GiB, PostgreSQL 403 MiB (its data directory is a tmpfs and counts here), the two Valkey data nodes 15 and 16 MiB, each
Sentinel 7 MiB, PgBouncer 3 MiB, about 1.8 GiB in all, idle CPU near zero. The Bastion's Valkey, measured on 2026-11-28 on instance 9: 13
MiB, ready 0.1 s after its container started, healthy for `docker compose up --wait` after 1.8 s (its first health check comes after the
interval of 1 s); adding it to a running instance created that one container and recreated none. Docker Desktop's VM on the development machine has
15.8 GiB, and the UI development profile and the kind clusters take their share of it.

### An instance follows the pins by itself

An instance lives as long as nobody takes it down, and a pin of [tools/versions.env](../../tools/versions.env) changes under it. So `locked.sh`, once it holds the lock of an instance that serves, compares
the instance with the main checkout before it runs the command (`current` in [locked.sh](../../test/integration/locked.sh)):

- **the definition:** `up.sh` records in `.dev/integration[-<n>]/definition` the sha256 of what it started the instance from, the
  main checkout's `compose.yaml` as `docker compose config` resolves it with the pins (every image with its digest, every setting,
  port and mount) and the files of `conf/` (`it_config` and `it_definition` of [instance.sh](../../test/integration/instance.sh));
  `locked.sh` computes the same sum;
- **the images:** the image of every container of the instance's compose project against the images that configuration names.

An instance whose record differs or is missing, or a container of which runs an image the configuration does not name, is taken
down and up again by the main checkout's `down.sh` and `up.sh` while the lock is held, so no run is inside it, and then the command
runs on it. The containers hold only the tests' data (a tmpfs, throwaway volumes); the certificates are kept. A recreation that
fails ends the script with exit 1 for a pinned or only instance and skips the instance otherwise, as for one that does not serve.

```text
locked.sh: 2026-12-16 09:44:39 instance 1 (quader-it) runs postgres:18.6, valkey/valkey:9.1.3-alpine3.24, which the pins of /path/to/quader/tools/versions.env no longer name: taking it down and up again under its lock
locked.sh: 2026-12-16 09:45:09 instance 1 (quader-it) recreated in 30 s
locked.sh: 2026-12-16 09:45:09 took instance 1 (quader-it) after waiting 90 s and recreating it in 30 s (pid 5488): true
locked.sh: 2026-12-16 09:42:33 instance 2 (quader-it2) no definition is recorded (started by an up.sh that did not record one): taking it down and up again under its lock
locked.sh: 2026-12-16 09:42:55 instance 2 (quader-it2) recreated in 22 s
locked.sh: 2026-12-16 09:42:55 took instance 2 (quader-it2) after waiting 0 s and recreating it in 22 s (pid 4884): true
```

The line of the instance taken counts the recreation apart from the wait for a lock: the wait is the time to the lock minus every
recreation the run did, its own and that of an instance it then skipped.

The comparison costs about 0.5 s a run: `QUADER_TEST_INSTANCE=2 locked.sh true` took 0.69 to 0.76 s
(three runs, host load 28, 2026-12-16). A change of `compose.yaml`, `conf/` or a pin therefore recreates every instance once, at
its first run after the change lands in the main checkout. The pipeline is not affected: it starts a stack per job and runs
`make test-integration`, which takes no lock.

### An instance whose Valkey roles a failover swapped is recreated

A failover of the stack's Valkey leaves the replica's container the primary until another failover undoes it. The stack's health
check holds the second node to be a replica, so the container turns unhealthy a minute later. Two things leave the roles
so:

- **A test that forces a failover and does not undo it.** Every test that forces one registers `testenv.KeepValkeyLayout(t)`
  (`failover` of the area `valkey`, `TestValkeyClientFollowsASentinelFailover` of `smoke`): its cleanup returns the stack to its
  initial layout when the test ends, also after a failure or a panic, and fails the test when it cannot. The area `valkey`'s TestMain
  checks the layout once more after its tests. A run that `go test`'s `-timeout` or a signal ends runs no cleanup. The
  restore does not wait for a Sentinel to turn the old primary into a replica, 8 to 18 s after a failover: it sends the `REPLICAOF`
  the Sentinel would send. The area `valkey` takes 108 s, `TestValkeyClientFollowsASentinelFailover` 33 s (one run each, 2026-12-16);
  waiting for the Sentinels instead, the area takes 150 s.
- **A failover the Sentinels make on their own**, when the primary does not answer them for `down-after-milliseconds`: a stall of the whole
  host is enough. [sentinel.conf](../../test/integration/conf/sentinel.conf) allows 30 s, Sentinel's default; no integration test stops the primary.

Whatever the cause, `locked.sh` asks the roles first once it holds an instance's lock (`swapped`: `ROLE` of both data nodes, one
`docker exec` in the primary's container): an instance whose primary's container reports a replica, or whose replica's container a
primary, is taken down and up again under the lock as above, and the command runs on it. The check costs nothing measurable
(three runs with it and without, 2026-12-16). Its lines after a forced `SENTINEL FAILOVER`:

```text
locked.sh: 2026-12-16 14:38:15 instance 2 (quader-it2) has its Valkey roles swapped (valkey-primary is a master, valkey-replica a master), as a failover left them: taking it down and up again under its lock
locked.sh: 2026-12-16 14:38:39 instance 2 (quader-it2) recreated in 24 s
locked.sh: 2026-12-16 14:38:39 took instance 2 (quader-it2) after waiting 1 s and recreating it in 24 s (pid 92237): sh -c echo ran on $QUADER_TEST_INSTANCE
```

### Statement statistics

PostgreSQL preloads `pg_stat_statements` (`shared_preload_libraries` in `compose.yaml`), and `up.sh` creates its view in the database
`postgres`, which no test uses; there it lists the statements of every database of the instance, the tests' clones included.
Quader's own databases do not get the extension, so a support bundle's `slow-queries` stays absent in the tests as on an
installation without it.

```sh
docker exec quader-it2-postgres psql -U quader -d postgres -c 'SELECT pg_stat_statements_reset()'   # before the run
docker exec quader-it2-postgres psql -U quader -d postgres -c \
  "SELECT calls, round(total_exec_time) AS ms, round(max_exec_time) AS max_ms, left(query, 100) FROM pg_stat_statements
   ORDER BY total_exec_time DESC LIMIT 20"
```

What it costs, measured on 2026-12-16 with `pgbench` (scale 10, 8 clients, prepared statements, 15 s a run) on two containers of the
pinned image with the stack's locale, tmpfs and `max_connections`, one with the preload and one without, eight pairs in both orders at a host load of 21 to 69:
the ratio of the transactions per second with to without was 0.78 to 1.39 for the select-only run (median 0.96; one pair of 0.09
under a burst of load left out) and 0.90 to 1.45 for the TPC-B-like run (median 1.2). The spread between two runs of the same container
is larger than any cost of the extension, so no cost was measurable.

### Why one stack takes one run at a time

What a test does to a stack as a whole, so that two runs on one stack act on each other (read in the areas on 2026-11-23):

| Area, test | What it does to the whole stack |
|---|---|
| `valkey` (`TestFailover`, `TestFlightLockFailover`, `helpers_test.go`), `smoke` (`TestValkeyClientFollowsASentinelFailover`) | forces Sentinel failovers of the stack's one Valkey: every other run's clients lose the primary for seconds |
| `valkey` (`breaker_test.go`, `flight_test.go`) | `CLIENT PAUSE 3500 WRITE` on the primary: every write of every run waits; `TestR_HA_057_SlowValkeyBoundsEachRequest` pauses `ALL` commands for 1.5 s four times in about 7 s |
| `valkey` (`failover_test.go`) | `ACL SETUSER` on the Sentinels and data nodes; `smoke` resets the `ACL LOG` and expects it empty afterwards |
| the template's builder and `EnsureRuntimeRole` (`template.go`, called by `postgres` and `audit` before a migration of their own) | create the server-wide role `quader_app` with a fixed name and password; it is never dropped |
| every suite with replicas (pools of up to 8 connections each, plus lease sessions) | share the one server's `max_connections` (200, `compose.yaml`); two runs' pools together can use them up, and the next connection is refused |
| every suite | writes to the two buckets of the one SeaweedFS (each under its own prefix, removed at the end); the 100 volumes of SeaweedFS are shared, and a run that fills them fails every run after it |
| every suite on the harness (`testenv.NewStack`) | clones the stack's one migrated template of the day; a run of a checkout with other migration files makes the template of its own files and drops the other, so the next run of the first checkout makes its own again (one migration, about 0.6 s); a run that still clones a dropped template asks for the template again ([template.go](../../test/integration/testenv/template.go)) |
| the latency tests of `make test-performance` (`coordination`, `npm`, `api`, `deblocal`, `ci`, `audit`, `vulnapi`) | measure time on a stack whose containers another run would keep busy; the machine's CPU is shared by every instance, so an instance of its own does not take that away |

None of this but the CPU reaches past its own stack: a test reaches a stack only through the variables of the env file. A Valkey
process is reached through `QUADER_TEST_VALKEY_CONTAINERS`, the
certificates from `QUADER_TEST_CERT_DIR`, and every address from the env file; the throwaway Valkey of the `valkey` area has a
random name and port. So two instances take two runs at once.

### Integration shards

The job `integration` runs the packages in four shards, each on a stack of its own
([Q-ARCH-1219](../spec/architecture.md#q-arch-1219--the-integration-shards-are-cut-by-the-seconds-their-areas-took-in-ci)).
[shards.sh](../../test/integration/shards.sh) places them by the seconds each area took in CI, which
[weights.txt](../../test/integration/weights.txt) holds: heaviest first, each into the shard with the fewest seconds so far; `c` starts
with 60 s for the OCI conformance suite its job runs after the packages. An area the file does not name weighs its `default`, the
median, so a new area lands without an edit.

| Command | What it does |
|---|---|
| `make integration-shards` | the plan: a line per package, then each shard's seconds and packages |
| `test/integration/weights.sh <runs> <report.json>... > test/integration/weights.txt` | the file again, from the shards' `test-integration-<shard>.json` of one or more green runs (`gh run download <run> -n test-integration-<shard>`); when a shard passes 35 minutes green |
| `make integration-bin SHARD=<shard>` | the test binaries, stripped, and `quader` into `.out/integration-bin`; CI runs it while the stack starts |
| `make integration-report SHARD=<shard>` | the packages that failed (with their tests), the one a cut stopped in (with its test), those never started |

`make test-integration` runs the binaries `integration-bin` linked (`go test -o` with the same flags): with `-p 1` `go test` otherwise
links each package again before it runs it, 5 to 11 s a package on a runner. The tests that run quader (`server`, `tls`, `overload`,
`restoreversions`, `backup`, `login`, `postgres`, `identity`, `bastionreg`) take `testenv.QuaderBinary`, which `go build` keeps up to
date in `.out/integration-bin/quader`: built once in the job, checked in 0.7 s by each area.

A run on instance 2 to 9 writes its log and its coverage profile with the instance in the name (`test-integration-a-i2.json`), so two
runs of one shard in one checkout keep apart; `make integration-report SHARD=a INSTANCE=2` reads that log. They share the binaries, and
`integration-bin` builds them one run at a time.

## The in-process harness

A suite that exercises more than one component runs the production composition root, `app.New`, in the test
process through [test/integration/testenv](../../test/integration/testenv). The suite then meets the real chain,
the real authentication stage with real tokens, the real decision point and the real wiring; nothing in it is a
test double of production code. A suite of one component keeps its own environment on purpose: the authorization
engine, coordination, audit, PostgreSQL and the blob store (`test/integration/authz`, `coordination`, `audit`,
`postgres`, `blob`) test one component against the stack and have no use for a replica.

| Piece | What it is |
|---|---|
| `testenv.NewStack(tb, StackOptions{Name, Valkey, LimiterFallback, Env, SignIn, Empty})` ([stack.go](../../test/integration/testenv/stack.go), [template.go](../../test/integration/testenv/template.go), [signin.go](../../test/integration/testenv/signin.go)) | One installation: a database `quader_<Name>_<random>`, a clone of the migrated template of the day with identity rows of its own (below), dropped with the test, an S3 prefix `it/<database>` in the stack's bucket (`ObjectPrefix()`), removed with every version when the test ends, the shared environment of every replica (TLS to PostgreSQL, S3 and Valkey; short health and heartbeat timings; no drain delay, `health.shutdown_drain_delay` `0s`, which a test of the drain overrides in `Env`; the management API's rate limits off; no job a new database's first scheduler tick queues reaches the internet: the URLs of the advisory sources OSV, KEV and end-of-life name the closed port `127.0.0.1:1` (`closedAddr`), refused at once without a name lookup, no schedule runs their syncs or those of the image scanners' databases (`stackTasks`; a run through the task API still runs them, and a test's own `QUADER_MAINTENANCE_TASKS` is merged over the stack's, so it names only the tasks it changes, [Q-ARCH-1277](../spec/architecture.md#q-arch-1277--a-stack-schedules-no-sync-of-an-advisory-source-or-a-scanners-database)); the sources keep their mode `online`, since `off` changes nothing a store does; a test that needs R-NPM-038's 501 or its forwarding sets the repository's `npm.audit.mode`, because a scanning installation's default is the local mode, and `signatures.trust_root.refresh` is off, so the replicas hold the release's Sigstore root) and a validator of the OpenAPI document of the stack's own, over the one parse of the document the test process keeps (`apitest.New`, [Q-ARCH-580](../spec/architecture.md#q-arch-580--a-test-process-parses-the-api-document-for-its-response-validators-once)). `Valkey: false` points the Sentinel at `closedAddr`, the state "Valkey stopped" (degraded mode), and sets `valkey.startup_answer_timeout` to 0, so its replicas do not wait 30 s for an answer that cannot come. `LimiterFallback` names a stack whose tests are about the share a replica decides on without Valkey (below the table). `Env` is appended to every replica's environment. `SignIn` lists one login provider (`testenv.LoginProvider`, its issuer in `.invalid`, so no network) with the https base URL a provider needs; only on such a stack does `Stack.BrowserSession(person)` open a live session as a sign-in leaves it (`Headers()`: cookie, CSRF token, origin), because a replica refuses a session of a provider it does not list (R-AUTH-009). `Empty` creates the database from nothing (`testenv.NewDatabase`) with an empty schema `quader` instead of the clone: what a restore starts from, with no row, so no identity rows and no project `it`. With `QUADER_TEST_PG_POOLED=1`, or `Pooled` for one stack, the replicas' main pool and control connection go through PgBouncer in transaction mode (`testenv.ThroughPgBouncer`), and `testenv.PgBouncerClients` counts PgBouncer's clients of the database |
| `Stack.Start(tb, ReplicaOptions{Name, Role, Env, Endpoints, Extra, Database, UI, Docs})` ([replica.go](../../test/integration/testenv/replica.go)) | `app.New`, `Start`, waits for `Started` (a bootstrap error ends the wait at once with its text, through `App.Failed`), and shuts the replica down in the cleanup of the test, printing the tail of its log when the test failed and, beside it, the first 20 lines of level `ERROR` and the first 20 requests that answered 5xx with the lines of their trace IDs (`Failures`), which a busy replica's tail has long pushed out. `Role` is `web` (default), `worker`, `scanner` or `all`; a `worker` names a scanner at `http://127.0.0.1:1`, which nothing answers on, unless its `Env` names another (R-VULN-041: a worker without one is refused while the image scanning is on, and a scan it runs is put off with `scanner_unavailable`); `Endpoints` is the JSON of `server.endpoints`; `Extra` registers more routes through `app.Options.Extra` (a route below `/api/v1/` must be in the document, so a test resource lives elsewhere); `Database` adds options to the replica's database pools through `app.Options.Database` (tests only), such as the tracer below; `UI` replaces the UI tree (`app.Options.UIAssets`), and without one the replica serves the committed placeholder page alone, as the pipeline's binary does, also in a checkout that built the UI (`uiassets` passes its own trees); `Docs` replaces the documentation site's files below `/docs/_/` (`app.Options.DocsAssets`), and without them the replica serves and publishes none: its pages render without stylesheet, script and screenshots ([Q-ARCH-1083](../spec/architecture.md#q-arch-1083--a-replica-of-the-in-process-harness-publishes-no-documentation-files-unless-its-test-names-them)). A stop is immediate: the stack's drain delay is `0s`, and `StackOptions.Env` or `ReplicaOptions.Env` set another, which wins ([Q-ARCH-582](../spec/architecture.md#q-arch-582--a-replica-of-the-in-process-harness-drains-for-no-time-and-serves-the-placeholder-ui-unless-its-test-says-otherwise)) |
| `testenv.NewRequestTransactions()`, `Option()`, `Count(on)`, `Of(requestID)`, `PerRequest(ids)`, `SQL(name)` ([requests.go](../../test/integration/testenv/requests.go)) | Counts, inside the replicas given its `Option()` and between `Count(true)` and `Count(false)` (outside that the tracer reads one flag, so the requests a test does not measure are not slowed), the transactions and statements each HTTP request ran, by the request ID its context carries (`httpserver.RequestID`, the answer's `X-Request-Id`). It is the pgx tracer of the request pool and the control connection: a statement of the replica's own loops or batched writers has no request ID and is not counted, and nothing depends on when PostgreSQL publishes its statistics. A transaction is counted as PostgreSQL counts one (an explicit one from `BEGIN` to its end, a statement or a batch outside one), and `Of` returns each with the names of its statements, so a test can take out the transactions of named statements exactly, and each batch it sent (`RequestCost.Batches`), so a test can count round trips; the pool's liveness ping and the connection set-up are not statements of the tracer. `PerRequest` counts a name as a statement of every request when it ran in nine requests of ten, by its runs per request, and `SQL` gives the text of a name a request ran (the budgets of `querybudget` and `vulnblock`, Q-ARCH-700; no test reads the database's log). The performance run reads V-5b with it ([perf/README.md](../../perf/README.md#reading-a-run)) |
| `Replica.Addr(endpoint)`, `OpsAddr()`, `Metrics(tb)`, `Stop()`, `App` | Listener addresses, the ops listener's `/metrics`, a graceful stop (idempotent; it is how a test removes a replica), and the `*app.App` for the accessors the composition root exposes (`Queue`, `Repositories`, `RepositoryService`, `Valkey`, `Blobs`, `Changes`) |
| `Stack.ExpectClusterLimiter(tb, limiter)`, `ExpectClusterLimits(tb)`, `LimiterRefusals(tb, limiter, mode)` ([limiters.go](../../test/integration/testenv/limiters.go)) | Called before a test sends what a cluster limiter (or the download limits) is to refuse; the function returned, called after the refusal, fails the test unless the refusal was decided on Valkey's count (below the table) |
| `Stack.Do(replica, method, path, token, body, hdr...)`, `DoAt(addr, host, ...)` | One request with a bearer token and the Host of the endpoint; answers of `/api/v1/` are validated against the document and `Validator().Uncovered(...)` lists the operations a suite did not reach |
| `Stack.DoSetup(replica, method, path, token, body)`, `SetupDone(tb, answer, cut, code)`, `CutByBound(answer)` | `Do` for a request that sets a test up and is not what it asserts: an answer the handler's bound cut (503 `handler_timeout`) is asked again, up to three attempts; `cut` marks an answer of a later attempt, so a conflict with what the cut attempt left counts as done (`SetupDone`: a 2xx, or after a cut a 409 with the given code) ([above](#tests-that-hold-on-a-loaded-host)). A request a test asserts is never repeated |
| `Stack.User(name, groups...)`, `ServiceAccount`, `Bind(role, person)`, `Token(person, scope)`, `Repository(key, class, format, cfg)`, `Policy(...)` ([seed.go](../../test/integration/testenv/seed.go)) | Rows written straight into the database **before** the first replica starts, so that every replica builds its first grant index with them. A token is minted the way `token.Service` stores one (the SHA-256 of the value, never the value) and is a real `qdr_` token, so the request meets the production authentication stage. A token exercises the capabilities its scope names that the owner's roles grant (R-AUTHZ-013), so a scope that should read settings names `settings:read`. `Policy` fails the test when it names no repository or a key that resolves to none (a bare key of another project's repository, a call before the repository exists): such a policy selects nothing and grants nothing, and a test that expects a refusal would pass for that alone |
| `testenv.DefaultProject` (`it`), `Stack.Project(key)`, `Stack.Member(project, person, role)`, `Stack.RepositoryIn(project, key, class, format, cfg)`; `testenv.ProtocolURL(format, project, key)`, `FilesURL(project, key)`, `ManagementURL(project, key)` ([names.go](../../test/integration/testenv/names.go), [seed.go](../../test/integration/testenv/seed.go)) | Every repository belongs to a project: `NewStack` creates the project `it`, and `Repository` puts a bare key into it (a key `<project>/<key>` into that project, which `RepositoryIn` names explicitly; both create a missing project). `Member` writes a membership row with its role (`reader`, `developer`, `maintainer`, `owner`). The URL helpers render `/api/<format>/<project>/<key>/`, `/files/<project>/<key>/` and `/api/v1/projects/<project>/repositories/<key>` |
| `Stack.Exec`, `Text`, `Number`, `Query` | SQL on the installation's database as its owner, for state a test sets up or asserts. Rows the product writes (audit events, journal rows, the change log) are read here instead of through a recorder double. A lost connection is not opened again: the first statement that meets it fails the test with the cause (`PostgreSQL restarted during the test, …`, or that it did not restart), `TryText`, `TryNumber` and `TryQuery` included, and `WaitFor` ends at once ([pgloss.go](../../test/integration/testenv/pgloss.go)) |
| `Stack.DropIndexes(names...)` ([stack.go](../../test/integration/testenv/stack.go)) | Drops indexes before a seed of many rows and returns the build of each from its own definition: a GIN index written row by row costs about ten times its build (231,000 advisory records: 13.5 s with the search's trigram index, 1.8 s without it, 1.2 s to build it). A test whose statements do not read the index leaves it dropped, which also keeps the row count of a first import that a build would set |
| `Stack.WaitJob(tb, id)`, `WaitJobsOfKind(tb, kind)` ([jobs.go](../../test/integration/testenv/jobs.go)) | Waits until a job has succeeded and returns its result, following its state instead of a clock: longer only while it moves (waits for its `run_at`, waits for its queue while another job of the queue runs, runs under a live lease); it fails at once with the job's state and its queue's when the job fails, is cancelled or records an error before a retry, and after 30 s without moving or 5 minutes in all |
| `Stack.SignatureDiagnosis(repo, path)`, `Stack.SignatureDiagnosisOf(where, args...)` ([signatures.go](../../test/integration/testenv/signatures.go)), `WaitForExplained` ([stack.go](../../test/integration/testenv/stack.go)) | What every wait for a signature or trust verdict prints when its deadline runs out: the signatures of the file's blob, or of a condition on the row `s` of `signatures` for a subject no stored file names (an image's digest, an npm version, an attachment's location), with state, reason, due, attempts, `not_before` and every trust row; and the jobs of the signature kinds (mode, task, queued, started, ended, result), on the database's clock. It tells a run that never came after the commit from a check put off or decided otherwise. `WaitForExplained` is `WaitFor` that prints such an answer |
| `Stack.Journal(tb, event)` ([journal.go](../../test/integration/testenv/journal.go)) | The revocation journal's entries of an event (every entry for `""`) wherever each stands: a row of `revocation_outbox`, or the object a replica of the role `worker` or `all` shipped to the stack's connection before it deleted the row (R-HA-054, within `ship_interval`, 5 s). A count of the outbox alone loses what was shipped meanwhile; this reads the outbox first and the store second, and the shipper writes before it deletes, so an entry is neither missed nor counted twice, and nothing waits. Each `JournalEntry` has its ID (the audit event's), the entry decoded (`Entry`) and as written (`Raw`, for a replay or a type of the test's own), and `Shipped`. `Stack.JournalAuth(tb)` signs and opens entries with the stack's key ring, for a test that ships, replays or plants one ([Q-HA-588](../spec/ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)). Read a journal entry with `Stack.Journal` wherever such a replica runs; a stack with `backup.revocation_journal.enabled` false drops the rows unshipped |
| `testenv.SentinelBoundsOf(ctx, tb, v)`, `WaitFailoverReady(ctx, tb, v, within)`, `RestoreValkeyLayout(ctx)`, `KeepValkeyLayout(t)` ([sentinel.go](../../test/integration/testenv/sentinel.go)) | The precondition of a forced failover of the stack's Valkey, for a test that asserts what a client does across one. `SentinelBoundsOf` reads `SENTINEL DEBUG` (INFO-PERIOD, PUBLISH-PERIOD, TILT-PERIOD) and the failover-timeout of `SENTINEL MASTER`: `Ready` is 2 × INFO-PERIOD + 4 × PUBLISH-PERIOD + TILT-PERIOD (58 s), `Failover` failover-timeout + TILT-PERIOD (45 s). `WaitFailoverReady` returns the primary once every Sentinel names it, the first Sentinel (the one to send `SENTINEL FAILOVER` to) lists a replica it would promote, and no other Sentinel's last look found that replica a primary: such a Sentinel turns the promoted replica back at its next look and the failover aborts. That the old primary rejoins is Sentinel's work; a test waits for it here and asserts its client. `testenv.RestoreValkeyLayout(ctx)` returns the stack to its initial layout: one failover, after the same precondition, when the first data node is not the primary; before it and after it, a node that still reports itself a primary although the Sentinels name another is made a replica of that one (`REPLICAOF`, the step a Sentinel takes itself 8 to 18 s later); and then a wait (within `Ready`) until every Sentinel names the first node, which reports itself the primary, and the second reports itself its replica with a connected link. `testenv.KeepValkeyLayout(t)` runs it in a cleanup of every test that forces a failover and fails the test when it cannot (the stack's health check holds the second node to be a replica, and `locked.sh` recreates an instance whose roles are swapped, [above](#an-instance-whose-valkey-roles-a-failover-swapped-is-recreated)); the area `valkey`'s TestMain calls it once more after `m.Run` |
| `testenv.RemoveObjectsAtCleanup(tb, bucket, prefix)`, `Leftovers(tb, bucket, prefix)` ([cleanup.go](../../test/integration/testenv/cleanup.go)) | The removal of a test's own prefix when the test ends: the unfinished multipart uploads, every object version and every delete marker below `<prefix>/`. The blob bucket keeps every version, so a deletion through Quader's object store only writes a delete marker and the bytes stay; a suite that gives an object-store client a prefix of its own calls it once, before anything writes there, and `NewStack` calls it for `it/<database>`. A removal that fails fails the test. `Leftovers` counts versions, delete markers and uploads below a prefix, for the test of a cleanup |
| `testenv.ChildEnv(extra...)` ([childenv.go](../../test/integration/testenv/childenv.go)), `testenv.FreeAddr(tb)` ([freeaddr.go](../../test/integration/testenv/freeaddr.go)) | The environment of every process a test starts (a quader process, a `go build`, a third party's suite): the test process's own without the caller's `QUADER_` variables, then what the test names; `TestNoIntegrationTestReadsTheCallersWholeEnvironment` fails on any other read of `os.Environ()` in the tree. A loopback address no other call of the process got, for a listener started later; `TestFreeAddrHandsNoAddressOutTwice` |
| `Stack.Environ()` | The environment every replica of the stack shares, for a suite that runs the binary instead of `Stack.Start` ([overload](../../test/integration/overload): a memory limit is per process) |

**A cluster limiter is tested on Valkey** ([Q-ARCH-1321](../spec/architecture.md#q-arch-1321--a-test-of-a-cluster-limiter-runs-on-valkey-and-the-harness-fails-one-that-proved-the-fallback)).
Without Valkey a cluster limiter of R-ARCH-034, and the download limits (R-LIM-019), decide on a replica's share, so a refusal there
proves the fallback, not the cluster's count. A replica of a stack without Valkey reads its metrics when it stops and fails its test
if it refused a request on its share, unless the stack says `LimiterFallback`. A refusal on Valkey that a share would make as well (an
even flood over the replicas, one replica) is asserted with `ExpectClusterLimiter`:

| The test means | Its stack | It asserts |
|---|---|---|
| the cluster's count | `Valkey: true` | the refusal, and `ExpectClusterLimiter` (`ExpectClusterLimits` for the download limits) |
| the fallback | `Valkey: false, LimiterFallback: true` | the share's refusal and `quader_ratelimit_fallback` 1 |
| neither (no refusal) | either | nothing; a refusal on the share fails it when its replica stops |

The suites with a composition of their own (`identity`, `bastionshared`, `bastioniface`, `login`, the Bastions of `bastion`) build their
limiters themselves and are not checked; `identity` asserts the mode of its case with Valkey itself.

**The template every stack clones** ([template.go](../../test/integration/testenv/template.go),
[Q-ARCH-581](../spec/architecture.md#q-arch-581--every-stack-of-the-in-process-harness-is-a-clone-of-a-migrated-template-with-identity-rows-of-its-own)).
A stack does not run the migrations: its database is `CREATE DATABASE … TEMPLATE quader_ittpl_<day>_<hash>`, a template the stack's
PostgreSQL holds for the embedded migration files of the day (`<day>` is the UTC date as `YYYYMMDD`, `<hash>` 16 hex digits of the
SHA-256 over the files and a format number of the harness). The first stack of a test process that finds none makes it, under a
session advisory lock in the database `postgres`, so that two test binaries that start at once make it once: it migrates
`<name>_build`, marks it a template that takes no connections and renames it to its name last, so a template of the name is complete
or absent; a build whose migration fails is dropped. It then drops the harness's other templates (another hash, an earlier day, a
build a killed process left), recognised by the whole name and the database's comment, never another database. After the clone,
`NewStack` draws `installation_id`, `keyspace_id` and `incarnation` of `system_state` again, as the first migration draws them: two
stacks never share a Valkey keyspace. The builder creates the runtime role `quader_app` before it migrates, so every clone carries
the two-role mode's grants whichever test process reached a fresh server first. What a clone keeps from the template's migration
(timestamps up to a day old, the ids of the built-in limit profiles) is [H-1470](../spec/architecture.md#h-1470--a-stack-of-the-in-process-harness-carries-what-the-templates-migration-wrote-with-the-time-of-its-run).
A changed migration during development changes the hash: the next stack makes a new template and the old one is dropped; nothing has
to be cleaned by hand. Between runs each instance's PostgreSQL holds one template, about 17 MB. What tests the migrations or restores
into fresh databases does not use it: the migration tests of `postgres` (`newDatabase`, the rest clone through `migrated`), the
`quader migrate` of `server` and `tls`, the restore targets of `backup` (empty, `StackOptions.Empty`), the tests of `audit` that read what a migration creates (`newMigratedEnv`), and `uploads` with
its own template. The areas with a database of their own and no stack clone it as well (`testenv.MigratedDatabase`): `authz`, `audit`,
`backup` (`newInstall`, `newTwin`), `bastioniface`, `bastionreg`, `blob`, `coordination`, `files`, `identity`, `login`, `proxy`,
`repository`, `virtual`, and the access API of [test/integration/stack](../../test/integration/stack) that `authz`, `audit`, `login`,
`projects` and `upstream` build on.

The suites on the harness: [transfer](../../test/integration/transfer) (the HTTP surface of the files transfer and the
repository operations, with the users and grants of `webenv_test.go`),
[endpoints](../../test/integration/endpoints) (three replicas behind a dispatcher, Valkey
running and stopped, requests on the default and the further endpoints), [api](../../test/integration/api) (the
conventions on a test resource registered through `Extra`, the cluster-wide rate limits, the system operations with a
web replica that enqueues and a worker replica that executes, key rings that differ between replicas),
[apikey](../../test/integration/apikey) (the API-key credential on a test format whose push, delete and relist declare
`Route.APIKey`: the stage, the dispatcher's match, the audit, the request log and the metrics), and
[repository](../../test/integration/repository) (the service, the snapshot, the deletion job on a worker). The
repository suite builds one component next to the replicas, the counting reader of `probe_test.go`, because the number
of transactions a reader starts is visible only on its runner. Suites that need a seam inside a component keep the
component environment of their package on purpose: the storage hooks, the counting and delaying object store, the
recorder that fails and the spool of [files](../../test/integration/files) (`commit_test.go`, `races_test.go`, `scan_test.go`, `transfer_test.go`); that
package also registers a format with a data port of its own, which the composition root refuses to start with because
only the root binds data ports, so a replica cannot run in it; the suites that need one are in `transfer`,
the catalog, routing and recorder of the claims and invalidation tests of `repository`, and the upstream-test operations of
`api`, which serve the management API over an upstream client of their own (`component_test.go`). A new format suite uses
only the harness.

[bastion](../../test/integration/bastion) is the harness with a TLS front of its own in front of the web replica and in-process Bastion replicas next to it (the role started from a
configuration file, the volume or the bucket backend, with or without Valkey); [developer/bastion.md](bastion.md#the-integration-suite-r-bas-048) describes it. It runs in
`make test-integration` (about 90 s).

The OCI registry's suites use the harness as well: [oci](../../test/integration/oci) (the data port against PostgreSQL, the protocol
criteria over `/v2/` on three replicas, the rows of the action map of R-AUTHZ-007 the kit's check 13 does not reach, the registry with Valkey stopped, and the conformance runner behind
the build tag `ociconformance`), [ocilocal](../../test/integration/ocilocal) (tags in pages, referrers, a raw delete with its cascade, the
sweep, the replay and the reinstate), [ociremote](../../test/integration/ociremote) and [ocivirtual](../../test/integration/ocivirtual)
(against the counting stub registry [test/ocistub](../../test/ocistub) in the test process), [registry](../../test/integration/registry)
(the walk through the endpoint's handler, the version check, the catalog, the bound host), [uploads](../../test/integration/uploads) (the
upload sessions against PostgreSQL and S3 on three replicas), and the OCI files of [mirror](../../test/integration/mirror) (`oci_test.go`)
and [identity](../../test/integration/identity) (`registrytoken_test.go`). `make oci-conformance` builds and runs the distribution conformance
suite after `make test-integration` in shard `c`
([oci.md](oci.md#the-protocol-tests-and-the-conformance-suite)).

The Debian format's suites use the harness too: [deblocal](../../test/integration/deblocal) (upload, coordinates, deletion and replay, the index
builder on the real publication port, three replicas, the time rules, the management API's rows of the action map of R-AUTHZ-007, the crafted inputs over HTTP, real `apt-get`
clients in docker, and the delay bound that `make test-performance` enforces), [repokeys](../../test/integration/repokeys) (the signing keys of every format that declares them, with Debian's cases, and the
reindex), [debremote](../../test/integration/debremote) (the remote class against the counting stub archive [test/debstub](../../test/debstub) in the test
process) and [itempublish](../../test/integration/itempublish) (the publication port), and the Debian files of
[mirror](../../test/integration/mirror) (`deb_test.go`), [querybudget](../../test/integration/querybudget) (`deb_test.go`) and
[postgres](../../test/integration/postgres) (`deb_test.go`, `deb_reseal_test.go`) ([deb.md](deb.md#tests)).

The signing identity's suite [signing](../../test/integration/signing) (signatures.md R-SIG-046 to R-SIG-048, R-SIG-055) starts a web replica
and a worker per test with an announce period and a reload interval of a second: the identity of the files loaded at the worker's start,
rotated and refused by writing new files and swapping a link as the kubelet swaps a volume, and the uploaded identity through the API with
a CA of the test ([signatures.md](signatures.md#quader-signs)); the replay of a withdrawn identity is in
[backup](../../test/integration/backup) (`journal_signing_replay_test.go`).

Three things a suite should know. A replica's start is a real start-up: a principal that is named like the local administrator
account (`auth.break_glass.username`, default `admin`) is refused, so name the user otherwise; the account itself exists only with
`QUADER_AUTH_BREAK_GLASS_ENABLED=true` and a password file. The audit table can be made to refuse an insert with
a trigger (`failAudit` in the repository suite), which is how a test shows that a change never exists without its audit
record without a double of the recorder. The scheduler of a real worker enqueues a task's first run on its own, so a
test that triggers a task by hand accepts the `409` that names the scheduled run.

## Failures seen once

A test that failed once on a loaded machine, was green when it ran again, and whose cause is not known. Search this table by the text when a
run is red. A second occurrence takes the row out and is worked on.

| Test | Text to search for | What is known |
|---|---|---|
| the render `repository-npm-upstream-readme` | the README not visible within 15 s; `egress_denied` | 2026-12-18 in CI, as power at 1,024 px: neither the walk's route nor the server answered the lookup of `lodash` for 15 s ([H-4189](../spec/api-and-ui.md#h-4189--why-a-call-a-walk-routes-went-unanswered-and-reached-the-server-is-not-known)) |
| the render `repository-quota-notice` | a timeout on the storage-quota answer (`answerWith`) | 2026-12-15 in the nightly, as admin at 1,024 px: after the walk's second reload the page showed the unchanged answer. The same walk passed at 1,440 px, and four local runs were green |
| the render `package-nuget-widest-row` | `needs 0 px more for one line` | 2026-12-16, as plain, English, 1,440 px, light: the grade "1,145 vulnerabilities · 112 fixable" stood in two lines, short by under a pixel, on a host at full load. A second time is the rounding of the check `cramped` or the column's width under load |
| the render `admin-dashboard` | `GET /api/v1/users/me` answered 503 | 2026-12-16, English, at a load of about 30: the storage overview and the upstream downloads' summary answered 503 too, and the verification mark never showed. Alone on the same tree it passed |
| `TestHASuite_ObjectStoreOutage`, 30 s (set `ha-suite`) | `ECONNRESET`, "socket hang up" of an `npm publish` | 2026-11-06, on a laptop: one of 273 commands, 8 s into the outage, ended with a network error instead of the `503` the test asks for. The edge logged two attempts of that publish and no third |
| `TestEndpointFailover` (area `valkey`) | `the client to meet the replica behind the endpoint` | 2026-12-16, at a load of about 29: not met within 15 s. 13 runs alone and two of the whole area on the same tree passed |
| `TestDrainLoadPooler` (set `drain-load-pooler`) | `R-HA-059: p99 from the first eviction until 2 minutes after the drain is` | 2026-12-15 in the nightly, on a host that was not full: 157 ms against twice 76 ms. The slow seconds came with the eviction and with the end of the four 400 MiB upload probes, when `quader-s3` rose from 1.0 to 2.7 cores. A second time is the upload's commit on a single S3 pod |
| `TestBastion_R_BAS_049_ColdAndWarmCache/volume`, `TestBastion_R_BAS_049_RoutingByPath` | `a path the npm clients filled over HTTP/1.1 reached another replica over HTTP/2 (R-BAS-033)` | 2026-12-17 in CI: the Bastion with two replicas on volumes served a warm `npm ci`, pnpm, Yarn 4 and `dotnet restore` partly from the main installation; the Bastion on a bucket passed in the same run, and the rerun passed |
