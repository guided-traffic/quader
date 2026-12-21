#!/bin/sh
# Entrypoint of the VS Code extension client pod (test/e2e/vsxclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the
# in-cluster edge, so that the repository URL (https://localhost:<edge port>/api/vsx/...) works unchanged and its certificate is verified
# for `localhost`. code-server's Node trusts the dev CA through NODE_EXTRA_CA_CERTS, which the pod manifest sets in the container's
# environment (the commands the tests exec inherit it). The arguments are the forwarder's.
set -eu
: "${NODE_EXTRA_CA_CERTS:?}"
test -s "$NODE_EXTRA_CA_CERTS"
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
