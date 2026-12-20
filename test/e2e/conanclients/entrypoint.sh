#!/bin/sh
# Entrypoint of the Conan client pod (test/e2e/conanclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge,
# so that the remote's URL (https://localhost:<edge port>/api/conan/...) works unchanged and its certificate is verified for `localhost`.
# Conan trusts the dev CA through core.net.http:cacert_path, which each case sets to the file the pod manifest mounts. The arguments are
# the forwarder's.
set -eu
test -s /etc/quader-ca/ca.crt
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
