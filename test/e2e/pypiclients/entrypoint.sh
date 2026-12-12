#!/bin/sh
# Entrypoint of the PyPI client pod (test/e2e/pypiclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge, so
# that the repository URLs (https://localhost:<edge port>/api/pypi/...) work unchanged and their certificate is verified for `localhost`. The
# clients trust the dev CA through SSL_CERT_FILE and REQUESTS_CA_BUNDLE, which the pod manifest sets in the container's environment (the
# commands the tests exec inherit them). The arguments are the forwarder's.
set -eu
: "${SSL_CERT_FILE:?}" "${REQUESTS_CA_BUNDLE:?}"
test -s "$SSL_CERT_FILE"
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
