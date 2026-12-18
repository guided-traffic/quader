# One apk client of the e2e set apk (formats/alpine.md R-APK-020, R-APK-026, Q-APK-15, docs/developer/e2e.md#the-apk-tests): the official
# image of Alpine 3.25, Alpine 3.22 or OpenWrt 25.12 at its pinned digest, plus the forwarder that lets the client use the repository's base
# URL unchanged. Nothing is installed: apk, BusyBox wget (Alpine) and uclient-fetch (OpenWrt) are the image's own, so the client under test
# is what the digest says and the build fetches nothing but the base. It is a test image, never pushed, built by
# test/e2e/apkclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it; entrypoint.sh
# appends it to the bundle) and any credential.
#
#   BASE_IMAGE   one of the E2E_APKCLIENTS_*_IMAGE pins of tools/versions.env
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
