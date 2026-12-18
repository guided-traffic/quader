#!/usr/bin/env bash
# Builds the client image of the conda e2e set (formats/conda.md R-CONDA-020, R-CONDA-025, Q-CONDA-21) into the local Docker: the static
# forwarder (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile (pixi of its pin on the pinned
# Miniforge image, whose conda and mamba are the clients as it ships them). `make conda-clients-image` and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-condaclients-: the image is <prefix>miniforge:<DEV_TAG> (DEV_TAG of deploy/dev/dev-tag.sh:
#                            dev in the main checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-condaclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_CONDACLIENTS_IMAGE E2E_CONDACLIENTS_PIXI_VERSION E2E_CONDACLIENTS_PIXI_SHA256_LINUX_AMD64 E2E_CONDACLIENTS_PIXI_SHA256_LINUX_ARM64; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
image_ci_context "$build/ci"
dir="$REPO_ROOT/test/e2e/condaclients"

log "building ${prefix}miniforge:$DEV_TAG: pixi $E2E_CONDACLIENTS_PIXI_VERSION on $E2E_CONDACLIENTS_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_CONDACLIENTS_IMAGE" \
  --build-arg PIXI_VERSION="$E2E_CONDACLIENTS_PIXI_VERSION" --build-arg PIXI_SHA256_LINUX_AMD64="$E2E_CONDACLIENTS_PIXI_SHA256_LINUX_AMD64" \
  --build-arg PIXI_SHA256_LINUX_ARM64="$E2E_CONDACLIENTS_PIXI_SHA256_LINUX_ARM64" \
  --build-context "fwd=$build" --build-context "ci=$build/ci" -f "$dir/Dockerfile" -t "${prefix}miniforge:$DEV_TAG" "$dir"

# The image the tag named before is untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to it.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
