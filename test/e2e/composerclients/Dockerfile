# The client image of the e2e set composer (formats/composer.md R-COMPOSER-023, R-COMPOSER-029, Q-COMPOSER-32,
# docs/developer/e2e.md#the-composer-tests): the official Composer image at its pinned digest, Composer, PHP and curl as the image brings
# them, plus the forwarder that lets Composer use the repository URL unchanged. Nothing is installed, so the client under test is what the
# digest says and the build fetches nothing but the base. It is a test image, never pushed, built by test/e2e/composerclients/build.sh and
# loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it and names it in COMPOSER_CAFILE and CURL_CA_BUNDLE)
# and any credential.
#
#   BASE_IMAGE   E2E_COMPOSERCLIENTS_IMAGE of tools/versions.env
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
