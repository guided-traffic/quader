#!/usr/bin/env bash
# Builds the client image of the Ollama e2e set (formats/ollama.md R-OLL-021, Q-OLL-16) into the local Docker: `bin/ollama` of the pinned
# release on the pinned Debian 13 slim image (the Dockerfile). `make ollama-clients-image` and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-ollamaclients-: the image is <prefix>ollama:<DEV_TAG> (DEV_TAG of deploy/dev/dev-tag.sh:
#                            dev in the main checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-ollamaclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_OLLAMACLIENTS_BASE_IMAGE E2E_OLLAMACLIENTS_VERSION E2E_OLLAMACLIENTS_SHA256_LINUX_AMD64 E2E_OLLAMACLIENTS_SHA256_LINUX_ARM64; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
image_ci_context "$build/ci"
dir="$REPO_ROOT/test/e2e/ollamaclients"
log "building ${prefix}ollama:$DEV_TAG: Ollama $E2E_OLLAMACLIENTS_VERSION on $E2E_OLLAMACLIENTS_BASE_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_OLLAMACLIENTS_BASE_IMAGE" \
  --build-arg VERSION="$E2E_OLLAMACLIENTS_VERSION" --build-arg SHA256_LINUX_AMD64="$E2E_OLLAMACLIENTS_SHA256_LINUX_AMD64" \
  --build-arg SHA256_LINUX_ARM64="$E2E_OLLAMACLIENTS_SHA256_LINUX_ARM64" --build-context "ci=$build/ci" -f "$dir/Dockerfile" \
  -t "${prefix}ollama:$DEV_TAG" "$dir"
# The images the tag named before are untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to them.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
