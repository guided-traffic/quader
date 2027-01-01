# Task runner for quader. GNU Make 3.81 or later (the version macOS ships).
#
# Every tool and image pin lives in tools/versions.env, which this file includes
# and CI appends to $GITHUB_ENV (E0.2). Go itself is pinned by the `go` line of go.mod;
# sqlc and oapi-codegen by the `tool` directives of go.mod; Node by web/.nvmrc.

SHELL := /bin/bash

include tools/versions.env
# Hand the pins to scripts (deploy/dev/*.sh, test/integration/*.sh).
export $(shell sed -n 's/^\([A-Z0-9_]*\)=.*/\1/p' tools/versions.env)

MODULE      := github.com/guided-traffic/quader
comma       := ,
space       := $(subst ,, )
GOVERSION   := $(shell go env GOVERSION)
GO_MOD_GO   := $(shell awk '$$1=="go"{print $$2}' go.mod)
NODE_VERSION := $(shell tr -d '[:space:]' < web/.nvmrc)
# The binary accepts only vMAJOR.MINOR.PATCH or "dev" as its version: a commit hash would
# never become ready. A v0.* tag on HEAD is the version, with its v, as build.yml sets it (Q-HA-2131); every other checkout is "dev".
VERSION     ?= $(or $(shell git describe --tags --exact-match 2>/dev/null | sed -n '/^v0\./p'),dev)
COMMIT      ?= $(shell git rev-parse --verify -q HEAD 2>/dev/null || echo unknown)
# The build date is the commit's date, as build.yml sets it: the same commit builds the same binary, and an image
# build's cache holds. The docs search's indexer carries no commit and no date, so make docs-search-index embeds the
# manual again only when the manual or a package the indexer builds from changes, not on every commit.
DATE        ?= $(or $(shell TZ=UTC0 git log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ 2>/dev/null),$(shell date -u +%Y-%m-%dT%H:%M:%SZ))
LDFLAGS     := -s -w \
	-X $(MODULE)/internal/buildinfo.version=$(VERSION) \
	-X $(MODULE)/internal/buildinfo.commit=$(COMMIT) \
	-X $(MODULE)/internal/buildinfo.date=$(DATE)

# LOCAL_CORES caps the cores of a local gate: every Go command of a target runs with GOMAXPROCS and -p of that number, and the
# pinned lint with --concurrency of the GOMAXPROCS it runs with. Four builders' gates beside each other took the development machine to a load above 100 on
# 2026-11-23, and tests failed by it. LOCAL_CORES= (empty) lifts the cap, for a single run on an idle machine; the pipeline's
# workflows set it empty, so a job keeps its own settings (docs/developer/build-and-test.md, "The cap of the cores").
# test/integration/run.sh honours the same variable. A GOMAXPROCS or a -p in GOFLAGS that the caller set stays.
LOCAL_CORES ?= 6
ifneq ($(strip $(LOCAL_CORES)),)
GOMAXPROCS ?= $(LOCAL_CORES)
export GOMAXPROCS
ifeq ($(filter -p=%,$(GOFLAGS)),)
export GOFLAGS := $(strip $(GOFLAGS) -p=$(LOCAL_CORES))
endif
endif
# The lint's concurrency follows GOMAXPROCS, the cap's or the caller's (the pipeline sets 8): golangci-lint otherwise takes the
# node's cores and holds that many packages' analyses in memory at once, whatever threads it runs on. On a 32-core node that took
# a small runner's 10 GiB pod to its limit and lost the runner twice on 2026-12-14.
ifneq ($(strip $(GOMAXPROCS)),)
LINT_CONCURRENCY := --concurrency $(GOMAXPROCS)
endif

# The tools' binary names carry their pin and the Go toolchain that built them, so a change
# of either one rebuilds them and a stale binary is never reused.
LINT_BIN       := .bin/golangci-lint-$(GOLANGCI_LINT_VERSION)-$(GOVERSION)
GOIMPORTS_BIN  := .bin/goimports-golangci-lint-$(GOLANGCI_LINT_VERSION)-$(GOVERSION)
GOVULNCHECK_BIN := .bin/govulncheck-$(GOVULNCHECK_VERSION)-$(GOVERSION)
GOCYCLO_BIN    := .bin/gocyclo-$(GOCYCLO_VERSION)-$(GOVERSION)
OASDIFF_BIN    := .bin/oasdiff-$(OASDIFF_VERSION)-$(GOVERSION)
OSV_SCANNER_BIN := .bin/osv-scanner-$(OSV_SCANNER_VERSION)-$(GOVERSION)
# promtool is a release binary, not built by Go, so its name carries the pin only (tools/versions.env).
PROMTOOL_BIN   := .bin/promtool-$(PROMTOOL_VERSION)
PROMTOOL_OS    := $(shell uname -s | tr '[:upper:]' '[:lower:]')
PROMTOOL_ARCH  := $(shell uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')
# Terraform and OpenTofu are release binaries too (tools/versions.env), the CLIs of the Terraform provider's acceptance tests.
TERRAFORM_BIN  := .bin/terraform-$(TERRAFORM_VERSION)
TOFU_BIN       := .bin/tofu-$(TOFU_VERSION)
# oxipng is a release binary too (tools/versions.env); its archive names the platform by its Rust target.
OXIPNG_BIN     := .bin/oxipng-$(OXIPNG_VERSION)
# shellcheck is a release binary too (tools/versions.env); its archive names the platform as darwin|linux and x86_64|aarch64.
SHELLCHECK_BIN := .bin/shellcheck-$(SHELLCHECK_VERSION)
SHELLCHECK_PLATFORM := $(PROMTOOL_OS).$(shell uname -m | sed -e 's/arm64/aarch64/')
OXIPNG_TARGET  := $(shell uname -m | sed -e 's/arm64/aarch64/')-$(if $(filter Darwin,$(shell uname -s)),apple-darwin,unknown-linux-gnu)
# Trivy is the binary of the analyser's image TRIVY_IMAGE (tools/versions.env, R-HA-070): `make trivy` takes it out of that image, so
# the container scan runs the scanner's own analyser. Its directory carries the image's tag and the start of its index digest, so a new
# digest of the same version is taken out again. `make scan-image` runs it.
TRIVY_TAG      := $(lastword $(subst :, ,$(firstword $(subst @, ,$(TRIVY_IMAGE)))))
TRIVY_DIGEST   := $(patsubst sha256:%,%,$(word 2,$(subst @, ,$(TRIVY_IMAGE))))
TRIVY_DIR      := .bin/trivy-$(TRIVY_TAG)-$(shell printf '%.12s' '$(TRIVY_DIGEST)')
TRIVY_BIN      := $(TRIVY_DIR)/trivy

# The tag of every image this checkout builds for the profiles: `dev` in the main checkout, `dev-<worktree>` in a git worktree
# (deploy/dev/dev-tag.sh, QUADER_DEV_TAG overrides), so two checkouts never run each other's image (F-059). Read once, when a
# recipe or a default needs it: a plain `make` of another target runs no git.
DEV_TAG = $(eval DEV_TAG := $(shell deploy/dev/dev-tag.sh))$(DEV_TAG)
IMAGE       ?= guidedtraffic/quader:$(DEV_TAG)
# The image of the working tree with the second UI bundle (make image-marked): the upgrade test across two bundles
# installs it and upgrades to IMAGE (R-HA-020, Q-HA-124).
IMAGE_MARKED ?= guidedtraffic/quader:$(DEV_TAG)-marked
# The public documentation's image of the working tree (make image-docs, R-ARCH-039).
IMAGE_DOCS  ?= guidedtraffic/quader-docs:$(DEV_TAG)
# The Bastion's image of the working tree (make image-bastion, R-BAS-001): what deploy/dev/bastion.sh runs in the chart quader-bastion.
IMAGE_BASTION ?= guidedtraffic/quader-bastion:$(DEV_TAG)
# The docs search's two images of the working tree (make image-docs-search, make docs-search-index, R-AGENT-016): the binary with the
# model's files, and PostgreSQL with the index of the manual.
IMAGE_DOCS_SEARCH ?= guidedtraffic/quader-docs-search:$(DEV_TAG)
IMAGE_DOCS_SEARCH_POSTGRES ?= guidedtraffic/quader-docs-search-postgres:$(DEV_TAG)
UI_BUNDLE_MARK ?=
IMAGE_ARCH  ?= $(shell go env GOARCH)
# Runs one fetch with a wall-clock bound per attempt and three attempts, and names it when the last fails
# (.github/scripts/fetch.sh). The test upstreams' images build on RUNTIME_BASE_IMAGE alone, so a bound of their whole build is a
# bound of that pull: one stalled registry costs minutes, not a leg's limit (2026-11-23).
FETCH := .github/scripts/fetch.sh
# Every image of the end-to-end sets that this repository builds (the e2e driver, the test upstreams, the clients images) carries this
# label, as make image's carry theirs: a build that takes the tag of an earlier one leaves that one untagged, and the prune after
# each build removes the untagged images with the label and nothing else (the Docker VM of the development machine was full on
# 2026-11-12). deploy/dev/e2e.sh and test/e2e/*/build.sh use the same label.
E2E_IMAGE_BUILD_LABEL := quader.build=e2e-image

# The integration stack belongs to the checkout that started it; a worktree uses the main checkout's (the parent of git's common
# directory), as test/integration/locked.sh does. INSTANCE picks one of the instances that run side by side (1 to 9,
# test/integration/instance.sh): instance 1 is .dev/integration, the pipeline's, instance n .dev/integration-<n>. It defaults to
# QUADER_TEST_INSTANCE, which every env file carries and locked.sh and run.sh export for the instance they took, and then to 1.
INSTANCE ?= $(or $(QUADER_TEST_INSTANCE),1)
INTEGRATION_ENV := $(abspath $(dir $(abspath $(shell git rev-parse --git-common-dir 2>/dev/null || echo .git))))/.dev/integration$(if $(filter-out 1,$(INSTANCE)),-$(INSTANCE))/env
COVERAGE_DIR := .out/coverage
# With -coverpkg=./... go test writes every block once per test binary (the unit tier: once per binary that links its package,
# test/coverage/exec.sh); covermerge leaves one line per block (the unit profile: 0.6 GB to 18 MB in 1 s,
# docs/developer/releasing.md#coverage), and with -pods it adds the blocks the integration binaries wrote in binary form. It runs where
# the profile is made, also after a failed run.
COVERMERGE  := go run ./internal/tools/covermerge

# Cyclomatic complexity: no function of the module's own code above CYCLO_THRESHOLD. Tests and
# the generated code (sqlc in internal/meta/postgres/q, oapi-codegen in internal/api/v1/gen) are
# not the team's to simplify. The threshold is a ratchet, as in cogpit: it is the complexity of the
# most complex function today (config's validateEndpoints, 33), and a change that simplifies that
# function lowers it to the new maximum in the same commit. The 15 of valkey-operator is the goal:
# 40 functions are above it today (docs/developer/releasing.md, Cyclomatic complexity).
CYCLO_THRESHOLD ?= 33
CYCLO_IGNORE := _test\.go|/q/|/gen/|node_modules

# Go packages of the module. npm packages in web/node_modules and root node_modules can ship Go
# files; the `ignore` directive in go.mod keeps them out of `./...`.
PKGS        = ./...

.DEFAULT_GOAL := help

.PHONY: help
help: ## List the targets
	@awk 'BEGIN{FS=":.*## "} /^[a-zA-Z0-9_.-]+:.*## /{printf "  %-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

##@ Build

.PHONY: build
build: ## Build the static binaries bin/quader and bin/quader-bastion (CGO_ENABLED=0, -trimpath, version via ldflags)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/quader ./cmd/quader
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/quader-bastion ./cmd/quader-bastion

.PHONY: web-ci
web-ci: ## npm ci in web/ (Node from web/.nvmrc; fails when package.json and the lockfile disagree); a worktree without packages clones the main checkout's when both files are equal; UI_NO_INSTALL=1 forbids the install (deploy/ui-dev/web-packages.sh)
	deploy/ui-dev/web-packages.sh --ci

# The README's banners (docs/images/banner-{light,dark}.{svg,png} at the top, banner-bastion-* at the Bastion's section):
# web/scripts/readme-banner.mjs draws them from the marks of web/public/brand and outlines of Inter, renders the PNGs in
# Playwright's Chromium, then oxipng recompresses them losslessly (never --alpha, its one lossy option). After web-ci and
# `npx playwright install chromium`.
.PHONY: readme-banner
readme-banner: $(OXIPNG_BIN) ## Draw the README's banners into docs/images and optimise their PNGs losslessly
	cd web && node scripts/readme-banner.mjs
	$(OXIPNG_BIN) -q -o max --zopfli --strip safe -- docs/images/banner-light.png docs/images/banner-dark.png \
	  docs/images/banner-bastion-light.png docs/images/banner-bastion-dark.png

# The release archive of oxipng at its pin, verified against the SHA-256 of the platform in tools/versions.env.
$(OXIPNG_BIN):
	@mkdir -p .bin
	@set -euo pipefail; \
	  want="$$(printenv "OXIPNG_SHA256_$$(echo '$(PROMTOOL_OS)_$(PROMTOOL_ARCH)' | tr '[:lower:]' '[:upper:]')" || true)"; \
	  if [ -z "$$want" ]; then echo "oxipng: tools/versions.env has no digest for $(PROMTOOL_OS)/$(PROMTOOL_ARCH)"; exit 1; fi; \
	  tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	  name="oxipng-$(OXIPNG_VERSION:v%=%)-$(OXIPNG_TARGET)"; \
	  tools/github-download.sh "https://github.com/shssoichiro/oxipng/releases/download/$(OXIPNG_VERSION)/$$name.tar.gz" "$$tmp/oxipng.tar.gz"; \
	  if command -v sha256sum >/dev/null; then got="$$(sha256sum "$$tmp/oxipng.tar.gz" | awk '{print $$1}')"; \
	  else got="$$(shasum -a 256 "$$tmp/oxipng.tar.gz" | awk '{print $$1}')"; fi; \
	  if [ "$$got" != "$$want" ]; then echo "oxipng: $$name.tar.gz has SHA-256 $$got, tools/versions.env pins $$want"; exit 1; fi; \
	  tar -xzf "$$tmp/oxipng.tar.gz" -C "$$tmp" --strip-components=1 "$$name/oxipng"; \
	  mv "$$tmp/oxipng" $@

# The release archive of shellcheck at its pin, verified against the SHA-256 of the platform in tools/versions.env. The archive stays
# beside the binary in .bin; the binary is written under a second name and moved, so a cut download never stands as the tool.
$(SHELLCHECK_BIN):
	@mkdir -p .bin
	@set -euo pipefail; \
	  want="$$(printenv "SHELLCHECK_SHA256_$$(echo '$(PROMTOOL_OS)_$(PROMTOOL_ARCH)' | tr '[:lower:]' '[:upper:]')" || true)"; \
	  if [ -z "$$want" ]; then echo "shellcheck: tools/versions.env has no digest for $(PROMTOOL_OS)/$(PROMTOOL_ARCH)"; exit 1; fi; \
	  name="shellcheck-$(SHELLCHECK_VERSION).$(SHELLCHECK_PLATFORM).tar.gz"; \
	  tools/github-download.sh "https://github.com/koalaman/shellcheck/releases/download/$(SHELLCHECK_VERSION)/$$name" "$@.tar.gz"; \
	  if command -v sha256sum >/dev/null; then got="$$(sha256sum "$@.tar.gz" | awk '{print $$1}')"; \
	  else got="$$(shasum -a 256 "$@.tar.gz" | awk '{print $$1}')"; fi; \
	  if [ "$$got" != "$$want" ]; then echo "shellcheck: $$name has SHA-256 $$got, tools/versions.env pins $$want"; exit 1; fi; \
	  tar -xzOf "$@.tar.gz" "shellcheck-$(SHELLCHECK_VERSION)/shellcheck" > "$@.new"; \
	  chmod 0755 "$@.new"; \
	  mv "$@.new" $@

# A script with neither a shebang nor a `# shellcheck shell=` directive is checked as POSIX sh: the Terraform provider's import
# examples (terraform/provider/examples/**/import.sh), which tfplugindocs copies verbatim into the provider's documentation. shellcheck's
# `shell=` of .shellcheckrc would override every shebang and directive, so the dialect is given to those files alone.
.PHONY: shellcheck
shellcheck: $(SHELLCHECK_BIN) ## shellcheck (pinned, never the copy on PATH) over every committed *.sh, with .shellcheckrc (CI: workflows)
	@set -euo pipefail; with=(); without=(); \
	  while IFS= read -r -d '' f; do \
	    if [ "$$(head -c 2 "$$f")" = '#!' ] || grep -q '^# shellcheck shell=' "$$f"; then with+=("$$f"); else without+=("$$f"); fi; \
	  done < <(git ls-files -z '*.sh'); \
	  echo "shellcheck $(SHELLCHECK_VERSION): $${#with[@]} scripts, $${#without[@]} without a shebang or a shell directive as sh"; \
	  status=0; \
	  jobs="$$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)"; \
	  printf '%s\0' "$${with[@]}" | xargs -0 -n 8 -P "$$jobs" $(SHELLCHECK_BIN) || status=1; \
	  if [ "$${#without[@]}" -gt 0 ]; then $(SHELLCHECK_BIN) --shell=sh "$${without[@]}" || status=1; fi; \
	  exit "$$status"

.PHONY: actionlint
actionlint: $(SHELLCHECK_BIN) ## actionlint (ACTIONLINT_VERSION, on PATH: go install at the pin) over .github/workflows, with the pinned shellcheck over their run scripts (CI: workflows)
	@v="$$(actionlint -version | head -1)"; [ "v$${v#v}" = "$(ACTIONLINT_VERSION)" ] || { echo "actionlint on PATH is $$v, tools/versions.env pins $(ACTIONLINT_VERSION)"; exit 1; }
	actionlint -shellcheck=$(SHELLCHECK_BIN)

.PHONY: web-lint
web-lint: ## ESLint, the type checks of web/e2e (the renders' answers against the API's schemas) and of the unit tests and component states, and the R-UI-046 rules in web/, with the renders' rules of typed answers and of walks without English words (after web-ci)
	cd web && npm run lint

.PHONY: web-test
web-test: ## Angular unit tests, the R-UI-046 lint-rule tests and the tests of the render selection, the renders' egress check, the count of Vitest's workers, the report of a crashed build, the check of an install and the report of the advisories in web/ (after web-ci; the workers follow the run's memory, WEB_TEST_MEMORY where a container cannot see it); .out/test-web.xml and .out/test-web-lint.xml (JUnit) for the coverage generator
	cd web && npm test && npm run test:lint

.PHONY: web-i18n
web-i18n: ## Extract the translation source into web/src/locale/messages.xlf and bring messages.de.xlf to its units and location notes (after web-ci; the last step of a UI change)
	cd web && node scripts/i18n-check.mjs --write

.PHONY: web-i18n-check
web-i18n-check: ## Fail when the translation source differs from a fresh extraction, the German file has a missing, stale or moved unit, or gives a glossary term a second word (after web-ci; CI: web)
	cd web && node scripts/i18n-check.mjs

.PHONY: web-embed
web-embed: ## Build the two Angular applications and embed them into internal/webui/dist and internal/bastion/gui/dist (after web-ci)
	cd web && npm run build:embed

# The tests that need the built UI (R-UI-001, R-BAS-116): skipped on the placeholder elsewhere, a failure here. Their go test -json
# stream is the report the coverage generator reads of them (artifact test-web).
.PHONY: web-embed-test
web-embed-test: ## The notices of the embedded build of both applications (after web-embed; CI: web); .out/test-web-embed.json for the coverage generator
	@mkdir -p .out
	@set -o pipefail; QUADER_UI_BUILT=1 go test -count=1 -json -run 'TestR_UI_001_ThirdPartyNotices|TestR_BAS_116_TheEmbeddedBundleCarriesItsNotices' \
	  ./internal/webui/ ./internal/bastion/gui/ | tee .out/test-web-embed.json | $(TESTLOG)

# npm audit exits 1 on any finding, and with an error object as its answer when the registry cannot be read: the script reads both, and
# neither fails the target.
.PHONY: web-audit
web-audit: ## What the npm registry's advisories say of web/package-lock.json, those of packages a browser gets first (after web-embed, whose notices name them; asks the registry; CI: web, gates nothing; web/scripts/audit-report.mjs)
	cd web && { npm audit --json || true; } | node scripts/audit-report.mjs

.PHONY: web
web: web-ci web-embed ## web-ci, then web-embed (what a local build of the UI needs)

# UI development profile (docs/developer/web-ui.md#local-ui-development): its own containers, volumes and
# ports, so it runs next to the integration stack and the kind cluster without touching either. UI_INSTANCE=2..8 picks another
# instance beside instance 1, one per builder (deploy/ui-dev/instance.sh); a worktree claims a free one when it names none.
.PHONY: ui-dev-up
ui-dev-up: ## PostgreSQL, Valkey and SeaweedFS (TLS) for UI work; writes .dev/ui-dev (deploy/ui-dev/up.sh)
	deploy/ui-dev/up.sh

.PHONY: ui-dev-backend
ui-dev-backend: ## Write .dev/ui-dev/quader.yaml again, build quader, migrate, run one replica of role all on https://127.0.0.1:19080 in the foreground (deploy/ui-dev/serve.sh)
	deploy/ui-dev/serve.sh

.PHONY: ui-dev-web
ui-dev-web: ## Angular dev server with hot reload on https://localhost:4200/ui/, everything else proxied to ui-dev-backend (after web-ci; deploy/ui-dev/web.sh)
	deploy/ui-dev/web.sh

.PHONY: ui-dev-bastion
ui-dev-bastion: ## The profile's Bastion beside ui-dev-backend: registered as ui-dev with its web interface and docs on, on https://localhost:19091/ui/ in instance 1, in the foreground (UI_BASTION_BUILD=0 keeps the last build; deploy/ui-dev/bastion.sh)
	deploy/ui-dev/bastion.sh

.PHONY: ui-dev-down
ui-dev-down: ## Stop the UI development services; PURGE=1 also removes their data and .dev/ui-dev (deploy/ui-dev/down.sh)
	deploy/ui-dev/down.sh $(if $(PURGE),--purge)

# Hard rule 11 of docs/projektplan/rules.md: a UI change is rendered and looked at before it lands. Test and Release runs the same
# targets on every push (Q-ARCH-510): ui-layout-test and ui-states in the job ui-layout-fixtures, ui-renders SHARD=i/n in each leg of
# the job ui-layout (Q-ARCH-1071).
.PHONY: ui-layout-test
ui-layout-test: ## The layout checks of the renders on fixture pages in Chromium, Firefox and WebKit: no stack, seconds (after web-ci and `npx playwright install chromium firefox webkit`; web/e2e/playwright.layout.config.ts)
	cd web && npx --no playwright test -c e2e/playwright.layout.config.ts

.PHONY: ui-states
ui-states: ## Every dialog, its failure and its validation, the confirm shapes, the token's secret and tooltips at the edge, measured by the layout checks in headless Chromium at 390 and 1440 px, in English and in German: no stack, about 1.5 minutes (after web-ci and `npx playwright install chromium`; UI_STATES_PICTURES=1 writes .out/ui-states and .out/ui-states/de; docs/developer/web-ui.md#dialog-states)
	cd web && npx --no ng run web:states --no-watch
	cd web && npx --no ng run web:states:de --no-watch

.PHONY: ui-renders
ui-renders: ## Render every screen as every kind of user, light and dark, at 1440, 1024 and 390 px into .out/ui-renders (after web-ci; GREP=<regex> limits the screens; SHARD=i/n renders the i-th of n parts, as a leg of CI does; deploy/ui-dev/renders.sh)
	$(if $(SHARD),UI_RENDERS_SHARD='$(SHARD)') deploy/ui-dev/renders.sh $(if $(GREP),--grep '$(GREP)')

.PHONY: ui-renders-parts-check
ui-renders-parts-check: ## The parts of ui-renders SHARD=i/n hold every screen of the whole pass exactly once, from Playwright's lists: seconds, nothing rendered, no stack (after web-ci; PARTS=n, default 6; deploy/ui-dev/renders-parts-check.sh)
	deploy/ui-dev/renders-parts-check.sh $(PARTS)

# The documentation's illustrations (R-UI-276, docs/developer/manual.md#illustrations): drawn and taken locally, committed under
# docs/manual; the docs test holds them to their pages, and the renders of ui-layout find a stale screenshot.
.PHONY: docs-diagrams
docs-diagrams: ## Draw every Mermaid block of docs/manual into docs/manual/_diagrams in the pinned Chromium and mermaid, its colours the site's tokens: seconds, no stack (after web-ci; web/scripts/docs-diagrams.mjs)
	cd web && node scripts/docs-diagrams.mjs

# The pictures are lossless WebP, encoded by the libwebp Playwright carries (Q-UI-2548, web/e2e/renders/webp.ts): no tool to fetch, the
# same bytes for the same pixels on macOS and Linux.
.PHONY: docs-shots
docs-shots: ## Take the documentation's screenshots from the render seed into docs/manual/shots, light, dark (lossless WebP) and the fingerprint, at 1024 px (after web-ci; GREP=<id> limits them; web/e2e/renders/docs-shots.ts, deploy/ui-dev/renders.sh)
	UI_DOCS_SHOTS=1 deploy/ui-dev/renders.sh $(if $(GREP),--grep '$(GREP)')

# The release image builds the Angular bundle itself (Containerfile, stage web); no Node.js is
# needed on the host. The build arguments read the same pins as the rest of the repository.
# Every image make image builds carries this label (the release pipeline, build.yml, builds without it). A build that takes the
# tag of an earlier one leaves that one untagged; the prune after the build removes the untagged images that carry the label and
# no other image of the machine, and none a container still uses. A prune that fails is reported and does not fail the build.
IMAGE_BUILD_LABEL := quader.build=make-image

# The Go workers of an image build follow the cap of a local gate (LOCAL_CORES); without a cap the Containerfile's default holds.
IMAGE_GO_WORKERS := $(if $(strip $(LOCAL_CORES)),--build-arg GO_BUILD_WORKERS=$(strip $(LOCAL_CORES)))

# GO_TAGS are the build tags of the binary make image builds (the Containerfile's GO_TAGS), carried as the image's label quader.go-tags:
# none by default, as in the release image. make image-e2e builds the image of the end-to-end legs with e2etestkeys, whose database task
# trusts the tests' keys in place of ClamAV's (internal/malware/database/keys_e2etestkeys.go, docs/developer/e2e.md). build.yml and
# make build never set it.
GO_TAGS ?=

.PHONY: image
image: ## Build the release image (IMAGE, VERSION, IMAGE_ARCH) for linux/IMAGE_ARCH with the Containerfile, loaded into the local Docker; removes the untagged images earlier builds of this target left
	docker buildx build --load --platform linux/$(IMAGE_ARCH) \
		--build-arg NODE_BUILD_IMAGE=$(NODE_BUILD_IMAGE) \
		--build-arg GO_BUILD_IMAGE=$(GO_BUILD_IMAGE) $(IMAGE_GO_WORKERS) \
		--build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		--build-arg UI_BUNDLE_MARK=$(UI_BUNDLE_MARK) \
		--build-arg GO_TAGS=$(GO_TAGS) \
		--label quader.go-tags=$(GO_TAGS) \
		--label $(IMAGE_BUILD_LABEL) \
		-f Containerfile -t $(IMAGE) .
	-docker image prune --force --filter dangling=true --filter label=$(IMAGE_BUILD_LABEL)

.PHONY: image-docs
image-docs: ## Build the public documentation's image (IMAGE_DOCS, VERSION, IMAGE_ARCH) with the Containerfile's target docs, loaded into the local Docker (R-ARCH-039)
	docker buildx build --load --platform linux/$(IMAGE_ARCH) --target docs \
		--build-arg NODE_BUILD_IMAGE=$(NODE_BUILD_IMAGE) \
		--build-arg GO_BUILD_IMAGE=$(GO_BUILD_IMAGE) $(IMAGE_GO_WORKERS) \
		--build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		--label $(IMAGE_BUILD_LABEL) \
		-f Containerfile -t $(IMAGE_DOCS) .
	-docker image prune --force --filter dangling=true --filter label=$(IMAGE_BUILD_LABEL)

.PHONY: image-bastion
image-bastion: ## Build the Bastion's image (IMAGE_BASTION, VERSION, IMAGE_ARCH) with the Containerfile's target bastion, loaded into the local Docker (R-BAS-001); the e2e Bastions of deploy/dev/bastion.sh run it
	docker buildx build --load --platform linux/$(IMAGE_ARCH) --target bastion \
		--build-arg NODE_BUILD_IMAGE=$(NODE_BUILD_IMAGE) \
		--build-arg GO_BUILD_IMAGE=$(GO_BUILD_IMAGE) $(IMAGE_GO_WORKERS) \
		--build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		--label $(IMAGE_BUILD_LABEL) \
		-f Containerfile -t $(IMAGE_BASTION) .
	-docker image prune --force --filter dangling=true --filter label=$(IMAGE_BUILD_LABEL)

.PHONY: image-docs-search
image-docs-search: ## Build the docs search's image (IMAGE_DOCS_SEARCH, VERSION, IMAGE_ARCH) with the Containerfile's target docs-search: quader-docs-search and the pinned model's files, downloaded and checked once (R-AGENT-017)
	docker buildx build --load --platform linux/$(IMAGE_ARCH) --target docs-search \
		--build-arg NODE_BUILD_IMAGE=$(NODE_BUILD_IMAGE) \
		--build-arg GO_BUILD_IMAGE=$(GO_BUILD_IMAGE) $(IMAGE_GO_WORKERS) \
		--build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		--label $(IMAGE_BUILD_LABEL) \
		-f Containerfile -t $(IMAGE_DOCS_SEARCH) .
	-docker image prune --force --filter dangling=true --filter label=$(IMAGE_BUILD_LABEL)

.PHONY: image-docs-search-program
image-docs-search-program: ## Build the docs search's image without its model as the release's gate scans it (IMAGE_DOCS_SEARCH, VERSION, IMAGE_ARCH) with the Containerfile's target docs-search-program: nothing is downloaded but the bases and the Go modules
	docker buildx build --load --platform linux/$(IMAGE_ARCH) --target docs-search-program \
		--build-arg NODE_BUILD_IMAGE=$(NODE_BUILD_IMAGE) \
		--build-arg GO_BUILD_IMAGE=$(GO_BUILD_IMAGE) $(IMAGE_GO_WORKERS) \
		--build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		--label $(IMAGE_BUILD_LABEL) \
		-f Containerfile -t $(IMAGE_DOCS_SEARCH) .
	-docker image prune --force --filter dangling=true --filter label=$(IMAGE_BUILD_LABEL)

.PHONY: docs-search-check
docs-search-check: ## The nightly's check of the index build on this machine's platform (the job docs-search-index of the nightly, R-AGENT-016): the Containerfile's target docs-search-eval builds the index as docs-search-index does, checks the model's card and fails when the product's ranking of the measurement's questions falls below the hit@5 floors (Q-AGENT-26); nothing is kept but the build cache
	docker buildx build --platform linux/$(IMAGE_ARCH) --target docs-search-eval --progress=plain --output type=cacheonly \
		--build-arg NODE_BUILD_IMAGE=$(NODE_BUILD_IMAGE) \
		--build-arg GO_BUILD_IMAGE=$(GO_BUILD_IMAGE) $(IMAGE_GO_WORKERS) \
		--build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) \
		--build-arg DOCS_SEARCH_POSTGRES_IMAGE=$(DOCS_SEARCH_POSTGRES_IMAGE) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		-f Containerfile .

