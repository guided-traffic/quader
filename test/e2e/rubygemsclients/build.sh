#!/usr/bin/env bash
# Builds the client image of the e2e set rubygems (formats/rubygems.md R-GEMS-022, Q-GEMS-33) into the local Docker: the static forwarder
# (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile on the pinned Ruby image. `make
# rubygems-clients-image` and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-rubygemsclients-: the image is <prefix>ruby:<DEV_TAG> (deploy/dev/dev-tag.sh: dev in the
#                            main checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-rubygemsclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
[ -n "${E2E_RUBYGEMSCLIENTS_IMAGE:-}" ] || die "E2E_RUBYGEMSCLIENTS_IMAGE is not set in tools/versions.env"
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
dir="$REPO_ROOT/test/e2e/rubygemsclients"
log "building ${prefix}ruby:$DEV_TAG on $E2E_RUBYGEMSCLIENTS_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_RUBYGEMSCLIENTS_IMAGE" \
  --build-context "fwd=$build" -f "$dir/Dockerfile" -t "${prefix}ruby:$DEV_TAG" "$dir"
# The image the tag named before is untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to it.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
