# The client of the Ollama e2e set (formats/ollama.md R-OLL-021, Q-OLL-16): `bin/ollama` of one Ollama release on the pinned Debian 13 slim
# image, and nothing else. The release's archive carries the GPU libraries beside the binary (1.7 GB); the set pulls and pushes and loads no
# model, so the image takes the binary alone. It is a test image, never pushed, built by test/e2e/ollamaclients/build.sh and loaded into
# kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it; SSL_CERT_FILE points the server's TLS at it, which Go reads on
# Linux), the proxy (HTTPS_PROXY of the pod) and the server's key, which `ollama serve` makes at its first start.
#
#   BASE_IMAGE            E2E_OLLAMACLIENTS_BASE_IMAGE of tools/versions.env
#   VERSION               the release, v<major>.<minor>.<patch> (E2E_OLLAMACLIENTS_VERSION)
#   SHA256_LINUX_AMD64, SHA256_LINUX_ARM64   the SHA-256 of the release's ollama-linux-<arch>.tar.zst, from its sha256sum.txt
#   --build-context ci=<dir>    .github/scripts/apt-install.sh and fetch.sh (build.sh copies them): every fetch of the build runs
#                         through one of them, bounded per attempt and retried, so a stalled mirror fails the build within minutes
#                         and names the fetch (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN alone, in no layer
ARG BASE_IMAGE
FROM ${BASE_IMAGE} AS release
ARG TARGETARCH
ARG VERSION
ARG SHA256_LINUX_AMD64
ARG SHA256_LINUX_ARM64
# The archive is checked against its pinned SHA-256 before the binary, its first entry, is unpacked; the archive stays in this stage.
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    QUADER_APT_OPTIONS="-o APT::Install-Recommends=false" bash /ci/apt-install.sh ca-certificates curl zstd; \
    case "$TARGETARCH" in amd64) sum="$SHA256_LINUX_AMD64" ;; arm64) sum="$SHA256_LINUX_ARM64" ;; *) echo "no digest for linux/$TARGETARCH" >&2; exit 1 ;; esac; \
    file="/tmp/ollama-linux-$TARGETARCH.tar.zst"; \
    bash /ci/fetch.sh "Ollama $VERSION for linux/$TARGETARCH from github.com" 600 2 curl --fail --silent --show-error --location \
      --connect-timeout 10 --output "$file" "https://github.com/ollama/ollama/releases/download/$VERSION/ollama-linux-$TARGETARCH.tar.zst"; \
    echo "$sum  $file" | sha256sum --check --strict -; \
    tar --zstd -xf "$file" -C /usr/local bin/ollama; \
    rm "$file"

FROM ${BASE_IMAGE}
ARG VERSION
COPY --from=release /usr/local/bin/ollama /usr/local/bin/ollama
# A release that prints another version than its pin fails the build; without a server the CLI names its own version in a warning.
RUN test "$(ollama --version 2>&1 | tail -n 1)" = "Warning: client version is ${VERSION#v}" && \
    useradd --uid 10001 --create-home --home-dir /home/ollama --shell /usr/sbin/nologin ollama
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
# The server runs without privileges; its models and its key live in its home.
USER 10001:10001
ENV HOME=/home/ollama
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