.PHONY: docs-search-index
docs-search-index: ## Build the index of the manual as the release does: the Containerfile's target docs-search-postgres (IMAGE_DOCS_SEARCH_POSTGRES, VERSION, IMAGE_ARCH) embeds the whole manual with the real model on this machine (about 45 CPU-minutes in Docker on an M1 Ultra) after the model card's check, and loads PostgreSQL with the index (R-AGENT-016)
	docker buildx build --load --platform linux/$(IMAGE_ARCH) --target docs-search-postgres --progress=plain \
		--build-arg NODE_BUILD_IMAGE=$(NODE_BUILD_IMAGE) \
		--build-arg GO_BUILD_IMAGE=$(GO_BUILD_IMAGE) $(IMAGE_GO_WORKERS) \
		--build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) \
		--build-arg DOCS_SEARCH_POSTGRES_IMAGE=$(DOCS_SEARCH_POSTGRES_IMAGE) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		--label $(IMAGE_BUILD_LABEL) \
		-f Containerfile -t $(IMAGE_DOCS_SEARCH_POSTGRES) .
	-docker image prune --force --filter dangling=true --filter label=$(IMAGE_BUILD_LABEL)

.PHONY: image-e2e
image-e2e: ## Build the image of the end-to-end legs (IMAGE): make image with GO_TAGS=e2etestkeys, so the vuln profile's database signed with the tests' keys is taken; never pushed or released
	$(MAKE) image GO_TAGS=e2etestkeys

.PHONY: image-marked
image-marked: ## Build IMAGE_MARKED: make image-e2e with the second UI bundle (UI_BUNDLE_MARK=1), the same code under other hashed names, for the upgrade test across two bundles
	$(MAKE) image IMAGE=$(IMAGE_MARKED) UI_BUNDLE_MARK=1 GO_TAGS=e2etestkeys

##@ Code generation

# What the web workspace's generators write (web/scripts/generate.mjs). Without web/node_modules, generate and generate-check leave
# them and the translation files out and say so, so a Go-only checkout needs no npm ci: the CI job generate has no Node.js, and
# the job web, which has, runs web-generate-check and web-i18n-check.
WEB_GENERATED := web/src/app/api/generated web/public/brand web/public/favicon.svg web/public/favicon.ico web/src/bastion/public \
	web/src/app/shared/brand/mark-geometry.ts internal/statusbadge/drawing.json docs/images/banner-light.svg docs/images/banner-dark.svg \
	docs/images/banner-bastion-light.svg docs/images/banner-bastion-dark.svg

# The go:generate directives that write Go source other directives compile: sqlc (internal/meta/postgres/q), the copy of the API
# description internal/api/v1 embeds, and oapi-codegen (internal/api/v1/gen, internal/tfprovider/gen). They run first and read
# nothing generated; the rest run after them, because their `go run` compiles these packages. In the import-path order of a
# single `go generate ./...`, the tool of internal/bastion/settings would compile a query sqlc has not written yet.
GENERATE_SOURCES = ./internal/meta/postgres ./internal/api/v1 ./internal/api/v1/gen ./internal/tfprovider/gen

.PHONY: generate
generate: ## Run every go:generate directive (sqlc and oapi-codegen first, then config schemas and the Bastion chart files derived from them, the documentation's generated reference with the formats' pages and typed page list, the Terraform provider's documentation), then web-generate when web/node_modules is installed
	go generate $(GENERATE_SOURCES)
	go generate $$(go list $(PKGS) | grep -v -x -F $(foreach p,$(GENERATE_SOURCES),-e $(MODULE)/$(p:./%=%)))
	@if [ -d web/node_modules ]; then $(MAKE) --no-print-directory web-generate; \
	  else echo "generate: web/node_modules is not installed, so the web's generated files are not written: run make web-ci, then make generate"; fi

.PHONY: web-generate
web-generate: ## The web workspace's generators: the API's TypeScript types, the brand files, the status badges' outlines, the README banners' SVGs (after web-ci; web/scripts/generate.mjs)
	cd web && node scripts/generate.mjs

.PHONY: web-generate-check
web-generate-check: web-generate ## web-generate, then fail when its files differ from the committed ones (after web-ci; CI: web)
	git diff --exit-code -- $(WEB_GENERATED)
	@untracked="$$(git ls-files --others --exclude-standard -- $(WEB_GENERATED))"; \
	  if [ -n "$$untracked" ]; then echo "generated files are not committed:"; echo "$$untracked"; exit 1; fi

.PHONY: shipped-anchors
shipped-anchors: ## Refresh the release's snapshot of the public Sigstore TUF repository (trusted_root.json, npm's keys, the TUF metadata) into internal/signatures/shipped/data (R-SIG-017; needs the network; commit the result)
	go run ./internal/tools/shippedanchors -out internal/signatures/shipped/data

.PHONY: generate-check
generate-check: generate ## Generate, then fail when the tree differs from the committed files; with web/node_modules also the translation files (web-i18n-check) (CI: generate, the web's part in web)
	git diff --exit-code
	@untracked="$$( { git ls-files --others --exclude-standard | grep -E '(^|/)(gen|q)/|schema\.json$$|chart-managed-keys\.yaml$$|^docs/manual/reference/|^docs/developer/format-capabilities\.md$$|^terraform/provider/docs/'; \
	  git ls-files --others --exclude-standard -- $(WEB_GENERATED); } || true)"; \
	  if [ -n "$$untracked" ]; then echo "generated files are not committed:"; echo "$$untracked"; exit 1; fi
	@if [ -d web/node_modules ]; then $(MAKE) --no-print-directory web-i18n-check; \
	  else echo "generate-check: web/node_modules is not installed, so the web's generated files and translation files were not checked: run make web-ci, then make generate-check (CI: the job web checks them)"; fi

##@ Quality

$(LINT_BIN):
	@mkdir -p .bin
	@tmp="$$(mktemp -d)"; \
	  GOBIN="$$tmp" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) && \
	  mv "$$tmp/golangci-lint" $@ && rmdir "$$tmp"

# goimports runs as its own command and not as golangci-lint's formatter: golangci-lint v2.15 calls imports.Process without options
# for every file, and x/tools builds a new process environment for each call. Measured on 2026-12-12 over the module's 6,392 files:
# the formatter took 553 s of CPU (57 s user, 496 s system, the environments), the command 42 s, both with no finding. The command is
# built at the golang.org/x/tools version the pinned golangci-lint was built with, read from its binary, so the machine has one
# goimports whichever runs it. It checks every Go file git knows or would add, but the paths .golangci.yml excludes and the files
# that carry Go's marker of generated code, as golangci-lint's formatter did.
$(GOIMPORTS_BIN): $(LINT_BIN)
	@v="$$(go version -m $(LINT_BIN) | awk '$$1=="dep" && $$2=="golang.org/x/tools" {print $$3}')"; \
	  if [ -z "$$v" ]; then echo "goimports: $(LINT_BIN) names no golang.org/x/tools"; exit 1; fi; \
	  tmp="$$(mktemp -d)"; \
	  GOBIN="$$tmp" go install golang.org/x/tools/cmd/goimports@$$v && \
	  mv "$$tmp/goimports" $@ && rmdir "$$tmp"
