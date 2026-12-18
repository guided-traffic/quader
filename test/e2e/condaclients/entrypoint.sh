#!/bin/sh
# Entrypoint of the conda client pod (test/e2e/condaclients/Dockerfile): the clients trust the dev CA, appended to the two bundles they
# read (conda's and mamba's /opt/conda/ssl/cacert.pem, which certifi names too, and the system's, which pixi reads), and the forwarder
# carries 127.0.0.1:<edge port> and [::1]:<edge port> to the in-cluster edge, so that the repository's address
# (https://localhost:<edge port>/api/conda/...) works unchanged and its certificate is verified for `localhost`. The arguments are the
# forwarder's, starting with `-listen 127.0.0.1:<edge port>`.
set -eu
: "${QUADER_CA_FILE:?}"
test -s "$QUADER_CA_FILE"
cat "$QUADER_CA_FILE" >>/opt/conda/ssl/cacert.pem
cat "$QUADER_CA_FILE" >>/etc/ssl/certs/ca-certificates.crt
[ "$1" = -listen ] || { echo "entrypoint: the first argument must be -listen" >&2; exit 2; }
v4=$2
shift 2
/usr/local/bin/fwd -listen "[::1]:${v4##*:}" "$@" &
: >/tmp/ready
exec /usr/local/bin/fwd -listen "$v4" "$@"
