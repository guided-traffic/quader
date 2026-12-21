#!/bin/sh
# Entrypoint of the CRAN client pod (test/e2e/cranclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge,
# so that the repository URL (https://localhost:<edge port>/api/cran/...) works unchanged and its certificate is verified for `localhost`.
# R's libcurl and pak trust the dev CA through CURL_CA_BUNDLE, which the pod manifest sets in the container's environment (the commands the
# tests exec inherit it). The arguments are the forwarder's.
set -eu
: "${CURL_CA_BUNDLE:?}"
test -s "$CURL_CA_BUNDLE"
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
