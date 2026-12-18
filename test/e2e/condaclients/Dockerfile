# The client image of the conda e2e set (formats/conda.md R-CONDA-020, R-CONDA-025, Q-CONDA-21, docs/developer/e2e.md#the-conda-tests):
# Miniforge's image at its pinned digest, with conda and mamba as it ships them, plus pixi's release binary of its pin, the archive checked
# against its pinned SHA-256 before it is unpacked, and the forwarder that lets the clients use the repository's address unchanged. A test
# image, never pushed, built by test/e2e/condaclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the
# pod mounts it; entrypoint.sh appends it to the bundles the clients read), the channels and any credential (each case writes the setup
# snippets into a home of its own).
#
#   BASE_IMAGE                  E2E_CONDACLIENTS_IMAGE of tools/versions.env
#   PIXI_VERSION                E2E_CONDACLIENTS_PIXI_VERSION, v<major>.<minor>.<patch>
#   PIXI_SHA256_LINUX_AMD64, PIXI_SHA256_LINUX_ARM64   the SHA-256 of pixi-<arch>-unknown-linux-musl.tar.gz of each architecture
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>    .github/scripts/fetch.sh (build.sh copies it): the download runs through it, bounded per attempt and
#                         retried (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN alone, in no layer
#
# What the image changes of the clients' configuration keeps them to Quader: Miniforge's /opt/conda/.condarc names the channel conda-forge
# and, for mamba, two public mirrors of it, which the set cannot reach, so it is emptied; pixi verifies TLS with its own copy of the
# public roots unless told to read the system's, which /etc/pixi/config.toml does. Neither changes a request to a repository.
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG PIXI_VERSION
ARG PIXI_SHA256_LINUX_AMD64
ARG PIXI_SHA256_LINUX_ARM64
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    case "$TARGETARCH" in amd64) arch=x86_64; sum="$PIXI_SHA256_LINUX_AMD64" ;; arm64) arch=aarch64; sum="$PIXI_SHA256_LINUX_ARM64" ;; \
      *) echo "no digest for linux/$TARGETARCH" >&2; exit 1 ;; esac; \
    file="/tmp/pixi-$arch-unknown-linux-musl.tar.gz"; \
    bash /ci/fetch.sh "pixi $PIXI_VERSION for linux/$TARGETARCH (github.com)" 180 3 wget --quiet --timeout=30 --output-document="$file" \
      "https://github.com/prefix-dev/pixi/releases/download/$PIXI_VERSION/${file##*/}"; \
    echo "$sum  $file" | sha256sum --check --strict -; \
    tar -xzf "$file" -C /usr/local/bin pixi; \
    rm "$file"; \
    test "$(pixi --version)" = "pixi ${PIXI_VERSION#v}"; \
    : >/opt/conda/.condarc; \
    mkdir -p /etc/pixi; printf 'tls-root-certs = "system"\n' >/etc/pixi/config.toml
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
