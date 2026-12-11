#!/bin/sh
# Entrypoint of a Terraform client pod (test/e2e/terraformclients/Dockerfile): two forwarders carry the pod's loopback to the in-cluster
# edge, so that the addresses of the setup snippets work unchanged and the edge's certificate is verified for their names:
#   127.0.0.1:443          the bound hosts of the set's repositories, tf-registry.quader.localhost, tf-limits.quader.localhost and
#                          tf-remote.quader.localhost
#                          (hostAliases of the pod), on the port a TF_TOKEN_<host> variable can name: neither a module address nor
#                          the variable carries a port (formats/terraform.md R-TF-009); the forwarder carries the bytes, so the edge
#                          reads the host from the client's SNI
#   127.0.0.1:<edge port>  the main host, https://localhost:<edge port>: the repository URL of the publish and the API
# The client trusts the dev CA through SSL_CERT_FILE, which the pod manifest sets in the container's environment (the commands the tests
# exec inherit it).
#
#   quader-entrypoint.sh <edge port> <target host:port>
set -eu
: "${SSL_CERT_FILE:?}"
test -s "$SSL_CERT_FILE"
edge="$1" target="$2"
/usr/local/bin/fwd -listen 127.0.0.1:443 -to "$target" -target-file /tmp/target &
: >/tmp/ready
exec /usr/local/bin/fwd -listen "127.0.0.1:$edge" -to "$target" -target-file /tmp/target
