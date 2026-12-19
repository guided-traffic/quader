#!/usr/bin/env bash
# Builds the client image of the Maven e2e set (formats/maven.md R-MVN-019, R-MVN-026, R-MVN-031, Q-MVN-23) into the local Docker: the
# static forwarder (test/e2e/clients/fwd, the one of the npm clients) for linux/<arch>, then the Dockerfile (Maven, Gradle and sbt of their
# pinned releases, the two Maven plugins of their pins and sbt's repository on the pinned Temurin JDK 21 image). `make maven-clients-image`
# and deploy/dev/e2e.sh both call it.
#
#   build.sh [tag-prefix]    default quader-e2e-mavenclients-: the image is <prefix>jdk21:<DEV_TAG> (DEV_TAG of deploy/dev/dev-tag.sh: dev
#                            in the main checkout)
#
# Environment: QUADER_E2E_CLIENTS_ARCH (amd64|arm64, default the host's).
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../deploy/dev" && pwd)/lib.sh"

prefix="${1:-quader-e2e-mavenclients-}"
arch="${QUADER_E2E_CLIENTS_ARCH:-$(arch)}"
for v in E2E_MAVENCLIENTS_IMAGE MAVEN_VERSION MAVEN_SHA512 GRADLE_VERSION GRADLE_SHA256 E2E_MAVENCLIENTS_SBT_VERSION \
  E2E_MAVENCLIENTS_SBT_SHA256 E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION E2E_MAVENCLIENTS_DEPENDENCY_PLUGIN_VERSION; do
  [ -n "${!v:-}" ] || die "$v is not set in tools/versions.env"
done
command -v docker >/dev/null 2>&1 || die "docker is required"

build="$(mktemp -d)"
trap 'rm -r "${build:?}"' EXIT
log "building the forwarder for linux/$arch"
(cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$build/fwd-linux-$arch" ./test/e2e/clients/fwd)
image_ci_context "$build/ci"
dir="$REPO_ROOT/test/e2e/mavenclients"

log "building ${prefix}jdk21:$DEV_TAG: Maven $MAVEN_VERSION, Gradle $GRADLE_VERSION, sbt $E2E_MAVENCLIENTS_SBT_VERSION on $E2E_MAVENCLIENTS_IMAGE"
docker buildx build --load --label quader.build=e2e-image --platform "linux/$arch" --build-arg BASE_IMAGE="$E2E_MAVENCLIENTS_IMAGE" \
  --build-arg MAVEN_VERSION="$MAVEN_VERSION" --build-arg MAVEN_SHA512="$MAVEN_SHA512" \
  --build-arg GRADLE_VERSION="$GRADLE_VERSION" --build-arg GRADLE_SHA256="$GRADLE_SHA256" \
  --build-arg SBT_VERSION="$E2E_MAVENCLIENTS_SBT_VERSION" --build-arg SBT_SHA256="$E2E_MAVENCLIENTS_SBT_SHA256" \
  --build-arg DEPLOY_PLUGIN_VERSION="$E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION" \
  --build-arg DEPENDENCY_PLUGIN_VERSION="$E2E_MAVENCLIENTS_DEPENDENCY_PLUGIN_VERSION" \
  --build-context "fwd=$build" --build-context "ci=$build/ci" -f "$dir/Dockerfile" -t "${prefix}jdk21:$DEV_TAG" "$dir"

# The image the tag named before is untagged now; the label (the Makefile's E2E_IMAGE_BUILD_LABEL) keeps the prune to it.
docker image prune --force --filter dangling=true --filter label=quader.build=e2e-image >/dev/null 2>&1 || log "the prune of the untagged e2e images failed; it fails nothing"
