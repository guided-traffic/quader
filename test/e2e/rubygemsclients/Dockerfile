# The client image of the e2e set rubygems (formats/rubygems.md R-GEMS-022, R-GEMS-028, Q-GEMS-33, docs/developer/e2e.md#the-rubygems-tests):
# the official Ruby image at its pinned digest, gem and bundle as the image brings them, plus the forwarder that lets both use the repository
# URL unchanged. Nothing is installed, so the clients under test are what the digest says and the build fetches nothing but the base. It is
# a test image, never pushed, built by test/e2e/rubygemsclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA
# (the pod mounts it and names it in SSL_CERT_FILE) and any credential.
#
#   BASE_IMAGE   E2E_RUBYGEMSCLIENTS_IMAGE of tools/versions.env
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
