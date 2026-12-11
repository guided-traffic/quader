#!/usr/bin/env bash
# Builds the two client images of the Hugging Face e2e set (formats/huggingface.md R-HF-017, Q-HF-14) into the local Docker: the static
# forwarder (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then Dockerfile.hf (huggingface_hub of the pinned release
# with hf and hf_xet on the pinned Python image) and Dockerfile.llamacpp (the pinned llama.cpp image). `make huggingface-clients-image` and
# deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-huggingfaceclients-: the images are <prefix>hf:<DEV_TAG> and <prefix>llamacpp:<DEV_TAG>
#                            (DEV_TAG of deploy/dev/dev-tag.sh: dev in the main checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-huggingfaceclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_HUGGINGFACECLIENTS_HF_IMAGE E2E_HUGGINGFACECLIENTS_HF_VERSION E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
image_ci_context "$build/ci"
dir="$REPO_ROOT/test/e2e/huggingfaceclients"

log "building ${prefix}hf:$DEV_TAG: huggingface_hub $E2E_HUGGINGFACECLIENTS_HF_VERSION on $E2E_HUGGINGFACECLIENTS_HF_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_HUGGINGFACECLIENTS_HF_IMAGE" \
  --build-arg HF_VERSION="$E2E_HUGGINGFACECLIENTS_HF_VERSION" --build-context "fwd=$build" --build-context "ci=$build/ci" \
  -f "$dir/Dockerfile.hf" -t "${prefix}hf:$DEV_TAG" "$dir"

log "building ${prefix}llamacpp:$DEV_TAG on $E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE" \
  --build-context "fwd=$build" -f "$dir/Dockerfile.llamacpp" -t "${prefix}llamacpp:$DEV_TAG" "$dir"

# The images the tags named before are untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to them.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
