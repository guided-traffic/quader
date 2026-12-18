#!/usr/bin/env bash
# Builds the three client images of the apk e2e set (formats/alpine.md R-APK-020, Q-APK-15) into the local Docker: the static forwarder
# (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile on each pinned base image. OpenWrt publishes one
# rootfs image per target, so its pin is the one of the host's architecture (x86-64 on amd64, armsr-armv8 on arm64). `make
# apk-clients-image` and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-apkclients-: the images are <prefix>alpine325:<DEV_TAG> (deploy/dev/dev-tag.sh: dev in
#                            the main checkout), alpine322 and openwrt2512
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-apkclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
openwrt="E2E_APKCLIENTS_OPENWRT_$(printf '%s' "$arch" | tr '[:lower:]' '[:upper:]')_IMAGE"
for v in E2E_APKCLIENTS_ALPINE325_IMAGE E2E_APKCLIENTS_ALPINE322_IMAGE "$openwrt"; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
dir="$REPO_ROOT/test/e2e/apkclients"
build_one() {
  local name="$1" base="$2"
  log "building ${prefix}${name}:$DEV_TAG on $base"
  docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$base" \
    --build-context "fwd=$build" -f "$dir/Dockerfile" -t "${prefix}${name}:$DEV_TAG" "$dir"
}
build_one alpine325 "$E2E_APKCLIENTS_ALPINE325_IMAGE"
build_one alpine322 "$E2E_APKCLIENTS_ALPINE322_IMAGE"
build_one openwrt2512 "${!openwrt}"
# The images the tags named before are untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to them.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