GOIMPORTS_LOCAL = $(shell go list -m)
GOIMPORTS_FILES = git ls-files -z --cached --others --exclude-standard -- '*.go' ':!:web/node_modules/**' \
  ':!:internal/archtest/testdata/**' ':!:third_party/**' | xargs -0 grep -L --null -E '^// Code generated .* DO NOT EDIT\.$$'
GOIMPORTS_RUN = $(GOIMPORTS_FILES) | xargs -0 -n 100 -P $(or $(LOCAL_CORES),8) $(GOIMPORTS_BIN) -local $(GOIMPORTS_LOCAL)

$(GOVULNCHECK_BIN):
	@mkdir -p .bin
	@tmp="$$(mktemp -d)"; \
	  GOBIN="$$tmp" go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) && \
	  mv "$$tmp/govulncheck" $@ && rmdir "$$tmp"

$(GOCYCLO_BIN):
	@mkdir -p .bin
	@tmp="$$(mktemp -d)"; \
	  GOBIN="$$tmp" go install github.com/fzipp/gocyclo/cmd/gocyclo@$(GOCYCLO_VERSION) && \
	  mv "$$tmp/gocyclo" $@ && rmdir "$$tmp"

# The one time limit of golangci-lint (make lint, make gosec); .golangci.yml sets none, and golangci-lint v2 has none by default.
# On the CI runner make lint took 2.2 to 2.6 minutes (Test and Release 45113997417 to 45133371730); on a development machine at
# a load of 70 it passed the former limit of ten minutes. 20 minutes stays below the 25 of the lint job, so a run that hangs there
# ends with golangci-lint's own message and not the runner's.
LINT_TIMEOUT ?= 20m
# golangci-lint holds a lock in the system's temporary directory. Without --allow-serial-runners a second run on the machine (another
# worktree, make gosec beside make lint) ended at once with "parallel golangci-lint is running"; with it, the second waits for the
# first, so the machine runs one lint at a time (the lock stays: four builders' gates at once took it above a load of 100). LINT_WAIT
# says that it waits. It asks for a process whose command line begins with the pinned binary under .bin, as make starts it: a pattern
# anywhere in the line also matched shells whose command text mentions such a run (a recipe, an agent's command) and said "another
# golangci-lint runs" while none linted.
# LINT_CACHE is the checkout's own cache of golangci-lint, keyed by its path and gone with it: a run in one worktree reported a finding
# in a file of another worktree (W36-P8, 2026-11-27) and a rerun with a cache of its own did not; golangci-lint's default cache is one
# directory for every checkout of the machine (docs/developer/build-and-test.md, "The lint's cache").
LINT_CACHE ?= $(CURDIR)/.out/golangci-lint-cache
# LINT_MEMLIMIT is the soft memory limit of golangci-lint (GOMEMLIMIT): its live heap stays near 4 GB, but at Go's default GOGC its
# heap grows to twice that before a collection, 10.5 GB resident on 2026-12-14, which held a small runner's pod at its 10 GiB limit
# until the job ran out of time. With 7 GiB it stays at 7.5 GB resident for a fifth more time (38 s against 48 s on the same misses).
LINT_MEMLIMIT ?= 7GiB
LINT_ENV = GOLANGCI_LINT_CACHE=$(LINT_CACHE) GOMEMLIMIT=$(LINT_MEMLIMIT)
# LINT_SEED is the warm cache a checkout's own cache starts from when it has none yet: the main checkout's, which make lint-seed
# refreshes from a checkout whose lint has just passed. The start is a clone (cp -c on APFS, a copy elsewhere), so a new worktree's
# first lint analyses only the packages whose content the seed has not seen, where it used to analyse all of them (a cold run took
# 9 min 12 s, a warm one 3.6 s; four builders' cold runs held the machine's one lint lock for up to 47 minutes on 2026-12-12). The
# cache stays the checkout's own after the start, so W36-P8's answer holds. In the main checkout and in CI the seed is the cache
# itself, and nothing is cloned; CI's lint job restores that cache from the Actions cache (Q-ARCH-1271).
LINT_SEED ?= $(patsubst %/.git,%,$(shell git rev-parse --path-format=absolute --git-common-dir 2>/dev/null))/.out/golangci-lint-cache
LINT_SEED_STEP = if [ ! -d "$(LINT_CACHE)" ] && [ -d "$(LINT_SEED)" ] && [ "$(LINT_SEED)" != "$(LINT_CACHE)" ]; then \
  echo "make: the lint's cache starts as a clone of $(LINT_SEED)"; mkdir -p "$(dir $(LINT_CACHE))" && \
  { cp -cR "$(LINT_SEED)" "$(LINT_CACHE)" 2>/dev/null || { rm -rf "$(LINT_CACHE)"; cp -R "$(LINT_SEED)" "$(LINT_CACHE)"; }; }; fi
LINT_FLAGS = --timeout $(LINT_TIMEOUT) --allow-serial-runners $(LINT_CONCURRENCY)
LINT_WAIT = if pgrep -f '^([^ ]*/)?\.bin/golangci-lint-[^ ]* run( |$$)' >/dev/null 2>&1; then \
  echo "make: another golangci-lint runs on this machine; this one waits for the lock while that run holds it"; fi

.PHONY: lint
# golangci-lint's run reads the packages of the root module with the default build tags; its fmt, which make fmt runs, writes every Go
# file under the path, the module of the Grype analyser (cmd/quader-grype, in the shipped image) and the files of other build tags
# (hack/'s measurements) too. So make lint runs the linters over that module as well and checks with fmt --diff what make fmt would
# write: the two read the same files, and a make fmt changes nothing after a make lint passed.
lint: $(LINT_BIN) $(GOIMPORTS_BIN) ## goimports, golangci-lint (pinned, rebuilt when the pin or the Go toolchain changes; gosec among its linters; LINT_TIMEOUT, waits for another run; a new worktree's cache starts from LINT_SEED) and go vet
	@out="$$($(GOIMPORTS_RUN) -l)" || { echo "goimports failed"; exit 1; }; \
	  if [ -n "$$out" ]; then echo "goimports -local $(GOIMPORTS_LOCAL) would change these files (make fmt rewrites them):"; echo "$$out"; exit 1; fi
	@$(LINT_SEED_STEP)
	@$(LINT_WAIT)
	$(LINT_ENV) $(LINT_BIN) run $(LINT_FLAGS) ./...
	cd cmd/quader-grype && $(LINT_ENV) $(abspath $(LINT_BIN)) run $(LINT_FLAGS) --config $(abspath .golangci.yml) ./...
	$(LINT_BIN) fmt --diff ./...
	go vet $(PKGS)

# The swap takes a lock directory, so two checkouts that refresh at once leave one seed and not one inside the other.
.PHONY: lint-seed
lint-seed: ## Make this checkout's lint cache the seed a new worktree's first lint starts from (LINT_SEED; run after a lint passed)
	@if [ ! -d "$(LINT_CACHE)" ] || [ "$(LINT_SEED)" = "$(LINT_CACHE)" ]; then echo "lint-seed: nothing to do (no cache here, or this is the seed)"; exit 0; fi; \
	  mkdir -p "$(dir $(LINT_SEED))"; \
	  if ! mkdir "$(LINT_SEED).lock" 2>/dev/null; then echo "lint-seed: another checkout refreshes the seed"; exit 0; fi; \
	  trap 'rm -rf "$(LINT_SEED).new"; rmdir "$(LINT_SEED).lock"' EXIT; \
	  rm -rf "$(LINT_SEED).new" "$(LINT_SEED).old"; \
	  { cp -cR "$(LINT_CACHE)" "$(LINT_SEED).new" 2>/dev/null || { rm -rf "$(LINT_SEED).new"; cp -R "$(LINT_CACHE)" "$(LINT_SEED).new"; }; } && \
	  { [ ! -d "$(LINT_SEED)" ] || mv "$(LINT_SEED)" "$(LINT_SEED).old"; } && mv "$(LINT_SEED).new" "$(LINT_SEED)" && rm -rf "$(LINT_SEED).old" && \
	  echo "lint-seed: $(LINT_SEED) is now a clone of $(LINT_CACHE)"

.PHONY: cores
cores: ## Print the cap of the cores a local gate runs with (LOCAL_CORES; LOCAL_CORES= lifts it): GOMAXPROCS, GOFLAGS, the lint's concurrency and its memory limit
	@echo "GOMAXPROCS=$${GOMAXPROCS:-} GOFLAGS=$${GOFLAGS:-} lint=$(strip $(LINT_CONCURRENCY)) lint-memory=$(LINT_MEMLIMIT)"

.PHONY: fmt
fmt: $(LINT_BIN) $(GOIMPORTS_BIN) ## Format Go code: goimports, then the formatters of .golangci.yml (gofumpt)
	@$(GOIMPORTS_RUN) -w
	@$(LINT_SEED_STEP)
	$(LINT_ENV) $(LINT_BIN) fmt ./...

# gosec runs through golangci-lint, at the pinned golangci-lint version, with the gosec settings of
# .golangci.yml: the accepted findings carry their reason there or at the line (//nolint:gosec). One
# gosec version, the one golangci-lint bundles, so the repository has no second copy to disagree.
.PHONY: gosec
gosec: $(LINT_BIN) ## gosec over the module through the pinned golangci-lint (CI: GoSec Security Scan; LINT_TIMEOUT, waits for another run)
	@$(LINT_SEED_STEP)
	@$(LINT_WAIT)
	$(LINT_ENV) $(LINT_BIN) run $(LINT_FLAGS) --enable-only=gosec ./...

# The second run checks the module of the Grype analyser: govulncheck's JSON output exits 0 whatever it finds, and govulnaccept fails on
# what govulncheck would fail on, less the advisories without a fix that cmd/quader-grype/govulncheck-accepted.yaml accepts.
.PHONY: vuln
vuln: $(GOVULNCHECK_BIN) ## govulncheck (pinned) over the module, and over cmd/quader-grype less its accepted advisories (CI: govulncheck)
	GOFLAGS="-buildvcs=false" $(GOVULNCHECK_BIN) ./...
	@mkdir -p .out
	GOFLAGS="-buildvcs=false" $(GOVULNCHECK_BIN) -C cmd/quader-grype -format json ./... > .out/govulncheck-quader-grype.json
	go run ./internal/tools/govulnaccept -module cmd/quader-grype -findings .out/govulncheck-quader-grype.json

.PHONY: cyclo
cyclo: $(GOCYCLO_BIN) ## gocyclo (pinned): fails on any function above CYCLO_THRESHOLD (CI: cyclomatic-complexity)
	@over="$$($(GOCYCLO_BIN) -over $(CYCLO_THRESHOLD) -ignore '$(CYCLO_IGNORE)' .)"; \
	if [ -n "$$over" ]; then \
	  echo "$$over"; \
	  echo "functions above the complexity threshold $(CYCLO_THRESHOLD) (CYCLO_THRESHOLD in the Makefile)"; \
	  exit 1; \
	fi; \
	echo "every function is at or below the complexity threshold $(CYCLO_THRESHOLD)"

.PHONY: cyclo-report
cyclo-report: $(GOCYCLO_BIN) ## The 20 most complex functions, tests included
	@$(GOCYCLO_BIN) -top 20 .

# ClamAV over the source tree with the product's ClamAV (R-MAL-031): freshclam and clamscan of CLAMAV_IMAGE, one version of the tool
# for the product and this scan. freshclam keeps the database in .out/clamav-db, so a second run fetches the day's differences only
# (CI keeps that directory in a cache whose key changes once a day; ClamAV's network limits whole downloads per address). The tree
# is mounted read-only; the build outputs (.out, .bin, .dev, bin) and node_modules are not source. The report is kept in .out.
CLAMAV_DB_DIR := .out/clamav-db

.PHONY: malware-scan-db
malware-scan-db: ## freshclam of CLAMAV_IMAGE into .out/clamav-db: the whole database once, then the day's differences (CI: malware-scan; needs docker)
	@mkdir -p $(CLAMAV_DB_DIR)
	docker run --rm --user "$$(id -u):$$(id -g)" --entrypoint /bin/sh -v "$(CURDIR)/$(CLAMAV_DB_DIR):/var/lib/clamav" $(CLAMAV_IMAGE) -c \
	  'printf "DatabaseDirectory /var/lib/clamav\nDatabaseMirror database.clamav.net\nScriptedUpdates yes\n" > /tmp/freshclam.conf && freshclam --config-file=/tmp/freshclam.conf --stdout'

.PHONY: malware-scan
malware-scan: malware-scan-db ## clamscan of CLAMAV_IMAGE over the source tree; fails on any infected file or when the scan does not finish (CI: malware-scan; needs docker)
	@mkdir -p .out
	@set -o pipefail; docker run --rm --user "$$(id -u):$$(id -g)" --entrypoint clamscan -v "$(CURDIR):/src:ro" \
	  -v "$(CURDIR)/$(CLAMAV_DB_DIR):/var/lib/clamav:ro" -w /src $(CLAMAV_IMAGE) --database=/var/lib/clamav --recursive --infected \
	  --exclude-dir='(^|/)(\.git|node_modules|\.out|\.bin|\.dev|bin)$$' /src | tee .out/clamav-report.txt
	@grep -q 'Infected files: 0' .out/clamav-report.txt || { echo "malware scan found files or did not finish: see .out/clamav-report.txt"; exit 1; }
	@echo "no malware in the source tree"

.PHONY: test-release-tooling
test-release-tooling: ## Release tooling: npm ci without install scripts, as the release installs it, npm audit signatures, and the release notes of .releaserc.json rendered (CI: release-tooling; needs node and npm)
	.github/scripts/fetch.sh "npm ci of the release tools" 90 3 npm ci --no-fund --ignore-scripts
	npm audit signatures
	node hack/verify-release-tooling.mjs

# R-ARCH-025 and R-ARCH-026 against the latest v0.* release, and R-ARCH-026 against the history of main (the compat
# job of release.yml). The checker is built
# at its pin into .bin, and the name carries the pin and the Go toolchain, as the linters' names do. The tests need
# the release tags in the clone: fetch-depth 0 and fetch-tags.
$(OASDIFF_BIN):
	@mkdir -p .bin
	@tmp="$$(mktemp -d)"; \
	  GOBIN="$$tmp" go install github.com/oasdiff/oasdiff@$(OASDIFF_VERSION) && \
	  mv "$$tmp/oasdiff" $@ && rmdir "$$tmp"

.PHONY: compat-check
compat-check: $(OASDIFF_BIN) ## R-ARCH-025 (OpenAPI breaking changes), R-ARCH-026 (migrations only added since the latest v0.* release; no migration of main changed) (CI: compat; needs the tags and the history)
	QUADER_OASDIFF=$(abspath $(OASDIFF_BIN)) go test -tags compat -count=1 -v ./test/compat/...

# The unit tests of hack/pins/fill-checksums.mjs, the post-upgrade task of Renovate that fills a moved client pin's checksum, and of the
# check of the Conan client image's Dockerfile: no network, under a second; the job versions runs them beside versions-check.
.PHONY: pins-test
pins-test: ## Unit tests of the pin scripts under hack/pins and of the Conan image's pin check (node --test, no network)
	node --test hack/pins/fill-checksums.test.mjs test/e2e/conanclients/dockerfile.test.mjs

