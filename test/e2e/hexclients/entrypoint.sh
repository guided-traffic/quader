#!/bin/sh
# Entrypoint of the Hex client pod (test/e2e/hexclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge, so
# that the repository URL (https://localhost:<edge port>/api/hex/...) works unchanged and its certificate is verified for `localhost`. Mix
# trusts the dev CA through HEX_CACERTS_PATH, which the pod manifest sets in the container's environment (the commands the tests exec
# inherit it); rebar3 through ssl_cacerts_path of each case's global configuration. The arguments are the forwarder's.
set -eu
: "${HEX_CACERTS_PATH:?}"
test -s "$HEX_CACERTS_PATH"
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
