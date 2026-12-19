#!/bin/sh
# Entrypoint of the Composer client pod (test/e2e/composerclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster
# edge, so that the repository URLs (https://localhost:<edge port>/api/composer/...) work unchanged and their certificate is verified for
# `localhost`. Composer trusts the dev CA alone through COMPOSER_CAFILE and curl through CURL_CA_BUNDLE, which the pod manifest sets in the
# container's environment (the commands the tests exec inherit them), so no request of a case reaches a host outside the cluster. The
# arguments are the forwarder's.
set -eu
: "${COMPOSER_CAFILE:?}" "${CURL_CA_BUNDLE:?}"
test -s "$COMPOSER_CAFILE"
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
