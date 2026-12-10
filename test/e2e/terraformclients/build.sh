#!/usr/bin/env bash
# Builds the three client images of the Terraform e2e set (formats/terraform.md R-TF-014, Q-TF-4) into the local Docker: the static
# forwarder (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile for each pinned release on the pinned
# Debian 13 slim image: Terraform 1.5.7, the oldest supported release; the newest Terraform; the newest OpenTofu. `make terraform-clients-image`
# and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-terraformclients-: the images are <prefix>terraform15, <prefix>terraform and <prefix>tofu, each
#                            :<DEV_TAG> (DEV_TAG of deploy/dev/dev-tag.sh: dev in the main checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-terraformclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_TERRAFORMCLIENTS_BASE_IMAGE E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION E2E_TERRAFORMCLIENTS_TERRAFORM15_SHA256_LINUX_AMD64 \
  E2E_TERRAFORMCLIENTS_TERRAFORM15_SHA256_LINUX_ARM64 TERRAFORM_VERSION TERRAFORM_SHA256_LINUX_AMD64 TERRAFORM_SHA256_LINUX_ARM64 TOFU_VERSION \
  TOFU_SHA256_LINUX_AMD64 TOFU_SHA256_LINUX_ARM64; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
image_ci_context "$build/ci"
dir="$REPO_ROOT/test/e2e/terraformclients"
build_one() {
  local name="$1" client="$2" version="$3" amd64="$4" arm64="$5"
  log "building ${prefix}${name}:$DEV_TAG: $client $version on $E2E_TERRAFORMCLIENTS_BASE_IMAGE"
  docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_TERRAFORMCLIENTS_BASE_IMAGE" \
    --build-arg CLIENT="$client" --build-arg VERSION="$version" --build-arg SHA256_LINUX_AMD64="$amd64" --build-arg SHA256_LINUX_ARM64="$arm64" \
    --build-context "fwd=$build" --build-context "ci=$build/ci" -f "$dir/Dockerfile" -t "${prefix}${name}:$DEV_TAG" "$dir"
}
build_one terraform15 terraform "$E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION" "$E2E_TERRAFORMCLIENTS_TERRAFORM15_SHA256_LINUX_AMD64" \
  "$E2E_TERRAFORMCLIENTS_TERRAFORM15_SHA256_LINUX_ARM64"
build_one terraform terraform "$TERRAFORM_VERSION" "$TERRAFORM_SHA256_LINUX_AMD64" "$TERRAFORM_SHA256_LINUX_ARM64"
build_one tofu tofu "$TOFU_VERSION" "$TOFU_SHA256_LINUX_AMD64" "$TOFU_SHA256_LINUX_ARM64"
# The images the tags named before are untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to them.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
