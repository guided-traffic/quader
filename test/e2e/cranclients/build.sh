#!/usr/bin/env bash
# Builds the client image of the e2e set cran (formats/cran.md R-CRAN-022, R-CRAN-028, Q-CRAN-36) into the local Docker: the static
# forwarder (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile (renv, remotes and pak of their pins,
# each file checked against its SHA-256) on the pinned r-base image. `make cran-clients-image` and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-cranclients-: the image is <prefix>r:<DEV_TAG> (deploy/dev/dev-tag.sh: dev in the main
#                            checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-cranclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_CRANCLIENTS_IMAGE E2E_CRANCLIENTS_RENV_VERSION E2E_CRANCLIENTS_RENV_SHA256 E2E_CRANCLIENTS_REMOTES_VERSION \
  E2E_CRANCLIENTS_REMOTES_SHA256 E2E_CRANCLIENTS_PAK_VERSION E2E_CRANCLIENTS_PAK_SHA256_LINUX_AMD64 E2E_CRANCLIENTS_PAK_SHA256_LINUX_ARM64; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
image_ci_context "$build/ci"
dir="$REPO_ROOT/test/e2e/cranclients"
log "building ${prefix}r:$DEV_TAG: renv $E2E_CRANCLIENTS_RENV_VERSION, remotes $E2E_CRANCLIENTS_REMOTES_VERSION and pak $E2E_CRANCLIENTS_PAK_VERSION on $E2E_CRANCLIENTS_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_CRANCLIENTS_IMAGE" \
  --build-arg RENV_VERSION="$E2E_CRANCLIENTS_RENV_VERSION" --build-arg RENV_SHA256="$E2E_CRANCLIENTS_RENV_SHA256" \
  --build-arg REMOTES_VERSION="$E2E_CRANCLIENTS_REMOTES_VERSION" --build-arg REMOTES_SHA256="$E2E_CRANCLIENTS_REMOTES_SHA256" \
  --build-arg PAK_VERSION="$E2E_CRANCLIENTS_PAK_VERSION" --build-arg PAK_SHA256_AMD64="$E2E_CRANCLIENTS_PAK_SHA256_LINUX_AMD64" \
  --build-arg PAK_SHA256_ARM64="$E2E_CRANCLIENTS_PAK_SHA256_LINUX_ARM64" \
  --build-context "fwd=$build" --build-context "ci=$build/ci" -f "$dir/Dockerfile" -t "${prefix}r:$DEV_TAG" "$dir"
# The image the tag named before is untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to it.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
