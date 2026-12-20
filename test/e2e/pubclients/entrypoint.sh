#!/bin/sh
# Entrypoint of the pub client pod (test/e2e/pubclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge, so
# that the repository URLs (https://localhost:<edge port>/api/pub/...) work unchanged and their certificate is verified for `localhost`. dart
# trusts the dev CA through the system's certificate bundle, over which the pod manifest mounts it. The arguments are the forwarder's.
set -eu
test -s /etc/ssl/certs/ca-certificates.crt
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
