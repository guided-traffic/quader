# The client image of the e2e set vsx (formats/vsx.md R-VSX-026, Q-VSX-24, docs/developer/e2e.md#the-vs-code-extension-tests): code-server
# of its pinned release, the archive the project publishes for linux/<arch> (it carries its own Node), checked against its pinned SHA-256
# and unpacked on the pinned Debian 13 slim image, plus the forwarder that lets the editor use the repository URL unchanged. The archive is
# fetched and unpacked in a first stage, so curl and the archive are in no layer of the image. It is a test image, never pushed, built by
# test/e2e/vsxclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it and names it in
# NODE_EXTRA_CA_CERTS), the repository URL and any credential (each case's script sets EXTENSIONS_GALLERY from the setup's lines).
#
#   BASE_IMAGE                    E2E_VSXCLIENTS_BASE_IMAGE of tools/versions.env
#   VERSION                       E2E_VSXCLIENTS_CODESERVER_VERSION: code-server's release
#   SHA256_LINUX_AMD64, _ARM64    E2E_VSXCLIENTS_CODESERVER_SHA256_LINUX_AMD64 and _ARM64: the SHA-256 of the release's linux archive
#   --build-context fwd=<dir>     a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>      .github/scripts/apt-install.sh and fetch.sh (build.sh copies them): every fetch runs through one of
#                                 them, bounded per attempt and retried (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN
#                                 alone, in no layer
ARG BASE_IMAGE
FROM ${BASE_IMAGE} AS fetch
ARG TARGETARCH
ARG VERSION
ARG SHA256_LINUX_AMD64
ARG SHA256_LINUX_ARM64
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    QUADER_APT_OPTIONS="-o APT::Install-Recommends=false" bash /ci/apt-install.sh ca-certificates curl; \
    case "$TARGETARCH" in amd64) sum="$SHA256_LINUX_AMD64" ;; arm64) sum="$SHA256_LINUX_ARM64" ;; *) echo "no digest for linux/$TARGETARCH" >&2; exit 1 ;; esac; \
    file="/tmp/code-server-$VERSION-linux-$TARGETARCH.tar.gz"; \
    bash /ci/fetch.sh "code-server $VERSION for linux/$TARGETARCH from github.com" 300 3 curl --fail --silent --show-error --location \
      --connect-timeout 10 --output "$file" "https://github.com/coder/code-server/releases/download/v$VERSION/${file##*/}"; \
    echo "$sum  $file" | sha256sum --check --strict -; \
    mkdir /opt/code-server; \
    tar -xzf "$file" -C /opt/code-server --strip-components=1

FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG VERSION
COPY --from=fetch /opt/code-server /opt/code-server
# A release that prints another version than its pin fails the build. code-server writes a default configuration below HOME on its first
# start: a directory that goes with the RUN.
RUN set -eu; ln -s /opt/code-server/bin/code-server /usr/local/bin/code-server; \
    home="$(mktemp -d)"; \
    test "$(HOME="$home" code-server --version 2>/dev/null | sed -n 's/^\([0-9][0-9.]*\) .*/\1/p')" = "$VERSION"; \
    rm -r "$home"
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
# The base image starts in /, which the client's user may not write to; each case works below /tmp.
WORKDIR /tmp
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
