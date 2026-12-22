# The client image of the e2e set hex (formats/hex.md R-HEX-021, R-HEX-027, Q-HEX-38, docs/developer/e2e.md#the-hex-tests): Mix of the
# official Elixir image at its pinned digest with the Hex client's archive installed, and the rebar3 escript of its pin in place of the
# older rebar3 the image brings, each file checked against its pinned digest before it is used; curl of its pinned apt version, which
# Mix's setup snippet runs to fetch the repository's public key (H-4686 ended); and the forwarder that lets the clients use the
# repository URL unchanged. It is a test image, never pushed, built by test/e2e/hexclients/build.sh and loaded into kind by
# deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it; Mix reads it from HEX_CACERTS_PATH, curl from CURL_CA_BUNDLE, rebar3
# from ssl_cacerts_path of its global configuration), the repository URL, its key and any credential (each case writes its own HOME).
#
#   BASE_IMAGE                    E2E_HEXCLIENTS_IMAGE of tools/versions.env
#   HEX_VERSION, HEX_ELIXIR,      E2E_HEXCLIENTS_HEX_VERSION, _HEX_ELIXIR and _HEX_OTP: the Hex client's release and the Elixir and
#   HEX_OTP                       the OTP it was built for
#   HEX_SHA512                    E2E_HEXCLIENTS_HEX_SHA512: the archive's SHA-512 of builds.hex.pm's installs list
#   REBAR3_VERSION, REBAR3_SHA256 E2E_HEXCLIENTS_REBAR3_VERSION and _REBAR3_SHA256: rebar3's release and its escript's SHA-256
#   CURL_VERSION                  E2E_HEXCLIENTS_CURL_VERSION: curl's exact apt version in the image's Debian release
#   --build-context fwd=<dir>     a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>      .github/scripts/apt-install.sh and fetch.sh (build.sh copies them): every fetch runs through one of
#                                 them, bounded per attempt and retried (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN
#                                 alone, in no layer
ARG BASE_IMAGE
FROM ${BASE_IMAGE} AS fetch
ARG HEX_VERSION
ARG HEX_ELIXIR
ARG HEX_OTP
ARG HEX_SHA512
ARG REBAR3_VERSION
ARG REBAR3_SHA256
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    QUADER_APT_OPTIONS="-o APT::Install-Recommends=false" bash /ci/apt-install.sh ca-certificates curl; \
    mkdir /out; \
    bash /ci/fetch.sh "Hex $HEX_VERSION for Elixir $HEX_ELIXIR on OTP $HEX_OTP from builds.hex.pm" 180 3 curl --fail --silent --show-error --location \
      --connect-timeout 10 --output "/out/hex-$HEX_VERSION.ez" "https://builds.hex.pm/installs/$HEX_ELIXIR/hex-$HEX_VERSION-otp-$HEX_OTP.ez"; \
    echo "$HEX_SHA512  /out/hex-$HEX_VERSION.ez" | sha512sum --check --strict -; \
    bash /ci/fetch.sh "rebar3 $REBAR3_VERSION from github.com" 180 3 curl --fail --silent --show-error --location \
      --connect-timeout 10 --output /out/rebar3 "https://github.com/erlang/rebar3/releases/download/$REBAR3_VERSION/rebar3"; \
    echo "$REBAR3_SHA256  /out/rebar3" | sha256sum --check --strict -

FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG HEX_VERSION
ARG REBAR3_VERSION
ARG CURL_VERSION
# curl without its recommended ca-certificates: the pod reaches the edge alone and trusts the dev CA through CURL_CA_BUNDLE.
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    QUADER_APT_OPTIONS="-o APT::Install-Recommends=false" bash /ci/apt-install.sh "curl=${CURL_VERSION}"; \
    rm -rf /var/lib/apt/lists/*
# The archive goes to MIX_ARCHIVES outside every HOME, so each case's HOME (~/.mix, ~/.hex, ~/.cache/rebar3, ~/.config/rebar3) starts empty
# and the client's user cannot change the archive. A Hex or a rebar3 that prints another version than its pin, or a Hex whose modules this
# OTP does not load (an archive built for another OTP), fails the build.
# The build's own runs of the BEAM map the JIT's code once (+JMsingle): its double mapping fails under the emulation of a cross build
# (linux/amd64 on an arm64 host: "failed_to_start_child,user,nouser") [V]. The image itself keeps the default.
ENV MIX_ARCHIVES=/opt/mix/archives
COPY --from=fetch /out /tmp/hexclients
RUN set -eu; \
    export ERL_FLAGS="+JMsingle true"; \
    home="$(mktemp -d)"; \
    HOME="$home" mix archive.install --force "/tmp/hexclients/hex-$HEX_VERSION.ez" >/dev/null; \
    install -m 0755 /tmp/hexclients/rebar3 "$(command -v rebar3)"; \
    rm -r /tmp/hexclients; \
    HOME="$home" mix archive | grep -qx "\* hex-$HEX_VERSION"; \
    test -z "$(HOME="$home" mix help hex.repo 2>&1 >/dev/null)"; \
    test "$(HOME="$home" rebar3 --version | sed -n 's/^rebar \([0-9][0-9.]*\) .*/\1/p')" = "$REBAR3_VERSION"; \
    rm -r "$home"
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
# The base image starts in /, which the client's user may not write to; each case works below /tmp.
WORKDIR /tmp
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
