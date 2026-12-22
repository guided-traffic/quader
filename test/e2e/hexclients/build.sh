#!/usr/bin/env bash
# Builds the client image of the e2e set hex (formats/hex.md R-HEX-021, R-HEX-027, Q-HEX-38) into the local Docker: the static forwarder
# (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile (the Hex archive and the rebar3 escript of their
# pins, each checked against its digest, and curl of its apt version) on the pinned Elixir image. `make hex-clients-image` and
# deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-hexclients-: the image is <prefix>mix:<DEV_TAG> (deploy/dev/dev-tag.sh: dev in the main
#                            checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-hexclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_HEXCLIENTS_IMAGE E2E_HEXCLIENTS_HEX_VERSION E2E_HEXCLIENTS_HEX_ELIXIR E2E_HEXCLIENTS_HEX_OTP E2E_HEXCLIENTS_HEX_SHA512 E2E_HEXCLIENTS_REBAR3_VERSION \
  E2E_HEXCLIENTS_REBAR3_SHA256 E2E_HEXCLIENTS_CURL_VERSION; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
image_ci_context "$build/ci"
dir="$REPO_ROOT/test/e2e/hexclients"
log "building ${prefix}mix:$DEV_TAG: Hex $E2E_HEXCLIENTS_HEX_VERSION and rebar3 $E2E_HEXCLIENTS_REBAR3_VERSION on $E2E_HEXCLIENTS_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_HEXCLIENTS_IMAGE" \
  --build-arg HEX_VERSION="$E2E_HEXCLIENTS_HEX_VERSION" --build-arg HEX_ELIXIR="$E2E_HEXCLIENTS_HEX_ELIXIR" \
  --build-arg HEX_OTP="$E2E_HEXCLIENTS_HEX_OTP" \
  --build-arg HEX_SHA512="$E2E_HEXCLIENTS_HEX_SHA512" \
  --build-arg REBAR3_VERSION="$E2E_HEXCLIENTS_REBAR3_VERSION" --build-arg REBAR3_SHA256="$E2E_HEXCLIENTS_REBAR3_SHA256" \
  --build-arg CURL_VERSION="$E2E_HEXCLIENTS_CURL_VERSION" \
  --build-context "fwd=$build" --build-context "ci=$build/ci" -f "$dir/Dockerfile" -t "${prefix}mix:$DEV_TAG" "$dir"
# The image the tag named before is untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to it.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
