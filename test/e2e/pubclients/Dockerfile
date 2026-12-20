# The client image of the e2e set pub (formats/pub.md R-PUB-024, R-PUB-027, docs/developer/e2e.md#the-pub-tests): the official Dart image at
# its pinned digest, `dart pub` as the SDK brings it, plus the forwarder that lets it use the repository URL unchanged. Nothing is installed,
# so the client under test is what the digest says and the build fetches nothing but the base. It is a test image, never pushed, built by
# test/e2e/pubclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it as the system's
# certificate bundle) and any credential.
#
#   BASE_IMAGE   E2E_PUBCLIENTS_IMAGE of tools/versions.env
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
# The base image starts in /root, which a user without privileges may not read; dart looks for bin/ in its working directory and stops there.
WORKDIR /tmp
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
