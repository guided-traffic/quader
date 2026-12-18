#!/usr/bin/env bash
# Builds the three client images of the RPM e2e set (formats/rpm.md R-RPM-023, R-RPM-032, Q-RPM-28) into the local Docker: the static
# forwarder (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile on each pinned base image.
# `make rpm-clients-image` and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-rpmclients-: the images are <prefix>almalinux10:<DEV_TAG> (deploy/dev/dev-tag.sh: dev in
#                            the main checkout), fedora and leap16
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-rpmclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_RPMCLIENTS_ALMALINUX10_IMAGE E2E_RPMCLIENTS_FEDORA_IMAGE E2E_RPMCLIENTS_LEAP16_IMAGE; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
dir="$REPO_ROOT/test/e2e/rpmclients"
build_one() {
  local name="$1" base="$2"
  log "building ${prefix}${name}:$DEV_TAG on $base"
  docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$base" \
    --build-context "fwd=$build" -f "$dir/Dockerfile" -t "${prefix}${name}:$DEV_TAG" "$dir"
}
build_one almalinux10 "$E2E_RPMCLIENTS_ALMALINUX10_IMAGE"
build_one fedora "$E2E_RPMCLIENTS_FEDORA_IMAGE"
build_one leap16 "$E2E_RPMCLIENTS_LEAP16_IMAGE"
# The images the tags named before are untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to them.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