# One version per tool (E0.2): every pin of a tool that is installed on PATH is compared with the
# pin, so a copy of another version can never be the one a check ran with.
.PHONY: versions-check
versions-check: ## One version per tool (E0.2): go, Node, sqlc, oapi-codegen, the linters, the CI tools, the npm and NuGet client pins against their pins, one Valkey, SeaweedFS and PostgreSQL version, each dev-profile chart and its images on one release (tools/check-server-pins.sh), the docs search's hugot, GoMLX and model revision in the product and the measurement (tools/check-docs-search-pins.sh)
	@set -e; fail=0; \
	have="$$(go env GOVERSION | sed 's/^go//')"; \
	if [ "$$have" != "$(GO_MOD_GO)" ]; then echo "go: running $$have, go.mod pins $(GO_MOD_GO)"; fail=1; fi; \
	have="$$(node --version | sed 's/^v//')"; \
	if [ "$$have" != "$(NODE_VERSION)" ]; then echo "node: running $$have, web/.nvmrc pins $(NODE_VERSION)"; fail=1; fi; \
	have="$(GO_BUILD_IMAGE)"; want="docker.io/library/golang:$(GO_MOD_GO)-alpine"; \
	if [ "$${have%@sha256:*}" != "$$want" ]; then echo "GO_BUILD_IMAGE: tools/versions.env pins $$have, the go line of go.mod wants $$want"; fail=1; fi; \
	have="$(NODE_BUILD_IMAGE)"; want="docker.io/library/node:$(NODE_VERSION)-trixie-slim"; \
	if [ "$${have%@sha256:*}" != "$$want" ]; then echo "NODE_BUILD_IMAGE: tools/versions.env pins $$have, web/.nvmrc wants $$want"; fail=1; fi; \
	want="$$(go list -m -f '{{.Version}}' github.com/sqlc-dev/sqlc)"; have="$$(go tool sqlc version)"; \
	if [ "$$have" != "$$want" ]; then echo "sqlc: running $$have, go.mod pins $$want"; fail=1; fi; \
	want="$$(go list -m -f '{{.Version}}' github.com/oapi-codegen/oapi-codegen/v2)"; have="$$(go tool oapi-codegen --version | tail -n 1)"; \
	if [ "$$have" != "$$want" ]; then echo "oapi-codegen: running $$have, go.mod pins $$want"; fail=1; fi; \
	if [ -x "$(LINT_BIN)" ]; then \
	  have="$$($(LINT_BIN) --version | sed -n 's/.*version \([^ ]*\) built with \(go[^ ]*\).*/\1 \2/p')"; \
	  if [ "$$have" != "$(GOLANGCI_LINT_VERSION:v%=%) $(GOVERSION)" ]; then echo "golangci-lint: running '$$have', pins are $(GOLANGCI_LINT_VERSION) built with $(GOVERSION)"; fail=1; fi; \
	fi; \
	if [ -x "$(OASDIFF_BIN)" ]; then have="$$(go version -m $(OASDIFF_BIN) | awk '$$1=="mod" && $$2=="github.com/oasdiff/oasdiff" {print $$3}')"; \
	  if [ "$$have" != "$(OASDIFF_VERSION)" ]; then echo "oasdiff: built at '$$have', pin is $(OASDIFF_VERSION)"; fail=1; fi; fi; \
	if command -v kind >/dev/null; then have="$$(kind version | awk '{print $$2}')"; \
	  if [ "$$have" != "$(KIND_VERSION)" ]; then echo "kind: installed $$have, pin is $(KIND_VERSION)"; fail=1; fi; fi; \
	if command -v kubectl >/dev/null; then have="$$(kubectl version --client -o json | sed -n 's/.*"gitVersion": "\([^"]*\)".*/\1/p' | head -n 1)"; \
	  if [ "$$have" != "$(KUBECTL_VERSION)" ]; then echo "kubectl: installed $$have, pin is $(KUBECTL_VERSION)"; fail=1; fi; fi; \
	if command -v helm >/dev/null; then have="$$(helm version --template '{{.Version}}')"; \
	  if [ "$$have" != "$(HELM_VERSION)" ]; then echo "helm: installed $$have, pin is $(HELM_VERSION)"; fail=1; fi; fi; \
	if [ -x "$(PROMTOOL_BIN)" ]; then have="$$($(PROMTOOL_BIN) --version | sed -n 's/^promtool, version \([^ ]*\) .*/v\1/p')"; \
	  if [ "$$have" != "$(PROMTOOL_VERSION)" ]; then echo "promtool: $(PROMTOOL_BIN) is $$have, pin is $(PROMTOOL_VERSION)"; fail=1; fi; fi; \
	if command -v promtool >/dev/null; then have="$$(promtool --version | sed -n 's/^promtool, version \([^ ]*\) .*/v\1/p')"; \
	  if [ "$$have" != "$(PROMTOOL_VERSION)" ]; then echo "promtool: installed $$have, pin is $(PROMTOOL_VERSION)"; fail=1; fi; fi; \
	for bin in "$(SHELLCHECK_BIN)" "$$(command -v shellcheck || true)"; do [ -x "$$bin" ] || continue; \
	  have="v$$("$$bin" --version | sed -n 's/^version: //p')"; \
	  if [ "$$have" != "$(SHELLCHECK_VERSION)" ]; then echo "shellcheck: $$bin is $$have, pin is $(SHELLCHECK_VERSION)"; fail=1; fi; done; \
	for tf in "terraform $(TERRAFORM_BIN) $(TERRAFORM_VERSION)" "tofu $(TOFU_BIN) $(TOFU_VERSION)"; do set -- $$tf; \
	  for bin in "$$2" "$$(command -v "$$1" || true)"; do [ -x "$$bin" ] || continue; \
	    have="v$$(CHECKPOINT_DISABLE=1 "$$bin" version -json | sed -n 's/.*"terraform_version": *"\([^"]*\)".*/\1/p')"; \
	    if [ "$$have" != "$$3" ]; then echo "$$1: $$bin is $$have, pin is $$3"; fail=1; fi; done; done; \
	if ! printf '%s' '$(TRIVY_IMAGE)' | grep -Eq '^[a-z0-9][a-z0-9./_-]*:[A-Za-z0-9._-]+@sha256:[a-f0-9]{64}$$'; then \
	  echo "trivy: TRIVY_IMAGE '$(TRIVY_IMAGE)' is not <repository>:<tag>@sha256:<digest>"; fail=1; fi; \
	if ! printf '%s' '$(BUILDKIT_IMAGE)' | grep -Eq '^[a-z0-9][a-z0-9./_-]*:[A-Za-z0-9._-]+@sha256:[a-f0-9]{64}$$'; then \
	  echo "buildkit: BUILDKIT_IMAGE '$(BUILDKIT_IMAGE)' is not <repository>:<tag>@sha256:<digest>"; fail=1; fi; \
	if grep -Eq '^TRIVY_(VERSION|SHA256_[A-Z0-9_]*)=' tools/versions.env; then echo "trivy: tools/versions.env pins the release archive beside TRIVY_IMAGE"; fail=1; fi; \
	if grep -Eiq '^FROM[[:space:]].*[[:space:]]AS[[:space:]]+trivy([[:space:]]|$$)|^ARG[[:space:]]+TRIVY_' Containerfile; then echo "trivy: the Containerfile builds the analyser or takes a pin of it, which only TRIVY_IMAGE carries"; fail=1; fi; \
	have="$$(awk '$$1=="github.com/anchore/" "syft" {print $$2}' cmd/quader-grype/go.mod)"; \
	if [ "$$have" != "$(SYFT_VERSION)" ]; then echo "syft: cmd/quader-grype/go.mod pins $$have, SYFT_VERSION is $(SYFT_VERSION)"; fail=1; fi; \
	if [ "$(PROMTOOL_OS)" = linux ] && [ -x "$(TRIVY_BIN)" ]; then have="$$($(TRIVY_BIN) --version | sed -n 's/^Version: \(.*\)/\1/p')"; \
	  if [ "$$have" != "$(TRIVY_TAG)" ]; then echo "trivy: $(TRIVY_BIN) is $$have, TRIVY_IMAGE is $(TRIVY_TAG)"; fail=1; fi; fi; \
	if command -v trivy >/dev/null; then have="$$(trivy --version | sed -n 's/^Version: \(.*\)/\1/p')"; \
	  if [ "$$have" != "$(TRIVY_TAG)" ]; then echo "trivy: $$(command -v trivy) is $$have, TRIVY_IMAGE is $(TRIVY_TAG)"; fail=1; fi; fi; \
	if command -v k6 >/dev/null; then have="$$(k6 version | sed -n 's/^k6 v\([^ ]*\).*/v\1/p')"; \
	  if [ "$$have" != "$(K6_VERSION)" ]; then echo "k6: installed $$have, pin is $(K6_VERSION)"; fail=1; fi; fi; \
	if docker buildx version >/dev/null 2>&1; then have="$$(docker buildx version | awk '{print $$2}')"; \
	  if [ "$$have" != "$(BUILDX_VERSION)" ]; then echo "docker buildx: installed $$have, pin is $(BUILDX_VERSION)"; fail=1; fi; fi; \
	tools/sbom-generator/check-pins.sh || fail=1; \
	tools/check-server-pins.sh || fail=1; \
	tools/check-docs-search-pins.sh || fail=1; \
	node test/e2e/clients/check-pins.mjs "$(E2E_CLIENTS_CURL_VERSION)" "$(E2E_CLIENTS_JQ_VERSION)" || fail=1; \
	node test/e2e/nugetclients/check-pins.mjs "$(E2E_NUGETCLIENTS_SDK_IMAGE)" "$(NUGETVECTORS_SDK_IMAGE)" "$(E2E_NUGETCLIENTS_MONO_VERSION)" "$(E2E_NUGETCLIENTS_NUGET_EXE_VERSION)" "$(E2E_NUGETCLIENTS_NUGET_EXE_SHA256)" "$(E2E_NUGETCLIENTS_JQ_VERSION)" "$(E2E_NUGETCLIENTS_SDK8_IMAGE)" "$(E2E_NUGETCLIENTS_SDK9_IMAGE)" "$(E2E_NUGETCLIENTS_DOTNET_SYMBOL_VERSION)" "$(E2E_NUGETCLIENTS_DOTNET_SYMBOL_SHA256)" || fail=1; \
	node test/e2e/ociclients/check-pins.mjs "$(E2E_OCICLIENTS_DOCKER_IMAGE)" "$(E2E_OCICLIENTS_PODMAN_IMAGE)" "$(E2E_OCICLIENTS_COSIGN_IMAGE)" "$(E2E_OCICLIENTS_DMR_VERSION)" "$(E2E_OCICLIENTS_DMR_SUM)" || fail=1; \
	node test/e2e/aptclients/check-pins.mjs "$(E2E_APTCLIENTS_DEBIAN13_IMAGE)" "$(E2E_APTCLIENTS_DEBIAN12_IMAGE)" "$(E2E_APTCLIENTS_UBUNTU2404_IMAGE)" "$(E2E_APTCLIENTS_UBUNTU2204_IMAGE)" || fail=1; \
	node test/e2e/ansibleclients/check-pins.mjs "$(E2E_ANSIBLECLIENTS_CORE217_IMAGE)" "$(E2E_ANSIBLECLIENTS_CORE217_VERSION)" "$(E2E_ANSIBLECLIENTS_CORE221_IMAGE)" "$(E2E_ANSIBLECLIENTS_CORE221_VERSION)" || fail=1; \
	node test/e2e/terraformclients/check-pins.mjs || fail=1; \
	node test/e2e/huggingfaceclients/check-pins.mjs || fail=1; \
	node test/e2e/ollamaclients/check-pins.mjs || fail=1; \
	node test/e2e/pypiclients/check-pins.mjs || fail=1; \
	node test/e2e/conanclients/check-pins.mjs || fail=1; \
	node test/e2e/mavenclients/check-pins.mjs || fail=1; \
	node test/e2e/rpmclients/check-pins.mjs || fail=1; \
	if [ $$fail -ne 0 ]; then exit 1; fi; \
	echo "versions ok: go $$(go env GOVERSION), node $(NODE_VERSION), sqlc, oapi-codegen match their pins"

##@ Tests

# The unit tests run under the race detector and write two things for the run's reports:
# .out/test-unit.json (go test -json, the requirement IDs of the test names) and the coverage
# profile of the unit tier, one line per block (merged with the integration profiles by `make coverage-report`).
# Each test binary writes the blocks of the packages it links, not every block of the module (test/coverage/exec.sh).
# The unit tier runs without the host's AWS configuration, as on the CI runner: a region or a credential from
# ~/.aws or the shell made TestBackupCommands pass locally and fail in Test and Release run 42387599073.
UNIT_ENV := env -u AWS_REGION -u AWS_DEFAULT_REGION -u AWS_PROFILE -u AWS_ACCESS_KEY_ID -u AWS_SECRET_ACCESS_KEY \
  -u AWS_SESSION_TOKEN AWS_CONFIG_FILE=/nonexistent AWS_SHARED_CREDENTIALS_FILE=/nonexistent AWS_EC2_METADATA_DISABLED=true
# The time one unit test binary may take under the race detector and coverage. Go's default of 10 minutes ended
# internal/api/v1, the slowest package by far: 476 to 487 s in the unit job in the morning of 2026-11-21, 585 s after the
# signatures' second package, over 600 s with the image analyser's move (Test and Release 44930739304); the next slowest
# (formattest, archtest, app) take 100 to 160 s. 20 minutes is twice what that package took in the morning and stays below
# the job's own limit of 30, whose whole run took 11.9 to 14.1 minutes that day: setup and the build take about 3 minutes
# before the first package ends and the uploads seconds after the last, so a package that hangs is ended by this bound with its
# goroutines printed, not by the runner without them.
UNIT_TIMEOUT ?= 20m

.PHONY: test
test: ## Unit tests with the race detector, without the host's AWS configuration; .out/test-unit.json for the coverage generator, .out/coverage/unit.out for the report
	@mkdir -p .out $(COVERAGE_DIR)
	@set -o pipefail; $(UNIT_ENV) go test -race -count=1 -timeout $(UNIT_TIMEOUT) -covermode=atomic -coverpkg=./... \
	  -exec $(CURDIR)/test/coverage/exec.sh -coverprofile=$(COVERAGE_DIR)/unit.out -json $(PKGS) | tee .out/test-unit.json | $(TESTLOG); status=$$?; \
	  if [ -s $(COVERAGE_DIR)/unit.out ]; then $(COVERMERGE) -o $(COVERAGE_DIR)/unit.out $(COVERAGE_DIR)/unit.out || exit 1; fi; \
	  exit $$status

# The time bounds of the conformance kit (R-ARCH-028: a crafted input is rejected within 5 s) hold for the code as it ships: the race
# run of `make test` stretches them fivefold, so the kit runs once more without it, with the flags of `make build`
# (CGO_ENABLED=0, -trimpath), and takes every package the build compiled. The job `build-no-node` runs it after its build (Q-ARCH-1278).
# The pattern selects the kit's own tests and every format's kit test, named TestR_ARCH_010_… or …_Conformance; the architecture
# test TestR_ARCH_028_EveryFormatsKitTestRunsInTheKitsTimeBounds names a kit test it misses (Q-ARCH-1396).
.PHONY: test-kit-bounds
test-kit-bounds: ## The conformance kit without the race detector and with the build's flags, so its time bounds hold for the code as it ships (after make build)
	$(UNIT_ENV) CGO_ENABLED=0 go test -trimpath -count=1 -run 'TestR_ARCH_010|_Conformance$$' ./internal/formats/...

# The unit run before a push: the packages of `make test` with the environment a runner has (UNIT_ENV), without the race
# detector and the coverage, so it takes minutes, not the unit job's quarter of an hour. A plain `go test` reads the host's
# AWS configuration and can pass where CI fails (TestBackupCommands, run 42387599073; the offline tool's tests, 7dd5646b3).
.PHONY: unit
unit: ## The unit tests as a runner runs them, without the race detector and the coverage (before a push): PKGS, UNIT_ENV, UNIT_TIMEOUT
	$(UNIT_ENV) go test -count=1 -timeout $(UNIT_TIMEOUT) $(PKGS)

.PHONY: integration-up
integration-up: ## Start PostgreSQL, PgBouncer, Valkey with Sentinel (TLS) and SeaweedFS; write .dev/integration/env (INSTANCE=2..9: another instance beside it, .dev/integration-<n>/env)
	test/integration/up.sh $(INSTANCE)

.PHONY: integration-down
integration-down: ## Stop the integration stack and remove its volumes (INSTANCE=2..9: that instance)
	test/integration/down.sh $(INSTANCE)

# One run of integration tests on whichever instance of the stack is free (test/integration/run.sh): it holds that instance's lock
# for the run, from the main checkout or a worktree. QUADER_TEST_INSTANCE=<n> pins an instance.
.PHONY: integration-run
integration-run: ## go test -count=1 -p 1 -tags integration -timeout 30m ARGS on a free instance of the stack, under its lock (test/integration/run.sh), e.g. ARGS=./test/integration/smoke/
	@test -n "$(ARGS)" || { echo "ARGS is empty: name the packages and flags, e.g. make integration-run ARGS=./test/integration/smoke/"; exit 2; }
	test/integration/run.sh $(ARGS)

.PHONY: lander-gate
lander-gate: ## The lander's gate on this checkout: every check once, a log each in .out/lander (IT=<integration packages>; the renders the change shows, or GREP=<screens to render in English and German>; STOP=1 at the first failure; hack/lander/README.md)
	IT="$(IT)" GREP="$(GREP)" STOP="$(STOP)" hack/lander/gate.sh

# SHARD=a|b|c|d splits the packages over the four CI jobs, each with its own stack (Q-ARCH-1219): test/integration/shards.sh places
# every package by the seconds its area took in CI, which test/integration/weights.txt holds (written by test/integration/weights.sh
# from the shards' reports), heaviest first into the shard that holds the fewest seconds so far. An area the file does not name yet
# weighs the file's default, the median of the areas, so a new area lands in a shard without anyone editing a list; the next refresh
# of the file weighs it. c starts with 60 s for the OCI conformance suite its job runs after the packages. `make integration-shards`
# prints the plan with each shard's seconds; internal/tools/ciworkflows checks that every package runs in exactly one shard of the
# workflow's matrix. Unset runs all.
# The list is read when a recipe needs it, once (the eval replaces the variable by its value): a `make` of any other target runs
# no `go list`, which in a job without the module cache downloaded every module of the graph (the gating jobs image,
# container-scan, malware-scan and release-tooling did, seen by the builder of W6 on 2026-11-23).
INTEGRATION_SHARDS := a b c+60 d
INTEGRATION_SHARD_NAMES := $(foreach s,$(INTEGRATION_SHARDS),$(firstword $(subst +, ,$(s))))
INTEGRATION_ALL = $(eval INTEGRATION_ALL := $(shell go list -tags integration ./test/integration/...))$(INTEGRATION_ALL)
INTEGRATION_PLAN = $(eval INTEGRATION_PLAN := $(shell printf '%s\n' $(INTEGRATION_ALL) | test/integration/shards.sh test/integration/weights.txt $(INTEGRATION_SHARDS) | tr ' ' ':'))$(INTEGRATION_PLAN)
INTEGRATION_SHARD_PKGS = $(patsubst $(1):%,%,$(filter $(1):%,$(INTEGRATION_PLAN)))
# The time one integration package may take. The default of 10 minutes is the sum of the area `backup` alone: about 235 tests that run one
# after the other in one process (8 minutes on an idle host, none of them longer than 45 s and none waiting on a fixed sleep a load could
# stretch), and coverage instrumentation and a loaded host add to it. A package that hangs is still ended, by this bound.
INTEGRATION_TIMEOUT ?= 30m
# How the test binaries are built, the same for the build before the run and for the run (go test -o), so that the run takes the
# binaries the build linked and links none of them again: with -p 1 a link of the next package's binary stood between every two
# packages, 5 to 11 s on a runner. Stripped, as go test strips a binary it only runs: the symbol table and DWARF take a third of
# a binary's 174 MB and most of its link time; a panic's trace reads the function table, which stays.
INTEGRATION_BUILD := -tags integration -covermode=atomic -coverpkg=./... -ldflags='-s -w'

# What the names of a run's log and coverage carry behind them: the shard, and the instance when it is not 1, so that two runs of one
# shard in one checkout, which locked.sh gives an instance each, write no file both name.
INTEGRATION_RUN = $(if $(SHARD),-$(SHARD))$(if $(filter-out 1,$(INSTANCE)),-i$(INSTANCE))

ifeq ($(SHARD),)
INTEGRATION_PKGS = ./test/integration/...
else ifneq ($(filter $(SHARD),$(INTEGRATION_SHARD_NAMES)),)
INTEGRATION_PKGS = $(call INTEGRATION_SHARD_PKGS,$(SHARD))
else ifneq ($(findstring /,$(SHARD)),)
# SHARD=i/n is a part of the screens of make ui-renders: a recipe that reads the packages with it stops there.
INTEGRATION_PKGS = $(error SHARD=$(SHARD) is a part of the screens of make ui-renders; the integration packages take $(INTEGRATION_SHARD_NAMES))
else
$(error SHARD must be one of $(INTEGRATION_SHARD_NAMES), a part i/n of make ui-renders, or unset, not $(SHARD))
endif

.PHONY: integration-shards
integration-shards: ## Print which shard of the integration job runs which package, and each shard's seconds by test/integration/weights.txt (Q-ARCH-1219)
	@printf '%s\n' $(INTEGRATION_ALL) | test/integration/shards.sh test/integration/weights.txt $(INTEGRATION_SHARDS)
	@printf '%s\n' $(INTEGRATION_ALL) | test/integration/shards.sh -s test/integration/weights.txt $(INTEGRATION_SHARDS)

# The test binaries of the run (SHARD as for test-integration) into .out/integration-bin, and beside them the quader binary the tests
# that run it take (testenv.QuaderBinary, built as the release builds it): one compile without coverage and one link for the whole
# run, in parallel with the test binaries' build, where nine areas linked a copy of their own inside a test or their TestMain.
# test-integration runs it first; the job integration runs it while the stack starts. One build at a time in a checkout, by a lock on
# .out/integration-bin.lock that is taken as test/integration/locked.sh takes an instance's: two runs share the binaries, and the second
# finds them up to date.
.PHONY: integration-bin
integration-bin: ## Build the integration test binaries of SHARD and the quader binary the tests run into .out/integration-bin (test-integration runs it first)
	@test -n "$(strip $(INTEGRATION_PKGS))" || { echo "shard $(SHARD) has no packages: test/integration/shards.sh placed none"; exit 1; }
	@mkdir -p .out/integration-bin
	@exec 8>>.out/integration-bin.lock; \
	  if command -v flock >/dev/null; then flock 8; elif command -v lockf >/dev/null; then lockf -s 8; fi; \
	  CGO_ENABLED=0 go build -o .out/integration-bin/quader ./cmd/quader & quader=$$!; \
	  go test -c -o .out/integration-bin/ $(INTEGRATION_BUILD) $(INTEGRATION_PKGS) >/dev/null; status=$$?; \
	  wait $$quader && exit $$status
	$(if $(filter ./test/integration/... %/tfprovider,$(INTEGRATION_PKGS)),@$(MAKE) --no-print-directory terraform)

# The coverage profile of a run is integration[-<shard>][-i<instance>].out, so the profiles of the shards merge into one report;
# covermerge leaves one line per block in it. Each test binary writes its coverage data in Go's binary form and no text profile, into a
# directory of its own below pods-integration[-<shard>][-i<instance>] (test/coverage/exec.sh -pods), and covermerge -pods turns them into
# the profile's blocks once; go test's own profile holds the packages without tests. -p 1 runs one package at a time; the binaries are
# linked in parallel first (integration-bin).
.PHONY: test-integration
test-integration: integration-bin ## Integration tests against the running stack (make integration-up; INSTANCE=<n> another instance, without its lock: locked.sh make test-integration takes a free one), SHARD=a|b|c|d for one quarter; .out/test-integration[-<shard>][-i<n>].json and .out/coverage/integration[-<shard>][-i<n>].out
	@test -f $(INTEGRATION_ENV) || { echo "$(INTEGRATION_ENV) is missing: run 'make integration-up INSTANCE=$(INSTANCE)' first"; exit 1; }
	@mkdir -p .out $(COVERAGE_DIR)
	@set -o pipefail; set -a; . $(INTEGRATION_ENV); set +a; \
	  profile=$(COVERAGE_DIR)/integration$(INTEGRATION_RUN).out; \
	  pods=$(CURDIR)/$(COVERAGE_DIR)/pods-integration$(INTEGRATION_RUN); rm -rf $$pods; mkdir -p $$pods; \
	  go test -count=1 -p 1 -o .out/integration-bin/ $(INTEGRATION_BUILD) -timeout $(INTEGRATION_TIMEOUT) \
	    -exec "$(CURDIR)/test/coverage/exec.sh -pods $$pods" -coverprofile=$$profile -json $(INTEGRATION_PKGS) \
	    | tee .out/test-integration$(INTEGRATION_RUN).json | $(TESTLOG); \
	  status=$$?; if [ -s $$profile ]; then $(COVERMERGE) -o $$profile -pods $$pods $$profile || exit 1; fi; rm -rf $$pods; exit $$status

# What a run left red or unfinished (test/integration/report.sh): its failed packages and tests, the package it was in when it was
# stopped, the packages it never started. The job integration runs it after the tests also when its limit stopped them.
.PHONY: integration-report
integration-report: ## Name the packages of the last test-integration [SHARD, INSTANCE] that failed, were stopped or never started, from .out/test-integration[-<shard>][-i<n>].json
	@test/integration/report.sh .out/test-integration$(INTEGRATION_RUN).json $(if $(SHARD),$(INTEGRATION_PKGS),$(INTEGRATION_ALL))

# The acceptance tests of the Terraform provider with OpenTofu instead of Terraform (R-TFP-001): the area tfprovider runs in the
# integration job with the pinned Terraform, and the nightly runs it once more with the pinned OpenTofu.
.PHONY: test-tfprovider-tofu
test-tfprovider-tofu: $(TOFU_BIN) ## The area tfprovider with OpenTofu at its pin against the running stack (make integration-up; the nightly runs it); .out/test-tfprovider-tofu.json
	@test -f $(INTEGRATION_ENV) || { echo "$(INTEGRATION_ENV) is missing: run 'make integration-up' first"; exit 1; }
	@mkdir -p .out
	@set -o pipefail; set -a; . $(INTEGRATION_ENV); set +a; \
	  TF_ACC_TERRAFORM_PATH=$(abspath $(TOFU_BIN)) TF_ACC_PROVIDER_HOST=registry.opentofu.org \
	  go test -count=1 -p 1 -tags integration -json ./test/integration/tfprovider/ | tee .out/test-tfprovider-tofu.json | $(TESTLOG)

# The latency bounds of P-13 and P-14 with Valkey, tail included (Q-ARCH-220), and the p99 of one decision with 1,000
# exposure rules (R-EP-013, Q-ARCH-250): the per-change tier asserts delivery, the p50 and the allocations; the p99
# bound is enforced here, by the nightly Performance workflow.
.PHONY: test-performance
test-performance: ## Latency targets of the per-change tier enforced (P-13, P-14, R-NPM-010, R-NPM-030, R-DEB-010, R-DEB-026, R-API-014, R-API-055, R-EP-013, R-ARCH-033, R-CI-019, R-OPS-015, R-OPS-021, V-7 of R-VULN-028) (make integration-up); .out/test-performance.json
	@test -f $(INTEGRATION_ENV) || { echo "$(INTEGRATION_ENV) is missing: run 'make integration-up' first"; exit 1; }
	@mkdir -p .out
	@set -o pipefail; set -a; . $(INTEGRATION_ENV); set +a; \
	  rc=0; \
	  QUADER_PERF_GATE=1 go test -count=1 -p 1 -tags integration -run 'TestChangePropagation|TestJobPickup|TestInvalidationPropagation|TestR_NPM_010_ThousandVersions|TestR_NPM_030_APublishToTheTarget|TestIdempotentCreate|TestR_DEB_010_DelayBound|TestR_DEB_026_|TestR_CI_009_ACachedMappingSetFollowsTheChangeAreaOnEveryReplica|TestR_OPS_015_AsyncEventsDoNotBlockWhileTheTableIsLocked|TestR_VULN_020_TheFirstPageAtScale|TestR_VULN_028_TheSearchesOfTheDashboardAtScale' \
	    -json ./test/integration/coordination/... ./test/integration/npm/... ./test/integration/api/... ./test/integration/deblocal/... ./test/integration/debvirtual/... \
	    ./test/integration/ci/... ./test/integration/audit/... ./test/integration/vulnapi/... | tee .out/test-performance.json | $(TESTLOG) || rc=$$?; \
	  QUADER_PERF_GATE=1 go test -count=1 -p 1 -run 'TestR_EP_013_CeilingPerformance' \
	    -json ./internal/authz/ | tee -a .out/test-performance.json | $(TESTLOG) || rc=$$?; \
	  QUADER_PERF_GATE=1 go test -count=1 -p 1 -run 'TestFlightLockWait' \
	    -json ./internal/cluster/kv/ | tee -a .out/test-performance.json | $(TESTLOG) || rc=$$?; \
	  QUADER_PERF_GATE=1 go test -count=1 -p 1 -run 'TestR_BAS_026_AFeedPageOfAThousandEntries' \
	    -json ./internal/bastion/engine/ | tee -a .out/test-performance.json | $(TESTLOG) || rc=$$?; \
	  QUADER_PERF_GATE=1 go test -count=1 -p 1 -run 'TestR_API_055_TheWorstCaseInputsAreAccepted|TestR_API_055_TheSlowestAcceptedImagesDecodeInsideTheDeadline' \
	    -json ./internal/avatar/ | tee -a .out/test-performance.json | $(TESTLOG) || rc=$$?; \
	  exit $$rc

# S3 conformance against Silo (SILO_IMAGE), served over TLS only (INV-20). The tests are the same as against any store.
.PHONY: silo-up
silo-up: ## Start Silo at SILO_IMAGE, serve it over TLS and create the buckets; writes .dev/silo/env
	test/integration/silo.sh up

.PHONY: silo-down
silo-down: ## Stop the Silo started by silo-up
	test/integration/silo.sh down

.PHONY: s3-conformance
s3-conformance: ## S3 conformance tests (R-STOR-035) against the Silo of silo-up (CI: s3-conformance)
	@test -f .dev/silo/env || { echo ".dev/silo/env is missing: run 'make silo-up' first"; exit 1; }
	@set -a; . .dev/silo/env; set +a; \
	  .github/scripts/s3-conformance.sh "Silo"

.PHONY: coverage
coverage: ## Regenerate the requirement coverage checklist from the committed evidence record, and the index of decided questions in docs/decisions.md
	go run ./internal/tools/coverage

# Merges the profiles of one run (unit and each integration shard) into the combined coverage of
# the repository: coverage.txt, summary.md for the job summary, and coverage.json, the badge.
.PHONY: coverage-report
coverage-report: ## Merge .out/coverage/unit.out and integration-*.out: coverage.txt, summary.md, coverage.json (the badge)
	test/coverage/report.sh $(COVERAGE_DIR)

# TESTLOG prints the human-readable text of a `go test -json` stream: package
# results, failures and their output. Subtest chatter is dropped.
TESTLOG := sed -n -E -e 's/.*"Output":"(([^"\\]|\\.)*)".*/\1/p' | sed -e 's/\\n/\n/g' -e 's/\\t/\t/g' -e 's/\\"/"/g' -e 's/\\\\/\\/g' | { grep -v -E '^(=== |--- (PASS|RUN)|\s+--- PASS|PASS$$|^$$)' || true; }

##@ Chart and dev cluster (scripts are provided by the chart and dev-profile work packages)

.PHONY: chart-lint
chart-lint: ## helm lint and helm template over every value set (test/chart/lint.sh)
	test/chart/lint.sh

# The release archive of promtool at its pin, verified against the SHA-256 of the platform in tools/versions.env.
$(PROMTOOL_BIN):
	@mkdir -p .bin
	@set -euo pipefail; \
	  want="$$(printenv "PROMTOOL_SHA256_$$(echo '$(PROMTOOL_OS)_$(PROMTOOL_ARCH)' | tr '[:lower:]' '[:upper:]')" || true)"; \
	  if [ -z "$$want" ]; then echo "promtool: tools/versions.env has no digest for $(PROMTOOL_OS)/$(PROMTOOL_ARCH)"; exit 1; fi; \
	  tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	  name="prometheus-$(PROMTOOL_VERSION:v%=%).$(PROMTOOL_OS)-$(PROMTOOL_ARCH)"; \
	  tools/github-download.sh "https://github.com/prometheus/prometheus/releases/download/$(PROMTOOL_VERSION)/$$name.tar.gz" "$$tmp/promtool.tar.gz"; \
	  if command -v sha256sum >/dev/null; then got="$$(sha256sum "$$tmp/promtool.tar.gz" | awk '{print $$1}')"; \
	  else got="$$(shasum -a 256 "$$tmp/promtool.tar.gz" | awk '{print $$1}')"; fi; \
	  if [ "$$got" != "$$want" ]; then echo "promtool: $$name.tar.gz has SHA-256 $$got, tools/versions.env pins $$want"; exit 1; fi; \
	  tar -xzf "$$tmp/promtool.tar.gz" -C "$$tmp" --strip-components=1 "$$name/promtool"; \
	  mv "$$tmp/promtool" $@

.PHONY: promtool
promtool: $(PROMTOOL_BIN) ## Fetch promtool at its pin into .bin (the rule tests of the charts use it)

# Terraform at its pin from releases.hashicorp.com, and OpenTofu at its pin from its GitHub release, each verified against the
# SHA-256 of the platform in tools/versions.env. The acceptance tests of the Terraform provider run them
# (test/integration/tfprovider, R-TFP-001): the area takes .bin/terraform-<pin>, TF_ACC_TERRAFORM_PATH names another CLI.
$(TERRAFORM_BIN):
	@mkdir -p .bin
	@set -euo pipefail; \
	  want="$$(printenv "TERRAFORM_SHA256_$$(echo '$(PROMTOOL_OS)_$(PROMTOOL_ARCH)' | tr '[:lower:]' '[:upper:]')" || true)"; \
	  if [ -z "$$want" ]; then echo "terraform: tools/versions.env has no digest for $(PROMTOOL_OS)/$(PROMTOOL_ARCH)"; exit 1; fi; \
	  tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	  name="terraform_$(TERRAFORM_VERSION:v%=%)_$(PROMTOOL_OS)_$(PROMTOOL_ARCH).zip"; \
	  curl -q -fsSL --retry 3 --retry-all-errors --connect-timeout 20 --max-time 300 -o "$$tmp/$$name" \
	    "https://releases.hashicorp.com/terraform/$(TERRAFORM_VERSION:v%=%)/$$name"; \
	  if command -v sha256sum >/dev/null; then got="$$(sha256sum "$$tmp/$$name" | awk '{print $$1}')"; \
	  else got="$$(shasum -a 256 "$$tmp/$$name" | awk '{print $$1}')"; fi; \
	  if [ "$$got" != "$$want" ]; then echo "terraform: $$name has SHA-256 $$got, tools/versions.env pins $$want"; exit 1; fi; \
	  unzip -q -o "$$tmp/$$name" terraform -d "$$tmp"; \
	  mv "$$tmp/terraform" $@

$(TOFU_BIN):
	@mkdir -p .bin
	@set -euo pipefail; \
	  want="$$(printenv "TOFU_SHA256_$$(echo '$(PROMTOOL_OS)_$(PROMTOOL_ARCH)' | tr '[:lower:]' '[:upper:]')" || true)"; \
	  if [ -z "$$want" ]; then echo "tofu: tools/versions.env has no digest for $(PROMTOOL_OS)/$(PROMTOOL_ARCH)"; exit 1; fi; \
	  tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	  name="tofu_$(TOFU_VERSION:v%=%)_$(PROMTOOL_OS)_$(PROMTOOL_ARCH).tar.gz"; \
	  tools/github-download.sh "https://github.com/opentofu/opentofu/releases/download/$(TOFU_VERSION)/$$name" "$$tmp/$$name"; \
	  if command -v sha256sum >/dev/null; then got="$$(sha256sum "$$tmp/$$name" | awk '{print $$1}')"; \
	  else got="$$(shasum -a 256 "$$tmp/$$name" | awk '{print $$1}')"; fi; \
	  if [ "$$got" != "$$want" ]; then echo "tofu: $$name has SHA-256 $$got, tools/versions.env pins $$want"; exit 1; fi; \
	  tar -xzf "$$tmp/$$name" -C "$$tmp" tofu; \
	  mv "$$tmp/tofu" $@

.PHONY: terraform
terraform: $(TERRAFORM_BIN) ## Fetch Terraform at its pin into .bin (the acceptance tests of the Terraform provider, test/integration/tfprovider, run it)

.PHONY: tofu
tofu: $(TOFU_BIN) ## Fetch OpenTofu at its pin into .bin (the acceptance tests of the Terraform provider with TF_ACC_TERRAFORM_PATH=.bin/tofu-<pin>)

.PHONY: terraform-module-archive
terraform-module-archive: ## The release archive of the module quader-project (R-TFP-011) at .out/terraform-module/quader-project-<VERSION>.tar.gz; on a release tag, PROVIDER_SOURCE=<host>/<namespace>/quader
	@test -n "$(PROVIDER_SOURCE)" || { echo "terraform-module-archive: PROVIDER_SOURCE=<host>/<namespace>/quader is required"; exit 2; }
	hack/release/terraform-module.sh "$(VERSION)" "$(PROVIDER_SOURCE)" ".out/terraform-module/quader-project-$(VERSION:v%=%).tar.gz"

# The analyser's binary out of TRIVY_IMAGE, by its index digest, for the host's architecture (R-HA-070): the binary every scanner pod
# runs, so the container scan of the release image runs the scanner's own analyser, one version in the repository. Linux only: the
# image's binary is a Linux one; on another system the analyser runs as the image itself. Docker pulls the image (CI: logged in to
# Docker Hub); `docker create` starts nothing, `docker cp` copies the file out, and the copy must name the tag of the pin.
$(TRIVY_BIN):
	@set -euo pipefail; \
	  if [ "$(PROMTOOL_OS)" != "linux" ]; then \
	    echo "trivy: make trivy takes the Linux binary out of $(TRIVY_IMAGE) and runs on Linux only, not on $(PROMTOOL_OS); run the image instead: docker run --rm $(TRIVY_IMAGE) --version"; exit 1; fi; \
	  case "$(PROMTOOL_ARCH)" in amd64|arm64) ;; *) echo "trivy: $(TRIVY_IMAGE) is not taken out for $(PROMTOOL_ARCH)"; exit 1 ;; esac; \
	  mkdir -p $(TRIVY_DIR); id=""; \
	  trap '[ -z "$$id" ] || docker rm -f "$$id" >/dev/null 2>&1 || true; rm -f "$@.part"' EXIT; \
	  id="$$(docker create --platform linux/$(PROMTOOL_ARCH) $(TRIVY_IMAGE))"; \
	  docker cp "$$id:/usr/local/bin/trivy" "$@.part"; \
	  have="$$("./$@.part" --version | sed -n 's/^Version: \(.*\)/\1/p')"; \
	  if [ "$$have" != "$(TRIVY_TAG)" ]; then echo "trivy: the binary of $(TRIVY_IMAGE) says $$have, the tag is $(TRIVY_TAG)"; exit 1; fi; \
	  mv "$@.part" $@

.PHONY: trivy
trivy: $(TRIVY_BIN) ## Take the analyser's binary out of TRIVY_IMAGE into .bin/trivy-<tag>-<digest> (Linux only; CI: container-scan, upstream-image-scan)

.PHONY: trivy-dir
trivy-dir: ## Print the directory of make trivy's binary, relative to the repository (CI: upstream-image-scan appends it to GITHUB_PATH for the report's conversion)
	@echo $(TRIVY_DIR)

# One scan of one image by the pinned Trivy. The defaults are the gate's: a vulnerability of CRITICAL or HIGH that has a fix, and a secret
# or a misconfiguration of CRITICAL or HIGH, ends it with an error, less what the ignore file accepts. FORMAT=sarif reports every finding
# the ignore file does not accept, of any severity and without a fix too. Trivy fetches its vulnerability database at the first scan on a machine.
.PHONY: scan-image
scan-image: FORMAT = table
scan-image: OUTPUT =
scan-image: SCANNERS = vuln,secret,misconfig
scan-image: EXIT_CODE = 1
scan-image: $(TRIVY_BIN) ## Scan an image with the pinned Trivy: IMAGE=<reference> IGNORE=<ignore file> [FORMAT=table|json|sarif] [OUTPUT=<file>] [SCANNERS=<list>] [EXIT_CODE=0|1] (Linux; CI: container-scan, upstream-image-scan)
	$(if $(IGNORE),,$(error scan-image: IGNORE=<ignore file> is required, .trivyignore.yaml for an image Quader builds))$(TRIVY_BIN) image --pkg-types os,library $(if $(filter sarif,$(FORMAT)),,--ignore-unfixed --severity CRITICAL,HIGH) --scanners $(SCANNERS) --format $(FORMAT) --exit-code $(EXIT_CODE) $(if $(OUTPUT),--output $(OUTPUT)) --ignorefile $(IGNORE) $(IMAGE)

# The command lines of both pinned analysers on the Alpine fixture image (R-VULN-041, R-VULN-057; internal/vuln/imagescan/real_test.go):
# quader-grype against the fixture archive of Grype's database, and make trivy's binary against Trivy's fixture database. quader-grype is
# the file of the image GRYPE_IMAGE names, which is in the local Docker already (CI: the image the job scans), or without it a build with
# the flags of the Containerfile's stage grype-build: never one with cgo, which links other libraries than the shipped program
# (R-VULN-057). The unit tier skips both tests without their binaries; this target names them, so a skip cannot pass for a run. Linux only,
# as make trivy is (CI: container-scan, which takes the pinned Trivy out anyway). The unit tests of cmd/quader-grype, a module of its own
# that the unit tier's ./cmd/... does not reach, run here too.
.PHONY: test-analysers
test-analysers: $(TRIVY_BIN) ## The unit tests of cmd/quader-grype; quader-grype, built or out of the image GRYPE_IMAGE=<reference>, and the pinned Trivy analyse and detect the Alpine fixture image (Linux; CI: container-scan)
	CGO_ENABLED=0 go test -C cmd/quader-grype -count=1 ./...
ifeq ($(GRYPE_IMAGE),)
	CGO_ENABLED=0 go build -C cmd/quader-grype -trimpath -buildvcs=false -ldflags "-s -w" -o $(abspath .bin/quader-grype) .
else
	@set -euo pipefail; \
	  id="$$(docker create --pull never $(GRYPE_IMAGE))"; \
	  trap 'docker rm -f "$$id" >/dev/null 2>&1 || true' EXIT; \
	  docker cp "$$id:/usr/local/bin/quader-grype" .bin/quader-grype; \
	  echo "quader-grype: the file of $(GRYPE_IMAGE)"
endif
	QUADER_TEST_GRYPE_BIN=$(abspath .bin/quader-grype) QUADER_TEST_TRIVY_BIN=$(abspath $(TRIVY_BIN)) \
	  go test -count=1 -v -run 'TestR_VULN_057_ThePinnedGrype|TestR_VULN_041_ThePinnedTrivy' ./internal/vuln/imagescan/

.PHONY: chart-test
chart-test: $(PROMTOOL_BIN) ## Chart render assertions of E0.7 and the promtool rule tests of the PrometheusRule (test/chart/test.sh); .out/test-chart.json
	QUADER_PROMTOOL=$(abspath $(PROMTOOL_BIN)) test/chart/test.sh

.PHONY: dev-charts
dev-charts: ## Fetch the dev charts that are GitHub release assets into .dev/charts with GITHUB_TOKEN when set (deploy/dev/charts.sh; CI runs it before dev-up, Q-ARCH-356)
	deploy/dev/charts.sh

.PHONY: dev-up
dev-up: ## Create the kind cluster and install the dev profile (deploy/dev/up.sh)
	deploy/dev/up.sh

.PHONY: sbom-generator-check
sbom-generator-check: ## Build the SBOM generator of the release image at the syft pin and prove it on a two-platform test image written to a file (Q-HA-166; needs Docker with buildx and jq; CI: sbom-generator)
	tools/sbom-generator/check.sh

.PHONY: dev-down
dev-down: ## Delete the dev cluster (deploy/dev/down.sh)
	deploy/dev/down.sh

.PHONY: dev-failover
dev-failover: ## PostgreSQL switchover under load (deploy/dev/failover.sh)
	deploy/dev/failover.sh

.PHONY: dev-valkey-failover
dev-valkey-failover: ## Valkey Sentinel failover under load (deploy/dev/valkey-failover.sh)
	deploy/dev/valkey-failover.sh

.PHONY: dev-valkey-kill
dev-valkey-kill: ## Kill the Valkey primary under load (deploy/dev/valkey-kill.sh)
	deploy/dev/valkey-kill.sh

.PHONY: dev-s3-outage
dev-s3-outage: ## Stop the object store for DURATION (default 60s) under load (deploy/dev/s3-outage.sh)
	deploy/dev/s3-outage.sh $(or $(DURATION),60s)

.PHONY: dev-valkey-outage
dev-valkey-outage: ## Stop Valkey for DURATION (default 60s) under load (deploy/dev/valkey-outage.sh)
	deploy/dev/valkey-outage.sh $(or $(DURATION),60s)

.PHONY: dev-valkey-stop
dev-valkey-stop: ## Stop Valkey and the Sentinels until dev-valkey-start (deploy/dev/valkey-stop.sh)
	deploy/dev/valkey-stop.sh

.PHONY: dev-valkey-start
dev-valkey-start: ## End the outage of dev-valkey-stop (deploy/dev/valkey-start.sh)
	deploy/dev/valkey-start.sh

.PHONY: dev-pg-kill
dev-pg-kill: ## Force-delete the PostgreSQL primary pod, wait for the recovery (deploy/dev/pg-kill.sh)
	deploy/dev/pg-kill.sh

.PHONY: dev-pg-stop
dev-pg-stop: ## Stop PostgreSQL for DURATION (default 30s) by fencing the CloudNativePG cluster (deploy/dev/pg-stop.sh)
	deploy/dev/pg-stop.sh $(or $(DURATION),30s)

.PHONY: dev-drain
dev-drain: ## Drain a node under k6 load with cursor-persisting jobs; fails on a failed request (deploy/dev/drain.sh, E0.14)
	deploy/dev/drain.sh

.PHONY: nightly-load-guard
nightly-load-guard: ## Before a dispatch that measures: exit 1 while load legs of the nightly run, 2 when gh cannot tell (tools/nightly-load-guard.sh; docs/developer/releasing.md#a-code-push-during-a-nightly)
	tools/nightly-load-guard.sh

.PHONY: e2e
e2e: ## End-to-end tests on the dev cluster (deploy/dev/e2e.sh); SET=push|failover|access-long|access|full|drain|drain-roles|npm|npm-closing|npm-ha|npm-ha-crash|npm-ha-soak|npm-ha-closing|ha-suite|ha-faults|ha-pooler|nuget-clients|nuget|nuget-closing|nuget-ha|drain-load|drain-load-b|drain-load-c|drain-load-e|drain-load-pooler|cold-crash|oci-clients|oci|oci-closing|oci-long|apt-clients|deb|deb-closing|ansible-clients|ansible|ansible-closing|terraform-clients|terraform|huggingface-clients|huggingface|ollama-clients|ollama|pypi-clients|pypi|helm|go|maven-clients|maven|rpm-clients|rpm|apk-clients|apk|conda-clients|conda|cargo-clients|cargo|composer-clients|composer|rubygems-clients|rubygems|pub-clients|pub|conan-clients|conan|cran-clients|cran|vsx-clients|vsx|hex-clients|hex|ci|ci-ha|bastion|bastion-long|vuln|vuln-long|vuln-pooler|upgrade|backup|backup-pitr|<go test -run regexp>, default: all but the profile switch
	deploy/dev/e2e.sh '$(SET)'

# >>> M2 npm-clients
.PHONY: npm-clients-image
npm-clients-image: ## Build the image of the npm client matrix (R-NPM-045: npm 10-12, pnpm 10-12, Yarn 4, Yarn 1) into the local Docker; NPM_CLIENTS_IMAGE, default quader-e2e-clients:<DEV_TAG>
	test/e2e/clients/build.sh $(or $(NPM_CLIENTS_IMAGE),quader-e2e-clients:$(DEV_TAG))
# <<< M2 npm-clients

# >>> M3 nuget-clients
# The NuGet clients image (R-NUGET-027: the .NET 10 SDK and nuget.exe on Mono, test/e2e/nugetclients, docs/developer/e2e.md#the-nuget-clients)
# and its smoke test. Edit only between the markers.
.PHONY: nuget-clients-image
nuget-clients-image: ## Build the NuGet clients image (dotnet of the pinned SDK, nuget.exe on Mono) into the local Docker; NUGET_CLIENTS_IMAGE, default quader-e2e-nugetclients:<DEV_TAG>
	test/e2e/nugetclients/build.sh $(or $(NUGET_CLIENTS_IMAGE),quader-e2e-nugetclients:$(DEV_TAG))

.PHONY: nuget-clients-smoke
nuget-clients-smoke: nuget-clients-image nuget-stub-image ## Run the NuGet clients image like a pod against the counting NuGet test upstream: both runtimes, the CA bundle, TLS verified and refused (no cluster)
	test/e2e/nugetclients/smoke.sh $(or $(NUGET_CLIENTS_IMAGE),quader-e2e-nugetclients:$(DEV_TAG))
# <<< M3 nuget-clients

# >>> M2 npm-fuzz
# The fuzz run of the closing phase (roadmap M2, E2.6): npm's Match and Inspect with the R-ARCH-028 limits checked on
# every input. The workflow runs three legs (FUZZ=FuzzKitMatch, FuzzInspect, FuzzMatch) for 30 minutes
# each when it is dispatched with closing=true (Q-NPM-46). Locally: make fuzz-npm FUZZ=FuzzMatch FUZZTIME=1m.
FUZZ ?= FuzzKitMatch
FUZZTIME ?= 30m
# The time go test spends shrinking each new input a fuzz target finds, for every fuzz target of the Makefile (fuzz-npm,
# fuzz-nuget, fuzz-stored-format). Go's default is a minute per input, which stalls a target whose seeds are tens of kilobytes:
# 175 executions in two minutes against 565,507 with five seconds (plan entry of 2026-11-22). A crash is still written and
# fails the run; only its input may stay larger.
FUZZMINIMIZETIME ?= 5s

.PHONY: fuzz-npm
fuzz-npm: ## Fuzz one npm target (FUZZ, default FuzzKitMatch) for FUZZTIME (default 30m); a failing input stays in internal/formats/npm/testdata/fuzz
	go test ./internal/formats/npm -run '^$$' -fuzz '^$(FUZZ)$$' -fuzztime $(FUZZTIME) -fuzzminimizetime $(FUZZMINIMIZETIME)
# <<< M2 npm-fuzz

# >>> M2 npm-stub
# The counting test upstream of the npm tests (test/npmstub, docs/developer/e2e.md) and the reference
# lockfile resolved against it (perf/npm, perf/README.md). Edit only between the markers.
NPM_STUB_IMAGE ?= quader-e2e-npmstub:$(DEV_TAG)

.PHONY: npm-stub-image
npm-stub-image: ## Build the counting npm test upstream image (NPM_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/npmstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/npmstub/npmstub-linux-$(IMAGE_ARCH) ./test/npmstub/cmd/npmstub
	$(FETCH) "the build of $(NPM_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/npmstub/Containerfile -t $(NPM_STUB_IMAGE) .out/npmstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null

.PHONY: npm-reference
npm-reference: npm-stub-image ## Regenerate perf/npm/reference (package.json, package-lock.json) with the pinned Node image's npm against the stub
	NPM_STUB_IMAGE=$(NPM_STUB_IMAGE) perf/npm/reference.sh
# <<< M2 npm-stub

# >>> M4 oidc-stub
# The GitLab-shaped OIDC issuer double of the CI tests (test/oidcstub, docs/developer/e2e.md). Edit only between
# the markers.
OIDC_STUB_IMAGE ?= quader-e2e-oidcstub:$(DEV_TAG)

.PHONY: oidc-stub-image
oidc-stub-image: ## Build the GitLab-shaped OIDC issuer double image (OIDC_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/oidcstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/oidcstub/oidcstub-linux-$(IMAGE_ARCH) ./test/oidcstub/cmd/oidcstub
	$(FETCH) "the build of $(OIDC_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/oidcstub/Containerfile -t $(OIDC_STUB_IMAGE) .out/oidcstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null

# Re-records test/oidcstub/testdata from a real GitLab (Q-CI-25, docs/developer/e2e.md "Validating the double against a
# real GitLab"). Never part of CI. QUADER_GITLAB_URL and QUADER_GITLAB_TOKEN (an administrator's token, scope api) come
# from the environment; QUADER_GITLAB_CA_FILE names a PEM bundle for an instance behind an internal CA.
.PHONY: oidc-fixtures
oidc-fixtures: ## Re-record the GitLab fixtures of the OIDC issuer double from a real instance (QUADER_GITLAB_URL, QUADER_GITLAB_TOKEN, optional QUADER_GITLAB_CA_FILE), then test the double against them
	@test -n "$$QUADER_GITLAB_URL" && test -n "$$QUADER_GITLAB_TOKEN" || { echo "set QUADER_GITLAB_URL and QUADER_GITLAB_TOKEN"; exit 2; }
	go run ./test/oidcstub/cmd/record-gitlab -job-image $(INTEGRATION_TOOLS_IMAGE) $${QUADER_GITLAB_CA_FILE:+-ca-file "$$QUADER_GITLAB_CA_FILE"}
	go test -count=1 -run 'Recorded' ./test/oidcstub/
# <<< M4 oidc-stub

# >>> M3 nuget
# The NuGet format's fuzz targets (id, version, nupkg, nuspec, the v2 query; R-NUGET-003, R-NUGET-005, R-NUGET-042, R-ARCH-028) and those of the reader of a
# NuGet signature (the CMS of a .signature.p7s and the BER bounds; signatures.md R-SIG-013, Q-SIG-216), the golden vectors
# of the version and ID rules generated with NuGet.Versioning (tools/nugetvectors, R-NUGET-003) and the counting NuGet
# test upstream (test/nugetstub, docs/developer/e2e.md). A target is <package below internal/>:<Target>. Edit only between the markers.
NUGET_FUZZ_TARGETS ?= formats/nuget/nupkg:FuzzInspect formats/nuget/nuspec:FuzzNuspec \
  formats/nuget/version:FuzzNormalize formats/nuget/version:FuzzCompare formats/nuget/version:FuzzRange formats/nuget/id:FuzzID \
  formats/nuget/odata:FuzzQuery \
  formats/nuget/odata:FuzzReadFeed \
  signatures/scheme/nugetcms:FuzzSignatureP7s signatures/scheme/rawkey/pki:FuzzDefinite
NUGET_FUZZTIME ?= 5m
NUGET_STUB_IMAGE ?= quader-e2e-nugetstub:$(DEV_TAG)
NUGET_VECTORS := internal/formats/nuget/version/testdata/vectors.json

.PHONY: fuzz-nuget
fuzz-nuget: ## Fuzz every NuGet target (NUGET_FUZZ_TARGETS, package:Target pairs, the package below internal/) for NUGET_FUZZTIME each (default 5m); a failing input stays in the package's testdata/fuzz
	@set -e; for t in $(NUGET_FUZZ_TARGETS); do pkg=$${t%%:*}; fz=$${t##*:}; \
	  echo "fuzz $$pkg $$fz for $(NUGET_FUZZTIME)"; \
	  go test ./internal/$$pkg -run '^$$' -fuzz "^$$fz\$$" -fuzztime $(NUGET_FUZZTIME) -fuzzminimizetime $(FUZZMINIMIZETIME); \
	done

.PHONY: nuget-vectors
nuget-vectors: ## Regenerate the golden vectors of the version and ID rules with NuGet.Versioning in the pinned .NET SDK image (needs Docker; DOTNET=local uses a local dotnet)
	tools/nugetvectors/generate.sh

.PHONY: nuget-vectors-check
nuget-vectors-check: ## Fail when the committed golden vectors differ from a regeneration (needs Docker)
	@mkdir -p .out
	tools/nugetvectors/generate.sh .out/nuget-vectors.json
	cmp .out/nuget-vectors.json $(NUGET_VECTORS) || { echo "$(NUGET_VECTORS) differs from a regeneration: run make nuget-vectors"; exit 1; }

.PHONY: nuget-stub-image
nuget-stub-image: ## Build the counting NuGet test upstream image (NUGET_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/nugetstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/nugetstub/nugetstub-linux-$(IMAGE_ARCH) ./test/nugetstub/cmd/nugetstub
	$(FETCH) "the build of $(NUGET_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/nugetstub/Containerfile -t $(NUGET_STUB_IMAGE) .out/nugetstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null

# The reference solution of the NuGet tests (perf/nuget/reference) is generated from the counting upstream's package set,
# so a change of the set changes the files. CI runs this in the generate job (releasing.md#ci, Q-ARCH-279).
.PHONY: nuget-reference-check
nuget-reference-check: ## Fail when perf/nuget/reference differs from a regeneration by the counting NuGet test upstream (the corpus is deterministic; CI: generate)
	go run ./test/nugetstub/cmd/nugetstub reference -check perf/nuget/reference
# <<< M3 nuget

# >>> M4b osv-stub
# The test advisory source of the vulnerability-scanning tests (test/osvstub, R-VULN-029, docs/developer/e2e.md) and the
# refresh of the real records frozen for it. Edit only between the markers.
OSV_STUB_IMAGE ?= quader-e2e-osvstub:$(DEV_TAG)

.PHONY: osv-stub-image
osv-stub-image: ## Build the test advisory source image (OSV_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/osvstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/osvstub/osvstub-linux-$(IMAGE_ARCH) ./test/osvstub/cmd/osvstub
	$(FETCH) "the build of $(OSV_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/osvstub/Containerfile -t $(OSV_STUB_IMAGE) .out/osvstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null

$(OSV_SCANNER_BIN):
	@mkdir -p .bin
	@tmp="$$(mktemp -d)"; \
	  GOBIN="$$tmp" go install github.com/google/osv-scanner/v2/cmd/osv-scanner@$(OSV_SCANNER_VERSION) && \
	  mv "$$tmp/osv-scanner" $@ && rmdir "$$tmp"

.PHONY: osv-expected
osv-expected: $(OSV_SCANNER_BIN) ## Freeze the results of osv-scanner's offline mode (pinned) over the real OSV records in internal/vuln/match/testdata (R-VULN-009; needs the module proxy once)
	go run ./internal/tools/osvexpect -osv-scanner $(OSV_SCANNER_BIN) -real test/osvstub/testdata/real -out internal/vuln/match/testdata/osv-scanner-expected.json

.PHONY: osv-real-refresh
osv-real-refresh: ## Fetch the real OSV records of test/osvstub/testdata/real/ids.txt again from api.osv.dev (needs network); review the diff, the tests name fields of them
	go run ./test/osvstub/cmd/osvfreeze -dir test/osvstub/testdata/real
.PHONY: osv-reference-refresh
osv-reference-refresh: ## Record the public npm bulk answer for perf/npm/reference/package-lock.json and the OSV records behind it again (needs network); the reference test of R-VULN-017 compares against them
	go run ./test/osvstub/cmd/osvreference -lock perf/npm/reference/package-lock.json -dir test/osvstub/testdata/reference
# <<< M4b osv-stub

# >>> T16 oci-stub
# The counting OCI test upstream (test/ocistub, R-OCI-035, docs/developer/oci.md): a registry, a token realm and a blob CDN
# with a generated image set. Edit only between the markers.
OCI_STUB_IMAGE ?= quader-e2e-ocistub:$(DEV_TAG)

.PHONY: oci-stub-image
oci-stub-image: ## Build the counting OCI test upstream image (OCI_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/ocistub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/ocistub/ocistub-linux-$(IMAGE_ARCH) ./test/ocistub/cmd/ocistub
	$(FETCH) "the build of $(OCI_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/ocistub/Containerfile -t $(OCI_STUB_IMAGE) .out/ocistub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< T16 oci-stub

# >>> T17 deb-stub
# The counting Debian archive test upstream (test/debstub, R-DEB-035, docs/developer/deb.md): suites, components, architectures,
# a Sources index, by-hash, pdiffs, flat repositories and a large index, signed by test keys. Edit only between the markers.
DEB_STUB_IMAGE ?= quader-e2e-debstub:$(DEV_TAG)

.PHONY: deb-stub-image
deb-stub-image: ## Build the counting Debian archive test upstream image (DEB_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/debstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/debstub/debstub-linux-$(IMAGE_ARCH) ./test/debstub/cmd/debstub
	$(FETCH) "the build of $(DEB_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/debstub/Containerfile -t $(DEB_STUB_IMAGE) .out/debstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< T17 deb-stub

# >>> B2 ansible-stub
# The counting Ansible Galaxy test upstream (test/ansiblestub, R-ANS-032, docs/developer/ansible-remote.md): the Galaxy v3 and v1
# APIs, the GitHub stand-in for role archives and the single-sign-on realm of the hub, on five host names. Edit only between the markers.
ANSIBLE_STUB_IMAGE ?= quader-e2e-ansiblestub:$(DEV_TAG)

.PHONY: ansible-stub-image
ansible-stub-image: ## Build the counting Ansible Galaxy test upstream image (ANSIBLE_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/ansiblestub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/ansiblestub/ansiblestub-linux-$(IMAGE_ARCH) ./test/ansiblestub/cmd/ansiblestub
	$(FETCH) "the build of $(ANSIBLE_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/ansiblestub/Containerfile -t $(ANSIBLE_STUB_IMAGE) .out/ansiblestub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< B2 ansible-stub

# >>> TF-6 terraform-stub
# The counting Terraform registry test upstream (test/terraformstub, formats/terraform.md R-TF-015 to R-TF-018): service discovery, the
# provider and module registry protocols, the release host and the codeload host of the modules' archives, on one listener. Edit only between the markers.
TERRAFORM_STUB_IMAGE ?= quader-e2e-terraformstub:$(DEV_TAG)

.PHONY: terraform-stub-image
terraform-stub-image: ## Build the counting Terraform registry test upstream image (TERRAFORM_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/terraformstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/terraformstub/terraformstub-linux-$(IMAGE_ARCH) ./test/terraformstub/cmd/terraformstub
	$(FETCH) "the build of $(TERRAFORM_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/terraformstub/Containerfile -t $(TERRAFORM_STUB_IMAGE) .out/terraformstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< TF-6 terraform-stub

# >>> HF-3 hf-stub
# The counting Hugging Face Hub test upstream (test/hfstub, R-HF-017). Edit only between the markers.
HF_STUB_IMAGE ?= quader-e2e-hfstub:$(DEV_TAG)
.PHONY: hf-stub-image
hf-stub-image: ## Build the counting Hugging Face Hub test upstream image (HF_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/hfstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/hfstub/hfstub-linux-$(IMAGE_ARCH) ./test/hfstub/cmd/hfstub
	$(FETCH) "the build of $(HF_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/hfstub/Containerfile -t $(HF_STUB_IMAGE) .out/hfstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< HF-3 hf-stub

# >>> OL-6 ollama-stub
# The counting Ollama test upstream and its CONNECT proxy (test/ollamastub, formats/ollama.md R-OLL-021). Edit only between the markers.
OLLAMA_STUB_IMAGE ?= quader-e2e-ollamastub:$(DEV_TAG)
.PHONY: ollama-stub-image
ollama-stub-image: ## Build the counting Ollama test upstream image with its CONNECT proxy (OLLAMA_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/ollamastub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/ollamastub/ollamastub-linux-$(IMAGE_ARCH) ./test/ollamastub/cmd/ollamastub
	$(FETCH) "the build of $(OLLAMA_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/ollamastub/Containerfile -t $(OLLAMA_STUB_IMAGE) .out/ollamastub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< OL-6 ollama-stub

# >>> PY-9 pypi-stub
# The counting Python package index test upstream (test/pypistub, formats/pypi.md R-PYPI-025): the index and its files host on one
# listener, the projects of its corpus. Edit only between the markers.
PYPI_STUB_IMAGE ?= quader-e2e-pypistub:$(DEV_TAG)
.PHONY: pypi-stub-image
pypi-stub-image: ## Build the counting Python package index test upstream image (PYPI_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/pypistub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/pypistub/pypistub-linux-$(IMAGE_ARCH) ./test/pypistub/cmd/pypistub
	$(FETCH) "the build of $(PYPI_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/pypistub/Containerfile -t $(PYPI_STUB_IMAGE) .out/pypistub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< PY-9 pypi-stub

# >>> HELM-9 helm-stub
# The counting Helm chart repository test upstream (test/helmstub, formats/helm.md R-HELM-024): the index and its CDN host on one
# listener, the charts of its corpus. Edit only between the markers.
HELM_STUB_IMAGE ?= quader-e2e-helmstub:$(DEV_TAG)
.PHONY: helm-stub-image
helm-stub-image: ## Build the counting Helm chart repository test upstream image (HELM_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/helmstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/helmstub/helmstub-linux-$(IMAGE_ARCH) ./test/helmstub/cmd/helmstub
	$(FETCH) "the build of $(HELM_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/helmstub/Containerfile -t $(HELM_STUB_IMAGE) .out/helmstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null

# The push plugin of the Helm e2e set (helm cm-push, tools/versions.env HELM_PUSH_VERSION) as the directory HELM_PLUGINS names: the release
# archive of the host's platform, checked against the release's checksums file, unpacked with the plugin's Helm 4 manifest
# (testdata/plugin-helm4.yaml of the archive; the archive's own plugin.yaml is Helm 3's, which Helm 4 reads as a getter, not a command).
# No install hook runs.
HELM_PUSH_DIR := .bin/helm-push-$(HELM_PUSH_VERSION)
$(HELM_PUSH_DIR)/cm-push/plugin.yaml:
	@set -euo pipefail; \
	  tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	  v='$(HELM_PUSH_VERSION:v%=%)'; name="helm-push_$${v}_$(PROMTOOL_OS)_$(PROMTOOL_ARCH).tar.gz"; \
	  base="https://github.com/chartmuseum/helm-push/releases/download/$(HELM_PUSH_VERSION)"; \
	  tools/github-download.sh "$$base/helm-push_$${v}_checksums.txt" "$$tmp/checksums.txt"; \
	  tools/github-download.sh "$$base/$$name" "$$tmp/$$name"; \
	  want="$$(awk -v f="$$name" '$$2 == f { print $$1 }' "$$tmp/checksums.txt")"; \
	  if command -v sha256sum >/dev/null; then got="$$(sha256sum "$$tmp/$$name" | awk '{print $$1}')"; \
	  else got="$$(shasum -a 256 "$$tmp/$$name" | awk '{print $$1}')"; fi; \
	  if [ -z "$$want" ] || [ "$$got" != "$$want" ]; then echo "helm-push: $$name has SHA-256 $$got, the release's checksums name '$$want'"; exit 1; fi; \
	  mkdir -p "$$tmp/x" "$$tmp/cm-push/bin"; \
	  tar -xzf "$$tmp/$$name" -C "$$tmp/x" bin/helm-cm-push testdata/plugin-helm4.yaml; \
	  mv "$$tmp/x/bin/helm-cm-push" "$$tmp/cm-push/bin/helm-cm-push"; \
	  mv "$$tmp/x/testdata/plugin-helm4.yaml" "$$tmp/cm-push/plugin.yaml"; \
	  rm -rf $(HELM_PUSH_DIR); mkdir -p $(HELM_PUSH_DIR); mv "$$tmp/cm-push" $(HELM_PUSH_DIR)/cm-push

.PHONY: helm-push
helm-push: $(HELM_PUSH_DIR)/cm-push/plugin.yaml ## Fetch the Helm push plugin at its pin into .bin (the Helm e2e set runs helm with HELM_PLUGINS=.bin/helm-push-<pin>)
# <<< HELM-9 helm-stub

# >>> GO-10 go-stub
# The counting Go module proxy test upstream (test/gostub, formats/go.md R-GO-023): the module proxy, its storage host and its checksum
# database on one listener, the modules of its corpus. Edit only between the markers.
GO_STUB_IMAGE ?= quader-e2e-gostub:$(DEV_TAG)
.PHONY: go-stub-image
go-stub-image: ## Build the counting Go module proxy test upstream image (GO_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/gostub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/gostub/gostub-linux-$(IMAGE_ARCH) ./test/gostub/cmd/gostub
	$(FETCH) "the build of $(GO_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/gostub/Containerfile -t $(GO_STUB_IMAGE) .out/gostub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< GO-10 go-stub

# >>> MVN-11 maven-stub
# The counting Maven repository test upstream (test/mavenstub, formats/maven.md R-MVN-026): one host in the Maven 2 layout, the three
# artifacts of its e2e corpus. Edit only between the markers.
MAVEN_STUB_IMAGE ?= quader-e2e-mavenstub:$(DEV_TAG)
.PHONY: maven-stub-image
maven-stub-image: ## Build the counting Maven repository test upstream image (MAVEN_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/mavenstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/mavenstub/mavenstub-linux-$(IMAGE_ARCH) ./test/mavenstub/cmd/mavenstub
	$(FETCH) "the build of $(MAVEN_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/mavenstub/Containerfile -t $(MAVEN_STUB_IMAGE) .out/mavenstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< MVN-11 maven-stub

# >>> RPM-12 rpm-stub
# The counting RPM tree test upstream of the e2e set rpm (test/rpmstub, formats/rpm.md R-RPM-032): one root, el10/noarch, with one package
# built by rpmbuild (test/rpmstub/e2e) and its signed repodata/. Edit only between the markers.
RPM_STUB_IMAGE ?= quader-e2e-rpmstub:$(DEV_TAG)
.PHONY: rpm-stub-image
rpm-stub-image: ## Build the counting RPM tree test upstream image (RPM_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/rpmstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/rpmstub/rpmstub-linux-$(IMAGE_ARCH) ./test/rpmstub/cmd/rpmstub
	$(FETCH) "the build of $(RPM_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/rpmstub/Containerfile -t $(RPM_STUB_IMAGE) .out/rpmstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< RPM-12 rpm-stub

# >>> APK-10 apk-stub
# The counting apk tree (test/apkstub, formats/alpine.md R-APK-026): Alpine's tree of one architecture signed with the stub's key a. Edit
# only between the markers.
APK_STUB_IMAGE ?= quader-e2e-apkstub:$(DEV_TAG)
.PHONY: apk-stub-image
apk-stub-image: ## Build the counting apk tree test upstream image (APK_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/apkstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/apkstub/apkstub-linux-$(IMAGE_ARCH) ./test/apkstub/cmd/apkstub
	$(FETCH) "the build of $(APK_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/apkstub/Containerfile -t $(APK_STUB_IMAGE) .out/apkstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< APK-10 apk-stub

# >>> CONDA-13 conda-stub
# The counting conda channel (test/condastub, formats/conda.md R-CONDA-025): the channel e2e with two versions of stub-dep. Edit only
# between the markers.
CONDA_STUB_IMAGE ?= quader-e2e-condastub:$(DEV_TAG)
.PHONY: conda-stub-image
conda-stub-image: ## Build the counting conda channel test upstream image (CONDA_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/condastub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/condastub/condastub-linux-$(IMAGE_ARCH) ./test/condastub/cmd/condastub
	$(FETCH) "the build of $(CONDA_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/condastub/Containerfile -t $(CONDA_STUB_IMAGE) .out/condastub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< CONDA-13 conda-stub

# >>> CARGO-10 cargo-stub
# The counting Cargo registry (test/cargostub, formats/cargo.md R-CARGO-027): one crate of one line on an index, a files' and a web API's
# host. Edit only between the markers.
CARGO_STUB_IMAGE ?= quader-e2e-cargostub:$(DEV_TAG)
.PHONY: cargo-stub-image
cargo-stub-image: ## Build the counting Cargo registry test upstream image (CARGO_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/cargostub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/cargostub/cargostub-linux-$(IMAGE_ARCH) ./test/cargostub/cmd/cargostub
	$(FETCH) "the build of $(CARGO_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/cargostub/Containerfile -t $(CARGO_STUB_IMAGE) .out/cargostub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< CARGO-10 cargo-stub

# >>> COMPOSER-10 composer-stub
# The counting Composer repository (test/composerstub, formats/composer.md R-COMPOSER-029): one package of one file on a repository's, an
# archive address's and a files' host. Edit only between the markers.
COMPOSER_STUB_IMAGE ?= quader-e2e-composerstub:$(DEV_TAG)
.PHONY: composer-stub-image
composer-stub-image: ## Build the counting Composer repository test upstream image (COMPOSER_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/composerstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/composerstub/composerstub-linux-$(IMAGE_ARCH) ./test/composerstub/cmd/composerstub
	$(FETCH) "the build of $(COMPOSER_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/composerstub/Containerfile -t $(COMPOSER_STUB_IMAGE) .out/composerstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< COMPOSER-10 composer-stub

# >>> GEMS-11 rubygems-stub
# The counting RubyGems test upstream (test/rubygemsstub, formats/rubygems.md R-GEMS-028): one gem of one file, the compact index and the
# files on one host. Edit only between the markers.
RUBYGEMS_STUB_IMAGE ?= quader-e2e-rubygemsstub:$(DEV_TAG)
.PHONY: rubygems-stub-image
rubygems-stub-image: ## Build the counting RubyGems test upstream image (RUBYGEMS_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/rubygemsstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/rubygemsstub/rubygemsstub-linux-$(IMAGE_ARCH) ./test/rubygemsstub/cmd/rubygemsstub
	$(FETCH) "the build of $(RUBYGEMS_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/rubygemsstub/Containerfile -t $(RUBYGEMS_STUB_IMAGE) .out/rubygemsstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< GEMS-11 rubygems-stub

# >>> PUB-11 pub-stub
# The counting pub repository test upstream (test/pubstub, formats/pub.md R-PUB-027): one package of one version, the listing and the
# archive on one host. Edit only between the markers.
PUB_STUB_IMAGE ?= quader-e2e-pubstub:$(DEV_TAG)
.PHONY: pub-stub-image
pub-stub-image: ## Build the counting pub repository test upstream image (PUB_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/pubstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/pubstub/pubstub-linux-$(IMAGE_ARCH) ./test/pubstub/cmd/pubstub
	$(FETCH) "the build of $(PUB_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/pubstub/Containerfile -t $(PUB_STUB_IMAGE) .out/pubstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< PUB-11 pub-stub

# >>> CONAN-11 conan-stub
# The counting Conan remote test upstream (test/conanstub, formats/conan.md R-CONAN-030): one header-only recipe with its one binary, the
# answers of Conan's server API v2 as ConanCenter gives them. Edit only between the markers.
CONAN_STUB_IMAGE ?= quader-e2e-conanstub:$(DEV_TAG)
.PHONY: conan-stub-image
conan-stub-image: ## Build the counting Conan remote test upstream image (CONAN_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/conanstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/conanstub/conanstub-linux-$(IMAGE_ARCH) ./test/conanstub/cmd/conanstub
	$(FETCH) "the build of $(CONAN_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/conanstub/Containerfile -t $(CONAN_STUB_IMAGE) .out/conanstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< CONAN-11 conan-stub

# >>> CRAN-12 cran-stub
# The counting CRAN-like test upstream (test/cranstub, formats/cran.md R-CRAN-028, Q-CRAN-37): one source package of one R function at
# src/contrib of the root `cran`, the index in its three forms as write_PACKAGES writes them. Edit only between the markers.
CRAN_STUB_IMAGE ?= quader-e2e-cranstub:$(DEV_TAG)
.PHONY: cran-stub-image
cran-stub-image: ## Build the counting CRAN-like test upstream image (CRAN_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/cranstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/cranstub/cranstub-linux-$(IMAGE_ARCH) ./test/cranstub/cmd/cranstub
	$(FETCH) "the build of $(CRAN_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/cranstub/Containerfile -t $(CRAN_STUB_IMAGE) .out/cranstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< CRAN-12 cran-stub

# >>> VSX-10 vsx-stub
# The counting Open VSX test upstream of the e2e set vsx (test/vsxstub, formats/vsx.md R-VSX-026, Q-VSX-24): the registry `e2e` of
# vsxstub.NewE2E, one extension in two versions and one of a publisher the set blocks, each signed. Edit only between the markers.
VSX_STUB_IMAGE ?= quader-e2e-vsxstub:$(DEV_TAG)
.PHONY: vsx-stub-image
vsx-stub-image: ## Build the counting Open VSX test upstream image (VSX_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/vsxstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/vsxstub/vsxstub-linux-$(IMAGE_ARCH) ./test/vsxstub/cmd/vsxstub
	$(FETCH) "the build of $(VSX_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/vsxstub/Containerfile -t $(VSX_STUB_IMAGE) .out/vsxstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< VSX-10 vsx-stub

# >>> HEX-13 hex-stub
# The counting Hex repository test upstream of the e2e set hex (test/hexstub, formats/hex.md R-HEX-027, Q-HEX-38): the repository `e2e` of
# hexstub.NewE2E, one package of one module signed as hex.pm signs, and the control API that hands out its root keys and replaces its
# release. Edit only between the markers.
HEX_STUB_IMAGE ?= quader-e2e-hexstub:$(DEV_TAG)
.PHONY: hex-stub-image
hex-stub-image: ## Build the counting Hex repository test upstream image (HEX_STUB_IMAGE, IMAGE_ARCH) on the release base image
	@mkdir -p .out/hexstub
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) go build -trimpath -ldflags '-s -w' -o .out/hexstub/hexstub-linux-$(IMAGE_ARCH) ./test/hexstub/cmd/hexstub
	$(FETCH) "the build of $(HEX_STUB_IMAGE) on $(RUNTIME_BASE_IMAGE)" 120 3 docker buildx build --load --platform linux/$(IMAGE_ARCH) --build-arg RUNTIME_BASE_IMAGE=$(RUNTIME_BASE_IMAGE) --label $(E2E_IMAGE_BUILD_LABEL) \
	  -f test/hexstub/Containerfile -t $(HEX_STUB_IMAGE) .out/hexstub
	-docker image prune --force --filter dangling=true --filter label=$(E2E_IMAGE_BUILD_LABEL) >/dev/null
# <<< HEX-13 hex-stub

# >>> T16 oci-conformance
# The OCI distribution conformance suite (R-OCI-035, docs/developer/oci.md): the module at the pinned tag is downloaded into
# .out/oci-conformance/mod, its test package is compiled with the repository's Go toolchain (GOTOOLCHAIN=local, so no second Go is
# fetched) and run by test/integration/oci against one replica of the integration stack, once through a local repository and once
# through a virtual one. The conformance module is a sub-module of distribution-spec without version tags of its own
# (conformance@v1.1.1 is "unknown revision conformance/v1.1.1"), so the pin is the tag of the repository and the module is
# fetched at the commit that tag points at (Q-OCI-210). Edit only between the markers.
OCI_CONFORMANCE_TAG := v1.1.1
OCI_CONFORMANCE_REPO := https://github.com/opencontainers/distribution-spec.git
OCI_CONFORMANCE_DIR := .out/oci-conformance
OCI_CONFORMANCE_GO := GOMODCACHE="$(CURDIR)/$(OCI_CONFORMANCE_DIR)/mod" GOTOOLCHAIN=local GOFLAGS=-mod=mod

.PHONY: oci-conformance-build
oci-conformance-build: ## Download github.com/opencontainers/distribution-spec/conformance at the commit of OCI_CONFORMANCE_TAG into .out/oci-conformance and compile its test binary with the repository's Go
	@mkdir -p $(OCI_CONFORMANCE_DIR)/build
	@commit=$$(git ls-remote --tags $(OCI_CONFORMANCE_REPO) 'refs/tags/$(OCI_CONFORMANCE_TAG)^{}' | cut -f1); \
	  test -n "$$commit" || { echo "the tag $(OCI_CONFORMANCE_TAG) of $(OCI_CONFORMANCE_REPO) was not found"; exit 1; }; \
	  echo "conformance suite $(OCI_CONFORMANCE_TAG) = $$commit"; \
	  cd $(OCI_CONFORMANCE_DIR)/build && { test -f go.mod || GOTOOLCHAIN=local go mod init conformancebuild; } \
	  && $(OCI_CONFORMANCE_GO) go mod download github.com/opencontainers/distribution-spec/conformance@$$commit \
	  && $(OCI_CONFORMANCE_GO) go get github.com/opencontainers/distribution-spec/conformance@$$commit \
	  && $(OCI_CONFORMANCE_GO) go test -c -o ../conformance.test github.com/opencontainers/distribution-spec/conformance

.PHONY: oci-conformance
oci-conformance: oci-conformance-build ## OCI conformance suite (pull, push, content discovery, content management) against a replica, through a local and a virtual repository (make integration-up); JUnit in .out/oci-conformance/{local,virtual}/junit.xml
	@test -f $(INTEGRATION_ENV) || { echo "$(INTEGRATION_ENV) is missing: run 'make integration-up' first"; exit 1; }
	@set -o pipefail; set -a; . $(INTEGRATION_ENV); set +a; \
	  OCI_CONFORMANCE_BIN="$(CURDIR)/$(OCI_CONFORMANCE_DIR)/conformance.test" OCI_CONFORMANCE_OUT="$(CURDIR)/$(OCI_CONFORMANCE_DIR)" \
	  go test -count=1 -tags 'integration ociconformance' -timeout 45m -run 'TestOCIConformance$$' -v ./test/integration/oci/
# <<< T16 oci-conformance

# >>> T16 oci-clients
# The OCI clients images (R-OCI-035, Q-OCI-21: dockerd with Buildx and Podman in a privileged pod, test/e2e/ociclients,
# docs/developer/e2e.md#the-oci-clients). Edit only between the markers.
.PHONY: oci-clients-image
oci-clients-image: ## Build the OCI clients images (the pinned dind image with the forwarder, the pinned Podman image, the pinned cosign binary, Model Runner's dmr built at its pin) into the local Docker; OCI_CLIENTS_DOCKER_IMAGE, OCI_CLIENTS_PODMAN_IMAGE, OCI_CLIENTS_COSIGN_IMAGE and OCI_CLIENTS_DMR_IMAGE, default quader-e2e-ociclients-{docker,podman,cosign,dmr}:<DEV_TAG>
	test/e2e/ociclients/build.sh $(or $(OCI_CLIENTS_DOCKER_IMAGE),quader-e2e-ociclients-docker:$(DEV_TAG)) $(or $(OCI_CLIENTS_PODMAN_IMAGE),quader-e2e-ociclients-podman:$(DEV_TAG)) $(or $(OCI_CLIENTS_COSIGN_IMAGE),quader-e2e-ociclients-cosign:$(DEV_TAG)) $(or $(OCI_CLIENTS_DMR_IMAGE),quader-e2e-ociclients-dmr:$(DEV_TAG))
# <<< T16 oci-clients

# >>> T17 apt-clients
# The APT clients images of the Debian e2e set (R-DEB-035, Q-DEB-27: Debian 13 and 12, Ubuntu 24.04 and 22.04 at their pinned digests
# with curl and the forwarder, test/e2e/aptclients, docs/developer/e2e.md#the-apt-clients). Edit only between the markers.
.PHONY: apt-clients-image
apt-clients-image: ## Build the four APT clients images (the pinned Debian and Ubuntu images with the forwarder) into the local Docker; APT_CLIENTS_IMAGE_PREFIX, default quader-e2e-aptclients-
	test/e2e/aptclients/build.sh $(or $(APT_CLIENTS_IMAGE_PREFIX),quader-e2e-aptclients-)
# <<< T17 apt-clients

# >>> B4 ansible-clients-image
# The two Ansible client images of the e2e set `ansible` (R-ANS-032: the pinned Python images with ansible-core 2.17 and 2.21 and the
# forwarder, test/e2e/ansibleclients, docs/developer/e2e.md#the-ansible-clients). Edit only between the markers.
.PHONY: ansible-clients-image
ansible-clients-image: ## Build the two Ansible client images (ansible-core 2.17 and 2.21 on their pinned Python images with the forwarder) into the local Docker; ANSIBLE_CLIENTS_IMAGE_PREFIX, default quader-e2e-ansibleclients-
	test/e2e/ansibleclients/build.sh $(or $(ANSIBLE_CLIENTS_IMAGE_PREFIX),quader-e2e-ansibleclients-)
# <<< B4 ansible-clients-image

# >>> TF-5 terraform-clients-image
# The three Terraform client images of the e2e set `terraform` (formats/terraform.md R-TF-014: Terraform 1.5.7, the newest Terraform and the
# newest OpenTofu on the pinned Debian 13 slim image with the forwarder, test/e2e/terraformclients, docs/developer/e2e.md#the-terraform-clients).
# Edit only between the markers.
.PHONY: terraform-clients-image
terraform-clients-image: ## Build the three Terraform client images (Terraform 1.5.7, the newest Terraform, the newest OpenTofu on Debian 13 slim with the forwarder) into the local Docker; TERRAFORM_CLIENTS_IMAGE_PREFIX, default quader-e2e-terraformclients-
	test/e2e/terraformclients/build.sh $(or $(TERRAFORM_CLIENTS_IMAGE_PREFIX),quader-e2e-terraformclients-)
# <<< TF-5 terraform-clients-image

# >>> HF-5 huggingface-clients-image
# The two Hugging Face client images of the e2e set `huggingface` (formats/huggingface.md R-HF-017, Q-HF-14: hf of huggingface_hub with hf_xet on
# the pinned Python image, llama-cli of the pinned llama.cpp image, each with the forwarder, test/e2e/huggingfaceclients,
# docs/developer/e2e.md#the-hugging-face-clients). Edit only between the markers.
.PHONY: huggingface-clients-image
huggingface-clients-image: ## Build the two Hugging Face client images (hf with hf_xet on its pinned Python image, llama.cpp's llama-cli of its pinned image, with the forwarder) into the local Docker; HUGGINGFACE_CLIENTS_IMAGE_PREFIX, default quader-e2e-huggingfaceclients-
	test/e2e/huggingfaceclients/build.sh $(or $(HUGGINGFACE_CLIENTS_IMAGE_PREFIX),quader-e2e-huggingfaceclients-)
# <<< HF-5 huggingface-clients-image

# >>> OL-6 ollama-clients-image
# The Ollama client image of the e2e set `ollama` (formats/ollama.md R-OLL-021, Q-OLL-16: `bin/ollama` of the pinned release on the pinned
# Debian 13 slim image, test/e2e/ollamaclients, docs/developer/e2e.md#the-ollama-client). Edit only between the markers.
.PHONY: ollama-clients-image
ollama-clients-image: ## Build the Ollama client image (bin/ollama of the pinned release on Debian 13 slim) into the local Docker; OLLAMA_CLIENTS_IMAGE_PREFIX, default quader-e2e-ollamaclients-
	test/e2e/ollamaclients/build.sh $(or $(OLLAMA_CLIENTS_IMAGE_PREFIX),quader-e2e-ollamaclients-)
# <<< OL-6 ollama-clients-image

# >>> PY-9 pypi-clients-image
# The client image of the e2e set `pypi` (formats/pypi.md R-PYPI-019, Q-PYPI-21: pip, uv, Poetry and Twine of their pinned releases on the
# pinned Python image with the forwarder, test/e2e/pypiclients, docs/developer/e2e.md#the-pypi-clients). Edit only between the markers.
.PHONY: pypi-clients-image
pypi-clients-image: ## Build the PyPI client image (pip, uv, Poetry and Twine of their pins on the pinned Python image, with the forwarder) into the local Docker; PYPI_CLIENTS_IMAGE_PREFIX, default quader-e2e-pypiclients-
	test/e2e/pypiclients/build.sh $(or $(PYPI_CLIENTS_IMAGE_PREFIX),quader-e2e-pypiclients-)
# <<< PY-9 pypi-clients-image

# >>> MVN-11 maven-clients-image
# The client image of the e2e set `maven` (formats/maven.md R-MVN-019, R-MVN-026, Q-MVN-23: Maven and Gradle of their pinned releases on the
# pinned JDK 21 image, the deploy and dependency plugins prefetched, with the forwarder; test/e2e/mavenclients,
# docs/developer/e2e.md#the-maven-client). Edit only between the markers.
.PHONY: maven-clients-image
maven-clients-image: ## Build the Maven client image (Maven and Gradle of their pins on the pinned JDK 21 image, with the forwarder) into the local Docker; MAVEN_CLIENTS_IMAGE_PREFIX, default quader-e2e-mavenclients-
	test/e2e/mavenclients/build.sh $(or $(MAVEN_CLIENTS_IMAGE_PREFIX),quader-e2e-mavenclients-)
# <<< MVN-11 maven-clients-image

# >>> RPM-12 rpm-clients-image
# The three client images of the e2e set `rpm` (formats/rpm.md R-RPM-023, R-RPM-032, Q-RPM-28: AlmaLinux 10 with dnf 4, Fedora with dnf5 and
# openSUSE Leap 16 with zypper, each the official image at its pinned digest with the forwarder and nothing installed; test/e2e/rpmclients,
# docs/developer/e2e.md#the-rpm-clients). Edit only between the markers.
.PHONY: rpm-clients-image
rpm-clients-image: ## Build the three RPM client images (the pinned AlmaLinux 10, Fedora and openSUSE Leap 16 images with the forwarder) into the local Docker; RPM_CLIENTS_IMAGE_PREFIX, default quader-e2e-rpmclients-
	test/e2e/rpmclients/build.sh $(or $(RPM_CLIENTS_IMAGE_PREFIX),quader-e2e-rpmclients-)
# <<< RPM-12 rpm-clients-image

# >>> APK-10 apk-clients-image
# The client images of the e2e set `apk` (formats/alpine.md R-APK-020, R-APK-026, Q-APK-15: the official Alpine 3.25 and 3.22 images and
# OpenWrt 25.12's rootfs of the host's architecture at their pinned digests, with the forwarder; test/e2e/apkclients,
# docs/developer/e2e.md#the-apk-tests). Edit only between the markers.
.PHONY: apk-clients-image
apk-clients-image: ## Build the three apk client images (Alpine 3.25, Alpine 3.22 and OpenWrt 25.12 of their pins, with the forwarder) into the local Docker; APK_CLIENTS_IMAGE_PREFIX, default quader-e2e-apkclients-
	test/e2e/apkclients/build.sh $(or $(APK_CLIENTS_IMAGE_PREFIX),quader-e2e-apkclients-)
# <<< APK-10 apk-clients-image

# >>> CONDA-13 conda-clients-image
# The client image of the e2e set `conda` (formats/conda.md R-CONDA-020, R-CONDA-025, Q-CONDA-21: conda and mamba of the pinned Miniforge
# image and pixi's release binary of its pin, with the forwarder; test/e2e/condaclients, docs/developer/e2e.md#the-conda-tests). Edit only
# between the markers.
.PHONY: conda-clients-image
conda-clients-image: ## Build the conda client image (conda and mamba of the pinned Miniforge image, pixi of its pin, with the forwarder) into the local Docker; CONDA_CLIENTS_IMAGE_PREFIX, default quader-e2e-condaclients-
	test/e2e/condaclients/build.sh $(or $(CONDA_CLIENTS_IMAGE_PREFIX),quader-e2e-condaclients-)
# <<< CONDA-13 conda-clients-image

# >>> CARGO-10 cargo-clients-image
# The client image of the e2e set `cargo` (formats/cargo.md R-CARGO-021, R-CARGO-027, Q-CARGO-28: the official Rust image at its pinned
# digest, with the forwarder; test/e2e/cargoclients, docs/developer/e2e.md#the-cargo-tests). Edit only between the markers.
.PHONY: cargo-clients-image
cargo-clients-image: ## Build the Cargo client image (cargo and rustc of the pinned Rust image, with the forwarder) into the local Docker; CARGO_CLIENTS_IMAGE_PREFIX, default quader-e2e-cargoclients-
	test/e2e/cargoclients/build.sh $(or $(CARGO_CLIENTS_IMAGE_PREFIX),quader-e2e-cargoclients-)
# <<< CARGO-10 cargo-clients-image

# >>> COMPOSER-10 composer-clients-image
# The client image of the e2e set `composer` (formats/composer.md R-COMPOSER-023, R-COMPOSER-029, Q-COMPOSER-32: the official Composer image
# at its pinned digest, with the forwarder; test/e2e/composerclients, docs/developer/e2e.md#the-composer-tests). Edit only between the markers.
.PHONY: composer-clients-image
composer-clients-image: ## Build the Composer client image (Composer, PHP and curl of the pinned Composer image, with the forwarder) into the local Docker; COMPOSER_CLIENTS_IMAGE_PREFIX, default quader-e2e-composerclients-
	test/e2e/composerclients/build.sh $(or $(COMPOSER_CLIENTS_IMAGE_PREFIX),quader-e2e-composerclients-)
# <<< COMPOSER-10 composer-clients-image

# >>> GEMS-11 rubygems-clients-image
# The client image of the e2e set `rubygems` (formats/rubygems.md R-GEMS-022, R-GEMS-028, Q-GEMS-33: the official Ruby image at its pinned
# digest, with the forwarder; test/e2e/rubygemsclients, docs/developer/e2e.md#the-rubygems-tests). Edit only between the markers.
.PHONY: rubygems-clients-image
rubygems-clients-image: ## Build the RubyGems client image (gem and bundle of the pinned Ruby image, with the forwarder) into the local Docker; RUBYGEMS_CLIENTS_IMAGE_PREFIX, default quader-e2e-rubygemsclients-
	test/e2e/rubygemsclients/build.sh $(or $(RUBYGEMS_CLIENTS_IMAGE_PREFIX),quader-e2e-rubygemsclients-)
# <<< GEMS-11 rubygems-clients-image

# >>> PUB-11 pub-clients-image
# The client image of the e2e set `pub` (formats/pub.md R-PUB-024, R-PUB-027: the official Dart image at its pinned digest, with the
# forwarder; test/e2e/pubclients, docs/developer/e2e.md#the-pub-tests). Edit only between the markers.
.PHONY: pub-clients-image
pub-clients-image: ## Build the pub client image (dart pub of the pinned Dart image, with the forwarder) into the local Docker; PUB_CLIENTS_IMAGE_PREFIX, default quader-e2e-pubclients-
	test/e2e/pubclients/build.sh $(or $(PUB_CLIENTS_IMAGE_PREFIX),quader-e2e-pubclients-)
# <<< PUB-11 pub-clients-image

# >>> CONAN-11 conan-clients-image
# The client image of the e2e set `conan` (formats/conan.md R-CONAN-023, R-CONAN-030: Conan of its pin on the PyPI set's Python image, every
# download checked against test/e2e/conanclients/constraints.txt, with the forwarder; docs/developer/e2e.md#the-conan-tests). Edit only
# between the markers.
.PHONY: conan-clients-image
conan-clients-image: ## Build the Conan client image (conan of its pin on the PyPI set's Python image, with the forwarder) into the local Docker; CONAN_CLIENTS_IMAGE_PREFIX, default quader-e2e-conanclients-
	test/e2e/conanclients/build.sh $(or $(CONAN_CLIENTS_IMAGE_PREFIX),quader-e2e-conanclients-)
# <<< CONAN-11 conan-clients-image

# >>> CRAN-12 cran-clients-image
# The client image of the e2e set `cran` (formats/cran.md R-CRAN-022, R-CRAN-028, Q-CRAN-36: the official r-base image at its pinned
# digest with renv, remotes and pak of their pins, each file checked against its SHA-256, and the forwarder;
# docs/developer/e2e.md#the-cran-tests). Edit only between the markers.
.PHONY: cran-clients-image
cran-clients-image: ## Build the CRAN client image (R of the pinned r-base image with renv, remotes and pak, with the forwarder) into the local Docker; CRAN_CLIENTS_IMAGE_PREFIX, default quader-e2e-cranclients-
	test/e2e/cranclients/build.sh $(or $(CRAN_CLIENTS_IMAGE_PREFIX),quader-e2e-cranclients-)
# <<< CRAN-12 cran-clients-image

# >>> VSX-10 vsx-clients-image
# The client image of the e2e set `vsx` (formats/vsx.md R-VSX-026, Q-VSX-24, Q-VSX-79: code-server's release archive of its pin, checked
# against its SHA-256, on the pinned Debian 13 slim image, and the forwarder; docs/developer/e2e.md#the-vs-code-extension-tests). Edit only
# between the markers.
.PHONY: vsx-clients-image
vsx-clients-image: ## Build the VS Code extension client image (code-server of its pin on Debian 13 slim, with the forwarder) into the local Docker; VSX_CLIENTS_IMAGE_PREFIX, default quader-e2e-vsxclients-
	test/e2e/vsxclients/build.sh $(or $(VSX_CLIENTS_IMAGE_PREFIX),quader-e2e-vsxclients-)
# <<< VSX-10 vsx-clients-image

# >>> HEX-13 hex-clients-image
# The client image of the e2e set `hex` (formats/hex.md R-HEX-021, R-HEX-027, Q-HEX-38: Mix with the Hex archive and rebar3 of their pins,
# each checked against its digest, on the pinned Elixir image, and the forwarder; docs/developer/e2e.md#the-hex-tests). Edit only between the
# markers.
.PHONY: hex-clients-image
hex-clients-image: ## Build the Hex client image (Mix with the Hex archive and rebar3 of their pins on the Elixir image, with the forwarder) into the local Docker; HEX_CLIENTS_IMAGE_PREFIX, default quader-e2e-hexclients-
	test/e2e/hexclients/build.sh $(or $(HEX_CLIENTS_IMAGE_PREFIX),quader-e2e-hexclients-)
# <<< HEX-13 hex-clients-image

# >>> fuzz-stored-format
# The fuzz targets of the readers of the stored format of an encrypted connection (storage.md R-STOR-079, R-STOR-091,
# docs/developer/stored-content-encryption.md): the inverse of the stored size, the record, a whole object, a range and a staging
# tail. Their seeds run in every go test; the nightly job fuzz-stored-format of performance.yml runs each for five minutes, one
# after the other. Edit only between the markers.
STORED_FORMAT_FUZZ_TARGETS ?= FuzzPlainSize FuzzOpenRecord FuzzReadObject FuzzReadRange FuzzOpenTail
STORED_FORMAT_FUZZTIME ?= 5m

.PHONY: fuzz-stored-format
fuzz-stored-format: ## Fuzz every reader of the stored format (STORED_FORMAT_FUZZ_TARGETS) for STORED_FORMAT_FUZZTIME each (default 5m); a failing input stays in internal/blob/blobcrypt/testdata/fuzz
	@set -e; for fz in $(STORED_FORMAT_FUZZ_TARGETS); do \
	  echo "fuzz $$fz for $(STORED_FORMAT_FUZZTIME)"; \
	  go test ./internal/blob/blobcrypt -run '^$$' -fuzz "^$$fz\$$" -fuzztime $(STORED_FORMAT_FUZZTIME) -fuzzminimizetime $(FUZZMINIMIZETIME); \
	done
# <<< fuzz-stored-format

# >>> fuzz-readers
# The fuzz targets of every reader below internal/, without those of the stored format (fuzz-stored-format), in rotation within one budget
# (internal/tools/fuzzrotation, Q-ARCH-33440). Their seeds run in every go test; the nightly job fuzz-readers of
# performance.yml runs a day's share: a new target lengthens the round of days and not the night. A new input is shrunk for 100 ms and
# not for FUZZMINIMIZETIME: a turn of 40 s spent on shrinking tries a twentieth of the inputs. Edit only between the markers.
READERS_FUZZ_DIRS ?= internal
READERS_FUZZ_SKIP ?= internal/blob/blobcrypt
READERS_FUZZ_BUDGET ?= 12m
READERS_FUZZ_TARGETS ?= 15
READERS_FUZZ_DAY ?= $(shell date -u +%F)

.PHONY: fuzz-readers
fuzz-readers: ## Fuzz the day's share (READERS_FUZZ_DAY, default today in UTC; READERS_FUZZ_TARGETS, default 15) of the fuzz targets below READERS_FUZZ_DIRS without READERS_FUZZ_SKIP within READERS_FUZZ_BUDGET (default 12m, builds included); a failing input stays in the package's testdata/fuzz
	go run ./internal/tools/fuzzrotation -budget $(READERS_FUZZ_BUDGET) -targets $(READERS_FUZZ_TARGETS) -day $(READERS_FUZZ_DAY) -skip $(READERS_FUZZ_SKIP) $(READERS_FUZZ_DIRS)
# <<< fuzz-readers
