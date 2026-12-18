#!/bin/sh
# Entrypoint of the Cargo client pod (test/e2e/cargoclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge,
# so that the repository URLs (https://localhost:<edge port>/api/cargo/...) work unchanged and their certificate is verified for `localhost`.
# Cargo trusts the dev CA alone through CARGO_HTTP_CAINFO, which the pod manifest sets in the container's environment (the commands the
# tests exec inherit it), so no request of a case reaches a host outside the cluster. The arguments are the forwarder's.
set -eu
: "${CARGO_HTTP_CAINFO:?}"
test -s "$CARGO_HTTP_CAINFO"
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
