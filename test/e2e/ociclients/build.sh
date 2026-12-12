#!/usr/bin/env bash
# Builds the client images of the OCI acceptance suite (R-OCI-035, Q-OCI-21) into the local Docker: the static forwarder
# (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then Dockerfile.docker on the pinned dind image,
# Dockerfile.podman on the pinned Podman image, Dockerfile.cosign, the pinned cosign binary alone (signatures.md R-SIG-052), and
# Dockerfile.dmr, Docker Model Runner's `dmr` alone, built here from its module's source (formats/oci.md R-OCI-052).
# `make oci-clients-image` and deploy/dev/e2e.sh both call it.
#
#   build.sh [docker-image [podman-image [cosign-image [dmr-image]]]]
#     default quader-e2e-ociclients-{docker,podman,cosign,dmr}:<DEV_TAG>
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

docker_image="${1:-quader-e2e-ociclients-docker:$DEV_TAG}"
podman_image="${2:-quader-e2e-ociclients-podman:$DEV_TAG}"
cosign_image="${3:-quader-e2e-ociclients-cosign:$DEV_TAG}"
dmr_image="${4:-quader-e2e-ociclients-dmr:$DEV_TAG}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_OCICLIENTS_DOCKER_IMAGE E2E_OCICLIENTS_PODMAN_IMAGE E2E_OCICLIENTS_COSIGN_IMAGE E2E_OCICLIENTS_DMR_VERSION E2E_OCICLIENTS_DMR_SUM; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'chmod -R u+w "${build:?}" 2>/dev/null; rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)

# dmr: the module at the pinned version, refused unless its sum is the pin's; its dependencies are fetched once under a bound
# (.github/scripts/fetch.sh), and the build itself fetches nothing (GOPROXY=off). The repository's Go toolchain builds it.
fetch="$REPO_ROOT/.github/scripts/fetch.sh"
module="github.com/docker/model-runner@$E2E_OCICLIENTS_DMR_VERSION"
log "building dmr of $module for linux/$arch"
mkdir "$build/mod"
"$fetch" "the module $module from the Go module proxy" 300 3 sh -c 'cd "$1" && go mod download "$2"' sh "$build/mod" "$module"
info="$(cd "$build/mod" && go mod download -json "$module")"
sum="$(printf '%s\n' "$info" | sed -n 's/^[[:space:]]*"Sum": "\(.*\)",*$/\1/p')"
src="$(printf '%s\n' "$info" | sed -n 's/^[[:space:]]*"Dir": "\(.*\)",*$/\1/p')"
[ "$sum" = "$E2E_OCICLIENTS_DMR_SUM" ] || die "$module has the sum '$sum', tools/versions.env pins $E2E_OCICLIENTS_DMR_SUM"
[ -d "$src" ] || die "the Go module cache holds no directory for $module"
cp -R "$src" "$build/dmr-src"
chmod -R u+w "$build/dmr-src"
"$fetch" "the dependencies of $module from the Go module proxy" 600 3 sh -c 'cd "$1" && go mod download' sh "$build/dmr-src"
ldflags="-s -w -X main.Version=$E2E_OCICLIENTS_DMR_VERSION -X github.com/docker/model-runner/cmd/cli/desktop.Version=$E2E_OCICLIENTS_DMR_VERSION"
(cd "$build/dmr-src" && GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
  go build -trimpath -buildvcs=false -ldflags "$ldflags" -o "$build/dmr/dmr-linux-$arch" ./cmd/dmr)

dir="$REPO_ROOT/test/e2e/ociclients"
log "building $docker_image on $E2E_OCICLIENTS_DOCKER_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg DOCKER_IMAGE="$E2E_OCICLIENTS_DOCKER_IMAGE" \
  --build-context "fwd=$build" -f "$dir/Dockerfile.docker" -t "$docker_image" "$dir"
log "building $podman_image on $E2E_OCICLIENTS_PODMAN_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg PODMAN_IMAGE="$E2E_OCICLIENTS_PODMAN_IMAGE" \
  -f "$dir/Dockerfile.podman" -t "$podman_image" "$dir"
log "building $cosign_image on $E2E_OCICLIENTS_COSIGN_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg COSIGN_IMAGE="$E2E_OCICLIENTS_COSIGN_IMAGE" \
  -f "$dir/Dockerfile.cosign" -t "$cosign_image" "$dir"
log "building $dmr_image of dmr $E2E_OCICLIENTS_DMR_VERSION"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-context "dmr=$build/dmr" \
  -f "$dir/Dockerfile.dmr" -t "$dmr_image" "$dir"
# The images the tags named before are untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to them.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
